package service

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 各基础数据模块的业务规则。公共 CRUD 在 crud.go，这里只放「这一张表特有」的东西：
// 唯一性、必填、关联引用检查、单行约束。

// ---- 企业档案（单行） ----

// GetEnterprise 企业档案全库只有一行；没有则返回空结构，前端按「未填写」展示。
func GetEnterprise() (model.Enterprise, error) {
	var e model.Enterprise
	err := global.GVA_DB.Order("id asc").First(&e).Error
	if isNotFound(err) {
		return model.Enterprise{}, nil
	}
	return e, err
}

// SaveEnterprise 有则更新、无则创建，永远只有一行。
func SaveEnterprise(e *model.Enterprise) error {
	if e.Name == "" {
		return fmt.Errorf("企业名称不能为空")
	}
	cur, err := GetEnterprise()
	if err != nil {
		return err
	}
	if cur.ID == 0 {
		return global.GVA_DB.Create(e).Error
	}
	e.ID = cur.ID
	return CrudUpdate(cur.ID, e)
}

// ---- 区域 ----

func PrepareArea(a *model.Area) error {
	if a.Code == "" || a.Name == "" {
		return fmt.Errorf("区域编号和区域名称不能为空")
	}
	if a.AreaM2 <= 0 {
		return fmt.Errorf("面积必须大于 0（面积是能耗强度与分摊的计算基数）")
	}
	if a.Floors <= 0 {
		a.Floors = 1
	}
	return nil
}

// GuardDeleteArea 区域被设备或仪表挂靠时不允许删除，否则这些数据会变成孤儿。
func GuardDeleteArea(id uint) error {
	for _, ref := range []struct {
		name  string
		model any
	}{
		{"设备", &model.Device{}},
		{"仪表", &model.Meter{}},
	} {
		var cnt int64
		if err := global.GVA_DB.Model(ref.model).Where("area_id = ?", id).Count(&cnt).Error; err != nil {
			return err
		}
		if cnt > 0 {
			return fmt.Errorf("该区域下还有 %d 条%s数据，请先处理", cnt, ref.name)
		}
	}
	return nil
}

// ---- 设备 ----

func PrepareDevice(d *model.Device) error {
	if d.Code == "" || d.Name == "" {
		return fmt.Errorf("设备编号和设备名称不能为空")
	}
	if d.AreaID != 0 {
		ok, err := CrudExists[model.Area]("id = ?", d.AreaID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("所属区域不存在")
		}
	}
	return nil
}

func GuardDeleteDevice(id uint) error {
	var cnt int64
	if err := global.GVA_DB.Model(&model.Meter{}).Where("device_id = ?", id).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return fmt.Errorf("该设备绑定了 %d 个仪表，请先解绑", cnt)
	}
	return nil
}

// ---- 仪表 ----

func PrepareMeter(m *model.Meter) error {
	if m.Code == "" || m.Name == "" {
		return fmt.Errorf("仪表编号和仪表名称不能为空")
	}
	if m.EnergyType == "" {
		return fmt.Errorf("请选择对应能源类型")
	}
	return nil
}

// ---- 价格方案 ----

func PreparePrice(p *model.EnergyPrice) error {
	if p.Code == "" || p.Name == "" {
		return fmt.Errorf("方案编号和方案名称不能为空")
	}
	if p.EnergyType == "" {
		return fmt.Errorf("请选择能源类型")
	}
	if p.PriceType == "" {
		p.PriceType = "单一费率"
	}
	if p.Unit == "" {
		p.Unit = "元/" + model.DefaultUnit(p.EnergyType)
	}
	return nil
}

// SavePricePeriods 覆盖式保存某价格方案的分时时段。
func SavePricePeriods(priceID uint, list []model.PricePeriod) error {
	if priceID == 0 {
		return fmt.Errorf("缺少价格方案ID")
	}
	var price model.EnergyPrice
	if err := global.GVA_DB.Select("id").Where("id = ?", priceID).First(&price).Error; err != nil {
		return fmt.Errorf("价格方案不存在")
	}
	for i := range list {
		if list[i].StartTime == "" || list[i].EndTime == "" {
			return fmt.Errorf("第 %d 个时段缺少开始或结束时间", i+1)
		}
		if list[i].PeriodType == "" {
			return fmt.Errorf("第 %d 个时段缺少时段类型", i+1)
		}
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("price_id = ?", priceID).Delete(&model.PricePeriod{}).Error; err != nil {
			return err
		}
		if len(list) == 0 {
			return nil
		}
		for i := range list {
			list[i].ID = 0
			list[i].PriceID = priceID
		}
		return tx.Create(&list).Error
	})
}

// GetPricePeriods 取某价格方案的时段列表。
func GetPricePeriods(priceID uint) ([]model.PricePeriod, error) {
	list := []model.PricePeriod{}
	err := global.GVA_DB.Where("price_id = ?", priceID).Order("start_time asc").Find(&list).Error
	return list, err
}

// ---- 排放因子 ----

func PrepareFactor(f *model.Factor) error {
	if f.EnergyType == "" {
		return fmt.Errorf("请选择能源类型")
	}
	if f.EffectiveDate == "" {
		f.EffectiveDate = "1970-01-01"
	}
	return nil
}

// GuardFactorUnique 同一能源类型 + 同一生效日期只能有一条因子。
func GuardFactorUnique(f *model.Factor) error {
	var cnt int64
	err := global.GVA_DB.Model(&model.Factor{}).
		Where("energy_type = ? AND effective_date = ? AND id <> ?", f.EnergyType, f.EffectiveDate, f.ID).
		Count(&cnt).Error
	if err != nil {
		return err
	}
	if cnt > 0 {
		return fmt.Errorf("%s 在 %s 已配置过排放因子", f.EnergyType, f.EffectiveDate)
	}
	return nil
}

// ---- KPI 目标 ----

func PrepareKpiTarget(t *model.KpiTarget) error {
	if t.Year <= 0 {
		return fmt.Errorf("年份不能为空")
	}
	if t.TargetType == "" {
		return fmt.Errorf("请选择目标类型")
	}
	if t.TargetValue <= 0 {
		return fmt.Errorf("目标值必须大于 0")
	}
	if t.Month < 0 || t.Month > 12 {
		return fmt.Errorf("月份取值应为 0（全年）或 1-12")
	}
	var cnt int64
	if err := global.GVA_DB.Model(&model.KpiTarget{}).
		Where("year = ? AND month = ? AND target_type = ? AND id <> ?", t.Year, t.Month, t.TargetType, t.ID).
		Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return fmt.Errorf("%d 年 %s 的%s目标已存在", t.Year, monthDesc(t.Month), t.TargetType)
	}
	return nil
}

func monthDesc(m int) string {
	if m == 0 {
		return "全年"
	}
	return fmt.Sprintf("%d 月", m)
}
