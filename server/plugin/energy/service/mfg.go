package service

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 生产域业务规则。
//
// 核心约束：
//   - 工单的 DoneQty / BadQty 只由「报工」维护，任何表单都不能直接改
//   - 报工累计不能超过工单计划数量（超了就拒绝，不做静默截断）
//   - 工单状态由进度自动推导，只有「已关闭」是人工特殊状态，不被覆盖
//   - 报工不支持编辑，改错了就删掉重录（避免累计值反复回滚出错）

// ---- 产品主数据 ----

func PrepareProduct(p *model.MfgProduct) error {
	if p.Code == "" || p.Name == "" {
		return fmt.Errorf("产品编码和名称不能为空")
	}
	if p.Unit == "" {
		return fmt.Errorf("计量单位不能为空（否则工单数量没有意义）")
	}
	if p.Category == "" {
		p.Category = model.MfgCategoryProduct
	}
	if p.StdHours < 0 {
		return fmt.Errorf("标准工时不能为负")
	}
	return nil
}

// ---- 生产计划 ----

func PreparePlan(c *gin.Context, p *model.MfgPlan) error {
	if p.Code == "" {
		return fmt.Errorf("计划号不能为空")
	}
	if p.ProductID == 0 {
		return fmt.Errorf("请选择产品")
	}
	if p.PlanQty <= 0 {
		return fmt.Errorf("计划数量必须大于 0")
	}
	if err := checkDate(p.StartDate); err != nil {
		return fmt.Errorf("计划开始日：%w", err)
	}
	if p.EndDate != "" {
		if err := checkDate(p.EndDate); err != nil {
			return fmt.Errorf("计划完成日：%w", err)
		}
		if p.EndDate < p.StartDate {
			return fmt.Errorf("计划完成日不能早于开始日")
		}
	}
	if p.Status == "" {
		p.Status = model.MfgPlanDraft
	}
	return nil
}

// PlanBatchItem 批量新建计划时的一行产品。
type PlanBatchItem struct {
	ProductID uint
	PlanQty   float64
}

// PlanBatchInput 批量新建生产计划：日期/车间/状态/备注公共，数量按产品逐行给。
//
// 一张生产计划只挂一个产品（下达工单、成本归集都按产品算），
// 所以「一次选多个产品」在落库时拆成多张计划，而不是把产品塞进同一行。
type PlanBatchInput struct {
	Products  []PlanBatchItem
	StartDate string
	EndDate   string
	DeptID    uint
	Status    string
	Remark    string
}

// BatchCreatePlans 一次创建多张生产计划，计划号按月自动生成。
//
// 整批在一个事务里：任何一行产品不存在/数量非法都不落库，
// 避免用户看到「成功 2 张、失败 1 张」还要手工补。
func BatchCreatePlans(in PlanBatchInput) ([]model.MfgPlan, error) {
	if len(in.Products) == 0 {
		return nil, fmt.Errorf("请至少选择一个产品")
	}
	if err := checkDate(in.StartDate); err != nil {
		return nil, fmt.Errorf("计划开始日：%w", err)
	}
	if in.EndDate != "" {
		if err := checkDate(in.EndDate); err != nil {
			return nil, fmt.Errorf("计划完成日：%w", err)
		}
		if in.EndDate < in.StartDate {
			return nil, fmt.Errorf("计划完成日不能早于开始日")
		}
	}
	if in.Status == "" {
		in.Status = model.MfgPlanDraft
	}

	seen := make(map[uint]struct{}, len(in.Products))
	ids := make([]uint, 0, len(in.Products))
	for i, item := range in.Products {
		if item.ProductID == 0 {
			return nil, fmt.Errorf("第 %d 行没有选择产品", i+1)
		}
		if _, ok := seen[item.ProductID]; ok {
			return nil, fmt.Errorf("第 %d 行的产品重复，请删除重复行", i+1)
		}
		seen[item.ProductID] = struct{}{}
		if item.PlanQty <= 0 {
			return nil, fmt.Errorf("第 %d 行计划数量必须大于 0", i+1)
		}
		ids = append(ids, item.ProductID)
	}

	// 产品必须真实存在。只查 id，不限制类别：老数据里可能把半成品/原料当产品排产，
	// 直接拒绝会让历史用法突然不可用；前端弹框默认按「成品」筛选即可。
	var mats []model.Material
	if err := global.GVA_DB.Select("id", "code", "name").Where("id IN ?", ids).Find(&mats).Error; err != nil {
		return nil, err
	}
	found := make(map[uint]struct{}, len(mats))
	for _, m := range mats {
		found[m.ID] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := found[id]; !ok {
			return nil, fmt.Errorf("产品不存在或已删除，请刷新后重新选择")
		}
	}

	start, err := time.Parse("2006-01-02", in.StartDate)
	if err != nil {
		return nil, fmt.Errorf("计划开始日格式应为 YYYY-MM-DD")
	}

	plans := make([]model.MfgPlan, 0, len(in.Products))
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		for _, item := range in.Products {
			code, e := NextPlanCode(tx, start)
			if e != nil {
				return e
			}
			plan := model.MfgPlan{
				Code:      code,
				ProductID: item.ProductID,
				PlanQty:   item.PlanQty,
				StartDate: in.StartDate,
				EndDate:   in.EndDate,
				DeptID:    in.DeptID,
				Status:    in.Status,
				Remark:    in.Remark,
			}
			if e := tx.Create(&plan).Error; e != nil {
				return e
			}
			plans = append(plans, plan)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return plans, nil
}

// ---- 生产工单 ----

func PrepareWorkOrder(c *gin.Context, w *model.MfgWorkOrder) error {
	if w.Code == "" {
		return fmt.Errorf("工单号不能为空")
	}
	if w.ProductID == 0 {
		return fmt.Errorf("请选择产品")
	}
	if w.PlanQty <= 0 {
		return fmt.Errorf("计划数量必须大于 0")
	}
	if err := checkDate(w.StartDate); err != nil {
		return fmt.Errorf("开工日：%w", err)
	}
	if w.DueDate != "" {
		if err := checkDate(w.DueDate); err != nil {
			return fmt.Errorf("交期：%w", err)
		}
		if w.DueDate < w.StartDate {
			return fmt.Errorf("交期不能早于开工日")
		}
	}

	// 配方/工艺：必须真实存在。
	// 不校验的话，选了个已删除的配方，工单能建但按配方领料时需求算成 0，
	// 现场要到领料那一步才发现，很难查。
	if w.BomID > 0 {
		var n int64
		if err := global.GVA_DB.Model(&model.Bom{}).Where("id = ?", w.BomID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("所选配方不存在，请重新选择")
		}
	}
	if w.RouteID > 0 {
		var n int64
		if err := global.GVA_DB.Model(&model.Route{}).Where("id = ?", w.RouteID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("所选工艺路线不存在，请重新选择")
		}
	}

	// 班组：选了 ID 就把名称同步过来（列表和单据直接显示名称，不用再查表）
	if w.TeamID > 0 {
		var tm model.Team
		if err := global.GVA_DB.Select("name").First(&tm, w.TeamID).Error; err == nil {
			w.Team = tm.Name
		} else {
			return fmt.Errorf("所选班组不存在")
		}
	}

	// 计划号：选了来源计划就按计划主数据回填，保证工单上的计划号和计划页一致；
	// 独立工单（planId=0）清空，避免编辑时残留上一张计划的编号。
	if w.PlanID > 0 {
		var plan model.MfgPlan
		if err := global.GVA_DB.Select("id", "code").First(&plan, w.PlanID).Error; err != nil {
			return fmt.Errorf("所选生产计划不存在，请重新选择")
		}
		w.PlanCode = plan.Code
	} else {
		w.PlanCode = ""
	}

	id := RecordID(c, w.ID)
	if id == 0 {
		// 新建：累计值一律从 0 开始，不信任表单传上来的值
		w.DoneQty, w.BadQty = 0, 0
		w.FeedStatus = model.FeedNone
		w.InboundStatus = model.MfgInboundNone
		if w.Status == "" {
			w.Status = model.MfgOrderPending
		}
		return nil
	}

	// 编辑：保留系统维护的累计值，否则表单一次保存就把进度清零了
	var cur model.MfgWorkOrder
	if err := global.GVA_DB.Select("done_qty", "bad_qty", "status", "feed_status", "inbound_status").
		First(&cur, id).Error; err != nil {
		return fmt.Errorf("工单不存在")
	}
	// 关闭工单前先过质量关：有不合格或待判定的检验单就不允许关
	if w.Status == model.MfgOrderClosed && cur.Status != model.MfgOrderClosed {
		if err := CheckOrderCloseable(id); err != nil {
			return err
		}
	}
	if w.PlanQty < cur.DoneQty {
		return fmt.Errorf("计划数量不能小于已报工数量 %v", cur.DoneQty)
	}
	w.DoneQty, w.BadQty = cur.DoneQty, cur.BadQty
	// 领料状态由领料单维护，编辑工单不能改
	w.FeedStatus = cur.FeedStatus
	if w.FeedStatus == "" {
		w.FeedStatus = model.FeedNone
	}
	// 入库状态由生产入库单维护，编辑工单不能改
	w.InboundStatus = cur.InboundStatus
	if w.InboundStatus == "" {
		w.InboundStatus = model.MfgInboundNone
	}
	if w.Status == "" {
		w.Status = cur.Status
	}
	return nil
}

// ---- 报工 ----

func PrepareReport(c *gin.Context, r *model.MfgReport) error {
	if err := checkDate(r.ReportDate); err != nil {
		return fmt.Errorf("报工日期：%w", err)
	}
	if r.WorkOrderID == 0 {
		return fmt.Errorf("请选择工单")
	}
	if r.GoodQty < 0 || r.BadQty < 0 {
		return fmt.Errorf("数量不能为负")
	}
	if r.GoodQty+r.BadQty <= 0 {
		return fmt.Errorf("合格数与不良数不能同时为 0")
	}
	if r.Hours < 0 {
		return fmt.Errorf("工时不能为负")
	}
	if r.Operator == "" {
		r.Operator = getUserNameOrEmpty(c)
	}
	return nil
}

// CreateReport 新建报工并回写工单。整段在一个事务里，避免「报工写进去了但工单没更新」。
func CreateReport(r *model.MfgReport) (err error) {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var wo model.MfgWorkOrder
		if e := tx.Select("id", "plan_qty", "done_qty", "status", "device_id").First(&wo, r.WorkOrderID).Error; e != nil {
			return fmt.Errorf("工单不存在")
		}
		if wo.Status == model.MfgOrderClosed {
			return fmt.Errorf("工单已关闭，不能再报工")
		}
		// 设备与生产联动：故障/维保/停用的设备上不可能产出
		if e := checkDeviceCanProduce(tx, wo.DeviceID); e != nil {
			return e
		}
		qty := r.GoodQty + r.BadQty
		remaining := wo.PlanQty - wo.DoneQty
		if qty > remaining+1e-9 {
			return fmt.Errorf("超出可报数量：计划 %v，已报 %v，剩余 %v，本次 %v", wo.PlanQty, wo.DoneQty, remaining, qty)
		}
		if e := tx.Create(r).Error; e != nil {
			return e
		}
		return refreshOrderProgress(tx, wo.ID, wo.Status)
	})
}

// DeleteReport 删除报工并重算工单进度。
// 用 SUM 重算而不是做减法：万一历史数据有偏差，重算能自己修正回来。
func DeleteReport(id uint) (err error) {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var rep model.MfgReport
		if e := tx.Select("id", "work_order_id").First(&rep, id).Error; e != nil {
			return fmt.Errorf("报工记录不存在")
		}
		var wo model.MfgWorkOrder
		if e := tx.Select("id", "status").First(&wo, rep.WorkOrderID).Error; e != nil {
			return fmt.Errorf("工单不存在")
		}
		if e := tx.Delete(&model.MfgReport{}, id).Error; e != nil {
			return e
		}
		return refreshOrderProgress(tx, wo.ID, wo.Status)
	})
}

// refreshOrderProgress 按报工明细重算工单的累计数量与状态。
// keepStatus 为「已关闭」时保持不动，其它状态按进度重新推导。
func refreshOrderProgress(tx *gorm.DB, orderID uint, keepStatus string) error {
	var agg struct {
		Good float64
		Bad  float64
	}
	err := tx.Model(&model.MfgReport{}).
		Select("COALESCE(SUM(good_qty),0) as good, COALESCE(SUM(bad_qty),0) as bad").
		Where("work_order_id = ?", orderID).Scan(&agg).Error
	if err != nil {
		return err
	}
	var cur struct {
		PlanQty   float64
		OutputQty float64
		PlanID    uint
	}
	if err = tx.Model(&model.MfgWorkOrder{}).Select("plan_qty", "output_qty", "plan_id").
		Where("id = ?", orderID).Scan(&cur).Error; err != nil {
		return err
	}

	done := agg.Good + agg.Bad
	status := deriveOrderStatus(done, cur.PlanQty, cur.OutputQty)
	if keepStatus == model.MfgOrderClosed {
		status = model.MfgOrderClosed
	}
	if err = tx.Model(&model.MfgWorkOrder{}).Where("id = ?", orderID).Updates(map[string]any{
		"done_qty": done,
		"bad_qty":  agg.Bad,
		"status":   status,
	}).Error; err != nil {
		return err
	}
	// 报工变了，应入库量（分母）也跟着变，入库状态要重算。
	if err = RefreshOrderInboundStatus(tx, orderID); err != nil {
		return err
	}
	// 工单状态/入库状态变了，来源计划的状态可能跟着变（全部完成入库 → 计划已完成）。
	if cur.PlanID > 0 {
		return RefreshPlanStatus(tx, cur.PlanID)
	}
	return nil
}

// deriveOrderStatus 判定工单业务状态。
//
// 完成的条件是「报工满 + 有入库」两个都满足：
//
//	只报工满、没入库 → 仍算进行中。
//	因为报工是车间自报产量，入库要等成品检验合格，两者可能差好几天。
//	只看报工满就把工单置为已完成，会出现「已完成但产出为 0」的怪状态，
//	收率也算不出来。
func deriveOrderStatus(done, planQty, outputQty float64) string {
	switch {
	case done <= 0 && outputQty <= 0:
		return model.MfgOrderPending
	case planQty > 0 && done >= planQty-1e-9 && outputQty > 0:
		return model.MfgOrderFinished
	default:
		return model.MfgOrderRunning
	}
}

// getUserNameOrEmpty 报工人默认取当前登录用户，取不到就留空由前端填
func getUserNameOrEmpty(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if v, ok := c.Get("claims"); ok {
		if claims, ok := v.(interface{ GetNickName() string }); ok {
			return claims.GetNickName()
		}
	}
	return ""
}
