package service

import (
	"math"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 统计口径是这套系统的核心，公式错了客户立刻能看出来，所以单独验证。

func closeTo(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestWeightedPrice(t *testing.T) {
	periods := []model.PricePeriod{
		{PeriodType: "尖峰", StartTime: "11:00", EndTime: "12:00", Price: 0.85},
		{PeriodType: "高峰", StartTime: "08:00", EndTime: "11:00", Price: 0.72},
		{PeriodType: "平段", StartTime: "21:00", EndTime: "23:00", Price: 0.55},
		{PeriodType: "谷段", StartTime: "23:00", EndTime: "07:00", Price: 0.32}, // 跨零点
	}
	// Σ(分钟×单价) = 60×0.85 + 180×0.72 + 120×0.55 + 480×0.32 = 400.2；Σ分钟 = 840
	want := 400.2 / 840
	if got := weightedPrice(periods); !closeTo(got, want, 1e-9) {
		t.Errorf("加权均价期望 %.6f，实际 %.6f", want, got)
	}

	if got := weightedPrice(nil); got != 0 {
		t.Errorf("无时段时应返回 0，实际 %v", got)
	}
	// 跨零点必须是 480 分钟，不能算成负数
	if m := minutesBetween("23:00", "07:00"); m != 480 {
		t.Errorf("跨零点时段应为 480 分钟，实际 %d", m)
	}
	if m := minutesBetween("24:00", "24:00"); m != 1440 {
		t.Errorf("24:00-24:00 应视为整天，实际 %d", m)
	}
}

func TestUnitScale(t *testing.T) {
	cases := []struct {
		usageUnit, factorUnit string
		want                  float64
	}{
		{"kWh", "kgce/kWh", 1},
		{"m³", "kgce/m³", 1},
		{"吨", "kgce/吨", 1},
		{"吨", "kgce/kg", 1000}, // 生物质：用量按吨，系数按 kg
		{"kg", "kgce/吨", 0.001},
	}
	for _, c := range cases {
		if got := unitScale(c.usageUnit, c.factorUnit); got != c.want {
			t.Errorf("unitScale(%s, %s) 期望 %v，实际 %v", c.usageUnit, c.factorUnit, c.want, got)
		}
	}
}

func seedBase(t *testing.T, db *gorm.DB) {
	t.Helper()
	db.Create(&model.Factor{EnergyType: model.EnergyElectricity, CoalFactor: 0.1229, CoalUnit: "kgce/kWh", EffectiveDate: "1970-01-01"})
	db.Create(&model.Factor{EnergyType: model.EnergyBiomass, CoalFactor: 0.5, CoalUnit: "kgce/kg", EffectiveDate: "1970-01-01"})
	db.Create(&model.EnergyPrice{Code: "P1", Name: "电", EnergyType: model.EnergyElectricity, PriceType: "单一费率", Price: 0.6, Unit: "元/kWh", EffectiveDate: "1970-01-01"})
	db.Create(&model.Enterprise{Name: "测试企业", TotalArea: 25000, EmployeeCount: 100})
}

// 企业档案「总建筑面积」为空时，单位面积能耗应退回区域主数据面积合计，
// 不能因为一个空字段让大屏显示 0。
func TestOverviewAreaIntensityFallsBackToAreaMaster(t *testing.T) {
	db := setupImportDB(t)
	db.Create(&model.Factor{EnergyType: model.EnergyElectricity, CoalFactor: 0.1229, CoalUnit: "kgce/kWh", EffectiveDate: "1970-01-01"})
	db.Create(&model.EnergyPrice{Code: "P1", Name: "电", EnergyType: model.EnergyElectricity, PriceType: "单一费率", Price: 0.6, Unit: "元/kWh", EffectiveDate: "1970-01-01"})
	db.Create(&model.Enterprise{Name: "测试企业", TotalArea: 0, EmployeeCount: 100})
	db.Create(&model.Area{Code: "A1", Name: "一号厂房", AreaM2: 4000})
	db.Create(&model.Area{Code: "A2", Name: "二号厂房", AreaM2: 2000})
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 1000})

	ov, err := GetOverview("2025-04-01", "2025-04-01", nil)
	if err != nil {
		t.Fatalf("取总览失败: %v", err)
	}
	// 1000 kWh × 0.1229 kgce/kWh = 122.9 kgce；区域面积合计 6000 m²
	want := 122.9 / 6000
	if !closeTo(ov.AreaIntensity, want, 1e-9) {
		t.Errorf("单位面积能耗期望 %v，实际 %v", want, ov.AreaIntensity)
	}
}

func TestAggEnergies(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 1000})
	db.Create(&model.EnergyDaily{StatDate: "2025-04-02", EnergyType: model.EnergyElectricity, UsageAmount: 1000})
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyBiomass, UsageAmount: 2})

	list, err := aggEnergies("2025-04-01", "2025-04-02")
	if err != nil {
		t.Fatalf("聚合失败: %v", err)
	}
	byType := map[string]EnergyAmount{}
	for _, e := range list {
		byType[e.EnergyType] = e
	}

	// 电：2000 kWh × 0.1229 kgce/kWh ÷ 1000 = 0.2458 tce；费用 2000 × 0.6 = 1200
	e := byType[model.EnergyElectricity]
	if !closeTo(e.Tce, 0.2458, 1e-9) {
		t.Errorf("电折标煤期望 0.2458 tce，实际 %v", e.Tce)
	}
	if !closeTo(e.Cost, 1200, 1e-9) {
		t.Errorf("电费期望 1200，实际 %v", e.Cost)
	}

	// 生物质：2 吨 × 0.5 kgce/kg × 1000 ÷ 1000 = 1 tce（单位换算生效）
	b := byType[model.EnergyBiomass]
	if !closeTo(b.Tce, 1.0, 1e-9) {
		t.Errorf("生物质折标煤期望 1.0 tce，实际 %v", b.Tce)
	}

	// 占比按折标煤计算，合计为 1
	var sum float64
	for _, it := range list {
		sum += it.Share
	}
	if !closeTo(sum, 1, 1e-9) {
		t.Errorf("占比合计应为 1，实际 %v", sum)
	}
}

func TestDeptSharesIncludesChildren(t *testing.T) {
	db := setupImportDB(t)

	prod := model.Department{Code: "D1", Name: "生产部"}
	admin := model.Department{Code: "D2", Name: "行政部"}
	db.Create(&prod)
	db.Create(&admin)
	sub := model.Department{Code: "D3", Name: "生产车间A", ParentID: prod.ID}
	db.Create(&sub)

	db.Create(&model.Area{Code: "A1", Name: "车间", DeptID: sub.ID, AreaM2: 15000})
	db.Create(&model.Area{Code: "A2", Name: "部门直属", DeptID: prod.ID, AreaM2: 5000})
	db.Create(&model.Area{Code: "A3", Name: "办公", DeptID: admin.ID, AreaM2: 5000})

	shares, names, err := deptShares("2025-04-01", "2025-04-30")
	if err != nil {
		t.Fatalf("分摊失败: %v", err)
	}
	// 没有设备时基础负荷正比于面积，占比退化为面积占比：
	// 总面积 25000：生产部含子部门 20000 → 0.8；子部门 15000 → 0.6；行政部 5000 → 0.2
	if !closeTo(shares[prod.ID], 0.8, 1e-9) {
		t.Errorf("生产部占比期望 0.8（要含子部门），实际 %v", shares[prod.ID])
	}
	if !closeTo(shares[sub.ID], 0.6, 1e-9) {
		t.Errorf("生产车间A 占比期望 0.6，实际 %v", shares[sub.ID])
	}
	if !closeTo(shares[admin.ID], 0.2, 1e-9) {
		t.Errorf("行政部占比期望 0.2，实际 %v", shares[admin.ID])
	}
	if names[prod.ID] != "生产部" {
		t.Errorf("部门名未带出: %q", names[prod.ID])
	}

	// 部门权限：只看车间 → 0.6
	if got := scopeShareSum([]uint{sub.ID}, shares); !closeTo(got, 0.6, 1e-9) {
		t.Errorf("车间权限占比期望 0.6，实际 %v", got)
	}
}

func TestGetRankingSumsToTotal(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	prod := model.Department{Code: "D1", Name: "生产部"}
	admin := model.Department{Code: "D2", Name: "行政部"}
	db.Create(&prod)
	db.Create(&admin)
	db.Create(&model.Area{Code: "A1", Name: "车间", DeptID: prod.ID, AreaM2: 3000})
	db.Create(&model.Area{Code: "A2", Name: "办公", DeptID: admin.ID, AreaM2: 1000})
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 4000})

	items, estimated, err := GetRanking("2025-04-01", "2025-04-30", "dept", nil)
	if err != nil {
		t.Fatalf("排名失败: %v", err)
	}
	if !estimated {
		t.Errorf("部门维度必须标记为估算")
	}
	var sumTce float64
	for _, it := range items {
		sumTce += it.Tce
	}
	// 全厂 4000×0.1229/1000 = 0.4916 tce，分摊后合计应等于全厂
	if !closeTo(sumTce, 0.4916, 1e-9) {
		t.Errorf("分摊后合计应等于全厂 0.4916，实际 %v", sumTce)
	}
	// 车间 3000/4000 = 75%
	for _, it := range items {
		if it.Name == "生产部" && !closeTo(it.Share, 0.75, 1e-9) {
			t.Errorf("生产部占比期望 0.75，实际 %v", it.Share)
		}
	}
}

func TestOverviewYoY(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 1000})
	db.Create(&model.EnergyDaily{StatDate: "2024-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 800})

	ov, err := GetOverview("2025-04-01", "2025-04-01", nil)
	if err != nil {
		t.Fatalf("总览失败: %v", err)
	}
	if ov.Days != 1 {
		t.Errorf("天数应为 1，实际 %d", ov.Days)
	}
	if ov.TceYoY == nil {
		t.Fatalf("同比应能算出来")
	}
	// (1000 - 800) / 800 = +25%
	if !closeTo(*ov.TceYoY, 0.25, 1e-9) {
		t.Errorf("同比期望 +25%%，实际 %v", *ov.TceYoY)
	}
	// 基期为 0 时返回 nil，前端显示「—」
	if ov.TceQoQ != nil {
		t.Errorf("上一期没有数据时环比应为 nil，实际 %v", *ov.TceQoQ)
	}
	// 强度：0.1229 tce × 1000 / 25000 m² = 0.004916 kgce/m²
	if !closeTo(ov.AreaIntensity, 0.004916, 1e-9) {
		t.Errorf("单位面积能耗期望 0.004916 kgce/m²，实际 %v", ov.AreaIntensity)
	}
}

func TestGetTrendGrouping(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 100})
	db.Create(&model.EnergyDaily{StatDate: "2025-04-15", EnergyType: model.EnergyElectricity, UsageAmount: 200})
	db.Create(&model.EnergyDaily{StatDate: "2025-05-01", EnergyType: model.EnergyElectricity, UsageAmount: 300})

	day, err := GetTrend("2025-04-01", "2025-05-31", "day")
	if err != nil {
		t.Fatalf("日趋势失败: %v", err)
	}
	if len(day) != 3 {
		t.Errorf("日粒度应有 3 个点，实际 %d", len(day))
	}

	month, err := GetTrend("2025-04-01", "2025-05-31", "month")
	if err != nil {
		t.Fatalf("月趋势失败: %v", err)
	}
	if len(month) != 2 {
		t.Fatalf("月粒度应有 2 个点，实际 %d", len(month))
	}
	if month[0].Period != "2025-05" && month[1].Period != "2025-05" {
		t.Errorf("月份分组键应为 YYYY-MM，实际 %q / %q", month[0].Period, month[1].Period)
	}
	for _, p := range month {
		if p.Period == "2025-04" && !closeTo(p.Energies[model.EnergyElectricity], 300, 1e-9) {
			t.Errorf("4 月电量期望 300，实际 %v", p.Energies[model.EnergyElectricity])
		}
	}

	if _, err = GetTrend("2025-04-01", "2025-05-31", "week"); err == nil {
		t.Errorf("不支持的粒度应当报错")
	}
}
