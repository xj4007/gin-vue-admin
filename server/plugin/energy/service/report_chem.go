package service

import (
	"fmt"
	"sort"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 化工业务报表：采购 / 生产 / 销售 / 库存。
//
// 全部复用 ReportTable 结构，导出走同一个 ExportReport，
// 所以这些报表天然支持「页面看 + 导 Excel」，不用各写一份导出逻辑。
//
// 一条原则：报表数字必须能从单据追溯回去。
// 所以每个报表都按单据明细汇总，不做二次估算。

// BuildPurchaseReport 采购报表：按供应商 + 物料汇总
func BuildPurchaseReport(start, end string) (*ReportTable, error) {
	if start == "" || end == "" {
		return nil, fmt.Errorf("请指定开始和结束日期")
	}

	var rows []struct {
		Supplier string
		Code     string
		Name     string
		Unit     string
		Qty      float64
		Amount   float64
		N        int
	}
	err := global.GVA_DB.Table("pur_inbound_line AS l").
		Select(`s.name AS supplier, m.code AS code, m.name AS name, l.unit AS unit,
			COALESCE(SUM(l.qty),0) AS qty, COALESCE(SUM(l.amount),0) AS amount,
			COUNT(DISTINCT h.id) AS n`).
		Joins("JOIN pur_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Joins("JOIN mdm_supplier AS s ON s.id = h.supplier_id AND s.deleted_at IS NULL").
		Joins("JOIN mdm_material AS m ON m.id = l.material_id AND m.deleted_at IS NULL").
		Where("h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).
		Group("s.name, m.code, m.name, l.unit").
		Order("amount desc").Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	t := &ReportTable{
		Title:   "采购入库报表",
		Columns: []string{"供应商", "物料编码", "物料名称", "入库数量", "单位", "金额(元)", "入库单数"},
		Rows:    make([][]any, 0, len(rows)),
	}
	var totalQty, totalAmount float64
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.Supplier, r.Code, r.Name, roundN(r.Qty, 4), r.Unit,
			roundN(r.Amount, 2), r.N,
		})
		totalQty += r.Qty
		totalAmount += r.Amount
	}
	t.Footer = []any{"合计", "—", "—", roundN(totalQty, 4), "—", roundN(totalAmount, 2), len(rows)}
	t.Subtitle = fmt.Sprintf("统计区间 %s ~ %s　｜　只统计已审核的采购入库单", start, end)
	t.Filename = fmt.Sprintf("采购入库报表_%s_%s.xlsx", start, end)

	if len(rows) == 0 {
		t.Columns = []string{"提示"}
		t.Rows = [][]any{{"该区间没有已审核的采购入库单"}}
		t.Footer = []any{}
	}
	return t, nil
}

// BuildProductionReport 生产报表：按批次明细，带收率
//
// 化工最关心「这批料进了多少、出了多少、收率多少」，
// 所以按批次一行，把投料、产出、收率并排放在一起。
func BuildProductionReport(start, end string) (*ReportTable, error) {
	if start == "" || end == "" {
		return nil, fmt.Errorf("请指定开始和结束日期")
	}

	var rows []struct {
		Code      string
		BatchNo   string
		Product   string
		PlanQty   float64
		OutputQty float64
		YieldRate float64
		StartDate string
		Status    string
	}
	err := global.GVA_DB.Table("mfg_work_order AS w").
		Select(`w.code, w.batch_no, m.name AS product, w.plan_qty, w.output_qty,
			w.yield_rate, w.start_date, w.status`).
		Joins("LEFT JOIN mdm_material AS m ON m.id = w.product_id AND m.deleted_at IS NULL").
		Where("w.deleted_at IS NULL AND w.start_date >= ? AND w.start_date <= ?", start, end).
		Order("w.start_date asc, w.id asc").Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	// 每批的投料量单独查，避免和主查询互相干扰
	feedByOrder := map[string]float64{}
	var feeds []struct {
		Code string
		Qty  float64
	}
	global.GVA_DB.Table("mfg_feeding_line AS l").
		Select("w.code, COALESCE(SUM(l.actual_qty),0) AS qty").
		Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id AND h.deleted_at IS NULL").
		Joins("JOIN mfg_work_order AS w ON w.id = h.order_id AND w.deleted_at IS NULL").
		Where("h.status = ? AND w.start_date >= ? AND w.start_date <= ?", model.DocAudited, start, end).
		Group("w.code").Scan(&feeds)
	for _, f := range feeds {
		feedByOrder[f.Code] = f.Qty
	}

	t := &ReportTable{
		Title:   "生产批次报表",
		Columns: []string{"生产订单", "生产批号", "产出产品", "计划产量", "投料总量", "合格产出", "收率", "开工日", "状态"},
		Rows:    make([][]any, 0, len(rows)),
	}
	var sumPlan, sumFeed, sumOut float64
	for _, r := range rows {
		feed := feedByOrder[r.Code]
		t.Rows = append(t.Rows, []any{
			r.Code, r.BatchNo, r.Product, roundN(r.PlanQty, 4), roundN(feed, 4),
			roundN(r.OutputQty, 4), pctText(r.YieldRate), r.StartDate, r.Status,
		})
		sumPlan += r.PlanQty
		sumFeed += feed
		sumOut += r.OutputQty
	}
	avgYield := 0.0
	if sumFeed > 0 {
		avgYield = sumOut / sumFeed
	}
	t.Footer = []any{"合计", "—", "—", roundN(sumPlan, 4), roundN(sumFeed, 4),
		roundN(sumOut, 4), pctText(avgYield), "—", "—"}
	t.Subtitle = fmt.Sprintf("统计区间 %s ~ %s　｜　收率 = 合格产出 ÷ 投料总量", start, end)
	t.Filename = fmt.Sprintf("生产批次报表_%s_%s.xlsx", start, end)

	if len(rows) == 0 {
		t.Columns = []string{"提示"}
		t.Rows = [][]any{{"该区间没有生产订单"}}
		t.Footer = []any{}
	}
	return t, nil
}

// BuildSalesReport 销售报表：按客户 + 物料汇总
func BuildSalesReport(start, end string) (*ReportTable, error) {
	if start == "" || end == "" {
		return nil, fmt.Errorf("请指定开始和结束日期")
	}

	var rows []struct {
		Customer string
		Code     string
		Name     string
		Unit     string
		Qty      float64
		Amount   float64
		N        int
	}
	err := global.GVA_DB.Table("sal_outbound_line AS l").
		Select(`c.name AS customer, m.code AS code, m.name AS name, l.unit AS unit,
			COALESCE(SUM(l.qty),0) AS qty, COALESCE(SUM(l.amount),0) AS amount,
			COUNT(DISTINCT h.id) AS n`).
		Joins("JOIN sal_outbound AS h ON h.id = l.outbound_id AND h.deleted_at IS NULL").
		Joins("JOIN mdm_customer AS c ON c.id = h.customer_id AND c.deleted_at IS NULL").
		Joins("JOIN mdm_material AS m ON m.id = l.material_id AND m.deleted_at IS NULL").
		Where("h.status = ? AND h.out_date >= ? AND h.out_date <= ?",
			model.DocAudited, start, end).
		Group("c.name, m.code, m.name, l.unit").
		Order("amount desc").Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	t := &ReportTable{
		Title:   "销售出库报表",
		Columns: []string{"客户", "物料编码", "物料名称", "出库数量", "单位", "金额(元)", "出库单数"},
		Rows:    make([][]any, 0, len(rows)),
	}
	var totalQty, totalAmount float64
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.Customer, r.Code, r.Name, roundN(r.Qty, 4), r.Unit,
			roundN(r.Amount, 2), r.N,
		})
		totalQty += r.Qty
		totalAmount += r.Amount
	}
	t.Footer = []any{"合计", "—", "—", roundN(totalQty, 4), "—", roundN(totalAmount, 2), len(rows)}
	t.Subtitle = fmt.Sprintf("统计区间 %s ~ %s　｜　只统计已审核的销售出库单", start, end)
	t.Filename = fmt.Sprintf("销售出库报表_%s_%s.xlsx", start, end)

	if len(rows) == 0 {
		t.Columns = []string{"提示"}
		t.Rows = [][]any{{"该区间没有已审核的销售出库单"}}
		t.Footer = []any{}
	}
	return t, nil
}

// BuildStockReport 库存报表：按物料 + 批次 + 仓位，带金额
//
// 期末结存报表，财务对账用。按物料汇总，再列出批次明细。
func BuildStockReport(asOf string) (*ReportTable, error) {
	if asOf == "" {
		return nil, fmt.Errorf("请指定截止日期")
	}

	var rows []struct {
		Code      string
		Name      string
		Category  string
		BatchNo   string
		Warehouse string
		Location  string
		Qty       float64
		Unit      string
		AvgCost   float64
	}
	err := global.GVA_DB.Table("wms_stock AS s").
		Select(`m.code, m.name, m.category, s.batch_no,
			COALESCE(w.name,'') AS warehouse, COALESCE(l.name,'') AS location,
			s.qty, s.unit, s.avg_cost`).
		Joins("JOIN mdm_material AS m ON m.id = s.material_id AND m.deleted_at IS NULL").
		Joins("LEFT JOIN mdm_warehouse AS w ON w.id = s.warehouse_id AND w.deleted_at IS NULL").
		Joins("LEFT JOIN mdm_location AS l ON l.id = s.location_id AND l.deleted_at IS NULL").
		Where("s.deleted_at IS NULL AND s.qty > 0").
		Order("m.category asc, m.code asc, s.batch_no asc").Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	t := &ReportTable{
		Title: "库存结存报表",
		Columns: []string{"物料编码", "物料名称", "类别", "批号", "仓库", "仓位",
			"结存数量", "单位", "平均单价", "金额(元)"},
		Rows: make([][]any, 0, len(rows)),
	}
	var totalQty, totalAmount float64
	for _, r := range rows {
		amount := r.Qty * r.AvgCost
		t.Rows = append(t.Rows, []any{
			r.Code, r.Name, r.Category, r.BatchNo, r.Warehouse, r.Location,
			roundN(r.Qty, 4), r.Unit, roundN(r.AvgCost, 4), roundN(amount, 2),
		})
		totalQty += r.Qty
		totalAmount += amount
	}
	t.Footer = []any{"合计", "—", "—", "—", "—", "—",
		roundN(totalQty, 4), "—", "—", roundN(totalAmount, 2)}
	t.Subtitle = fmt.Sprintf("截止 %s　｜　只统计结存数量大于 0 的批次", asOf)
	t.Filename = fmt.Sprintf("库存结存报表_%s.xlsx", asOf)

	if len(rows) == 0 {
		t.Columns = []string{"提示"}
		t.Rows = [][]any{{"当前没有结存库存"}}
		t.Footer = []any{}
	}
	return t, nil
}

// BuildSupplierQualityReport 供应商来料质量报表。
//
// 替换金蝶/用友的一个实用点：采购决策不只看价格，还要看这家来料合不合格。
func BuildSupplierQualityReport(start, end string) (*ReportTable, error) {
	if start == "" || end == "" {
		return nil, fmt.Errorf("请指定开始和结束日期")
	}

	var rows []struct {
		Supplier string
		Total    int
		Pass     int
	}
	err := global.GVA_DB.Model(&model.QaInspection{}).
		Select(`supplier,
			COUNT(*) AS total,
			SUM(CASE WHEN result IN (?, ?) THEN 1 ELSE 0 END) AS pass`,
			model.QaResultPass, model.QaResultConcess).
		Where("stage = ? AND inspect_date >= ? AND inspect_date <= ?",
			model.QaStageIncoming, start, end).
		Where("supplier <> ''").
		Group("supplier").Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	type stat struct {
		supplier string
		total    int
		pass     int
		rate     float64
	}
	list := make([]stat, 0, len(rows))
	for _, r := range rows {
		s := stat{supplier: r.Supplier, total: r.Total, pass: r.Pass}
		if r.Total > 0 {
			s.rate = float64(r.Pass) / float64(r.Total)
		}
		list = append(list, s)
	}
	// 合格率低的排前面——这才是要关注的对象
	sort.Slice(list, func(i, j int) bool { return list[i].rate < list[j].rate })

	t := &ReportTable{
		Title:   "供应商来料质量报表",
		Columns: []string{"供应商", "来料检验批次", "合格批次", "不合格批次", "合格率"},
		Rows:    make([][]any, 0, len(list)),
	}
	var totalN, totalPass int
	for _, s := range list {
		t.Rows = append(t.Rows, []any{
			s.supplier, s.total, s.pass, s.total - s.pass, pctText(s.rate),
		})
		totalN += s.total
		totalPass += s.pass
	}
	overallRate := 0.0
	if totalN > 0 {
		overallRate = float64(totalPass) / float64(totalN)
	}
	t.Footer = []any{"合计", totalN, totalPass, totalN - totalPass, pctText(overallRate)}
	t.Subtitle = fmt.Sprintf("统计区间 %s ~ %s　｜　合格率低的排前面，采购时可作参考", start, end)
	t.Filename = fmt.Sprintf("供应商质量报表_%s_%s.xlsx", start, end)

	if len(list) == 0 {
		t.Columns = []string{"提示"}
		t.Rows = [][]any{{"该区间没有来料检验记录"}}
		t.Footer = []any{}
	}
	return t, nil
}
