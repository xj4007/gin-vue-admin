package service

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	systemservice "github.com/flipped-aurora/gin-vue-admin/server/service/system"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 主数据业务逻辑。

// PrepareMaterial 物料校验。
//
// 编码唯一性必须在这里查：GVA 的唯一索引报错信息是数据库原文，
// 直接抛给用户就是「Error 1062: Duplicate entry ...」。
func PrepareMaterial(c *gin.Context, m *model.Material) error {
	if m.Code == "" {
		return fmt.Errorf("物料编码不能为空")
	}
	if m.Name == "" {
		return fmt.Errorf("物料名称不能为空")
	}
	if m.Category == "" {
		return fmt.Errorf("请选择物料类别")
	}
	if m.Status == "" {
		m.Status = "启用"
	}
	// 单位从单位表选了编码，就把中文名同步过来：
	// 单据上存的是中文单位（"吨"），换算用编码（TON）。
	// 必须先同步再校验 Unit，否则只传 unitCode 的新建请求会被误判为"没填基本单位"。
	if m.UnitCode != "" {
		SyncMaterialUnit(m)
		if m.Unit == "" {
			return fmt.Errorf("所选计量单位不存在")
		}
	}
	if m.Unit == "" {
		return fmt.Errorf("请填写基本单位")
	}

	// 同编码查重，编辑时排除自己
	id := RecordID(c, m.ID)
	q := global.GVA_DB.Model(&model.Material{}).Where("code = ?", m.Code)
	if id > 0 {
		q = q.Where("id <> ?", id)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("物料编码「%s」已存在", m.Code)
	}

	// 纯度/水分是百分比，超出 100 基本是录错了
	if m.Purity > 100 {
		return fmt.Errorf("纯度不能大于 100%%")
	}
	if m.Moisture > 100 {
		return fmt.Errorf("水分不能大于 100%%")
	}
	return nil
}

// MaterialOptionsByCategories 按类别取物料选项，供配方/单据的下拉使用。
// categories 为空时返回全部启用物料。
func MaterialOptionsByCategories(categories []string) ([]model.Material, error) {
	db := global.GVA_DB.Select("id", "code", "name", "category", "unit", "spec").
		Where("status = ?", "启用")
	if len(categories) > 0 {
		db = db.Where("category IN ?", categories)
	}
	var list []model.Material
	err := db.Order("code asc").Find(&list).Error
	return list, err
}

// BomLines 取配方明细，带上物料名称/类别/单位，前端不用再查一次物料表
func BomLines(bomID uint) ([]BomLineView, error) {
	var lines []model.BomLine
	if err := global.GVA_DB.Where("bom_id = ?", bomID).Order("seq asc, id asc").
		Find(&lines).Error; err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return []BomLineView{}, nil
	}

	ids := make([]uint, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.MaterialID)
	}
	var mats []model.Material
	if err := global.GVA_DB.Select("id", "code", "name", "category", "unit", "spec").
		Where("id IN ?", ids).Find(&mats).Error; err != nil {
		return nil, err
	}
	idx := make(map[uint]model.Material, len(mats))
	for _, m := range mats {
		idx[m.ID] = m
	}

	out := make([]BomLineView, 0, len(lines))
	for _, l := range lines {
		m := idx[l.MaterialID]
		out = append(out, BomLineView{
			BomLine: l,
			Code:    m.Code, Name: m.Name, Category: m.Category, Spec: m.Spec,
		})
	}
	return out, nil
}

// BomLineView 配方行 + 物料信息
type BomLineView struct {
	model.BomLine
	Code     string `json:"code"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Spec     string `json:"spec"`
}

// SaveBomLines 保存配方明细：先清后建，整批替换。
//
// 配方可以投原料、辅料、半成品；成品和副产品是产出物，不能当投料。
// 校验放在一个事务外，先把物料一次性查出来，避免逐行查库。
func SaveBomLines(bomID uint, lines []model.BomLine) error {
	var bom model.Bom
	if err := global.GVA_DB.First(&bom, bomID).Error; err != nil {
		return fmt.Errorf("配方不存在")
	}

	ids := make([]uint, 0, len(lines))
	for _, l := range lines {
		if l.MaterialID > 0 {
			ids = append(ids, l.MaterialID)
		}
	}
	mats := make(map[uint]model.Material, len(ids))
	if len(ids) > 0 {
		var list []model.Material
		if err := global.GVA_DB.Select("id", "code", "name", "category", "unit").
			Where("id IN ?", ids).Find(&list).Error; err != nil {
			return err
		}
		for _, m := range list {
			mats[m.ID] = m
		}
	}

	seen := map[uint]bool{}
	for i := range lines {
		l := &lines[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：配比用量必须大于 0", i+1)
		}
		m, ok := mats[l.MaterialID]
		if !ok {
			return fmt.Errorf("第 %d 行：物料不存在", i+1)
		}
		if l.MaterialID == bom.MaterialID {
			return fmt.Errorf("第 %d 行：物料不能与产出物料相同", i+1)
		}
		if !model.IsBomInputCategory(m.Category) {
			return fmt.Errorf("第 %d 行：「%s」是%s，配方只能选原料/辅料/半成品", i+1, m.Name, m.Category)
		}
		if seen[l.MaterialID] {
			return fmt.Errorf("第 %d 行：物料重复", i+1)
		}
		seen[l.MaterialID] = true
		// 单位没填时用物料的基本单位兜底，避免单据上出现空单位
		if l.Unit == "" {
			l.Unit = m.Unit
		}
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("bom_id = ?", bomID).Delete(&model.BomLine{}).Error; err != nil {
			return err
		}
		if len(lines) == 0 {
			return nil
		}
		for i := range lines {
			lines[i].ID = 0
			lines[i].BomID = bomID
			if lines[i].Seq <= 0 {
				lines[i].Seq = i + 1
			}
			if lines[i].LossRate > 0 && lines[i].LossRate >= 1 {
				return fmt.Errorf("第 %d 行：损耗率应在 0~1 之间（0.02 表示 2%%）", i+1)
			}
		}
		return tx.CreateInBatches(lines, 100).Error
	})
}

// RouteSteps 取工艺步骤
func RouteSteps(routeID uint) ([]model.RouteStep, error) {
	var list []model.RouteStep
	err := global.GVA_DB.Where("route_id = ?", routeID).Order("seq asc, id asc").Find(&list).Error
	if list == nil {
		list = []model.RouteStep{}
	}
	return list, err
}

type DeviceClassOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// DeviceClassOptions 返回「设备分类」字典里启用中的分类，设备台账与工序步骤共用。
func DeviceClassOptions() ([]DeviceClassOption, error) {
	dict, err := systemservice.DictionaryServiceApp.GetSysDictionary(model.DeviceClassDictType, 0, nil)
	options := make([]DeviceClassOption, 0, len(dict.SysDictionaryDetails))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return options, nil
	}
	if err != nil {
		return nil, err
	}
	for _, detail := range dict.SysDictionaryDetails {
		if detail.Value != "" {
			options = append(options, DeviceClassOption{Label: detail.Label, Value: detail.Value})
		}
	}
	return options, nil
}

// SaveRouteSteps 保存工艺步骤：先清后建，整批替换。
func SaveRouteSteps(routeID uint, steps []model.RouteStep) error {
	var rt model.Route
	if err := global.GVA_DB.First(&rt, routeID).Error; err != nil {
		return fmt.Errorf("工艺路线不存在")
	}
	for i, s := range steps {
		if strings.TrimSpace(s.StepName) == "" {
			return fmt.Errorf("第 %d 步：工序名称不能为空", i+1)
		}
		if hours, err := strconv.ParseFloat(strings.TrimSpace(string(s.StdHours)), 64); err == nil && hours < 0 {
			return fmt.Errorf("第 %d 步：标准时长不能为负", i+1)
		}
		for _, field := range []struct {
			label string
			value model.RouteParameter
		}{
			{"标准时长", s.StdHours}, {"温度", s.Temperature}, {"压力", s.Pressure},
		} {
			if utf8.RuneCountInString(string(field.value)) > model.RouteParameterMaxLength {
				return fmt.Errorf("第 %d 步：%s不能超过 %d 个字符", i+1, field.label, model.RouteParameterMaxLength)
			}
		}
		if utf8.RuneCountInString(s.DeviceClass) > 40 {
			return fmt.Errorf("第 %d 步：设备类型的字典值不能超过 40 个字符", i+1)
		}
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("route_id = ?", routeID).Delete(&model.RouteStep{}).Error; err != nil {
			return err
		}
		if len(steps) == 0 {
			return nil
		}
		for i := range steps {
			steps[i].ID = 0
			steps[i].RouteID = routeID
			steps[i].Seq = i + 1
		}
		return tx.CreateInBatches(steps, 100).Error
	})
}

// FindDefaultBom 找某物料当前启用的配方（取最新一条）
func FindDefaultBom(materialID uint) (*model.Bom, error) {
	var bom model.Bom
	err := global.GVA_DB.Where("material_id = ? AND status = ?", materialID, "启用").
		Order("id desc").First(&bom).Error
	if err != nil {
		return nil, err
	}
	return &bom, nil
}

// FindDefaultRoute 找某物料当前启用的工艺路线
func FindDefaultRoute(materialID uint) (*model.Route, error) {
	var rt model.Route
	err := global.GVA_DB.Where("material_id = ? AND status = ?", materialID, "启用").
		Order("id desc").First(&rt).Error
	if err != nil {
		return nil, err
	}
	return &rt, nil
}
