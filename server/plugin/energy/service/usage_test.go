package service

import (
	"net/http/httptest"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/gin-gonic/gin"
)

// 用量/光伏的校验与批量 upsert 是 Phase 3 的核心逻辑，单独验证。
// setupImportDB 会把全部 15 张表都建好，直接复用。

func testCtxWithID(id uint) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("crudID", id)
	return c
}

func TestPrepareUsageDuplicate(t *testing.T) {
	db := setupImportDB(t)

	first := model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 5000}
	if err := PrepareUsage(nil, &first); err != nil {
		t.Fatalf("首次录入不应报错: %v", err)
	}
	if err := db.Create(&first).Error; err != nil {
		t.Fatalf("入库失败: %v", err)
	}

	// 同一天同一能源再新建 → 必须拒绝，否则统计会重复累加
	dup := model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 6000}
	if err := PrepareUsage(nil, &dup); err == nil {
		t.Fatalf("重复的 日期+能源 不应允许新建")
	}

	// 编辑自己时不应被自己的记录挡住
	edit := model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 6000}
	if err := PrepareUsage(testCtxWithID(first.ID), &edit); err != nil {
		t.Fatalf("编辑自身不应被判为重复: %v", err)
	}

	// 换一种能源可以录
	other := model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyWater, UsageAmount: 85}
	if err := PrepareUsage(nil, &other); err != nil {
		t.Fatalf("不同能源类型不应被判为重复: %v", err)
	}
}

func TestPrepareUsageValidation(t *testing.T) {
	setupImportDB(t)

	cases := []struct {
		name string
		in   model.EnergyDaily
	}{
		{"日期为空", model.EnergyDaily{EnergyType: model.EnergyElectricity, UsageAmount: 1}},
		{"日期格式错", model.EnergyDaily{StatDate: "2025/4/1", EnergyType: model.EnergyElectricity, UsageAmount: 1}},
		{"能源类型为空", model.EnergyDaily{StatDate: "2025-04-01", UsageAmount: 1}},
		{"能源类型不存在", model.EnergyDaily{StatDate: "2025-04-01", EnergyType: "核能", UsageAmount: 1}},
		{"负数用量", model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: -5}},
	}
	for _, c := range cases {
		in := c.in
		if err := PrepareUsage(nil, &in); err == nil {
			t.Errorf("%s: 应该被拒绝但通过了", c.name)
		}
	}

	// 单位留空时按能源类型自动补
	ok := model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyWater, UsageAmount: 10}
	if err := PrepareUsage(nil, &ok); err != nil {
		t.Fatalf("合法数据不应报错: %v", err)
	}
	if ok.Unit != "吨" {
		t.Errorf("水的单位应自动补为「吨」，实际 %q", ok.Unit)
	}
	if ok.DataSource != model.SourceManual {
		t.Errorf("数据来源应默认「手工」，实际 %q", ok.DataSource)
	}
}

func TestSaveUsageBatchUpserts(t *testing.T) {
	db := setupImportDB(t)

	items := []model.EnergyDaily{
		{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 100},
		{StatDate: "2025-04-01", EnergyType: model.EnergyWater, UsageAmount: 10},
		{StatDate: "2025-04-02", EnergyType: model.EnergyElectricity, UsageAmount: 200},
	}
	saved, err := SaveUsageBatch(items)
	if err != nil {
		t.Fatalf("批量保存失败: %v", err)
	}
	if saved != 3 {
		t.Errorf("应保存 3 条，实际 %d", saved)
	}

	// 再存一次，同键应覆盖而不是新增
	saved, err = SaveUsageBatch([]model.EnergyDaily{
		{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 999},
	})
	if err != nil {
		t.Fatalf("二次保存失败: %v", err)
	}
	if saved != 1 {
		t.Errorf("应保存 1 条，实际 %d", saved)
	}

	var cnt int64
	db.Model(&model.EnergyDaily{}).Count(&cnt)
	if cnt != 3 {
		t.Errorf("覆盖写入不应新增行，期望 3 行，实际 %d", cnt)
	}
	var got model.EnergyDaily
	db.Where("stat_date = ? AND energy_type = ?", "2025-04-01", model.EnergyElectricity).First(&got)
	if got.UsageAmount != 999 {
		t.Errorf("用量应被覆盖成 999，实际 %v", got.UsageAmount)
	}
}

func TestSaveUsageBatchRollsBack(t *testing.T) {
	db := setupImportDB(t)

	// 第二行日期非法 → 整批回滚，第一行也不能落库
	_, err := SaveUsageBatch([]model.EnergyDaily{
		{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 100},
		{StatDate: "不是日期", EnergyType: model.EnergyWater, UsageAmount: 10},
	})
	if err == nil {
		t.Fatalf("含非法日期应整批失败")
	}
	var cnt int64
	db.Model(&model.EnergyDaily{}).Count(&cnt)
	if cnt != 0 {
		t.Errorf("失败应回滚，实际残留 %d 行", cnt)
	}
}

func TestPreparePvDailyInvariant(t *testing.T) {
	setupImportDB(t)

	// 自用 + 上网 超过发电量 → 拒绝
	bad := model.PvDaily{StatDate: "2025-04-01", Generation: 100, SelfUse: 80, ExportAmount: 40}
	if err := PreparePvDaily(nil, &bad); err == nil {
		t.Fatalf("自用+上网 超过发电量应被拒绝")
	}

	// 相等 → 通过
	ok := model.PvDaily{StatDate: "2025-04-01", Generation: 100, SelfUse: 80, ExportAmount: 20}
	if err := PreparePvDaily(nil, &ok); err != nil {
		t.Fatalf("自用+上网 等于发电量应通过: %v", err)
	}

	// 只填发电量，自用/上网留 0 → 通过
	onlyGen := model.PvDaily{StatDate: "2025-04-02", Generation: 120}
	if err := PreparePvDaily(nil, &onlyGen); err != nil {
		t.Fatalf("只填发电量应通过: %v", err)
	}
}

// 页面批量保存的 payload 不带 unit / data_source：空值必须沿用原值，
// 不能把导入的 Excel 来源和氮气/空气单位覆盖掉（2026-11-27 漂移事件的回归）。
func TestSaveUsageBatchPreservesUnitAndSource(t *testing.T) {
	db := setupImportDB(t)

	seed := model.EnergyDaily{
		StatDate: "2025-04-01", EnergyType: model.EnergyAir, UsageAmount: 100,
		Unit: "m³", DataSource: model.SourceExcel,
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("种子数据入库失败: %v", err)
	}

	saved, err := SaveUsageBatch([]model.EnergyDaily{
		{StatDate: "2025-04-01", EnergyType: model.EnergyAir, UsageAmount: 120},
	})
	if err != nil || saved != 1 {
		t.Fatalf("批量保存失败 saved=%d err=%v", saved, err)
	}

	var got model.EnergyDaily
	if err := db.Where("stat_date = ? AND energy_type = ?", "2025-04-01", model.EnergyAir).First(&got).Error; err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if got.UsageAmount != 120 {
		t.Errorf("用量应被覆盖为 120，实际 %v", got.UsageAmount)
	}
	if got.Unit != "m³" {
		t.Errorf("空 unit 应沿用原值 m³，实际 %q", got.Unit)
	}
	if got.DataSource != model.SourceExcel {
		t.Errorf("空 data_source 应沿用原值 Excel，实际 %q", got.DataSource)
	}
}

func TestPrepareUsagePreservesUnitAndSourceOnEdit(t *testing.T) {
	db := setupImportDB(t)

	seed := model.EnergyDaily{
		StatDate: "2025-04-02", EnergyType: model.EnergyAir, UsageAmount: 50,
		Unit: "m³", DataSource: model.SourceExcel,
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("种子数据入库失败: %v", err)
	}

	edit := model.EnergyDaily{
		StatDate: "2025-04-02", EnergyType: model.EnergyAir, UsageAmount: 55,
	}
	if err := PrepareUsage(testCtxWithID(seed.ID), &edit); err != nil {
		t.Fatalf("编辑校验失败: %v", err)
	}
	if edit.Unit != "m³" || edit.DataSource != model.SourceExcel {
		t.Errorf("编辑时应沿用原值，实际 unit=%q source=%q", edit.Unit, edit.DataSource)
	}
}

func TestPrepareUsageAirDefaultUnit(t *testing.T) {
	setupImportDB(t)

	air := model.EnergyDaily{StatDate: "2025-04-03", EnergyType: model.EnergyAir, UsageAmount: 10}
	if err := PrepareUsage(nil, &air); err != nil {
		t.Fatalf("空气用量校验失败: %v", err)
	}
	if air.Unit != "m³" {
		t.Errorf("空气默认单位应为 m³，实际 %q", air.Unit)
	}
	if air.DataSource != model.SourceManual {
		t.Errorf("新建记录默认来源应为手工，实际 %q", air.DataSource)
	}
}
