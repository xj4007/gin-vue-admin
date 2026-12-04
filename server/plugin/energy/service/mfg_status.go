package service

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 生产工单「入库状态」与生产计划「状态」的自动推导。
//
// 这两条规则是连在一起的：
//   入库状态：按已审核生产入库的累计量，和工单的「应入库量」比对；
//   计划状态：计划下所有工单都「已完成 + 完全入库」时，计划自动变「已完成」。
//
// 都用重算而不是累加，弃审、改单、补单都能自己修正回来，不会越算越偏。

// auditedInboundQty 工单已审核的生产入库合计。
// 生产入库单弃审后 status 会先回到待审核，所以只统计已审核的单据。
func auditedInboundQty(tx *gorm.DB, orderID uint) (float64, error) {
	var row struct{ Qty float64 }
	err := tx.Table("mfg_inbound_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
		Scan(&row).Error
	return row.Qty, err
}

// orderInboundTarget 工单的应入库量。
//
// 优先取累计报工良品数：车间报了多少合格品，理论上就该入库多少，
// 这样有收率损耗（计划 100 实际出 90）的批次也能正常判定「完全入库」。
// 没有报工时退回计划产量——化工常见的「投料 → 直接入库」路径不走报工。
func orderInboundTarget(tx *gorm.DB, orderID uint) (float64, error) {
	var rep struct{ Qty float64 }
	if err := tx.Model(&model.MfgReport{}).
		Select("COALESCE(SUM(good_qty),0) AS qty").
		Where("work_order_id = ?", orderID).Scan(&rep).Error; err != nil {
		return 0, err
	}
	if rep.Qty > 1e-9 {
		return rep.Qty, nil
	}

	var wo struct{ PlanQty float64 }
	if err := tx.Model(&model.MfgWorkOrder{}).Select("plan_qty").
		Where("id = ?", orderID).Scan(&wo).Error; err != nil {
		return 0, err
	}
	return wo.PlanQty, nil
}

// deriveInboundStatus 由入库量和应入库量推导入库状态。
func deriveInboundStatus(inQty, target float64) string {
	switch {
	case inQty <= 1e-9:
		return model.MfgInboundNone
	case target > 1e-9 && inQty+1e-9 >= target:
		return model.MfgInboundAll
	default:
		// 有入库但还没到应入库量；应入库量算不出来（计划量为 0 的历史数据）也只能算部分
		return model.MfgInboundPartial
	}
}

// RefreshOrderInboundStatus 重算单个工单的入库状态。
func RefreshOrderInboundStatus(tx *gorm.DB, orderID uint) error {
	inQty, err := auditedInboundQty(tx, orderID)
	if err != nil {
		return err
	}
	target, err := orderInboundTarget(tx, orderID)
	if err != nil {
		return err
	}
	return tx.Model(&model.MfgWorkOrder{}).Where("id = ?", orderID).
		Update("inbound_status", deriveInboundStatus(inQty, target)).Error
}

// RefreshPlanStatus 按计划下工单的执行情况回写计划状态。
//
//   - 所有工单都「完全入库」（有报工的还要报满）→ 已完成
//   - 只要还有工单没完成入库 → 已下达（把误置的已完成退回来）
//   - 已取消是人工终态，不参与自动推导
//   - 没有工单时保持原状态，避免手工建的计划被无端改写
func RefreshPlanStatus(tx *gorm.DB, planID uint) error {
	var plan model.MfgPlan
	if err := tx.Select("id", "status").First(&plan, planID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if plan.Status == model.MfgPlanCanceled {
		return nil
	}

	var orders []model.MfgWorkOrder
	if err := tx.Select("id", "status", "done_qty", "inbound_status").
		Where("plan_id = ?", planID).Find(&orders).Error; err != nil {
		return err
	}
	if len(orders) == 0 {
		return nil
	}

	allDone := true
	for _, o := range orders {
		if o.InboundStatus != model.MfgInboundAll {
			allDone = false
			break
		}
		// 有报工的工单要报满（状态已完成/已关闭），防止「只报了 50 就全部入库」
		// 的半成品被误判成计划完成；化工常见的「投料→直接入库」没有报工，
		// done_qty=0，此时只看入库状态（应入库量已按计划产量兜底）。
		if o.DoneQty > 1e-9 && o.Status != model.MfgOrderFinished && o.Status != model.MfgOrderClosed {
			allDone = false
			break
		}
	}
	next := model.MfgPlanReleased
	if allDone {
		next = model.MfgPlanDone
	}
	if plan.Status == next {
		return nil
	}
	return tx.Model(&model.MfgPlan{}).Where("id = ?", planID).Update("status", next).Error
}

// RefreshPlanStatuses 批量刷新所有未取消计划的执行状态。
// 计划列表查询前调用，保证列表上的状态和工单执行情况一致。
func RefreshPlanStatuses() error {
	var ids []uint
	if err := global.GVA_DB.Model(&model.MfgPlan{}).
		Where("status <> ?", model.MfgPlanCanceled).
		Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := RefreshPlanStatus(global.GVA_DB, id); err != nil {
			return err
		}
	}
	return nil
}

// BackfillMfgStatuses 启动时回填生产域新增字段，并重算派生状态。
//
// 新增 plan_code / inbound_status 字段后，老数据没有值：
//  1. 来源工单按 plan_id 回填计划号；
//  2. 所有工单按入库明细重算入库状态；
//  3. 计划按工单执行情况重算状态。
//
// 批量查询 + 只更新有变化的行，启动时跑一次不会随数据量线性变慢。
func BackfillMfgStatuses() error {
	if err := backfillPlanCodes(); err != nil {
		return err
	}
	if err := backfillInboundStatuses(); err != nil {
		return err
	}
	return RefreshPlanStatuses()
}

func backfillPlanCodes() error {
	return global.GVA_DB.Exec(`UPDATE mfg_work_order
		SET plan_code = (SELECT p.code FROM mfg_plan p WHERE p.id = mfg_work_order.plan_id)
		WHERE plan_id > 0 AND (plan_code IS NULL OR plan_code = '')`).Error
}

func backfillInboundStatuses() error {
	var orders []struct {
		ID      uint
		PlanQty float64
	}
	if err := global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Select("id", "plan_qty").Find(&orders).Error; err != nil {
		return err
	}
	if len(orders) == 0 {
		return nil
	}

	// 报工良品数：入库状态的分母
	reports := map[uint]float64{}
	var repRows []struct {
		OrderID uint
		Qty     float64
	}
	if err := global.GVA_DB.Model(&model.MfgReport{}).
		Select("work_order_id AS order_id, COALESCE(SUM(good_qty),0) AS qty").
		Group("work_order_id").Scan(&repRows).Error; err != nil {
		return err
	}
	for _, r := range repRows {
		reports[r.OrderID] = r.Qty
	}

	// 已审核入库量
	inbounds := map[uint]float64{}
	var inRows []struct {
		OrderID uint
		Qty     float64
	}
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("h.order_id AS order_id, COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.status = ?", model.DocAudited).
		Group("h.order_id").Scan(&inRows).Error; err != nil {
		return err
	}
	for _, r := range inRows {
		inbounds[r.OrderID] = r.Qty
	}

	for _, o := range orders {
		target := o.PlanQty
		if q := reports[o.ID]; q > 1e-9 {
			target = q
		}
		status := deriveInboundStatus(inbounds[o.ID], target)
		if err := global.GVA_DB.Model(&model.MfgWorkOrder{}).
			Where("id = ? AND (inbound_status IS NULL OR inbound_status <> ?)", o.ID, status).
			Update("inbound_status", status).Error; err != nil {
			return err
		}
	}
	return nil
}
