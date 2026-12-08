package service

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 设备域的关键逻辑：状态流水 → 运开率；维保到期顺延；预测规则命中。

func seedDevice(t *testing.T, code, status, devType string) model.Device {
	t.Helper()
	d := model.Device{Code: code, Name: code + "设备", DeviceType: devType, Status: status}
	if err := global.GVA_DB.Create(&d).Error; err != nil {
		t.Fatalf("造设备失败: %v", err)
	}
	return d
}

func addStatusLog(t *testing.T, devID uint, from, to, at string) {
	t.Helper()
	if err := global.GVA_DB.Create(&model.DevStatusLog{
		DeviceID: devID, FromStatus: from, ToStatus: to, ChangedAt: at, Operator: "测试",
	}).Error; err != nil {
		t.Fatalf("造状态流水失败: %v", err)
	}
}

func TestSwitchDeviceStatus(t *testing.T) {
	setupImportDB(t)
	dev := seedDevice(t, "EQ-A", model.DevStatusIdle, "生产设备")

	if err := SwitchDeviceStatus(dev.ID, model.DevStatusRunning, "张三", "开班"); err != nil {
		t.Fatalf("切换失败: %v", err)
	}
	var got model.Device
	global.GVA_DB.First(&got, dev.ID)
	if got.Status != model.DevStatusRunning {
		t.Errorf("设备状态应为运行，实际 %q", got.Status)
	}
	var logs int64
	global.GVA_DB.Model(&model.DevStatusLog{}).Where("device_id = ?", dev.ID).Count(&logs)
	if logs != 1 {
		t.Errorf("应写 1 条流水，实际 %d", logs)
	}
	var lg model.DevStatusLog
	global.GVA_DB.Where("device_id = ?", dev.ID).First(&lg)
	if lg.FromStatus != model.DevStatusIdle || lg.ToStatus != model.DevStatusRunning {
		t.Errorf("流水内容不对：%s → %s", lg.FromStatus, lg.ToStatus)
	}

	// 重复切到当前状态应被拒
	if err := SwitchDeviceStatus(dev.ID, model.DevStatusRunning, "张三", ""); err == nil {
		t.Errorf("切到相同状态应被拒绝")
	}
	// 非法状态应被拒
	if err := SwitchDeviceStatus(dev.ID, "离线", "张三", ""); err == nil {
		t.Errorf("非法状态应被拒绝")
	}
	// 不存在的设备应报错
	if err := SwitchDeviceStatus(99999, model.DevStatusRunning, "张三", ""); err == nil {
		t.Errorf("设备不存在应报错")
	}
}

func TestDeviceStatusMinutes(t *testing.T) {
	setupImportDB(t)
	dev := seedDevice(t, "EQ-B", model.DevStatusRunning, "生产设备")

	// 1/1 00:00 切到运行，1/1 12:00 故障，1/2 00:00 恢复运行（也在窗口结束点上）
	addStatusLog(t, dev.ID, "", model.DevStatusRunning, "2026-01-01 00:00:00")
	addStatusLog(t, dev.ID, model.DevStatusRunning, model.DevStatusFault, "2026-01-01 12:00:00")
	addStatusLog(t, dev.ID, model.DevStatusFault, model.DevStatusRunning, "2026-01-02 00:00:00")

	st, _ := parseDate("2026-01-01")
	et, _ := parseDate("2026-01-02")
	dur, err := deviceStatusMinutes(dev.ID, st, et)
	if err != nil {
		t.Fatalf("计算时长失败: %v", err)
	}
	// 00:00~12:00 运行 720 分钟；12:00~24:00 故障 720 分钟
	if !closeTo(dur[model.DevStatusRunning], 720, 0.01) {
		t.Errorf("运行时长应为 720 分钟，实际 %v", dur[model.DevStatusRunning])
	}
	if !closeTo(dur[model.DevStatusFault], 720, 0.01) {
		t.Errorf("故障时长应为 720 分钟，实际 %v", dur[model.DevStatusFault])
	}

	// 窗口从中途开始：应以窗口开始时的状态为准
	st2, _ := parseDate("2026-01-01")
	st2 = st2.Add(6 * time.Hour)
	dur2, err := deviceStatusMinutes(dev.ID, st2, et)
	if err != nil {
		t.Fatalf("计算时长失败: %v", err)
	}
	if !closeTo(dur2[model.DevStatusRunning], 360, 0.01) {
		t.Errorf("窗口内运行时长应为 360 分钟，实际 %v", dur2[model.DevStatusRunning])
	}

	// 没有流水的设备应返回空
	dur3, _ := deviceStatusMinutes(99999, st, et)
	if len(dur3) != 0 {
		t.Errorf("无流水设备应返回空，实际 %v", dur3)
	}
}

func TestMaintainPlanNextDateAndExecute(t *testing.T) {
	setupImportDB(t)
	dev := seedDevice(t, "EQ-C", model.DevStatusRunning, "生产设备")

	// 下次到期 = 上次 + 周期
	plan := model.DevMaintainPlan{
		Code: "WB-1", Name: "月度保养", DeviceID: dev.ID,
		CycleDays: 30, LastDate: "2026-01-01",
	}
	if err := PrepareMaintainPlan(&plan); err != nil {
		t.Fatalf("计划校验失败: %v", err)
	}
	if plan.NextDate != "2026-01-31" {
		t.Errorf("下次到期应为 2026-01-31，实际 %q", plan.NextDate)
	}
	if plan.Status != model.MaintPending {
		t.Errorf("状态应默认待执行，实际 %q", plan.Status)
	}
	if err := global.GVA_DB.Create(&plan).Error; err != nil {
		t.Fatalf("建计划失败: %v", err)
	}

	// 登记执行 → 到期日顺延一个周期
	rec := model.DevMaintainRecord{PlanID: plan.ID, ExecuteDate: "2026-02-05", Executor: "王师傅", Cost: float64Ptr(500)}
	if err := ExecuteMaintain(&rec); err != nil {
		t.Fatalf("登记维保失败: %v", err)
	}
	var after model.DevMaintainPlan
	global.GVA_DB.First(&after, plan.ID)
	if after.LastDate != "2026-02-05" {
		t.Errorf("上次执行应为 2026-02-05，实际 %q", after.LastDate)
	}
	// 2026-02-05 + 30 天 = 2026-03-07（2 月 28 天）
	if after.NextDate != "2026-03-07" {
		t.Errorf("下次到期应为 2026-03-07，实际 %q", after.NextDate)
	}
	if rec.DeviceID != dev.ID {
		t.Errorf("记录应自动带上设备ID，实际 %d", rec.DeviceID)
	}
	if rec.Result != "正常" {
		t.Errorf("结果应默认正常，实际 %q", rec.Result)
	}

	// 删除记录 → 到期日按剩余记录重算（没有剩余则清空）
	if err := DeleteMaintainRecord(rec.ID); err != nil {
		t.Fatalf("删除维保记录失败: %v", err)
	}
	var rolled model.DevMaintainPlan
	global.GVA_DB.First(&rolled, plan.ID)
	if rolled.LastDate != "" || rolled.NextDate != "" {
		t.Errorf("删除后到期日应清空，实际 last=%q next=%q", rolled.LastDate, rolled.NextDate)
	}
}

func TestPrepareMaintainPlanValidation(t *testing.T) {
	setupImportDB(t)
	bad := []model.DevMaintainPlan{
		{Name: "x", DeviceID: 1, CycleDays: 30},
		{Code: "c", DeviceID: 1, CycleDays: 30},
		{Code: "c", Name: "x", CycleDays: 30},
		{Code: "c", Name: "x", DeviceID: 1, CycleDays: 0},
		{Code: "c", Name: "x", DeviceID: 1, CycleDays: 30, LastDate: "2026/01/01"},
	}
	for i := range bad {
		p := bad[i]
		if err := PrepareMaintainPlan(&p); err == nil {
			t.Errorf("第 %d 条非法计划应被拒绝", i+1)
		}
	}
}

func TestPredictRuleCycleHit(t *testing.T) {
	setupImportDB(t)
	dev := seedDevice(t, "EQ-D", model.DevStatusRunning, "生产设备")

	// 40 天前做过一次维保
	old := time.Now().AddDate(0, 0, -40).Format("2006-01-02")
	global.GVA_DB.Create(&model.DevMaintainPlan{Code: "WB-D", Name: "保养", DeviceID: dev.ID, CycleDays: 30, LastDate: old, NextDate: nextMaintainDate(old, 30), Status: model.MaintPending})
	global.GVA_DB.Create(&model.DevMaintainRecord{PlanID: 1, DeviceID: dev.ID, ExecuteDate: old, Executor: "王", Result: "正常"})

	yes := true
	rule := model.DevPredictRule{Name: "维保超期", RuleType: model.PredictByCycle, Threshold: 25, Level: "重要", Enabled: &yes}
	if err := PreparePredictRule(&rule); err != nil {
		t.Fatalf("规则校验失败: %v", err)
	}
	global.GVA_DB.Create(&rule)

	hits, err := ScanPredictRules()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if len(hits) == 0 {
		t.Fatalf("距上次维保 40 天 > 阈值 25，应命中")
	}
	found := false
	for _, h := range hits {
		if h.DeviceID == dev.ID && h.RuleType == model.PredictByCycle {
			found = true
			if h.Actual == "" {
				t.Errorf("命中项应说明命中情况")
			}
		}
	}
	if !found {
		t.Errorf("应命中该设备的按周期规则，实际 %+v", hits)
	}
}

func TestPredictRuleFaultCount(t *testing.T) {
	setupImportDB(t)
	dev := seedDevice(t, "EQ-E", model.DevStatusRunning, "生产设备")

	day := time.Now().AddDate(0, 0, -5).Format("2006-01-02")
	global.GVA_DB.Create(&model.DevRepairOrder{Code: "WX-E", DeviceID: dev.ID, ReportAt: day + " 09:00", Status: model.RepairFixed})

	yes := true
	global.GVA_DB.Create(&model.DevPredictRule{
		Name: "高频故障", RuleType: model.PredictByFaults, Threshold: 1, WindowDays: 30, Level: "紧急", Enabled: &yes,
	})

	hits, err := ScanPredictRules()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	found := false
	for _, h := range hits {
		if h.DeviceID == dev.ID && h.RuleType == model.PredictByFaults {
			found = true
		}
	}
	if !found {
		t.Errorf("近 30 天报修 1 次 ≥ 阈值 1，应命中，实际 %+v", hits)
	}

	// 停用规则不应参与扫描
	off := false
	global.GVA_DB.Model(&model.DevPredictRule{}).Where("rule_type = ?", model.PredictByFaults).Update("enabled", off)
	hits2, _ := ScanPredictRules()
	for _, h := range hits2 {
		if h.RuleType == model.PredictByFaults {
			t.Errorf("停用规则不应命中")
		}
	}
}

func TestPreparePredictRuleValidation(t *testing.T) {
	bad := []model.DevPredictRule{
		{RuleType: model.PredictByCycle, Threshold: 10},
		{Name: "x", RuleType: "按天气", Threshold: 10},
		{Name: "x", RuleType: model.PredictByCycle, Threshold: 0},
		{Name: "x", RuleType: model.PredictByFaults, Threshold: 1}, // 缺统计窗口
	}
	for i := range bad {
		r := bad[i]
		if err := PreparePredictRule(&r); err == nil {
			t.Errorf("第 %d 条非法规则应被拒绝", i+1)
		}
	}
}

func TestPrepareRepairOrder(t *testing.T) {
	setupImportDB(t)
	if err := PrepareRepairOrder(&model.DevRepairOrder{DeviceID: 1, ReportAt: "2026-01-01 09:00"}); err == nil {
		t.Errorf("缺维修单号应被拒绝")
	}
	if err := PrepareRepairOrder(&model.DevRepairOrder{Code: "WX", ReportAt: "2026-01-01 09:00"}); err == nil {
		t.Errorf("缺设备应被拒绝")
	}

	// 改成已修复但没填停机时长 → 按报修/修复时间自动算
	o := model.DevRepairOrder{
		Code: "WX-1", DeviceID: 1, ReportAt: "2026-01-01 09:00",
		FixedAt: "2026-01-01 12:30", Status: model.RepairFixed,
	}
	if err := PrepareRepairOrder(&o); err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if o.DownMinutes != 210 {
		t.Errorf("停机时长应自动算为 210 分钟，实际 %d", o.DownMinutes)
	}
}

// 设备台账刚导入、还没有状态流水时，运开率不能一律算成 0；
// 应按设备当前状态视为区间内保持不变，和「设备 X 台、Y 台运行」对得上。
func TestDeviceDashboardFallsBackToCurrentStatusWithoutLogs(t *testing.T) {
	setupImportDB(t)
	seedDevice(t, "EQ-RUN", model.DevStatusRunning, "生产设备")
	seedDevice(t, "EQ-IDLE", model.DevStatusIdle, "生产设备")

	res, err := GetDeviceDashboard("2026-01-01", "2026-01-02")
	if err != nil {
		t.Fatalf("取设备驾驶舱失败: %v", err)
	}
	if res.TotalDevices != 2 {
		t.Fatalf("设备总数期望 2，实际 %d", res.TotalDevices)
	}
	if !closeTo(res.RunningRate, 0.5, 1e-4) {
		t.Errorf("运开率期望 0.5，实际 %v", res.RunningRate)
	}
	rates := map[string]float64{}
	for _, d := range res.Devices {
		rates[d.Code] = d.RunningRate
	}
	if !closeTo(rates["EQ-RUN"], 1, 1e-4) {
		t.Errorf("运行设备运开率期望 1，实际 %v", rates["EQ-RUN"])
	}
	if !closeTo(rates["EQ-IDLE"], 0, 1e-4) {
		t.Errorf("待机设备运开率期望 0，实际 %v", rates["EQ-IDLE"])
	}
}

// 维保费用「没填」和「填了 0」必须能区分：
// NULL 表示没填（列表显示「-」），0.00 表示确实花了 0 元（列表显示 0）。
func TestMaintainRecordCostNullVsZero(t *testing.T) {
	db := setupImportDB(t)
	dev := seedDevice(t, "EQ-COST", model.DevStatusRunning, "生产设备")
	plan := model.DevMaintainPlan{Code: "WB-COST", Name: "费用口径", DeviceID: dev.ID, CycleDays: 30}
	if err := PrepareMaintainPlan(&plan); err != nil {
		t.Fatalf("计划校验失败: %v", err)
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("建计划失败: %v", err)
	}

	// 1) 不填费用 → 库里应为 NULL
	noCost := model.DevMaintainRecord{PlanID: plan.ID, ExecuteDate: "2026-03-01", Executor: "甲"}
	if err := ExecuteMaintain(&noCost); err != nil {
		t.Fatalf("登记（未填费用）失败: %v", err)
	}
	if noCost.Cost != nil {
		t.Errorf("未填费用应保存为 NULL，实际 %v", *noCost.Cost)
	}

	// 2) 填 0 → 库里应为 0
	zero := model.DevMaintainRecord{PlanID: plan.ID, ExecuteDate: "2026-03-02", Executor: "乙", Cost: float64Ptr(0)}
	if err := ExecuteMaintain(&zero); err != nil {
		t.Fatalf("登记（费用 0）失败: %v", err)
	}
	if zero.Cost == nil || *zero.Cost != 0 {
		t.Errorf("填 0 应保存为 0，实际 %v", zero.Cost)
	}

	// 3) 普通金额
	paid := model.DevMaintainRecord{PlanID: plan.ID, ExecuteDate: "2026-03-03", Executor: "丙", Cost: float64Ptr(320.5)}
	if err := ExecuteMaintain(&paid); err != nil {
		t.Fatalf("登记（费用 320.5）失败: %v", err)
	}

	// 重查回写：NULL / 0 / 320.5 各自还原，不能混
	var rows []model.DevMaintainRecord
	if err := db.Where("plan_id = ?", plan.ID).Order("execute_date asc").Find(&rows).Error; err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("应有 3 条记录，实际 %d", len(rows))
	}
	if rows[0].Cost != nil {
		t.Errorf("未填费用读回应为 nil，实际 %v", *rows[0].Cost)
	}
	if rows[1].Cost == nil || *rows[1].Cost != 0 {
		t.Errorf("费用 0 读回应为 0，实际 %v", rows[1].Cost)
	}
	if rows[2].Cost == nil || *rows[2].Cost != 320.5 {
		t.Errorf("费用 320.5 读回应为 320.5，实际 %v", rows[2].Cost)
	}

	// 4) 负数仍然要拒绝
	neg := model.DevMaintainRecord{PlanID: plan.ID, ExecuteDate: "2026-03-04", Executor: "丁", Cost: float64Ptr(-1)}
	if err := ExecuteMaintain(&neg); err == nil {
		t.Errorf("负数费用应被拒绝")
	}
}
