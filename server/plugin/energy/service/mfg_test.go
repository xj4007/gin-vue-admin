package service

import (
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 生产域的核心是「报工累加 → 工单进度与状态」，这一段错了会让进度、达成率、
// 良率全部失真，所以单独验证。

func seedOrder(t *testing.T, planQty float64) *model.MfgWorkOrder {
	t.Helper()
	db := global.GVA_DB
	wo := model.MfgWorkOrder{
		Code: "GD-TEST-1", ProductID: 1, PlanQty: planQty,
		StartDate: "2026-10-01", Status: model.MfgOrderPending,
	}
	if err := db.Create(&wo).Error; err != nil {
		t.Fatalf("造工单失败: %v", err)
	}
	return &wo
}

func reloadOrder(t *testing.T, id uint) model.MfgWorkOrder {
	t.Helper()
	var wo model.MfgWorkOrder
	if err := global.GVA_DB.First(&wo, id).Error; err != nil {
		t.Fatalf("读工单失败: %v", err)
	}
	return wo
}

func TestCreateReportAccumulatesAndTransitions(t *testing.T) {
	db := setupImportDB(t)
	_ = db
	wo := seedOrder(t, 100)

	// 第一次报工 30：累计 30，状态 → 生产中
	if err := CreateReport(&model.MfgReport{
		WorkOrderID: wo.ID, ReportDate: "2026-10-02", GoodQty: 28, BadQty: 2,
	}); err != nil {
		t.Fatalf("首次报工失败: %v", err)
	}
	got := reloadOrder(t, wo.ID)
	if got.DoneQty != 30 || got.BadQty != 2 {
		t.Errorf("累计应 done=30 bad=2，实际 done=%v bad=%v", got.DoneQty, got.BadQty)
	}
	if got.Status != model.MfgOrderRunning {
		t.Errorf("状态应为生产中，实际 %q", got.Status)
	}

	// 第二次报工 70：累计 100（报满计划量）
	if err := CreateReport(&model.MfgReport{
		WorkOrderID: wo.ID, ReportDate: "2026-10-03", GoodQty: 70,
	}); err != nil {
		t.Fatalf("二次报工失败: %v", err)
	}
	got = reloadOrder(t, wo.ID)
	if got.DoneQty != 100 {
		t.Errorf("累计应为 100，实际 %v", got.DoneQty)
	}
	// 报工满了但还没有生产入库，仍算进行中。
	// 报工是车间自报产量，入库要等成品检验合格，两者可能差好几天。
	if got.Status != model.MfgOrderRunning {
		t.Errorf("报工满但未入库，状态应为进行中，实际 %q", got.Status)
	}
}

// TestOrderFinishedRequiresInbound 完成的条件是「报工满 + 有入库」，两个都要满足。
func TestOrderFinishedRequiresInbound(t *testing.T) {
	db := setupImportDB(t)
	wo := seedOrder(t, 100)

	// 报满
	if err := CreateReport(&model.MfgReport{
		WorkOrderID: wo.ID, ReportDate: "2026-10-02", GoodQty: 100,
	}); err != nil {
		t.Fatalf("报工失败: %v", err)
	}
	if got := reloadOrder(t, wo.ID); got.Status != model.MfgOrderRunning {
		t.Errorf("只有报工、没入库，应为进行中，实际 %q", got.Status)
	}

	// 补一笔入库产出 → 两个条件都成立
	if err := db.Model(&model.MfgWorkOrder{}).Where("id = ?", wo.ID).
		Update("output_qty", 85).Error; err != nil {
		t.Fatalf("写产出入失败: %v", err)
	}
	if err := refreshOrderProgress(db, wo.ID, ""); err != nil {
		t.Fatalf("重算进度失败: %v", err)
	}
	if got := reloadOrder(t, wo.ID); got.Status != model.MfgOrderFinished {
		t.Errorf("报工满且有入库，应为已完成，实际 %q", got.Status)
	}

	// 产出被冲回（弃审入库）→ 退回进行中
	if err := db.Model(&model.MfgWorkOrder{}).Where("id = ?", wo.ID).
		Update("output_qty", 0).Error; err != nil {
		t.Fatalf("清产出入失败: %v", err)
	}
	if err := refreshOrderProgress(db, wo.ID, ""); err != nil {
		t.Fatalf("重算进度失败: %v", err)
	}
	if got := reloadOrder(t, wo.ID); got.Status != model.MfgOrderRunning {
		t.Errorf("产出归零后应退回进行中，实际 %q", got.Status)
	}
}

func TestCreateReportRejectsOverPlan(t *testing.T) {
	db := setupImportDB(t)
	wo := seedOrder(t, 100)

	if err := CreateReport(&model.MfgReport{WorkOrderID: wo.ID, ReportDate: "2026-10-02", GoodQty: 90}); err != nil {
		t.Fatalf("首次报工失败: %v", err)
	}
	// 只剩 10，报 11 必须被拒
	err := CreateReport(&model.MfgReport{WorkOrderID: wo.ID, ReportDate: "2026-10-03", GoodQty: 11})
	if err == nil {
		t.Fatalf("超出计划数量应被拒绝")
	}
	got := reloadOrder(t, wo.ID)
	if got.DoneQty != 90 {
		t.Errorf("拒绝后累计不应变化，实际 %v", got.DoneQty)
	}
	var cnt int64
	db.Model(&model.MfgReport{}).Count(&cnt)
	if cnt != 1 {
		t.Errorf("被拒绝的报工不应入库，实际 %d 条", cnt)
	}
}

func TestCreateReportRejectsClosedOrder(t *testing.T) {
	db := setupImportDB(t)
	wo := seedOrder(t, 100)
	if err := db.Model(&model.MfgWorkOrder{}).Where("id = ?", wo.ID).
		Update("status", model.MfgOrderClosed).Error; err != nil {
		t.Fatalf("关闭工单失败: %v", err)
	}
	if err := CreateReport(&model.MfgReport{WorkOrderID: wo.ID, ReportDate: "2026-10-02", GoodQty: 1}); err == nil {
		t.Errorf("已关闭工单不应允许报工")
	}
}

func TestDeleteReportRollsBackProgress(t *testing.T) {
	db := setupImportDB(t)
	wo := seedOrder(t, 100)

	CreateReport(&model.MfgReport{WorkOrderID: wo.ID, ReportDate: "2026-10-02", GoodQty: 40})
	CreateReport(&model.MfgReport{WorkOrderID: wo.ID, ReportDate: "2026-10-03", GoodQty: 60})
	// 报满但没入库，仍是进行中（完成要求报工满 + 有入库）
	if got := reloadOrder(t, wo.ID); got.Status != model.MfgOrderRunning {
		t.Fatalf("报满未入库应为进行中，实际 %q", got.Status)
	}

	// 删掉第二条：累计回到 40，状态退回生产中
	var last model.MfgReport
	db.Where("work_order_id = ?", wo.ID).Order("id desc").First(&last)
	if err := DeleteReport(last.ID); err != nil {
		t.Fatalf("删除报工失败: %v", err)
	}
	got := reloadOrder(t, wo.ID)
	if got.DoneQty != 40 {
		t.Errorf("删除后累计应回到 40，实际 %v", got.DoneQty)
	}
	if got.Status != model.MfgOrderRunning {
		t.Errorf("删除后状态应退回生产中，实际 %q", got.Status)
	}

	// 全部删完：状态回到待生产
	db.Model(&model.MfgReport{}).Where("work_order_id = ?", wo.ID).Pluck("id", &[]uint{})
	var rest model.MfgReport
	db.Where("work_order_id = ?", wo.ID).First(&rest)
	DeleteReport(rest.ID)
	if got = reloadOrder(t, wo.ID); got.Status != model.MfgOrderPending || got.DoneQty != 0 {
		t.Errorf("全部删除后应回到待生产且累计 0，实际 status=%q done=%v", got.Status, got.DoneQty)
	}
}

func TestPrepareWorkOrderKeepsSystemFields(t *testing.T) {
	setupImportDB(t)
	wo := seedOrder(t, 100)
	CreateReport(&model.MfgReport{WorkOrderID: wo.ID, ReportDate: "2026-10-02", GoodQty: 30, BadQty: 5})
	before := reloadOrder(t, wo.ID)

	// 模拟编辑：前端表单不带 doneQty/badQty（或带 0），prepare 必须把它还原成系统值
	edited := model.MfgWorkOrder{
		Code: "GD-TEST-1", ProductID: 1, PlanQty: 120,
		StartDate: "2026-10-01", Status: "",
	}
	if err := PrepareWorkOrder(testCtxWithID(wo.ID), &edited); err != nil {
		t.Fatalf("编辑校验失败: %v", err)
	}
	if edited.DoneQty != before.DoneQty || edited.BadQty != before.BadQty {
		t.Errorf("编辑后累计值不应被表单清零：before done=%v bad=%v, after done=%v bad=%v",
			before.DoneQty, before.BadQty, edited.DoneQty, edited.BadQty)
	}
	if edited.Status != before.Status {
		t.Errorf("表单未传状态时应保留原状态：before %q after %q", before.Status, edited.Status)
	}

	// 计划数量不能改到小于已报工数
	tooSmall := model.MfgWorkOrder{Code: "GD-TEST-1", ProductID: 1, PlanQty: 10, StartDate: "2026-10-01"}
	if err := PrepareWorkOrder(testCtxWithID(wo.ID), &tooSmall); err == nil {
		t.Errorf("计划数量小于已报工数应被拒绝")
	}
}

func TestMfgValidations(t *testing.T) {
	setupImportDB(t)

	// 产品
	if err := PrepareProduct(&model.MfgProduct{Code: "P1", Name: "x"}); err == nil {
		t.Errorf("产品缺单位应被拒绝")
	}
	okP := model.MfgProduct{Code: "P1", Name: "压缩机", Unit: "台"}
	if err := PrepareProduct(&okP); err != nil {
		t.Fatalf("合法产品不应报错: %v", err)
	}
	if okP.Category != model.MfgCategoryProduct {
		t.Errorf("类别默认应为成品，实际 %q", okP.Category)
	}

	// 计划：数量必须 > 0、完成日不能早于开始日
	badPlans := []model.MfgPlan{
		{Code: "JH1", ProductID: 1, PlanQty: 0, StartDate: "2026-10-01"},
		{Code: "JH1", ProductID: 0, PlanQty: 10, StartDate: "2026-10-01"},
		{Code: "JH1", ProductID: 1, PlanQty: 10, StartDate: "2026-10-05", EndDate: "2026-10-01"},
		{Code: "JH1", ProductID: 1, PlanQty: 10, StartDate: ""},
	}
	for i := range badPlans {
		p := badPlans[i]
		if err := PreparePlan(nil, &p); err == nil {
			t.Errorf("第 %d 条非法计划应被拒绝", i+1)
		}
	}
	okPlan := model.MfgPlan{Code: "JH1", ProductID: 1, PlanQty: 10, StartDate: "2026-10-01"}
	if err := PreparePlan(nil, &okPlan); err != nil {
		t.Fatalf("合法计划不应报错: %v", err)
	}
	if okPlan.Status != model.MfgPlanDraft {
		t.Errorf("计划状态默认应为待下达，实际 %q", okPlan.Status)
	}

	// 报工：合格+不良不能同时为 0
	if err := PrepareReport(nil, &model.MfgReport{WorkOrderID: 1, ReportDate: "2026-10-01"}); err == nil {
		t.Errorf("合格数与不良数同时为 0 应被拒绝")
	}
	if err := PrepareReport(nil, &model.MfgReport{WorkOrderID: 0, ReportDate: "2026-10-01", GoodQty: 1}); err == nil {
		t.Errorf("未选工单应被拒绝")
	}
}

// TestBatchCreatePlans 一次勾选多个产品时，一个产品落一张计划，计划号按月自动生成。
func TestBatchCreatePlans(t *testing.T) {
	db := setupImportDB(t)

	products := []model.Material{
		{Code: "P-BATCH-1", Name: "精制硅油", Category: "成品", Unit: "吨", Status: "启用"},
		{Code: "P-BATCH-2", Name: "硅油C", Category: "成品", Unit: "吨", Status: "启用"},
	}
	for i := range products {
		if err := db.Create(&products[i]).Error; err != nil {
			t.Fatalf("造产品失败: %v", err)
		}
	}

	plans, err := BatchCreatePlans(PlanBatchInput{
		Products: []PlanBatchItem{
			{ProductID: products[0].ID, PlanQty: 120},
			{ProductID: products[1].ID, PlanQty: 60},
		},
		StartDate: "2026-12-01",
		EndDate:   "2026-12-31",
		DeptID:    7,
		Remark:    "批量排产",
	})
	if err != nil {
		t.Fatalf("批量建计划失败: %v", err)
	}
	if len(plans) != 2 {
		t.Fatalf("应创建 2 张计划，实际 %d", len(plans))
	}
	for i, p := range plans {
		if !strings.HasPrefix(p.Code, "JH-202612-") {
			t.Errorf("第 %d 张计划号应以 JH-202612- 开头，实际 %q", i+1, p.Code)
		}
		if p.Status != model.MfgPlanDraft {
			t.Errorf("第 %d 张计划状态应为待下达，实际 %q", i+1, p.Status)
		}
		if p.DeptID != 7 || p.Remark != "批量排产" {
			t.Errorf("第 %d 张计划公共字段未带上: %+v", i+1, p)
		}
	}
	if plans[0].Code == plans[1].Code {
		t.Errorf("同一批计划的计划号不能重复: %q", plans[0].Code)
	}
	if plans[0].PlanQty != 120 || plans[1].PlanQty != 60 {
		t.Errorf("每行数量应各自保留，实际 %v / %v", plans[0].PlanQty, plans[1].PlanQty)
	}
	if plans[0].ProductID != products[0].ID || plans[1].ProductID != products[1].ID {
		t.Errorf("产品应按勾选顺序落库，实际 %v / %v", plans[0].ProductID, plans[1].ProductID)
	}

	var n int64
	if err := db.Model(&model.MfgPlan{}).Count(&n).Error; err != nil {
		t.Fatalf("统计计划失败: %v", err)
	}
	if n != 2 {
		t.Errorf("库里应有 2 张计划，实际 %d", n)
	}

	// 软删除的计划仍占着 code 唯一索引，新计划号必须跳过它
	if err := db.Delete(&plans[0]).Error; err != nil {
		t.Fatalf("软删除计划失败: %v", err)
	}
	next, err := BatchCreatePlans(PlanBatchInput{
		Products:  []PlanBatchItem{{ProductID: products[0].ID, PlanQty: 5}},
		StartDate: "2026-12-01",
	})
	if err != nil {
		t.Fatalf("软删除后批量建计划失败: %v", err)
	}
	if next[0].Code == plans[0].Code || next[0].Code == plans[1].Code {
		t.Errorf("新计划号不能复用已删除计划的编号，实际 %q", next[0].Code)
	}
	if next[0].Code != "JH-202612-003" {
		t.Errorf("软删除后应顺延到 JH-202612-003，实际 %q", next[0].Code)
	}

	// 整批校验：任何一行非法都不落库
	bad := []PlanBatchInput{
		{StartDate: "2026-12-01"},
		{Products: []PlanBatchItem{{ProductID: products[0].ID, PlanQty: 10}, {ProductID: products[0].ID, PlanQty: 20}}, StartDate: "2026-12-01"},
		{Products: []PlanBatchItem{{ProductID: products[0].ID, PlanQty: 0}}, StartDate: "2026-12-01"},
		{Products: []PlanBatchItem{{ProductID: products[0].ID, PlanQty: 10}}, StartDate: "2026-12-05", EndDate: "2026-12-01"},
		{Products: []PlanBatchItem{{ProductID: 999999, PlanQty: 10}}, StartDate: "2026-12-01"},
	}
	for i := range bad {
		if _, err := BatchCreatePlans(bad[i]); err == nil {
			t.Errorf("第 %d 组非法批量计划应被拒绝", i+1)
		}
	}
	if err := db.Model(&model.MfgPlan{}).Count(&n).Error; err != nil {
		t.Fatalf("统计计划失败: %v", err)
	}
	if n != 2 {
		t.Errorf("非法批次不应落库，计划数仍应为 2，实际 %d", n)
	}
}
