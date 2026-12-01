package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// GetScopeDeptIDs 部门数据权限：返回当前登录用户可见的部门 ID 集合。
//
// 约定：ent_user_dept.user_id 对应 sys_users.id，取该用户所属部门及其全部子部门。
// 没有归属记录时返回 nil，表示不受部门限制（管理员/查看全部）。
// 返回空切片表示有归属但部门下无数据，调用方应当直接返回空结果。
func GetScopeDeptIDs(userID uint) ([]uint, error) {
	if userID == 0 {
		return nil, nil
	}
	var ud model.UserDept
	err := global.GVA_DB.Select("id", "dept_id").Where("user_id = ?", userID).First(&ud).Error
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if ud.DeptID == 0 {
		return nil, nil
	}

	// 逐层向下展开
	ids := []uint{ud.DeptID}
	frontier := []uint{ud.DeptID}
	for i := 0; i < 32 && len(frontier) > 0; i++ { // 深度上限防脏数据死循环
		var children []uint
		if err = global.GVA_DB.Model(&model.Department{}).
			Where("parent_id IN ?", frontier).
			Pluck("id", &children).Error; err != nil {
			return nil, err
		}
		if len(children) == 0 {
			break
		}
		ids = append(ids, children...)
		frontier = children
	}
	return ids, nil
}
