package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 能耗核算引擎的测试。
//
// 这套逻辑的核心不是「算出个数」，而是三条约束：
//  1. 运行时长取值必须严格按 状态流水 → 报工工时 → 默认班制 回退，且要记录用了哪一级
//  2. 区域分摊权重必须来自功率模型，不能退化成面积占比（这是旧实现的毛病）
//  3. 各区域分摊之和必须等于总表，账要对得上

func day(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	return t
}

func TestRunningMinutes(t *testing.T) {
	logs := []statusChange{
		{t: day("2025-04-01 08:00:00"), s: model.DevStatusRunning},
		{t: day("2025-04-01 12:00:00"), s: "停机"},
		{t: day("2025-04-01 13:00:00"), s: model.DevStatusRunning},
		{t: day("2025-04-01 17:30:00"), s: model.DevStatusRunning},
	}
	start := day("2025-04-01 00:00:00")
	end := day("2025-04-02 00:00:00")

	got := runningMinutes(logs, start, end, "")
	// 08:00-12:00 = 4h，13:00-17:30 = 4.5h，17:30 之后维持运行到当日 24:00 = 6.5h
	// 合计 15h = 900min
	if !closeTo(got, 900, 1e-9) {
		t.Errorf("运行分钟数期望 900（15 小时），实际 %v", got)
	}

	// 跨天：前一天的运行状态要延续到第二天
	got = runningMinutes([]statusChange{
		{t: day("2025-04-01 20:00:00"), s: model.DevStatusRunning},
	}, day("2025-04-02 00:00:00"), day("2025-04-03 00:00:00"), "")
	if !closeTo(got, 1440, 1e-9) {
		t.Errorf("上一日进入运行状态、次日整天应算 1440 分钟，实际 %v", got)
	}
}

func TestCalcDeviceEnergySourceChain(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	area := model.Area{Code: "A1", Name: "车间", AreaM2: 10000, AreaType: "生产车间"}
	db.Create(&area)
	dev := model.Device{
		Code: "EQ-1", Name: "绕线机", AreaID: area.ID, RatedPower: 100,
		EnergyType: model.EnergyElectricity, LoadFactor: 0.75, DutyHours: 8, Status: "运行",
	}
	db.Create(&dev)

	// ① 状态流水优先：08:00→16:00 运行 8 小时
	db.Create(&model.DevStatusLog{
		DeviceID: dev.ID, ToStatus: model.DevStatusRunning, ChangedAt: "2025-04-01 08:00:00",
	})
	db.Create(&model.DevStatusLog{
		DeviceID: dev.ID, ToStatus: "停机", ChangedAt: "2025-04-01 16:00:00",
	})

	list, err := CalcDeviceEnergyRange(dev, "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("计算失败: %v", err)
	}
	c := list[0]
	if c.RunSource != model.RunSourceStatus {
		t.Errorf("应走状态流水，实际来源 %s", c.RunSource)
	}
	if !closeTo(c.RunHours, 8, 1e-9) {
		t.Errorf("运行时长期望 8h，实际 %v", c.RunHours)
	}
	// 100kW × 8h × 0.75 = 600 kWh
	if !closeTo(c.Amount, 600, 1e-9) {
		t.Errorf("能耗期望 600 kWh，实际 %v", c.Amount)
	}

	// ② 无状态流水时走报工工时
	dev2 := model.Device{
		Code: "EQ-2", Name: "冲床", AreaID: area.ID, RatedPower: 50,
		EnergyType: model.EnergyElectricity, LoadFactor: 1, DutyHours: 8, Status: "运行",
	}
	db.Create(&dev2)
	wo := model.MfgWorkOrder{Code: "WO-1", DeviceID: dev2.ID, PlanQty: 100, Status: "进行中"}
	db.Create(&wo)
	db.Create(&model.MfgReport{WorkOrderID: wo.ID, ReportDate: "2025-04-01", GoodQty: 10, Hours: 6})

	list2, err := CalcDeviceEnergyRange(dev2, "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("计算失败: %v", err)
	}
	if list2[0].RunSource != model.RunSourceReport {
		t.Errorf("无流水应回退到报工工时，实际 %s", list2[0].RunSource)
	}
	if !closeTo(list2[0].RunHours, 6, 1e-9) {
		t.Errorf("报工工时应为 6h，实际 %v", list2[0].RunHours)
	}

	// ③ 都没有时走默认班制
	dev3 := model.Device{
		Code: "EQ-3", Name: "检漏机", AreaID: area.ID, RatedPower: 20,
		EnergyType: model.EnergyElectricity, LoadFactor: 1, DutyHours: 10, Status: "运行",
	}
	db.Create(&dev3)
	list3, err := CalcDeviceEnergyRange(dev3, "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("计算失败: %v", err)
	}
	if list3[0].RunSource != model.RunSourceDuty {
		t.Errorf("无流水无报工应回退到默认班制，实际 %s", list3[0].RunSource)
	}
	if !closeTo(list3[0].RunHours, 10, 1e-9) {
		t.Errorf("默认班制应为 10h，实际 %v", list3[0].RunHours)
	}
}

func TestAreaModelEnergyUsesPowerNotArea(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	a1 := model.Area{Code: "A1", Name: "车间", AreaM2: 10000, AreaType: "生产车间"}
	a2 := model.Area{Code: "A2", Name: "空置车间", AreaM2: 1000, AreaType: "生产车间"}
	db.Create(&a1)
	db.Create(&a2)

	// A1 有一台 100kW 设备，每天跑 8 小时；A2 没有设备
	dev := model.Device{
		Code: "EQ-1", Name: "绕线机", AreaID: a1.ID, RatedPower: 100,
		EnergyType: model.EnergyElectricity, LoadFactor: 1, DutyHours: 8, Status: "运行",
	}
	db.Create(&dev)
	if _, err := RecalcDeviceEnergy("2025-04-01", "2025-04-01"); err != nil {
		t.Fatalf("重算失败: %v", err)
	}

	res, err := areaModelEnergy("电", "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("模型核算失败: %v", err)
	}

	// A1 设备 100×8×1 = 800 kWh；基础负荷 10000×6/1000×12 = 720 kWh → 1520
	// A2 设备 0；基础负荷 1000×6/1000×12 = 72 kWh → 72
	var m1, m2 AreaModel
	for _, a := range res.Areas {
		switch a.AreaCode {
		case "A1":
			m1 = a
		case "A2":
			m2 = a
		}
	}
	if !closeTo(m1.DeviceKwh, 800, 1e-6) {
		t.Errorf("A1 设备能耗期望 800，实际 %v", m1.DeviceKwh)
	}
	if !closeTo(m1.BaseKwh, 720, 1e-6) {
		t.Errorf("A1 基础负荷期望 720，实际 %v", m1.BaseKwh)
	}
	if !closeTo(m2.ModelKwh, 72, 1e-6) {
		t.Errorf("A2 模型能耗期望 72，实际 %v", m2.ModelKwh)
	}

	// 关键断言：分摊权重不能等于面积占比。
	// 面积占比 A1 = 10000/11000 = 0.909，功率模型占比 = 1520/1592 = 0.9548
	areaShare := 10000.0 / 11000.0
	if closeTo(m1.Share, areaShare, 1e-6) {
		t.Errorf("分摊权重不应等于面积占比 %v，实际 %v —— 模型没生效", areaShare, m1.Share)
	}
	if !closeTo(m1.Share, 1520.0/1592.0, 1e-6) {
		t.Errorf("A1 占比期望 %v，实际 %v", 1520.0/1592.0, m1.Share)
	}
}

func TestCalibrationAndAreaBreakdownSum(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	a1 := model.Area{Code: "A1", Name: "车间", AreaM2: 10000, AreaType: "生产车间"}
	a2 := model.Area{Code: "A2", Name: "办公楼", AreaM2: 5000, AreaType: "办公"}
	db.Create(&a1)
	db.Create(&a2)
	db.Create(&model.Device{
		Code: "EQ-1", Name: "绕线机", AreaID: a1.ID, RatedPower: 100,
		EnergyType: model.EnergyElectricity, LoadFactor: 1, DutyHours: 8, Status: "运行",
	})
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 1000})

	res, err := areaModelEnergy("电", "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("模型核算失败: %v", err)
	}
	// 模型合计 = 800 + 720（A1 基础）+ 5000×10/1000×12=600（A2 基础）= 2120
	if !closeTo(res.ModelTotal, 2120, 1e-6) {
		t.Errorf("模型合计期望 2120，实际 %v", res.ModelTotal)
	}
	// 总表 1000 → K = 1000/2120 = 0.4717，偏差过大应判为 bad
	if !closeTo(res.Calibration, 1000.0/2120.0, 1e-4) {
		t.Errorf("校准系数期望 %v，实际 %v", 1000.0/2120.0, res.Calibration)
	}
	if res.Confidence != "bad" {
		t.Errorf("偏差 2 倍以上应判 bad，实际 %s", res.Confidence)
	}

	// 区域分摊之和必须等于总表（这是财务对账的硬约束）
	bd, err := energyAreaBreakdown("电", "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("区域分摊失败: %v", err)
	}
	var sum float64
	for _, a := range bd.Areas {
		sum += a.Amount
	}
	if !closeTo(sum, 1000, 0.02) {
		t.Errorf("各区域分摊之和应等于总表 1000，实际 %v", sum)
	}
}

func TestNonElectricFallsBackToElectricStructure(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	a1 := model.Area{Code: "A1", Name: "车间", AreaM2: 10000, AreaType: "生产车间"}
	a2 := model.Area{Code: "A2", Name: "办公楼", AreaM2: 5000, AreaType: "办公"}
	db.Create(&a1)
	db.Create(&a2)
	db.Create(&model.Device{
		Code: "EQ-1", Name: "绕线机", AreaID: a1.ID, RatedPower: 100,
		EnergyType: model.EnergyElectricity, LoadFactor: 1, DutyHours: 8, Status: "运行",
	})
	// 水：只有全厂总量，没有区域分表
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyWater, UsageAmount: 100})

	bd, err := energyAreaBreakdown(model.EnergyWater, "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("水分摊失败: %v", err)
	}
	var sum float64
	for _, a := range bd.Areas {
		sum += a.Amount
	}
	if !closeTo(sum, 100, 0.01) {
		t.Errorf("水按电结构分摊后合计应等于 100，实际 %v", sum)
	}
	if bd.SourceOrDefault() != "model" && len(bd.Areas) > 0 {
		// 来源应为按结构推算，而不是分表实测
		for _, a := range bd.Areas {
			if a.Source != "model" {
				t.Errorf("水的来源应标记为 model，实际 %s", a.Source)
				break
			}
		}
	}
}

func TestCalibrationConfidenceLevels(t *testing.T) {
	// 防回归：Confidence 必须在 Calibration 算完之后判，
	// 否则 switch 拿到的永远是 0，任何月份都会显示 bad。
	cases := []struct {
		meter float64
		want  string
	}{
		{2120, "good"}, // K = 1.000
		{2120 * 0.95, "good"},
		{2120 * 1.08, "good"},
		{2120 * 0.80, "warn"}, // K = 0.80
		{2120 * 1.20, "warn"}, // K = 1.20
		{800, "bad"},          // K = 0.377
	}

	for _, c := range cases {
		// 开子测试：setupImportDB 用 t.Name() 做内存库名，
		// 不开子测试会在同一个库里重复建 sys_users 而报错。
		c := c
		t.Run(fmt.Sprintf("meter_%.0f", c.meter), func(t *testing.T) {
			db := setupImportDB(t)
			seedBase(t, db)
			a1 := model.Area{Code: "A1", Name: "车间", AreaM2: 10000, AreaType: "生产车间"}
			a2 := model.Area{Code: "A2", Name: "办公楼", AreaM2: 5000, AreaType: "办公"}
			db.Create(&a1)
			db.Create(&a2)
			db.Create(&model.Device{
				Code: "EQ-1", Name: "绕线机", AreaID: a1.ID, RatedPower: 100,
				EnergyType: model.EnergyElectricity, LoadFactor: 1, DutyHours: 8, Status: "运行",
			})
			db.Create(&model.EnergyDaily{
				StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: c.meter,
			})

			res, err := areaModelEnergy("电", "2025-04-01", "2025-04-01")
			if err != nil {
				t.Fatalf("模型核算失败: %v", err)
			}
			// 模型合计 = 800(设备) + 720(A1基础) + 600(A2基础) = 2120
			if !closeTo(res.ModelTotal, 2120, 1e-6) {
				t.Fatalf("模型合计期望 2120，实际 %v", res.ModelTotal)
			}
			if res.Confidence != c.want {
				t.Errorf("总表 %.0f（K=%.4f）应判 %s，实际 %s",
					c.meter, res.Calibration, c.want, res.Confidence)
			}
		})
	}
}

// SourceOrDefault 测试辅助：取第一个区域的来源
func (r *energyAreaResult) SourceOrDefault() string {
	if len(r.Areas) == 0 {
		return ""
	}
	return r.Areas[0].Source
}

func TestAreaBreakdownPrefersMeter(t *testing.T) {
	db := setupImportDB(t)
	seedBase(t, db)

	a1 := model.Area{Code: "A1", Name: "车间", AreaM2: 10000, AreaType: "生产车间"}
	db.Create(&a1)
	db.Create(&model.Device{
		Code: "EQ-1", Name: "绕线机", AreaID: a1.ID, RatedPower: 100,
		EnergyType: model.EnergyElectricity, LoadFactor: 1, DutyHours: 8, Status: "运行",
	})
	// 有区域分表实测：应直接采用，不走模型
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 500, AreaID: a1.ID})
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 300})

	bd, err := energyAreaBreakdown("电", "2025-04-01", "2025-04-01")
	if err != nil {
		t.Fatalf("分摊失败: %v", err)
	}
	if !bd.ByMeter {
		t.Errorf("有区域分表时应优先用实测")
	}
	if global.GVA_DB == nil {
		t.Fatal("测试库未初始化")
	}
}
