package service

import (
	"fmt"
	"sort"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// ---- 单耗：把产量和能耗接起来 ----

// UnitPoint 一个周期的单耗
type UnitPoint struct {
	Period  string  `json:"period"`
	Output  float64 `json:"output"`  // 完工良品数
	Tce     float64 `json:"tce"`     // 折标煤
	UnitTce float64 `json:"unitTce"` // kgce/件
}

// UnitResult 单耗分析结果
type UnitResult struct {
	Start       string      `json:"start"`
	End         string      `json:"end"`
	Granularity string      `json:"granularity"`
	Points      []UnitPoint `json:"points"`
	TotalTce    float64     `json:"totalTce"`
	TotalOutput float64     `json:"totalOutput"`
	AvgUnitTce  float64     `json:"avgUnitTce"`
	QoQ         *float64    `json:"qoq"` // 环比变化，正数表示单耗上升（恶化）
	Note        string      `json:"note"`
}

// periodKey 把日期归到周期键上
func periodKey(date, granularity string) string {
	if len(date) < 7 {
		return date
	}
	switch granularity {
	case "year":
		return date[:4]
	case "month", "":
		return date[:7]
	default: // day
		return date[:10]
	}
}

// GetUnitConsumption 单耗趋势。单耗 = 折标煤 ÷ 完工良品数，
// 单位 kgce/件。这是能源管理系统里最有业务含义的指标：
// 总能耗降了但产量降得更多，单耗其实是恶化的。
func GetUnitConsumption(start, end, granularity string) (*UnitResult, error) {
	if granularity == "" {
		granularity = "month"
	}
	res := &UnitResult{Start: start, End: end, Granularity: granularity}

	// 产量口径：化工按「生产入库」算，因为合格产出是在入库时确定的。
	// 旧的离散制造用报工良品数，这里保留兜底：没入库数据时再退回报工。
	var reportRows []struct {
		D string
		Q float64
	}
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("h.inbound_date AS d, COALESCE(SUM(l.qty),0) AS q").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).
		Group("h.inbound_date").Scan(&reportRows).Error; err != nil {
		return nil, err
	}
	if len(reportRows) == 0 {
		// 兜底：还没走生产入库的老数据，用报工良品数
		if err := global.GVA_DB.Model(&model.MfgReport{}).
			Select("report_date AS d, COALESCE(SUM(good_qty),0) AS q").
			Where("report_date >= ? AND report_date <= ?", start, end).
			Group("report_date").Scan(&reportRows).Error; err != nil {
			return nil, err
		}
	}
	outputByPeriod := map[string]float64{}
	for _, r := range reportRows {
		outputByPeriod[periodKey(r.D, granularity)] += r.Q
	}

	// 能耗：按能源类型折标煤后求和
	factors, err := factorByEnergy(end)
	if err != nil {
		return nil, err
	}
	var energyRows []struct {
		D          string
		EnergyType string
		Amount     float64
	}
	if err = plantLevel(global.GVA_DB.Model(&model.EnergyDaily{})).
		Select("stat_date AS d, energy_type, COALESCE(SUM(usage_amount),0) AS amount").
		Where("stat_date >= ? AND stat_date <= ?", start, end).
		Group("stat_date, energy_type").Scan(&energyRows).Error; err != nil {
		return nil, err
	}

	tceByPeriod := map[string]float64{}
	for _, r := range energyRows {
		unit := model.DefaultUnit(r.EnergyType)
		var tce float64
		if f, ok := factors[r.EnergyType]; ok {
			tce = r.Amount * f.CoalFactor * unitScale(unit, f.CoalUnit) / 1000
		}
		tceByPeriod[periodKey(r.D, granularity)] += tce
	}

	// 补齐所有周期（哪怕没数据也要出现在趋势里，否则图会断）
	seen := map[string]bool{}
	for k := range outputByPeriod {
		seen[k] = true
	}
	for k := range tceByPeriod {
		seen[k] = true
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		p := UnitPoint{
			Period: k,
			Output: roundN(outputByPeriod[k], 2),
			Tce:    roundN(tceByPeriod[k], 4),
		}
		if p.Output > 0 {
			// tce（吨）→ kgce ÷ 件数
			p.UnitTce = roundN(p.Tce*1000/p.Output, 6)
		}
		res.Points = append(res.Points, p)
		res.TotalTce += p.Tce
		res.TotalOutput += p.Output
	}
	res.TotalTce = roundN(res.TotalTce, 4)
	res.TotalOutput = roundN(res.TotalOutput, 2)
	if res.TotalOutput > 0 {
		res.AvgUnitTce = roundN(res.TotalTce*1000/res.TotalOutput, 6)
	}

	// 环比：本区间 vs 紧邻的等长区间
	days := dateSpan(start, end)
	if days > 0 {
		prevEnd := shiftDays(start, -1)
		prevStart := shiftDays(prevEnd, -(days - 1))
		if prev, e := unitRate(prevStart, prevEnd); e == nil {
			res.QoQ = ratio(res.AvgUnitTce, prev)
		}
	}

	if res.TotalOutput <= 0 {
		res.Note = "统计期内没有报工记录，单耗无法计算。请先在「完工报工」录入产量。"
	} else {
		res.Note = "单耗 = 折标煤(kgce) ÷ 完工良品数(件)。数值上升说明生产同样多的产品消耗了更多能源。"
	}
	return res, nil
}

// unitRate 区间单耗，供环比用
func unitRate(start, end string) (float64, error) {
	tce, _, err := periodTotals(start, end)
	if err != nil || tce <= 0 {
		return 0, err
	}
	var out struct{ Q float64 }
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS q").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).Scan(&out).Error; err != nil {
		return 0, err
	}
	if out.Q <= 0 {
		// 兜底同 GetUnitConsumption
		global.GVA_DB.Model(&model.MfgReport{}).
			Select("COALESCE(SUM(good_qty),0) AS q").
			Where("report_date >= ? AND report_date <= ?", start, end).Scan(&out)
	}
	if out.Q <= 0 {
		return 0, nil
	}
	return tce * 1000 / out.Q, nil
}

// OrderEnergyCost 工单能耗成本：按工单工时占期间总工时的比例，分摊期间能源费用。
// 这是估算，页面要标注。
type OrderEnergyCost struct {
	OrderID   uint    `json:"orderId"`
	Code      string  `json:"code"`
	ProductID uint    `json:"productId"`
	Hours     float64 `json:"hours"`
	GoodQty   float64 `json:"goodQty"`
	Cost      float64 `json:"cost"`     // 分摊到的能源费用
	UnitCost  float64 `json:"unitCost"` // 元/件
}

// GetOrderEnergyCost 按工时分摊期间能耗费用到工单。
func GetOrderEnergyCost(start, end string, limit int) ([]OrderEnergyCost, float64, error) {
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	_, totalCost, err := periodTotals(start, end)
	if err != nil {
		return nil, 0, err
	}

	var rows []struct {
		WorkOrderID uint
		Hours       float64
		Good        float64
	}
	if err = global.GVA_DB.Model(&model.MfgReport{}).
		Select("work_order_id, COALESCE(SUM(hours),0) AS hours, COALESCE(SUM(good_qty),0) AS good").
		Where("report_date >= ? AND report_date <= ?", start, end).
		Group("work_order_id").Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	var totalHours float64
	for _, r := range rows {
		totalHours += r.Hours
	}
	if totalHours <= 0 {
		return nil, totalCost, nil
	}

	out := make([]OrderEnergyCost, 0, len(rows))
	for _, r := range rows {
		c := r.Hours / totalHours * totalCost
		item := OrderEnergyCost{
			OrderID: r.WorkOrderID, Hours: roundN(r.Hours, 2),
			GoodQty: roundN(r.Good, 2), Cost: roundN(c, 2),
		}
		if r.Good > 0 {
			item.UnitCost = roundN(c/r.Good, 4)
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Cost > out[j].Cost })
	if len(out) > limit {
		out = out[:limit]
	}

	// 补工单号与产品，方便前端直接展示
	ids := make([]uint, 0, len(out))
	for _, o := range out {
		ids = append(ids, o.OrderID)
	}
	if len(ids) > 0 {
		var orders []model.MfgWorkOrder
		if err = global.GVA_DB.Select("id", "code", "product_id").Where("id IN ?", ids).Find(&orders).Error; err != nil {
			return nil, totalCost, err
		}
		idx := map[uint]model.MfgWorkOrder{}
		for _, o := range orders {
			idx[o.ID] = o
		}
		for i := range out {
			if o, ok := idx[out[i].OrderID]; ok {
				out[i].Code = o.Code
				out[i].ProductID = o.ProductID
			}
		}
	}
	return out, roundN(totalCost, 2), nil
}

// ---- 工作台 ----

// TodoItem 一条待办
type TodoItem struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Count int    `json:"count"`
	Level string `json:"level"` // danger / warning / info
	Desc  string `json:"desc"`
	Route string `json:"route"` // 前端路由名（不是路径）：GVA 的路径由菜单层级生成，
	//                             写死路径会在菜单调整后失效，按 name 跳转才稳
}

// Workbench 首页工作台
type Workbench struct {
	Date        string     `json:"date"`
	Todo        []TodoItem `json:"todo"`
	TodoTotal   int        `json:"todoTotal"`
	Month       MonthStat  `json:"month"`
	UnitTce     float64    `json:"unitTce"`
	UnitQoQ     *float64   `json:"unitQoQ"`
	Confidence  string     `json:"confidence"`
	Calibration float64    `json:"calibration"`
}

// MonthStat 本月实绩
type MonthStat struct {
	Period    string   `json:"period"`
	Tce       float64  `json:"tce"`
	Cost      float64  `json:"cost"`
	TceQoQ    *float64 `json:"tceQoQ"`
	OutputQty float64  `json:"outputQty"`
	AlarmOpen int      `json:"alarmOpen"`
	OrderWip  int      `json:"orderWip"`  // 在产工单
	OrderLate int      `json:"orderLate"` // 逾期工单
}

// GetWorkbench 首页工作台：先看待办，再看实绩。
func GetWorkbench() (*Workbench, error) {
	now := time.Now()
	today := now.Format("2006-01-02")
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).Format("2006-01-02")
	prevMonthEnd := shiftDays(monthStart, -1)
	prevMonthStart := prevMonthEnd[:8] + "01"

	wb := &Workbench{Date: today, Todo: []TodoItem{}}

	// ① 工单到期 / 逾期
	var lateOrders, dueToday int64
	lateOrders = countOrLog(global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Where("due_date < ? AND status NOT IN ?", today,
			[]string{model.MfgOrderFinished, model.MfgOrderClosed}), "逾期工单")
	dueToday = countOrLog(global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Where("due_date = ? AND status NOT IN ?", today,
			[]string{model.MfgOrderFinished, model.MfgOrderClosed}), "当日到期工单")
	if lateOrders > 0 {
		wb.Todo = append(wb.Todo, TodoItem{
			Key: "orderLate", Title: "工单已逾期", Count: int(lateOrders), Level: "danger",
			Desc: "已过交期但仍未完工，需要安排赶工或调整交期", Route: "chemMfgOrder",
		})
	}
	if dueToday > 0 {
		wb.Todo = append(wb.Todo, TodoItem{
			Key: "orderDue", Title: "今日到期工单", Count: int(dueToday), Level: "warning",
			Desc: "今天到交期，确认能否按时完工", Route: "chemMfgOrder",
		})
	}

	// ② 维保超期 / 即将到期
	var maintOverdue, maintSoon int64
	maintOverdue = countOrLog(global.GVA_DB.Model(&model.DevMaintainPlan{}).
		Where("next_date < ? AND (status IS NULL OR status <> ?)", today, "停用"), "超期维保")
	soon := shiftDays(today, 7)
	maintSoon = countOrLog(global.GVA_DB.Model(&model.DevMaintainPlan{}).
		Where("next_date >= ? AND next_date <= ? AND (status IS NULL OR status <> ?)", today, soon, "停用"),
		"即将到期维保")
	if maintOverdue > 0 {
		wb.Todo = append(wb.Todo, TodoItem{
			Key: "maintOverdue", Title: "维保已超期", Count: int(maintOverdue), Level: "danger",
			Desc: "超过计划维保日期，请尽快执行并登记维保记录", Route: "devMaintainPlan",
		})
	}
	if maintSoon > 0 {
		wb.Todo = append(wb.Todo, TodoItem{
			Key: "maintSoon", Title: "维保 7 天内到期", Count: int(maintSoon), Level: "info",
			Desc: "即将到期，可提前安排备件与停机窗口", Route: "devMaintainPlan",
		})
	}

	// ③ 待处理提醒
	var alarmOpen int64
	// 提醒状态只有「待确认/已确认/已处理/已关闭」四种，没有「待处理」。
	// 这里原来写死字面量导致工作台永远显示 0，和提醒列表对不上。
	alarmOpen = countOrLog(global.GVA_DB.Model(&model.AlarmRecord{}).
		Where("status = ?", model.AlarmPending), "待确认提醒")
	if alarmOpen > 0 {
		wb.Todo = append(wb.Todo, TodoItem{
			Key: "alarm", Title: "提醒待处理", Count: int(alarmOpen), Level: "warning",
			Desc: "用能超标等提醒还未处置", Route: "energyAlarmRecord",
		})
	}
	wb.Month.AlarmOpen = int(alarmOpen)

	// ④ 检验待判定
	var qaPending int64
	qaPending = countOrLog(global.GVA_DB.Model(&model.QaInspection{}).
		Where("result = ?", QaResultPending), "待判定检验")
	if qaPending > 0 {
		wb.Todo = append(wb.Todo, TodoItem{
			Key: "qaPending", Title: "检验待判定", Count: int(qaPending), Level: "warning",
			Desc: "已生成检验单但还没录合格数，工单因此无法关闭", Route: "qaFinal",
		})
	}

	// ⑤ 模型校准异常
	if err := ensureDeviceEnergy(monthStart, today); err == nil {
		if mr, e := areaModelEnergy("电", monthStart, today); e == nil {
			wb.Confidence = mr.Confidence
			wb.Calibration = mr.Calibration
			if mr.Confidence == "bad" {
				wb.Todo = append(wb.Todo, TodoItem{
					Key: "calibration", Title: "能耗模型偏差过大", Count: 1, Level: "danger",
					Desc: fmt.Sprintf("总表与设备模型偏差较大（K=%.2f），区域分摊结果不可信，请核对设备功率与运行时长",
						mr.Calibration),
					Route: "energyAnalysisEnergy",
				})
			}
		}
	}

	for _, t := range wb.Todo {
		wb.TodoTotal += t.Count
	}

	// 本月实绩
	tce, cost, err := periodTotals(monthStart, today)
	if err != nil {
		return nil, err
	}
	wb.Month.Period = monthStart[:7]
	wb.Month.Tce = roundN(tce, 3)
	wb.Month.Cost = roundN(cost, 2)
	if prevTce, _, e := periodTotals(prevMonthStart, prevMonthEnd); e == nil {
		wb.Month.TceQoQ = ratio(tce, prevTce)
	}
	var outQty struct{ Q float64 }
	global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS q").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, monthStart, today).Scan(&outQty)
	if outQty.Q <= 0 {
		global.GVA_DB.Model(&model.MfgReport{}).
			Select("COALESCE(SUM(good_qty),0) AS q").
			Where("report_date >= ? AND report_date <= ?", monthStart, today).Scan(&outQty)
	}
	wb.Month.OutputQty = roundN(outQty.Q, 2)
	if outQty.Q > 0 {
		wb.UnitTce = roundN(tce*1000/outQty.Q, 6)
		if prev, e := unitRate(prevMonthStart, prevMonthEnd); e == nil {
			wb.UnitQoQ = ratio(wb.UnitTce, prev)
		}
	}

	var wip, late int64
	wip = countOrLog(global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Where("status = ?", model.MfgOrderRunning), "在产工单")
	late = countOrLog(global.GVA_DB.Model(&model.MfgWorkOrder{}).
		Where("due_date < ? AND status NOT IN ?", today,
			[]string{model.MfgOrderFinished, model.MfgOrderClosed}), "逾期工单")
	wb.Month.OrderWip = int(wip)
	wb.Month.OrderLate = int(late)

	return wb, nil
}

// countOrLog 计数失败时记日志并返回 0。
// 工作台是概览页，某项统计失败不该让整页打不开，但也不能悄悄吞掉。
func countOrLog(q *gorm.DB, what string) int64 {
	var n int64
	if err := q.Count(&n).Error; err != nil {
		zap.L().Warn("工作台统计失败", zap.String("item", what), zap.Error(err))
		return 0
	}
	return n
}
