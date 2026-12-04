package service

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 提醒引擎的关键是「阈值判断正确」和「重复扫描不刷屏」，两者都容易出错。

func boolTrue() *bool { v := true; return &v }

func seedUsage(t *testing.T, db *gorm.DB, dates []string, energyType string, amount float64) {
	t.Helper()
	for _, d := range dates {
		if err := db.Create(&model.EnergyDaily{
			StatDate: d, EnergyType: energyType, UsageAmount: amount,
		}).Error; err != nil {
			t.Fatalf("造用量失败: %v", err)
		}
	}
}

func TestScanAlarmsDailyThreshold(t *testing.T) {
	db := setupImportDB(t)
	_ = db

	seedUsage(t, db, []string{"2025-04-01"}, model.EnergyElectricity, 5200)

	rule := model.AlarmRule{
		Name: "用电超标-日用量上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
		StatCycle: "日", ThresholdType: "上限", ThresholdValue: 5000, Unit: "kWh", Level: "重要",
		Enabled: boolTrue(),
	}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatalf("造规则失败: %v", err)
	}

	res, err := ScanAlarms("2025-04-01")
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if res.Rules != 1 || res.Created != 1 {
		t.Fatalf("应扫描 1 条规则并新增 1 条提醒，实际 rules=%d created=%d", res.Rules, res.Created)
	}

	var rec model.AlarmRecord
	if err = db.Where("rule_id = ?", rule.ID).First(&rec).Error; err != nil {
		t.Fatalf("没生成提醒记录: %v", err)
	}
	if rec.ActualValue != 5200 || rec.ThresholdValue != 5000 {
		t.Errorf("记录数值不对：actual=%v threshold=%v", rec.ActualValue, rec.ThresholdValue)
	}
	if rec.Status != model.AlarmPending {
		t.Errorf("新提醒状态应为待确认，实际 %q", rec.Status)
	}
	if rec.PeriodDesc != "2025-04-01" {
		t.Errorf("日周期的 period_desc 应为日期，实际 %q", rec.PeriodDesc)
	}
}

func TestScanAlarmsIdempotent(t *testing.T) {
	db := setupImportDB(t)

	seedUsage(t, db, []string{"2025-04-01"}, model.EnergyElectricity, 5200)
	db.Create(&model.AlarmRule{
		Name: "日上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
		StatCycle: "日", ThresholdType: "上限", ThresholdValue: 5000, Level: "重要", Enabled: boolTrue(),
	})

	if _, err := ScanAlarms("2025-04-01"); err != nil {
		t.Fatalf("首次扫描失败: %v", err)
	}
	// 同一天再扫，不能重复生成
	res, err := ScanAlarms("2025-04-01")
	if err != nil {
		t.Fatalf("二次扫描失败: %v", err)
	}
	if res.Created != 0 || res.Skipped != 1 {
		t.Errorf("二次扫描应跳过 1 条，实际 created=%d skipped=%d", res.Created, res.Skipped)
	}

	var cnt int64
	db.Model(&model.AlarmRecord{}).Count(&cnt)
	if cnt != 1 {
		t.Errorf("提醒记录应只有 1 条，实际 %d", cnt)
	}
}

func TestScanAlarmsNotBreached(t *testing.T) {
	db := setupImportDB(t)

	seedUsage(t, db, []string{"2025-04-01"}, model.EnergyElectricity, 4800)
	db.Create(&model.AlarmRule{
		Name: "日上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
		StatCycle: "日", ThresholdType: "上限", ThresholdValue: 5000, Level: "重要", Enabled: boolTrue(),
	})

	res, err := ScanAlarms("2025-04-01")
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if res.Created != 0 {
		t.Errorf("未超阈值不应提醒，实际新增 %d", res.Created)
	}
}

func TestScanAlarmsMonthCycle(t *testing.T) {
	db := setupImportDB(t)

	// 两天各 800，日阈值 1000 不超；月度合计 1600 超过月阈值 1500
	seedUsage(t, db, []string{"2025-04-01", "2025-04-02"}, model.EnergyElectricity, 800)
	db.Create(&model.AlarmRule{
		Name: "月上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
		StatCycle: "月", ThresholdType: "上限", ThresholdValue: 1500, Level: "重要", Enabled: boolTrue(),
	})

	res, err := ScanAlarms("2025-04-02")
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if res.Created != 1 {
		t.Fatalf("月合计超阈值应提醒，实际新增 %d", res.Created)
	}
	var rec model.AlarmRecord
	db.First(&rec)
	if rec.PeriodDesc != "2025-04" {
		t.Errorf("月周期的 period_desc 应为 YYYY-MM，实际 %q", rec.PeriodDesc)
	}
	if rec.ActualValue != 1600 {
		t.Errorf("月合计应为 1600，实际 %v", rec.ActualValue)
	}
}

func TestScanAlarmsIgnoresDeviceAndDisabled(t *testing.T) {
	db := setupImportDB(t)

	seedUsage(t, db, []string{"2025-04-01"}, model.EnergyElectricity, 99999)
	// 设备异常：无数据源，不参与扫描
	db.Create(&model.AlarmRule{
		Name: "电压异常", RuleType: model.AlarmDevice, StatCycle: "日",
		ThresholdType: "上限", ThresholdValue: 242, Level: "重要", Enabled: boolTrue(),
	})
	// 停用的用能规则也不扫
	off := false
	db.Create(&model.AlarmRule{
		Name: "停用的日上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
		StatCycle: "日", ThresholdType: "上限", ThresholdValue: 1, Level: "重要", Enabled: &off,
	})

	res, err := ScanAlarms("2025-04-01")
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if res.Rules != 0 || res.Created != 0 {
		t.Errorf("设备异常与停用规则都不应参与扫描，实际 rules=%d created=%d", res.Rules, res.Created)
	}
}

func TestPrepareAlarmRule(t *testing.T) {
	bad := []model.AlarmRule{
		{RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity, StatCycle: "日", ThresholdValue: 1},            // 没名字
		{Name: "x", RuleType: model.AlarmUsage, StatCycle: "日", ThresholdValue: 1},                                      // 用能规则缺能源类型
		{Name: "x", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity, StatCycle: "周", ThresholdValue: 1}, // 周期非法
		{Name: "x", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity, StatCycle: "日", ThresholdValue: 0}, // 阈值必须 >0
		{Name: "x", RuleType: "碳排超标", EnergyType: model.EnergyElectricity, StatCycle: "日", ThresholdValue: 1},           // 碳排不做
	}
	for i := range bad {
		b := bad[i]
		if err := PrepareAlarmRule(&b); err == nil {
			t.Errorf("第 %d 条非法规则应被拒绝: %+v", i+1, bad[i])
		}
	}

	ok := model.AlarmRule{
		Name: "用电日上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
		StatCycle: "日", ThresholdValue: 5000,
	}
	if err := PrepareAlarmRule(&ok); err != nil {
		t.Fatalf("合法规则不应报错: %v", err)
	}
	if ok.ThresholdType != "上限" {
		t.Errorf("阈值类型默认应为上限，实际 %q", ok.ThresholdType)
	}
	if ok.Unit != "kWh" {
		t.Errorf("单位应自动补为 kWh，实际 %q", ok.Unit)
	}
	if ok.Enabled == nil || !*ok.Enabled {
		t.Errorf("启用状态应默认 true")
	}
}

func TestHandleAlarmRecord(t *testing.T) {
	db := setupImportDB(t)

	rec := model.AlarmRecord{RuleName: "r", PeriodDesc: "2025-04-01", Status: model.AlarmPending}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatalf("造记录失败: %v", err)
	}

	if err := HandleAlarmRecord(rec.ID, "已处理", "张三", "已排查"); err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	var got model.AlarmRecord
	db.First(&got, rec.ID)
	if got.Status != model.AlarmHandled || got.HandleBy != "张三" || got.HandleAt == nil {
		t.Errorf("处理结果未落库: %+v", got)
	}

	if err := HandleAlarmRecord(rec.ID, "瞎写", "张三", ""); err == nil {
		t.Errorf("非法状态应被拒绝")
	}
	if err := HandleAlarmRecord(99999, "已处理", "张三", ""); err == nil {
		t.Errorf("不存在的记录应报错")
	}

	n, err := AlarmPendingCount()
	if err != nil {
		t.Fatalf("统计待确认失败: %v", err)
	}
	if n != 0 {
		t.Errorf("处理完后待确认应为 0，实际 %d", n)
	}
}
