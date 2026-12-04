package service

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 大屏是投屏用的无人值守页面，最怕两件事：
// 1) 客户第一次打开时还没数据，页面直接报错白屏
// 2) 目标只配了「全年」时，月度视图什么都不显示

func TestGetDashboardBasics(t *testing.T) {
	seedReportData(t)

	d, err := GetDashboard("2025-04")
	if err != nil {
		t.Fatalf("取大屏数据失败: %v", err)
	}
	if d.Month != "2025-04" {
		t.Errorf("月份应为 2025-04，实际 %q", d.Month)
	}
	if d.EnterpriseName != "测试企业" {
		t.Errorf("企业名应带出来，实际 %q", d.EnterpriseName)
	}
	if d.UpdatedAt == "" {
		t.Errorf("更新时间不能为空")
	}
	if !closeTo(d.Overview.TotalTce, 0.4916, 1e-4) {
		t.Errorf("本月综合能耗应为 0.4916 tce，实际 %v", d.Overview.TotalTce)
	}
	// 趋势覆盖 4 月 1 日这一天
	if len(d.Trend) != 1 || d.Trend[0].Period != "2025-04-01" {
		t.Errorf("趋势点不对：%+v", d.Trend)
	}
	// 排名最多 8 条
	if len(d.Top) > 8 {
		t.Errorf("排名最多 8 条，实际 %d", len(d.Top))
	}
	var sum float64
	for _, it := range d.Top {
		sum += it.Tce
	}
	if !closeTo(sum, d.Overview.TotalTce, 1e-6) {
		t.Errorf("排名合计应等于全厂综合能耗：%v vs %v", sum, d.Overview.TotalTce)
	}
	if d.Alarms == nil || d.Alarms.Recent == nil {
		t.Errorf("提醒区块不能是 nil，前端会崩")
	}
	if d.PV == nil || d.Targets == nil {
		t.Errorf("光伏/目标区块不能是 nil")
	}
}

func TestGetDashboardLatestUsesLatestDataMonth(t *testing.T) {
	seedReportData(t) // 2025-04 与 2025-05 各一条全厂用电；最近有数据的月份是 2025-05

	d, err := GetDashboardLatest("")
	if err != nil {
		t.Fatalf("取大屏默认月份失败: %v", err)
	}
	if d.Month != "2025-05" {
		t.Errorf("默认月份应取最近有数据的 2025-05，实际 %q", d.Month)
	}
	if len(d.Trend) != 1 || d.Trend[0].Period != "2025-05-01" {
		t.Errorf("趋势应按 2025-05 生成，实际 %+v", d.Trend)
	}
}

func TestGetDashboardDefaultStaysCurrentMonth(t *testing.T) {
	seedReportData(t) // 库里只有 2025-04/05 的历史数据

	d, err := GetDashboard("")
	if err != nil {
		t.Fatalf("取大屏当月失败: %v", err)
	}
	if want := time.Now().Format("2006-01"); d.Month != want {
		t.Errorf("GetDashboard 空月份应保持当月 %s，实际 %q", want, d.Month)
	}
}

func TestGetDashboardPvGreenRatio(t *testing.T) {
	db := seedReportData(t)

	db.Create(&model.PvDaily{StatDate: "2025-04-05", Generation: 500, SelfUse: 300, ExportAmount: 200})

	d, err := GetDashboard("2025-04")
	if err != nil {
		t.Fatalf("取大屏数据失败: %v", err)
	}
	if !closeTo(d.PV.Generation, 500, 1e-6) || !closeTo(d.PV.SelfUse, 300, 1e-6) {
		t.Errorf("光伏发电量/自用不对：%+v", d.PV)
	}
	// 绿电占比 = 自发自用 300 / 总用电 4000 = 0.075
	if !closeTo(d.PV.GreenRatio, 0.075, 1e-6) {
		t.Errorf("绿电占比应为 0.075，实际 %v", d.PV.GreenRatio)
	}
}

func TestGetDashboardTargetFallbackToYear(t *testing.T) {
	db := seedReportData(t)

	// 只配年度目标（甲方模板只有年度），月度视图也要能显示
	db.Create(&model.KpiTarget{Year: 2025, Month: 0, TargetType: "总能耗", TargetValue: 10, Unit: "tce"})

	d, err := GetDashboard("2025-04")
	if err != nil {
		t.Fatalf("取大屏数据失败: %v", err)
	}
	if len(d.Targets) != 1 {
		t.Fatalf("应回退到年度目标并返回 1 条，实际 %d", len(d.Targets))
	}
	// 回退到年度目标时用的是「全年累计实际值」（4月4000 + 5月6000 = 10000 kWh
	// → 1.229 tce），拿一个月的用量去比全年预算没有意义。
	if !closeTo(d.Targets[0].Actual, 1.229, 1e-4) {
		t.Errorf("年度目标对应的实际值应为全年累计 1.229，实际 %v", d.Targets[0].Actual)
	}
	if !closeTo(d.Targets[0].Progress, 0.1229, 1e-6) {
		t.Errorf("进度应为 12.29%%，实际 %v", d.Targets[0].Progress)
	}
}

func TestGetDashboardEmptyDoesNotFail(t *testing.T) {
	setupImportDB(t) // 一张数据都不插

	d, err := GetDashboard("")
	if err != nil {
		t.Fatalf("空库时也应当能返回，不能报错: %v", err)
	}
	if d.Overview == nil || d.PV == nil || d.Alarms == nil {
		t.Fatalf("空库时各区块仍需返回对象，不能是 nil")
	}
	if d.Overview.TotalTce != 0 {
		t.Errorf("空库能耗应为 0，实际 %v", d.Overview.TotalTce)
	}
	if len(d.Trend) != 0 || len(d.Top) != 0 || len(d.Targets) != 0 {
		t.Errorf("空库时列表应为空数组，实际 trend=%d top=%d targets=%d", len(d.Trend), len(d.Top), len(d.Targets))
	}
	// 非法月份要报错，不能静默返回当月
	if _, err = GetDashboard("2025-13"); err == nil {
		t.Errorf("非法月份应报错")
	}
}
