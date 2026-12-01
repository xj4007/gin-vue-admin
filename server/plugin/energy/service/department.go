package service

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model/request"
	"gorm.io/gorm"
)

var Department = department{}

type department struct{}

func (s department) CreateDepartment(d *model.Department) error {
	if d.ParentID != 0 {
		var cnt int64
		if err := global.GVA_DB.Model(&model.Department{}).Where("id = ?", d.ParentID).Count(&cnt).Error; err != nil {
			return err
		}
		if cnt == 0 {
			return fmt.Errorf("上级部门不存在")
		}
	}
	var exist int64
	if err := global.GVA_DB.Model(&model.Department{}).Where("code = ?", d.Code).Count(&exist).Error; err != nil {
		return err
	}
	if exist > 0 {
		return fmt.Errorf("部门编号 %s 已存在", d.Code)
	}
	return global.GVA_DB.Create(d).Error
}

// DeleteDepartment 删除前必须保证没有下级部门、没有区域 / 人员 / 设备 / 仪表挂靠，
// 否则这些数据会变成孤儿，统计直接少算。
func (s department) DeleteDepartment(id uint) error {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var child int64
		if err := tx.Model(&model.Department{}).Where("parent_id = ?", id).Count(&child).Error; err != nil {
			return err
		}
		if child > 0 {
			return fmt.Errorf("该部门下还有 %d 个子部门，请先删除子部门", child)
		}
		for _, ref := range []struct {
			name  string
			model any
			where string
		}{
			{"区域", &model.Area{}, "dept_id = ?"},
			{"用户归属", &model.UserDept{}, "dept_id = ?"},
			{"设备", &model.Device{}, "dept_id = ?"},
			{"仪表", &model.Meter{}, "dept_id = ?"},
		} {
			var cnt int64
			if err := tx.Model(ref.model).Where(ref.where, id).Count(&cnt).Error; err != nil {
				return err
			}
			if cnt > 0 {
				return fmt.Errorf("该部门下还有 %d 条%s数据，请先处理", cnt, ref.name)
			}
		}
		return tx.Delete(&model.Department{}, id).Error
	})
}

func (s department) DeleteDepartmentByIds(ids []uint) error {
	for _, id := range ids {
		if err := s.DeleteDepartment(id); err != nil {
			return err
		}
	}
	return nil
}

func (s department) UpdateDepartment(d model.Department) error {
	if d.ParentID == d.ID && d.ID != 0 {
		return fmt.Errorf("上级部门不能是自己")
	}
	if d.ParentID != 0 {
		inSub, err := s.isDescendant(d.ID, d.ParentID)
		if err != nil {
			return err
		}
		if inSub {
			return fmt.Errorf("上级部门不能是自己的子部门")
		}
		var cnt int64
		if err = global.GVA_DB.Model(&model.Department{}).Where("id = ?", d.ParentID).Count(&cnt).Error; err != nil {
			return err
		}
		if cnt == 0 {
			return fmt.Errorf("上级部门不存在")
		}
	}
	var dup int64
	if err := global.GVA_DB.Model(&model.Department{}).Where("code = ? AND id <> ?", d.Code, d.ID).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return fmt.Errorf("部门编号 %s 已存在", d.Code)
	}
	return global.GVA_DB.Model(&model.Department{}).Where("id = ?", d.ID).Updates(map[string]any{
		"code":        d.Code,
		"name":        d.Name,
		"short_code":  d.ShortCode,
		"parent_id":   d.ParentID,
		"leader_name": d.LeaderName,
		"sort":        d.Sort,
	}).Error
}

// isDescendant 判断 candidate 是否在 rootID 的子树内，用于阻止把父部门挂到自己的子孙下面形成环
func (s department) isDescendant(rootID, candidate uint) (bool, error) {
	if rootID == 0 {
		return false, nil
	}
	cur := candidate
	for i := 0; i < 64 && cur != 0; i++ { // 深度上限防脏数据死循环
		if cur == rootID {
			return true, nil
		}
		var p model.Department
		if err := global.GVA_DB.Select("id", "parent_id").Where("id = ?", cur).First(&p).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return false, nil
			}
			return false, err
		}
		cur = p.ParentID
	}
	return false, nil
}

func (s department) GetDepartment(id uint) (model.Department, error) {
	var d model.Department
	err := global.GVA_DB.Where("id = ?", id).First(&d).Error
	return d, err
}

func (s department) GetDepartmentList(search request.DepartmentSearch, scope []uint) (list []model.Department, total int64, err error) {
	db := global.GVA_DB.Model(&model.Department{})
	if search.Keyword != "" {
		db = db.Where("name LIKE ? OR code LIKE ? OR leader_name LIKE ?",
			"%"+search.Keyword+"%", "%"+search.Keyword+"%", "%"+search.Keyword+"%")
	}
	if search.ParentID != nil {
		db = db.Where("parent_id = ?", *search.ParentID)
	}
	if scope != nil {
		if len(scope) == 0 {
			return []model.Department{}, 0, nil
		}
		db = db.Where("id IN ?", scope)
	}
	if err = db.Count(&total).Error; err != nil {
		return
	}
	db = db.Order("sort asc, id asc")
	if search.PageSize > 0 {
		db = db.Scopes(search.Paginate())
	}
	err = db.Find(&list).Error
	return
}

func (s department) GetDepartmentTree(scope []uint) ([]request.DepartmentTree, error) {
	var all []model.Department
	db := global.GVA_DB.Model(&model.Department{})
	if scope != nil {
		if len(scope) == 0 {
			return []request.DepartmentTree{}, nil
		}
		db = db.Where("id IN ?", scope)
	}
	if err := db.Order("sort asc, id asc").Find(&all).Error; err != nil {
		return nil, err
	}

	nodes := make(map[uint]*request.DepartmentTree, len(all))
	for _, d := range all {
		nodes[d.ID] = &request.DepartmentTree{
			ID: d.ID, Code: d.Code, Name: d.Name, ShortCode: d.ShortCode,
			ParentID: d.ParentID, LeaderName: d.LeaderName, Sort: d.Sort,
			Children: []request.DepartmentTree{},
		}
	}
	// 先挂到父节点的指针上，最后一次性递归拷值，避免按值拷贝丢失孙节点
	childrenOf := make(map[uint][]*request.DepartmentTree, len(all))
	roots := []*request.DepartmentTree{}
	for _, d := range all {
		n := nodes[d.ID]
		if p, ok := nodes[d.ParentID]; ok && d.ParentID != 0 {
			childrenOf[p.ID] = append(childrenOf[p.ID], n)
		} else {
			roots = append(roots, n)
		}
	}
	var build func(n *request.DepartmentTree) request.DepartmentTree
	build = func(n *request.DepartmentTree) request.DepartmentTree {
		out := *n
		out.Children = make([]request.DepartmentTree, 0, len(childrenOf[n.ID]))
		for _, c := range childrenOf[n.ID] {
			out.Children = append(out.Children, build(c))
		}
		return out
	}
	result := make([]request.DepartmentTree, 0, len(roots))
	for _, r := range roots {
		result = append(result, build(r))
	}
	return result, nil
}
