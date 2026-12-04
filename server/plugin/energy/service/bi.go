package service

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// BI 驾驶舱的生产统计聚合。
// 质量/设备/能耗三块复用已有接口（qa/statistics、dashboard/device、dashboard/kpi）。

type ProdDaily struct {
	Date    string  `json:"date"`
	GoodQty float64 `json:"goodQty"`
	BadQty  float64 `json:"badQty"`
}

type ProdProductTop struct {
	ProductName string  `json:"productName"`
	OutputQty   float64 `json:"outputQty"` // 合格产出（生产入库）
	FeedQty     float64 `json:"feedQty"`   // 投料总量
	YieldRate   float64 `json:"yieldRate"` // 收率 = 产出/投料
}

type ProductionStats struct {
	OrderTotal    int     `json:"orderTotal"`
	OrderPending  int     `json:"orderPending"`
	OrderRunning  int     `json:"orderRunning"`
	OrderFinished int     `json:"orderFinished"`
	PlanQty       float64 `json:"planQty"`
	OutputQty     float64 `json:"outputQty"` // 区间内全部合格产出，来自生产入库
	FeedQty       float64 `json:"feedQty"`   // 投料总量
	// AchieveQty 达成率的分子：只统计「区间内开工的工单」的合格产出。
	// 不能直接用 OutputQty：上个月开工、这个月才入库的产出会被算进分子，
	// 而分母只有本月开工工单的计划量，达成率必然虚高（线上曾出现 265%）。
	AchieveQty  float64 `json:"achieveQty"`
	AchieveRate float64 `json:"achieveRate"` // AchieveQty / PlanQty
	// AvgYield 平均收率。化工最核心的生产指标：同样一吨料出多少货。
	// 口径：区间内已完工工单的合格产出合计 ÷ 这些工单的全生命周期投料总量。
	AvgYield    float64          `json:"avgYield"`
	StatusCount map[string]int   `json:"statusCount"`
	Daily       []ProdDaily      `json:"daily"`
	ProductTop  []ProdProductTop `json:"productTop"`
}

// lastInboundOrders 每张工单最后一张已审核入库日期。
// 工单没有独立完工时间字段，用最后一张入库日期判断区间内是否完工。
func lastInboundOrders() *gorm.DB {
	return global.GVA_DB.Table("mfg_inbound").
		Select("order_id, MAX(inbound_date) AS last_inbound").
		Where("status = ? AND deleted_at IS NULL", model.DocAudited).
		Group("order_id")
}

// orderFeedTotals 每张工单的已审核投料总量（全生命周期）。
// 算平均收率时必须用「同一批工单」的全生命周期投料，不能拿区间内投料去配区间内入库：
// 化工批次跨月时，本月入库的是上月批的产出，本月投料对应的是本月新批，两者会错配。
func orderFeedTotals() *gorm.DB {
	return global.GVA_DB.Table("mfg_feeding_line AS l").
		Select("h.order_id, COALESCE(SUM(l.actual_qty),0) AS qty").
		Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id AND h.deleted_at IS NULL").
		Where("l.deleted_at IS NULL AND h.status = ?", model.DocAudited).
		Group("h.order_id")
}

// GetProductionStats 区间内生产统计。
// 计划量/达成率按「区间内开工 + 当前在产 + 区间内完工」圈定工单；
// 区间产出按入库日期统计；平均收率按区间内已完工工单的全生命周期投料量统计。
func GetProductionStats(start, end string) (*ProductionStats, error) {
	return getProductionStats(start, end, time.Now().Format("2006-01-02"))
}

// getProductionStats 是 GetProductionStats 的实现，today 用于判断区间是否包含「现在」。
// 把 now 显式传进来，单测才能稳定覆盖月初/历史区间两种分支。
func getProductionStats(start, end, today string) (*ProductionStats, error) {
	if start == "" {
		start = time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	}
	if end == "" {
		end = time.Now().Format("2006-01-02")
	}
	if _, err := parseDate(start); err != nil {
		return nil, fmt.Errorf("startDate 格式应为 YYYY-MM-DD")
	}
	if _, err := parseDate(end); err != nil {
		return nil, fmt.Errorf("endDate 格式应为 YYYY-MM-DD")
	}

	res := &ProductionStats{
		StatusCount: map[string]int{},
		Daily:       []ProdDaily{},
		ProductTop:  []ProdProductTop{},
	}

	// 工单范围：区间内开工 + 当前在产 + 区间内完工。
	// 只按开工日圈定，月初会把上月开工、仍在产/已完工的工单全部排除，
	// 首页「在产」「已完工」都会变成 0。
	// 查历史区间时不并入「当前在产」，避免把现在的状态套到历史。
	activeStatuses := []string{model.MfgOrderPending, model.MfgOrderRunning}
	orderScope := "((mfg_work_order.start_date >= ? AND mfg_work_order.start_date <= ?) OR (mfg_work_order.status = ? AND li.last_inbound >= ? AND li.last_inbound <= ?))"
	orderArgs := []any{start, end, model.MfgOrderFinished, start, end}
	achieveScope := "((w.start_date >= ? AND w.start_date <= ?) OR (w.status = ? AND li.last_inbound >= ? AND li.last_inbound <= ?))"
	achieveArgs := []any{start, end, model.MfgOrderFinished, start, end}
	if end >= today {
		orderScope = "((mfg_work_order.start_date >= ? AND mfg_work_order.start_date <= ?) OR mfg_work_order.status IN ? OR (mfg_work_order.status = ? AND li.last_inbound >= ? AND li.last_inbound <= ?))"
		orderArgs = []any{start, end, activeStatuses, model.MfgOrderFinished, start, end}
		achieveScope = "((w.start_date >= ? AND w.start_date <= ?) OR w.status IN ? OR (w.status = ? AND li.last_inbound >= ? AND li.last_inbound <= ?))"
		achieveArgs = []any{start, end, activeStatuses, model.MfgOrderFinished, start, end}
	}

	// 工单：按状态计数 + 汇总计划量。合格产出不在工单上算，
	// 而是从生产入库里取——化工的产出必须经过入库才算数。
	var orders []struct {
		Status  string
		Cnt     int
		PlanQty float64
	}
	if err := global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Select("mfg_work_order.status, COUNT(*) as cnt, COALESCE(SUM(mfg_work_order.plan_qty),0) as plan_qty").
		Joins("LEFT JOIN (?) AS li ON li.order_id = mfg_work_order.id", lastInboundOrders()).
		Where(orderScope, orderArgs...).
		Group("mfg_work_order.status").Scan(&orders).Error; err != nil {
		return nil, err
	}
	for _, o := range orders {
		res.StatusCount[o.Status] = o.Cnt
		res.OrderTotal += o.Cnt
		res.PlanQty += o.PlanQty
		switch o.Status {
		case model.MfgOrderPending:
			res.OrderPending += o.Cnt
		case model.MfgOrderRunning:
			res.OrderRunning += o.Cnt
		case model.MfgOrderFinished:
			res.OrderFinished += o.Cnt
		}
	}

	// 合格产出：已审核的生产入库单
	var out struct{ Qty float64 }
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("l.deleted_at IS NULL AND h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).Scan(&out).Error; err != nil {
		return nil, err
	}
	res.OutputQty = roundN(out.Qty, 4)

	// 达成率分子：与分母用同一批工单的已审核入库产出。
	// 直接用区间内全部入库量会把上个月开工、这个月才入库的产出算进来，
	// 而分母只含区间内工单的计划量，达成率就会超过 100%。
	var achieved struct{ Qty float64 }
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Joins("JOIN mfg_work_order AS w ON w.id = h.order_id AND w.deleted_at IS NULL").
		Joins("LEFT JOIN (?) AS li ON li.order_id = w.id", lastInboundOrders()).
		Where("l.deleted_at IS NULL AND h.status = ? AND "+achieveScope,
			append([]any{model.DocAudited}, achieveArgs...)...).Scan(&achieved).Error; err != nil {
		return nil, err
	}
	res.AchieveQty = roundN(achieved.Qty, 4)

	// 投料总量：已审核的投料单
	var feed struct{ Qty float64 }
	if err := global.GVA_DB.Table("mfg_feeding_line AS l").
		Select("COALESCE(SUM(l.actual_qty),0) AS qty").
		Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id AND h.deleted_at IS NULL").
		Where("l.deleted_at IS NULL AND h.status = ? AND h.feed_date >= ? AND h.feed_date <= ?",
			model.DocAudited, start, end).Scan(&feed).Error; err != nil {
		return nil, err
	}
	res.FeedQty = roundN(feed.Qty, 4)

	if res.PlanQty > 0 {
		res.AchieveRate = roundN(res.AchieveQty/res.PlanQty, 4)
	}
	// 平均收率 = 区间内已完工工单的合格产出合计 ÷ 这些工单的投料总量合计。
	// 不能直接拿 res.OutputQty/res.FeedQty：前者按入库日期、后者按投料日期，
	// 跨月生产时两批货不是同一批，线上曾算出 154.9% 这种物理上不可能的值。
	// 按工单全生命周期汇总既能保证分子分母同批，也与「已完工批次」口径一致。
	var yieldAgg struct {
		OutputQty float64
		FeedQty   float64
	}
	if err := global.GVA_DB.Table("mfg_work_order AS w").
		Select("COALESCE(SUM(w.output_qty),0) AS output_qty, COALESCE(SUM(f.qty),0) AS feed_qty").
		Joins("LEFT JOIN (?) AS f ON f.order_id = w.id", orderFeedTotals()).
		Joins("LEFT JOIN (?) AS li ON li.order_id = w.id", lastInboundOrders()).
		Where("w.deleted_at IS NULL AND w.status = ?", model.MfgOrderFinished).
		Where("((w.start_date >= ? AND w.start_date <= ?) OR (li.last_inbound >= ? AND li.last_inbound <= ?))", start, end, start, end).
		Scan(&yieldAgg).Error; err != nil {
		return nil, err
	}
	if yieldAgg.FeedQty > 0 {
		res.AvgYield = roundN(yieldAgg.OutputQty/yieldAgg.FeedQty, 4)
	}

	// 日产量趋势：化工取生产入库（合格产出），旧的报工只做兜底
	var daily []struct {
		Date    string
		GoodQty float64
	}
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("h.inbound_date AS date, COALESCE(SUM(l.qty),0) AS good_qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("l.deleted_at IS NULL AND h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).
		Group("h.inbound_date").Order("h.inbound_date asc").Scan(&daily).Error; err != nil {
		return nil, err
	}
	if len(daily) == 0 {
		var legacy []struct {
			Date    string
			GoodQty float64
			BadQty  float64
		}
		global.GVA_DB.Model(&model.MfgReport{}).
			Select("report_date as date, COALESCE(SUM(good_qty),0) as good_qty, COALESCE(SUM(bad_qty),0) as bad_qty").
			Where("report_date >= ? AND report_date <= ?", start, end).
			Group("report_date").Order("report_date asc").Scan(&legacy)
		for _, d := range legacy {
			daily = append(daily, struct {
				Date    string
				GoodQty float64
			}{d.Date, d.GoodQty})
		}
	}
	for _, d := range daily {
		res.Daily = append(res.Daily, ProdDaily{
			Date: d.Date, GoodQty: roundN(d.GoodQty, 2),
		})
	}

	// 产品产量 TOP：生产入库 → 物料主数据（化工口径）
	var tops []struct {
		MaterialID  uint
		ProductName string
		OutputQty   float64
	}
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("l.material_id, m.name AS product_name, COALESCE(SUM(l.qty),0) AS output_qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Joins("JOIN mdm_material AS m ON m.id = l.material_id AND m.deleted_at IS NULL").
		Where("l.deleted_at IS NULL AND h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).
		Group("l.material_id, m.name").Order("output_qty desc").Limit(8).
		Scan(&tops).Error; err != nil {
		return nil, err
	}

	// 每个产品的投料量，用来算单品收率
	feedByMat := map[uint]float64{}
	var feeds []struct {
		MaterialID uint
		Qty        float64
	}
	if err := global.GVA_DB.Table("mfg_feeding_line AS l").
		Select("w.product_id AS material_id, COALESCE(SUM(l.actual_qty),0) AS qty").
		Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id AND h.deleted_at IS NULL").
		Joins("JOIN mfg_work_order AS w ON w.id = h.order_id AND w.deleted_at IS NULL").
		Where("l.deleted_at IS NULL AND h.status = ? AND h.feed_date >= ? AND h.feed_date <= ?",
			model.DocAudited, start, end).
		Group("w.product_id").Scan(&feeds).Error; err == nil {
		for _, f := range feeds {
			feedByMat[f.MaterialID] = f.Qty
		}
	}

	for _, t := range tops {
		item := ProdProductTop{
			ProductName: t.ProductName,
			OutputQty:   roundN(t.OutputQty, 2),
		}
		if f := feedByMat[t.MaterialID]; f > 0 {
			item.FeedQty = roundN(f, 2)
			item.YieldRate = roundN(t.OutputQty/f, 4)
		}
		res.ProductTop = append(res.ProductTop, item)
	}
	return res, nil
}
