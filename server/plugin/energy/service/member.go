package service

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// DeptMember 部门成员（部门 + GVA 用户 + 职务）。
type DeptMember struct {
	UserID   uint   `json:"userId"`
	Username string `json:"username"`
	NickName string `json:"nickName"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	DeptID   uint   `json:"deptId"`
	Position string `json:"position"`
}

// GetDeptMembers 取某部门的成员，信息来自 GVA 的 sys_users。
func GetDeptMembers(deptID uint) ([]DeptMember, error) {
	list := []DeptMember{}
	if deptID == 0 {
		return list, nil
	}
	err := global.GVA_DB.
		Table("ent_user_dept AS ud").
		Select("ud.user_id, u.username, u.nick_name, u.phone, u.email, ud.dept_id, ud.position").
		Joins("LEFT JOIN sys_users u ON u.id = ud.user_id").
		Where("ud.dept_id = ? AND ud.deleted_at IS NULL", deptID).
		Order("ud.id asc").
		Scan(&list).Error
	return list, err
}

// AddDeptMember 把系统用户挂到部门上。一个用户只能属于一个部门，
// 重复挂靠时覆盖原部门，避免数据权限出现两个来源。
func AddDeptMember(userID, deptID uint, position string) error {
	if userID == 0 || deptID == 0 {
		return fmt.Errorf("请选择用户和部门")
	}
	ok, err := CrudExists[model.Department]("id = ?", deptID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("部门不存在")
	}
	// 用户必须真的存在于 sys_users，否则会留下悬空归属
	var cnt int64
	if err = global.GVA_DB.Table("sys_users").Where("id = ? AND deleted_at IS NULL", userID).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt == 0 {
		return fmt.Errorf("系统用户不存在")
	}

	var exist model.UserDept
	err = global.GVA_DB.Where("user_id = ?", userID).First(&exist).Error
	if err != nil && !isNotFound(err) {
		return err
	}
	if err == nil {
		return global.GVA_DB.Model(&model.UserDept{}).Where("id = ?", exist.ID).
			Updates(map[string]any{"dept_id": deptID, "position": position}).Error
	}
	return global.GVA_DB.Create(&model.UserDept{UserID: userID, DeptID: deptID, Position: position}).Error
}

// RemoveDeptMember 解除用户与部门的归属关系，只删映射，不动 sys_users。
func RemoveDeptMember(userID uint) error {
	if userID == 0 {
		return fmt.Errorf("请选择用户")
	}
	return global.GVA_DB.Where("user_id = ?", userID).Delete(&model.UserDept{}).Error
}
