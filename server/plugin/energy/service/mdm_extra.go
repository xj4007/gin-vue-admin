package service

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 班组 / 计量单位 / 物料父子关系。

// ================= 班组 =================

// PrepareTeam 班组校验
func PrepareTeam(c *gin.Context, t *model.Team) error {
	if t.Code == "" {
		return fmt.Errorf("班组编码不能为空")
	}
	if t.Name == "" {
		return fmt.Errorf("班组名称不能为空")
	}
	if t.Status == "" {
		t.Status = "启用"
	}
	// 同编码查重，编辑时排除自己
	id := RecordID(c, t.ID)
	q := global.GVA_DB.Model(&model.Team{}).Where("code = ?", t.Code)
	if id > 0 {
		q = q.Where("id <> ?", id)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("班组编码「%s」已存在", t.Code)
	}
	return nil
}

// ================= 计量单位 =================

// PrepareUnit 计量单位校验
func PrepareUnit(c *gin.Context, u *model.Unit) error {
	if u.Code == "" {
		return fmt.Errorf("单位编码不能为空")
	}
	if u.Name == "" {
		return fmt.Errorf("单位名称不能为空")
	}
	if u.GroupCode == "" {
		return fmt.Errorf("请选择或填写单位组")
	}
	if u.Status == "" {
		u.Status = "启用"
	}

	// 基本单位换算率必须为 1，否则整组换算全乱
	if u.IsBase {
		u.Rate = 1
	}
	if u.Rate <= 0 {
		return fmt.Errorf("换算率必须大于 0（1 %s = ? 基本单位）", u.Name)
	}
	if u.Precision <= 0 {
		u.Precision = 4
	}

	id := RecordID(c, u.ID)
	q := global.GVA_DB.Model(&model.Unit{}).Where("code = ?", u.Code)
	if id > 0 {
		q = q.Where("id <> ?", id)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("单位编码「%s」已存在", u.Code)
	}

	// 一个单位组只能有一个基本单位
	if u.IsBase {
		q2 := global.GVA_DB.Model(&model.Unit{}).
			Where("group_code = ? AND is_base = ?", u.GroupCode, true)
		if id > 0 {
			q2 = q2.Where("id <> ?", id)
		}
		var baseN int64
		if err := q2.Count(&baseN).Error; err != nil {
			return err
		}
		if baseN > 0 {
			return fmt.Errorf("单位组「%s」已经有基本单位了，一个组只能有一个", u.GroupName)
		}
	}
	return nil
}

// ConvertUnit 单位换算：把 qty 从 fromUnit 换到 toUnit。
//
// 只在同一单位组内可换，跨组直接报错——重量换体积没有意义，
// 除非知道密度（那属于物料属性，不该让单位配置去猜）。
func ConvertUnit(qty float64, fromCode, toCode string) (float64, error) {
	if fromCode == toCode {
		return qty, nil
	}
	var from, to model.Unit
	if err := global.GVA_DB.Where("code = ?", fromCode).First(&from).Error; err != nil {
		return 0, fmt.Errorf("单位「%s」不存在", fromCode)
	}
	if err := global.GVA_DB.Where("code = ?", toCode).First(&to).Error; err != nil {
		return 0, fmt.Errorf("单位「%s」不存在", toCode)
	}
	if from.GroupCode != to.GroupCode {
		return 0, fmt.Errorf("「%s」和「%s」不在同一个单位组，不能直接换算",
			from.Name, to.Name)
	}
	// 先换到基本单位，再换到目标单位
	base := qty * from.Rate
	return roundN(base/to.Rate, 6), nil
}

// UnitGroups 取所有单位组，前端按组展示
type UnitGroup struct {
	GroupCode string       `json:"groupCode"`
	GroupName string       `json:"groupName"`
	BaseName  string       `json:"baseName"`
	Units     []model.Unit `json:"units"`
}

func UnitGroups() ([]UnitGroup, error) {
	var list []model.Unit
	if err := global.GVA_DB.Where("status = ?", "启用").
		Order("group_code asc, is_base desc, rate asc").Find(&list).Error; err != nil {
		return nil, err
	}
	out := []UnitGroup{}
	idx := map[string]int{}
	for _, u := range list {
		i, ok := idx[u.GroupCode]
		if !ok {
			i = len(out)
			idx[u.GroupCode] = i
			out = append(out, UnitGroup{
				GroupCode: u.GroupCode, GroupName: u.GroupName,
			})
		}
		if u.IsBase {
			out[i].BaseName = u.Name
		}
		out[i].Units = append(out[i].Units, u)
	}
	return out, nil
}

// ================= 物料父子关系 =================

// MaterialLinkView 父子关系展示行
type MaterialLinkView struct {
	ID        uint    `json:"id"`
	ChildID   uint    `json:"childId"`
	ChildCode string  `json:"childCode"`
	ChildName string  `json:"childName"`
	ChildSpec string  `json:"childSpec"`
	ChildUnit string  `json:"childUnit"`
	Qty       float64 `json:"qty"`
	Unit      string  `json:"unit"`
	Remark    string  `json:"remark"`
	FromBom   bool    `json:"fromBom"` // 来源是配方（只读）
}

// MaterialParentView 某物料「被谁用到」
type MaterialParentView struct {
	ParentID   uint    `json:"parentId"`
	ParentCode string  `json:"parentCode"`
	ParentName string  `json:"parentName"`
	Qty        float64 `json:"qty"`
	Unit       string  `json:"unit"`
	FromBom    bool    `json:"fromBom"`
}

// MaterialChildren 取某物料的子项。
//
// 两个来源合并展示：
//
//	① mdm_material_link  手工维护的结构关系（可增删）
//	② mdm_bom_line       配方定义的原料（只读，点进配方管理改）
//
// 这样用户不必理解"配方和父子关系有什么区别"，一眼看全。
func MaterialChildren(materialID uint) ([]MaterialLinkView, error) {
	shown := map[uint]bool{}
	out := []MaterialLinkView{}

	// ① 直接关联
	var links []model.MaterialLink
	if err := global.GVA_DB.Where("parent_id = ?", materialID).Find(&links).Error; err != nil {
		return nil, err
	}
	if len(links) > 0 {
		ids := make([]uint, 0, len(links))
		for _, l := range links {
			ids = append(ids, l.ChildID)
		}
		mats := map[uint]model.Material{}
		var rows []model.Material
		if err := global.GVA_DB.Select("id", "code", "name", "spec", "unit").
			Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, m := range rows {
			mats[m.ID] = m
		}
		for _, l := range links {
			m := mats[l.ChildID]
			out = append(out, MaterialLinkView{
				ID: l.ID, ChildID: l.ChildID,
				ChildCode: m.Code, ChildName: m.Name, ChildSpec: m.Spec, ChildUnit: m.Unit,
				Qty: l.Qty, Unit: l.Unit, Remark: l.Remark, FromBom: false,
			})
			shown[l.ChildID] = true
		}
	}

	// ② 配方里的原料
	var bomLines []struct {
		BomID   uint
		ChildID uint
		Qty     float64
		Unit    string
	}
	if err := global.GVA_DB.Table("mdm_bom_line AS l").
		Select("l.bom_id, l.material_id AS child_id, l.qty, l.unit").
		Joins("JOIN mdm_bom AS b ON b.id = l.bom_id AND b.deleted_at IS NULL").
		Where("b.material_id = ? AND b.status = ?", materialID, "启用").
		Find(&bomLines).Error; err != nil {
		return nil, err
	}
	if len(bomLines) > 0 {
		ids := make([]uint, 0, len(bomLines))
		for _, b := range bomLines {
			ids = append(ids, b.ChildID)
		}
		var rows []model.Material
		if err := global.GVA_DB.Select("id", "code", "name", "spec", "unit").
			Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		mats := map[uint]model.Material{}
		for _, m := range rows {
			mats[m.ID] = m
		}
		for _, b := range bomLines {
			if shown[b.ChildID] {
				continue // 直接关联里已经有了，不重复列
			}
			m := mats[b.ChildID]
			out = append(out, MaterialLinkView{
				ChildID:   b.ChildID,
				ChildCode: m.Code, ChildName: m.Name, ChildSpec: m.Spec, ChildUnit: m.Unit,
				Qty: b.Qty, Unit: b.Unit, FromBom: true,
			})
		}
	}
	return out, nil
}

// MaterialParents 取某物料「被谁用到」
func MaterialParents(materialID uint) ([]MaterialParentView, error) {
	shown := map[uint]bool{}
	out := []MaterialParentView{}

	var links []model.MaterialLink
	if err := global.GVA_DB.Where("child_id = ?", materialID).Find(&links).Error; err != nil {
		return nil, err
	}
	if len(links) > 0 {
		ids := make([]uint, 0, len(links))
		for _, l := range links {
			ids = append(ids, l.ParentID)
		}
		mats := map[uint]model.Material{}
		var rows []model.Material
		if err := global.GVA_DB.Select("id", "code", "name").
			Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, m := range rows {
			mats[m.ID] = m
		}
		for _, l := range links {
			m := mats[l.ParentID]
			out = append(out, MaterialParentView{
				ParentID: l.ParentID, ParentCode: m.Code, ParentName: m.Name,
				Qty: l.Qty, Unit: l.Unit, FromBom: false,
			})
			shown[l.ParentID] = true
		}
	}

	var bomParents []struct {
		ParentID uint
		Qty      float64
		Unit     string
	}
	if err := global.GVA_DB.Table("mdm_bom_line AS l").
		Select("b.material_id AS parent_id, l.qty, l.unit").
		Joins("JOIN mdm_bom AS b ON b.id = l.bom_id AND b.deleted_at IS NULL").
		Where("l.material_id = ? AND l.deleted_at IS NULL AND b.status = ?", materialID, "启用").
		Find(&bomParents).Error; err != nil {
		return nil, err
	}
	if len(bomParents) > 0 {
		ids := make([]uint, 0, len(bomParents))
		for _, b := range bomParents {
			ids = append(ids, b.ParentID)
		}
		var rows []model.Material
		if err := global.GVA_DB.Select("id", "code", "name").
			Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		mats := map[uint]model.Material{}
		for _, m := range rows {
			mats[m.ID] = m
		}
		for _, b := range bomParents {
			if shown[b.ParentID] {
				continue
			}
			m := mats[b.ParentID]
			out = append(out, MaterialParentView{
				ParentID: b.ParentID, ParentCode: m.Code, ParentName: m.Name,
				Qty: b.Qty, Unit: b.Unit, FromBom: true,
			})
		}
	}
	return out, nil
}

// SaveMaterialLinks 整批替换某物料的直接子项关联
func SaveMaterialLinks(parentID uint, links []model.MaterialLink) error {
	var mat model.Material
	if err := global.GVA_DB.First(&mat, parentID).Error; err != nil {
		return fmt.Errorf("父项物料不存在")
	}

	seen := map[uint]bool{}
	for i, l := range links {
		if l.ChildID == 0 {
			return fmt.Errorf("第 %d 行：请选择子项物料", i+1)
		}
		if l.ChildID == parentID {
			return fmt.Errorf("第 %d 行：子项不能是物料自己", i+1)
		}
		if seen[l.ChildID] {
			return fmt.Errorf("第 %d 行：子项重复", i+1)
		}
		seen[l.ChildID] = true
		if l.Qty < 0 {
			return fmt.Errorf("第 %d 行：用量不能为负", i+1)
		}
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("parent_id = ?", parentID).Delete(&model.MaterialLink{}).Error; err != nil {
			return err
		}
		if len(links) == 0 {
			return nil
		}
		for i := range links {
			links[i].ID = 0
			links[i].ParentID = parentID
			if links[i].Unit == "" {
				links[i].Unit = MaterialUnit(tx, links[i].ChildID)
			}
		}
		return tx.CreateInBatches(links, 100).Error
	})
}
