package service

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 生产计划/工单的状态联动：
//   工单入库状态 = 已审核入库量 vs 报工良品数（没报工则取计划产量）
//   计划已完成   = 计划下所有工单都「已完成 + 完全入库」
// 这里的口径错了，计划页和工单页会同时显示错误状态，所以单独验证。

func TestDeriveInboundStatus(t *testing.T) {
	cases := []struct {
		name          string
		inQty, target float64
		want          string
	}{
		{"没有入库", 0, 100, model.MfgInboundNone},
		{"入库少于应入库", 60, 100, model.MfgInboundPartial},
		{"入库等于应入库", 100, 100, model.MfgInboundAll},
		{"入库超过应入库", 120, 100, model.MfgInboundAll},
		{"浮点误差内算完全入库", 99.9999999999, 100, model.MfgInboundAll},
		{"应入库量未知时只算部分", 10, 0, model.MfgInboundPartial},
	}
	for _, c := range cases {
		if got := deriveInboundStatus(c.inQty, c.target); got != c.want {
			t.Errorf("%s：入库 %v / 应入库 %v，应为 %q，实际 %q",
				c.name, c.inQty, c.target, c.want, got)
		}
	}
}

func seedPlanOrder(t *testing.T, planQty float64) (*model.MfgPlan, *model.MfgWorkOrder) {
	t.Helper()
	plan := &model.MfgPlan{
		Code: "JH-STATUS-1", ProductID: 1, PlanQty: planQty,
		StartDate: "2026-12-01", Status: model.MfgPlanReleased,
	}
	if err := global.GVA_DB.Create(plan).Error; err != nil {
		t.Fatalf("造计划失败: %v", err)
	}
	wo := &model.MfgWorkOrder{
		Code: "WO-STATUS-1", PlanID: plan.ID, PlanCode: plan.Code,
		ProductID: 1, PlanQty: planQty, StartDate: "2026-12-01",
		Status: model.MfgOrderRunning, InboundStatus: model.MfgInboundNone,
	}
	if err := global.GVA_DB.Create(wo).Error; err != nil {
		t.Fatalf("造工单失败: %v", err)
	}
	return plan, wo
}

// addInbound 造一张已审核生产入库单并重算工单产出/状态。
// 不走 PostMfgInbound 是为了避开库存过账，只验证状态联动这段。
func addInbound(t *testing.T, orderID uint, qty float64, code, status string) *model.MfgInbound {
	t.Helper()
	head := &model.MfgInbound{
		DocFields:   model.DocFields{Code: code, Status: status},
		OrderID:     orderID,
		InboundDate: "2026-12-02",
		TotalQty:    qty,
	}
	if err := global.GVA_DB.Create(head).Error; err != nil {
		t.Fatalf("造入库单失败: %v", err)
	}
	if err := global.GVA_DB.Create(&model.MfgInboundLine{
		InboundID: head.ID, MaterialID: 1, Qty: qty, Unit: "吨", BatchNo: "B-STATUS-1",
	}).Error; err != nil {
		t.Fatalf("造入库明细失败: %v", err)
	}
	if err := updateOrderYield(global.GVA_DB, orderID, 0); err != nil {
		t.Fatalf("重算产出失败: %v", err)
	}
	return head
}

func reloadPlan(t *testing.T, id uint) model.MfgPlan {
	t.Helper()
	var p model.MfgPlan
	if err := global.GVA_DB.First(&p, id).Error; err != nil {
		t.Fatalf("读计划失败: %v", err)
	}
	return p
}

func TestInboundStatusDrivesPlanCompletion(t *testing.T) {
	db := setupImportDB(t)
	plan, wo := seedPlanOrder(t, 100)

	// 报满 100，但还没有入库：工单进行中、入库状态未入库、计划已下达
	if err := CreateReport(&model.MfgReport{
		WorkOrderID: wo.ID, ReportDate: "2026-12-02", GoodQty: 100,
	}); err != nil {
		t.Fatalf("报工失败: %v", err)
	}
	if got := reloadOrder(t, wo.ID); got.InboundStatus != model.MfgInboundNone {
		t.Errorf("未入库时入库状态应为未入库，实际 %q", got.InboundStatus)
	}
	if got := reloadPlan(t, plan.ID); got.Status != model.MfgPlanReleased {
		t.Errorf("工单未完成入库时计划应为已下达，实际 %q", got.Status)
	}

	// 先入库 60：报工满 + 有入库 → 工单已完成；但只入库了一部分 → 部分入库，计划不能完成
	addInbound(t, wo.ID, 60, "SCRK-STATUS-1", model.DocAudited)
	got := reloadOrder(t, wo.ID)
	if got.Status != model.MfgOrderFinished {
		t.Errorf("报工满且有入库，工单应为已完成，实际 %q", got.Status)
	}
	if got.InboundStatus != model.MfgInboundPartial {
		t.Errorf("入库 60/100 应为部分入库，实际 %q", got.InboundStatus)
	}
	if got := reloadPlan(t, plan.ID); got.Status != model.MfgPlanReleased {
		t.Errorf("还有工单未完全入库，计划应为已下达，实际 %q", got.Status)
	}

	// 再入库 40：工单完全入库 → 计划自动已完成
	addInbound(t, wo.ID, 40, "SCRK-STATUS-2", model.DocAudited)
	if got := reloadOrder(t, wo.ID); got.InboundStatus != model.MfgInboundAll {
		t.Errorf("入库 100/100 应为完全入库，实际 %q", got.InboundStatus)
	}
	if got := reloadPlan(t, plan.ID); got.Status != model.MfgPlanDone {
		t.Errorf("工单全部完成入库，计划应自动变已完成，实际 %q", got.Status)
	}

	// 弃审第二张入库：入库状态退回部分，计划也要退回已下达
	var second model.MfgInbound
	if err := db.Where("order_id = ? AND code = ?", wo.ID, "SCRK-STATUS-2").
		First(&second).Error; err != nil {
		t.Fatalf("读第二张入库单失败: %v", err)
	}
	if err := db.Model(&model.MfgInbound{}).Where("id = ?", second.ID).
		Update("status", model.DocPending).Error; err != nil {
		t.Fatalf("弃审入库单失败: %v", err)
	}
	if err := updateOrderYield(db, wo.ID, 0); err != nil {
		t.Fatalf("重算产出失败: %v", err)
	}
	if got := reloadOrder(t, wo.ID); got.InboundStatus != model.MfgInboundPartial {
		t.Errorf("弃审后应退回部分入库，实际 %q", got.InboundStatus)
	}
	if got := reloadPlan(t, plan.ID); got.Status != model.MfgPlanReleased {
		t.Errorf("入库被弃审后计划应退回已下达，实际 %q", got.Status)
	}
}

// TestPlanTargetFallsBackToPlanQty 没有报工时（化工投料→直接入库），
// 应入库量退回计划产量，避免一入库就显示完全入库。
func TestPlanTargetFallsBackToPlanQty(t *testing.T) {
	setupImportDB(t)
	plan, wo := seedPlanOrder(t, 80)

	addInbound(t, wo.ID, 20, "SCRK-STATUS-3", model.DocAudited)
	if got := reloadOrder(t, wo.ID); got.InboundStatus != model.MfgInboundPartial {
		t.Errorf("无报工时入库 20/80 应为部分入库，实际 %q", got.InboundStatus)
	}
	if got := reloadPlan(t, plan.ID); got.Status != model.MfgPlanReleased {
		t.Errorf("未完全入库时计划应为已下达，实际 %q", got.Status)
	}

	// 再入满 80：化工「投料→直接入库」没有报工，工单业务状态仍是进行中，
	// 但入库已经 100%，计划应该自动完成。
	addInbound(t, wo.ID, 60, "SCRK-STATUS-4", model.DocAudited)
	if got := reloadOrder(t, wo.ID); got.InboundStatus != model.MfgInboundAll {
		t.Errorf("入库 80/80 应为完全入库，实际 %q", got.InboundStatus)
	}
	if got := reloadPlan(t, plan.ID); got.Status != model.MfgPlanDone {
		t.Errorf("无报工但入库满，计划应自动变已完成，实际 %q", got.Status)
	}
}

func TestPrepareWorkOrderFillsPlanCode(t *testing.T) {
	db := setupImportDB(t)
	plan := &model.MfgPlan{
		Code: "JH-CODE-1", ProductID: 1, PlanQty: 10,
		StartDate: "2026-12-01", Status: model.MfgPlanDraft,
	}
	if err := db.Create(plan).Error; err != nil {
		t.Fatalf("造计划失败: %v", err)
	}

	// 新建：选了计划 → 计划号按计划主数据回填，入库状态从未入库开始
	w := &model.MfgWorkOrder{
		Code: "WO-CODE-1", PlanID: plan.ID, PlanCode: "前端乱填的",
		ProductID: 1, PlanQty: 10, StartDate: "2026-12-01",
	}
	if err := PrepareWorkOrder(nil, w); err != nil {
		t.Fatalf("新建工单校验失败: %v", err)
	}
	if w.PlanCode != plan.Code {
		t.Errorf("计划号应由计划主数据回填为 %q，实际 %q", plan.Code, w.PlanCode)
	}
	if w.InboundStatus != model.MfgInboundNone {
		t.Errorf("新建工单入库状态应为未入库，实际 %q", w.InboundStatus)
	}

	// 独立工单：planId=0 → 计划号清空
	standalone := &model.MfgWorkOrder{
		Code: "WO-CODE-2", PlanID: 0, PlanCode: plan.Code,
		ProductID: 1, PlanQty: 10, StartDate: "2026-12-01",
	}
	if err := PrepareWorkOrder(nil, standalone); err != nil {
		t.Fatalf("独立工单校验失败: %v", err)
	}
	if standalone.PlanCode != "" {
		t.Errorf("独立工单不应保留计划号，实际 %q", standalone.PlanCode)
	}

	// 不存在的计划必须拒绝，不能留一个关联不到计划的工单
	bad := &model.MfgWorkOrder{
		Code: "WO-CODE-3", PlanID: 99999,
		ProductID: 1, PlanQty: 10, StartDate: "2026-12-01",
	}
	if err := PrepareWorkOrder(nil, bad); err == nil {
		t.Errorf("关联不存在的计划应被拒绝")
	}

	// 编辑：入库状态由系统维护，表单传上来的值不能覆盖库里的值
	if err := db.Create(w).Error; err != nil {
		t.Fatalf("落库工单失败: %v", err)
	}
	if err := db.Model(&model.MfgWorkOrder{}).Where("id = ?", w.ID).
		Update("inbound_status", model.MfgInboundAll).Error; err != nil {
		t.Fatalf("写入库状态失败: %v", err)
	}
	edited := &model.MfgWorkOrder{
		Code: w.Code, PlanID: plan.ID,
		ProductID: 1, PlanQty: 20, StartDate: "2026-12-01",
		InboundStatus: model.MfgInboundNone,
	}
	edited.ID = w.ID
	if err := PrepareWorkOrder(nil, edited); err != nil {
		t.Fatalf("编辑工单校验失败: %v", err)
	}
	if edited.InboundStatus != model.MfgInboundAll {
		t.Errorf("编辑不应覆盖系统维护的入库状态，实际 %q", edited.InboundStatus)
	}
}

func TestBackfillMfgStatuses(t *testing.T) {
	db := setupImportDB(t)
	plan := &model.MfgPlan{
		Code: "JH-BACKFILL-1", ProductID: 1, PlanQty: 50,
		StartDate: "2026-12-01", Status: model.MfgPlanReleased,
	}
	if err := db.Create(plan).Error; err != nil {
		t.Fatalf("造计划失败: %v", err)
	}
	// 老数据：有 plan_id 但没有 plan_code / inbound_status
	if err := db.Exec(`INSERT INTO mfg_work_order
		(created_at, updated_at, code, plan_id, product_id, plan_qty, done_qty, bad_qty,
		 status, inbound_status, start_date)
		VALUES (datetime('now'), datetime('now'), ?, ?, 1, 50, 50, 0, ?, '', '2026-12-01')`,
		"WO-BACKFILL-1", plan.ID, model.MfgOrderFinished).Error; err != nil {
		t.Fatalf("造老工单失败: %v", err)
	}
	var wo model.MfgWorkOrder
	if err := db.Where("code = ?", "WO-BACKFILL-1").First(&wo).Error; err != nil {
		t.Fatalf("读老工单失败: %v", err)
	}
	// 报工满 + 入库满，让工单处于「已完成」；回填只负责派生字段，不重算工单状态
	if err := db.Create(&model.MfgReport{
		WorkOrderID: wo.ID, ReportDate: "2026-12-02", GoodQty: 50,
	}).Error; err != nil {
		t.Fatalf("造报工失败: %v", err)
	}
	if err := refreshOrderProgress(db, wo.ID, ""); err != nil {
		t.Fatalf("重算工单进度失败: %v", err)
	}
	addInbound(t, wo.ID, 50, "SCRK-BACKFILL-1", model.DocAudited)
	// 模拟新增字段之前的状态：派生字段为空，计划还停在已下达
	if err := db.Model(&model.MfgWorkOrder{}).Where("id = ?", wo.ID).
		Updates(map[string]any{"inbound_status": "", "plan_code": ""}).Error; err != nil {
		t.Fatalf("清空派生字段失败: %v", err)
	}
	if err := db.Model(&model.MfgPlan{}).Where("id = ?", plan.ID).
		Update("status", model.MfgPlanReleased).Error; err != nil {
		t.Fatalf("重置计划状态失败: %v", err)
	}

	if err := BackfillMfgStatuses(); err != nil {
		t.Fatalf("回填失败: %v", err)
	}
	if got := reloadOrder(t, wo.ID); got.PlanCode != plan.Code {
		t.Errorf("计划号应回填为 %q，实际 %q", plan.Code, got.PlanCode)
	}
	if got := reloadOrder(t, wo.ID); got.InboundStatus != model.MfgInboundAll {
		t.Errorf("入库状态应回填为完全入库，实际 %q", got.InboundStatus)
	}
	if got := reloadPlan(t, plan.ID); got.Status != model.MfgPlanDone {
		t.Errorf("计划状态应回填为已完成，实际 %q", got.Status)
	}
}
