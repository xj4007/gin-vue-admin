package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 业务流程串联。
//
// 原来生产、质量、设备三块各自独立：计划要手工建工单、报工完了要去检验页手填一张单、
// 工单有不合格品也能直接关。这里把断掉的环节补上，让数据能自己往下流。

// 待判定：检验单刚由报工生成、还没录结果时的状态
const QaResultPending = "待判定"

// PlanProgress 计划的执行情况，用于「计划 → 工单」前的可执行量判断
type PlanProgress struct {
	PlanID       uint     `json:"planId"`
	PlanQty      float64  `json:"planQty"`
	OrderedQty   float64  `json:"orderedQty"`  // 已生成工单的计划量合计
	RemainQty    float64  `json:"remainQty"`   // 还能生成多少
	OrderCount   int      `json:"orderCount"`  // 已生成的工单数
	CanGenerate  bool     `json:"canGenerate"` // 是否还能生成
	BlockReasons []string `json:"blockReasons"`
}

// GetPlanProgress 查计划已转成多少工单、还剩多少。
func GetPlanProgress(planID uint) (*PlanProgress, error) {
	var plan model.MfgPlan
	if err := global.GVA_DB.First(&plan, planID).Error; err != nil {
		return nil, fmt.Errorf("计划不存在")
	}
	p := &PlanProgress{PlanID: plan.ID, PlanQty: plan.PlanQty}

	var agg struct {
		Sum float64
		N   int
	}
	if err := global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Select("COALESCE(SUM(plan_qty),0) AS sum, COUNT(*) AS n").
		Where("plan_id = ?", planID).Scan(&agg).Error; err != nil {
		return nil, err
	}
	p.OrderedQty = roundN(agg.Sum, 2)
	p.OrderCount = agg.N
	p.RemainQty = roundN(plan.PlanQty-agg.Sum, 2)

	switch plan.Status {
	case model.MfgPlanCanceled:
		p.BlockReasons = append(p.BlockReasons, "计划已取消")
	case model.MfgPlanDone:
		p.BlockReasons = append(p.BlockReasons, "计划已完成")
	}
	if p.RemainQty <= 1e-9 {
		p.BlockReasons = append(p.BlockReasons, "计划量已全部下达为工单")
	}
	p.CanGenerate = len(p.BlockReasons) == 0
	return p, nil
}

// GenerateOrderFromPlan 把计划未下达的部分生成一张工单。
//
// 一次只生成一张：qty 为本次下达数量，不填取剩余全部。
// 要分批下达就分多次调用、每次填一个较小的数量。
func GenerateOrderFromPlan(planID, teamID, deviceID, deptID uint, qty float64, operator string) (*model.MfgWorkOrder, error) {
	var order *model.MfgWorkOrder

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var plan model.MfgPlan
		if e := tx.First(&plan, planID).Error; e != nil {
			return fmt.Errorf("计划不存在")
		}

		p, e := GetPlanProgress(planID)
		if e != nil {
			return e
		}
		if !p.CanGenerate {
			return fmt.Errorf("无法生成工单：%s", joinReasons(p.BlockReasons))
		}

		// 下达数量：不填默认取全部剩余量；填了就必须大于 0 且不能超过剩余量。
		if qty <= 0 {
			qty = p.RemainQty
		}
		qty = roundN(qty, 4)
		if qty <= 0 {
			return fmt.Errorf("下达数量必须大于 0")
		}
		if qty > p.RemainQty+1e-9 {
			return fmt.Errorf("下达数量不能超过剩余可下达量 %.4f", p.RemainQty)
		}

		if deptID == 0 {
			deptID = plan.DeptID
		}
		code, e := nextOrderCode(tx)
		if e != nil {
			return e
		}

		// 班组：必须由用户选（班组决定批号后缀和产量归属），
		// 不填就没法生成批号，所以这里强制校验。
		if teamID == 0 {
			return fmt.Errorf("请选择班组")
		}
		var tm model.Team
		if e = tx.First(&tm, teamID).Error; e != nil {
			return fmt.Errorf("所选班组不存在")
		}

		// 批号按规则自动生成，用户不用手编
		at := time.Now()
		if plan.StartDate != "" {
			if d, e2 := parseDate(plan.StartDate); e2 == nil {
				at = d
			}
		}
		batchNo, e := NextBatchNo(tx, deptID, tm.Shift, at)
		if e != nil {
			return e
		}

		w := &model.MfgWorkOrder{
			Code: code, PlanID: plan.ID, PlanCode: plan.Code, ProductID: plan.ProductID,
			PlanQty: qty, DeviceID: deviceID, DeptID: deptID,
			Team: tm.Name, TeamID: tm.ID,
			BatchNo:       batchNo,
			FeedStatus:    model.FeedNone,
			InboundStatus: model.MfgInboundNone,
			StartDate:     plan.StartDate, DueDate: plan.EndDate,
			Status: model.MfgOrderPending,
			Remark: fmt.Sprintf("由计划 %s 下达，操作人 %s", plan.Code, operator),
		}
		if w.DueDate == "" {
			w.DueDate = w.StartDate
		}
		if e = tx.Create(w).Error; e != nil {
			return e
		}

		// 计划全部下达完就置为已下达，让主线的状态能往前走
		if p.RemainQty <= 1e-9 {
			if e = tx.Model(&model.MfgPlan{}).Where("id = ?", plan.ID).
				Update("status", model.MfgPlanReleased).Error; e != nil {
				return e
			}
		} else {
			if e = tx.Model(&model.MfgPlan{}).Where("id = ? AND status = ?", plan.ID, model.MfgPlanDraft).
				Update("status", model.MfgPlanReleased).Error; e != nil {
				return e
			}
		}
		order = w
		return nil
	})
	return order, err
}

// nextOrderCode 生成 WO-日期-序号
func nextOrderCode(tx *gorm.DB) (string, error) {
	prefix := "WO-" + time.Now().Format("20060102") + "-"
	var n int64
	if err := tx.Model(&model.MfgWorkOrder{}).
		Where("code LIKE ?", prefix+"%").Count(&n).Error; err != nil {
		return "", err
	}
	for i := n + 1; i < n+100; i++ {
		code := fmt.Sprintf("%s%02d", prefix, i)
		var exist int64
		if err := tx.Model(&model.MfgWorkOrder{}).Where("code = ?", code).Count(&exist).Error; err != nil {
			return "", err
		}
		if exist == 0 {
			return code, nil
		}
	}
	return "", fmt.Errorf("工单号生成失败，请稍后重试")
}

func joinReasons(list []string) string {
	return strings.Join(list, "；")
}

// GenerateInspectionFromOrder 按工单已报工的良品数生成一张成品检验单。
//
// 抽样规则：批量 ≤ 10 全检；否则按 √n 取整（GB/T 2828 的精神，演示级别够用）。
// 结果留「待判定」，由质检员录合格数后自己判定，系统不猜。
func GenerateInspectionFromOrder(orderID uint, inspector string) (*model.QaInspection, error) {
	var insp *model.QaInspection

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var wo model.MfgWorkOrder
		if e := tx.First(&wo, orderID).Error; e != nil {
			return fmt.Errorf("工单不存在")
		}

		var agg struct{ Good float64 }
		if e := tx.Model(&model.MfgReport{}).
			Select("COALESCE(SUM(good_qty),0) AS good").
			Where("work_order_id = ?", orderID).Scan(&agg).Error; e != nil {
			return e
		}
		// 化工常见路径是「投料 → 入库」，不一定走报工。
		// 报工数为 0 时退到生产入库的合格产出，否则送了检也生成不了单。
		if agg.Good <= 0 {
			var in struct{ Qty float64 }
			if e := tx.Table("mfg_inbound_line AS l").
				Select("COALESCE(SUM(l.qty),0) AS qty").
				Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
				Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
				Scan(&in).Error; e == nil && in.Qty > 0 {
				agg.Good = in.Qty
			}
		}
		if agg.Good <= 0 {
			return fmt.Errorf("工单既没有报工良品数，也没有已审核的生产入库，无法生成完工检验")
		}

		// 已生成过就不重复生成，否则同一批会被检两遍
		var exist int64
		if e := tx.Model(&model.QaInspection{}).
			Where("work_order_id = ? AND stage = ?", orderID, model.QaStageFinal).
			Count(&exist).Error; e != nil {
			return e
		}
		if exist > 0 {
			return fmt.Errorf("该工单已生成过成品检验单")
		}

		sample := agg.Good
		if agg.Good > 10 {
			sample = math.Ceil(math.Sqrt(agg.Good))
		}
		if sample > agg.Good {
			sample = agg.Good
		}

		code := "FA-" + wo.Code
		in := &model.QaInspection{
			Code: code, Stage: model.QaStageFinal, ProductID: wo.ProductID,
			BatchNo: wo.BatchNo, WorkOrderID: wo.ID,
			InspectDate: time.Now().Format("2006-01-02"),
			InspectQty:  agg.Good, SampleQty: sample, QualifiedQty: 0,
			Result: QaResultPending, Inspector: inspector,
			Remark: "由报工自动生成的完工检验",
		}
		if e := tx.Create(in).Error; e != nil {
			return e
		}
		insp = in
		return nil
	})
	return insp, err
}

// CheckOrderCloseable 工单能否关闭。有不合格检验单就卡住，逼着走处置流程。
func CheckOrderCloseable(orderID uint) error {
	var failed int64
	if err := global.GVA_DB.Model(&model.QaInspection{}).
		Where("work_order_id = ? AND result = ?", orderID, model.QaResultFail).
		Count(&failed).Error; err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("该工单有 %d 张检验单判定为不合格，需先完成处置（返工/让步接收）再关闭", failed)
	}
	var pending int64
	if err := global.GVA_DB.Model(&model.QaInspection{}).
		Where("work_order_id = ? AND result = ?", orderID, QaResultPending).
		Count(&pending).Error; err != nil {
		return err
	}
	if pending > 0 {
		return fmt.Errorf("该工单还有 %d 张检验单待判定，请先录检验结果", pending)
	}
	return nil
}

// DeviceWarning 报工时的设备状态提醒。
// 不阻断报工——现场实际情况比系统记录可信，但要让操作者知道记录不一致。
func DeviceWarning(deviceID uint) string {
	if deviceID == 0 {
		return ""
	}
	var dev model.Device
	if err := global.GVA_DB.Select("id", "name", "status").First(&dev, deviceID).Error; err != nil {
		return ""
	}
	if dev.Status == model.DevStatusRunning {
		return ""
	}
	return fmt.Sprintf("设备「%s」当前状态是「%s」而不是「运行」，请确认是否需要先切换设备状态", dev.Name, dev.Status)
}

// InspectionSummary 工单的检验汇总，用于工单列表上直接看到质量情况
type InspectionSummary struct {
	OrderID     uint    `json:"orderId"`
	Total       int     `json:"total"`
	Passed      int     `json:"passed"`
	Failed      int     `json:"failed"`
	Pending     int     `json:"pending"`
	PassRate    float64 `json:"passRate"`
	CanClose    bool    `json:"canClose"`
	BlockReason string  `json:"blockReason"`
}

// GetInspectionSummary 批量查工单的检验情况，避免前端逐行调接口。
func GetInspectionSummary(orderIDs []uint) (map[uint]InspectionSummary, error) {
	out := make(map[uint]InspectionSummary, len(orderIDs))
	if len(orderIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		WorkOrderID uint
		Result      string
		N           int
	}
	if err := global.GVA_DB.Model(&model.QaInspection{}).
		Select("work_order_id, result, COUNT(*) AS n").
		Where("work_order_id IN ?", orderIDs).
		Group("work_order_id, result").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		s := out[r.WorkOrderID]
		s.OrderID = r.WorkOrderID
		s.Total += r.N
		switch r.Result {
		case model.QaResultPass:
			s.Passed += r.N
		case model.QaResultFail:
			s.Failed += r.N
		case QaResultPending:
			s.Pending += r.N
		}
		out[r.WorkOrderID] = s
	}
	for id, s := range out {
		if s.Total > 0 {
			s.PassRate = roundN(float64(s.Passed)/float64(s.Total), 4)
		}
		if err := CheckOrderCloseable(id); err != nil {
			s.BlockReason = err.Error()
		} else {
			s.CanClose = true
		}
		out[id] = s
	}
	return out, nil
}

// checkDeviceCanProduce 报工前的设备可用性校验。
//
// 只拦「运行/待机」以外的状态：故障、维保、停用的设备上不可能产出。
// 待机放行是因为“刚开机还没切状态”很常见，卡住反而影响现场。
func checkDeviceCanProduce(tx *gorm.DB, deviceID uint) error {
	if deviceID == 0 {
		return nil
	}
	var dev model.Device
	if err := tx.Select("id", "name", "status").First(&dev, deviceID).Error; err != nil {
		// 设备可能已被删除，不因此阻断报工
		return nil
	}
	switch dev.Status {
	case model.DevStatusRunning, model.DevStatusIdle:
		return nil
	default:
		return fmt.Errorf("设备「%s」当前状态是「%s」，不能报工；请先到「设备状态」页切到运行或待机",
			dev.Name, dev.Status)
	}
}

// NextBatchNo 生成生产批号。
//
// 规则沿用甲方现有的 LQ0012607013-B，拆开是五段：
//
//	LQ       企业前缀（隆桥）
//	001      车间序号（3 位，取部门 ID 后 3 位）
//	2607     年月 YYMM
//	013      同年月流水（3 位，从 001 起）
//	-B       班次（甲班→A，乙班→B，丙班→C，白班→D，夜班→N）
//
// 为什么按「同前缀同年月最大流水 +1」而不是 count+1：
// 批号是唯一索引，删过单据之后 count 会重复撞键，取 max 更稳。
func NextBatchNo(tx *gorm.DB, deptID uint, shift string, at time.Time) (string, error) {
	// 车间序号：部门 ID 后三位，不足补零
	deptPart := fmt.Sprintf("%03d", deptID%1000)
	ym := at.Format("0601")
	base := fmt.Sprintf("LQ%s%s", deptPart, ym)

	var last string
	if err := tx.Model(&model.MfgWorkOrder{}).
		Select("batch_no").
		Where("batch_no LIKE ?", base+"%").
		Order("batch_no desc").Limit(1).Scan(&last).Error; err != nil {
		return "", err
	}

	seq := 1
	if len(last) >= len(base)+3 {
		var n int
		if _, e := fmt.Sscanf(last[len(base):len(base)+3], "%03d", &n); e == nil {
			seq = n + 1
		}
	}

	// 班次后缀：班组主数据里存的是中文，这里映射成字母
	suffix := shiftSuffix(shift)

	for i := 0; i < 300; i++ {
		candidate := fmt.Sprintf("%s%03d-%s", base, seq+i, suffix)
		var exist int64
		if e := tx.Model(&model.MfgWorkOrder{}).Where("batch_no = ?", candidate).Count(&exist).Error; e != nil {
			return "", e
		}
		if exist == 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("批号生成失败，请稍后重试")
}

// shiftSuffix 班次中文 → 批号后缀字母。
// 认不出来的班次统一给 A，保证批号不会因为班组命名随意而生成不合法值。
func shiftSuffix(shift string) string {
	switch shift {
	case "甲班":
		return "A"
	case "乙班":
		return "B"
	case "丙班":
		return "C"
	case "白班":
		return "D"
	case "夜班":
		return "N"
	case "常白班":
		return "D"
	}
	return "A"
}
