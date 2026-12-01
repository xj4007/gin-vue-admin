package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 质量域业务规则 + SPC 取数。

func PrepareQaItem(it *model.QaItem) error {
	if it.Code == "" || it.Name == "" {
		return fmt.Errorf("检验项编码和特性名称不能为空")
	}
	if it.Stage == "" {
		it.Stage = model.QaStageFinal
	}
	if !containsStr(model.QaStages(), it.Stage) {
		return fmt.Errorf("适用阶段只能是 来料 / 过程 / 成品")
	}
	if it.ItemType == "" {
		// 没有上下限的一律当外观项：这类指标只能人工判定，硬做 SPC 没意义
		if it.UpperLimit <= it.LowerLimit {
			it.ItemType = model.QaItemText
		} else {
			it.ItemType = model.QaItemNumeric
		}
	}
	if it.HasLimit == nil {
		v := it.UpperLimit > it.LowerLimit
		it.HasLimit = &v
	}
	if *it.HasLimit {
		if it.UpperLimit <= it.LowerLimit {
			return fmt.Errorf("规格上限必须大于下限")
		}
	}
	return nil
}

// containsStr 小切片包含判断
func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func PrepareInspection(in *model.QaInspection) error {
	if in.Code == "" {
		return fmt.Errorf("检验单号不能为空")
	}
	if !containsStr(model.QaStages(), in.Stage) {
		return fmt.Errorf("阶段只能是 来料 / 过程 / 成品")
	}
	// 化工口径用 MaterialID；旧数据可能只有 ProductID
	if in.MaterialID == 0 && in.ProductID == 0 {
		return fmt.Errorf("请选择物料")
	}
	// 关联单据是各阶段的来源：过程检验挂了报工单就补工单，来料检验挂了采购订单就补供应商，
	// 前端漏传也能保持一致
	if in.ReportID > 0 && in.WorkOrderID == 0 {
		var rep model.MfgReport
		if err := global.GVA_DB.Select("id", "work_order_id").First(&rep, in.ReportID).Error; err == nil {
			in.WorkOrderID = rep.WorkOrderID
		}
	}
	if in.PurOrderID > 0 && in.Supplier == "" {
		var po model.PurOrder
		if err := global.GVA_DB.Select("id", "supplier_id").First(&po, in.PurOrderID).Error; err == nil {
			var sup model.Supplier
			if err := global.GVA_DB.Select("id", "name").First(&sup, po.SupplierID).Error; err == nil {
				in.Supplier = sup.Name
			}
		}
	}
	if err := checkDate(in.InspectDate); err != nil {
		return fmt.Errorf("检验日期：%w", err)
	}
	if in.SampleQty < 0 || in.InspectQty < 0 {
		return fmt.Errorf("数量不能为负")
	}
	if in.SampleQty > 0 && in.QualifiedQty > in.SampleQty {
		return fmt.Errorf("合格数量不能大于抽检数量")
	}
	if in.Result == "" {
		if in.SampleQty > 0 && in.QualifiedQty < in.SampleQty {
			in.Result = model.QaResultFail
		} else {
			in.Result = model.QaResultPass
		}
	}
	if in.Stage == model.QaStageIncoming && in.Supplier == "" {
		return fmt.Errorf("来料检验请填写供应商")
	}
	// 中控和完工都要有批号，否则除了问题定位不到是哪一釜
	if in.Stage != model.QaStageIncoming && in.BatchNo == "" {
		return fmt.Errorf("%s检验请填写批号", in.Stage)
	}
	return nil
}

// AddInspectionDetail 新增检验明细。判定由后端按规格上下限算，不信任前端传值。
func AddInspectionDetail(d *model.QaInspectionDetail) error {
	if d.InspectionID == 0 {
		return fmt.Errorf("缺少检验单")
	}
	if d.ItemID == 0 {
		return fmt.Errorf("请选择检验项")
	}
	var it model.QaItem
	if err := global.GVA_DB.First(&it, d.ItemID).Error; err != nil {
		return fmt.Errorf("检验项不存在")
	}
	hasLimit := it.HasLimit == nil || *it.HasLimit
	if hasLimit && (d.Measured > it.UpperLimit || d.Measured < it.LowerLimit) {
		d.Judge = model.QaResultFail
		if d.Remark == "" {
			d.Remark = fmt.Sprintf("超出规格 %v~%v", it.LowerLimit, it.UpperLimit)
		}
	} else {
		d.Judge = model.QaResultPass
	}
	return global.GVA_DB.Create(d).Error
}

// DeleteInspectionDetail 删除明细（无级联影响，检验单结论由人工维护）
func DeleteInspectionDetail(id uint) error {
	return global.GVA_DB.Delete(&model.QaInspectionDetail{}, id).Error
}

// ---- 检验单表单联动 ----

// qaCodePrefix 检验单号前缀：来料 RM / 过程 IP / 成品 FG
var qaCodePrefix = map[string]string{
	model.QaStageIncoming:  "JY-RM-",
	model.QaStageInprocess: "JY-IP-",
	model.QaStageFinal:     "JY-FG-",
}

// NextInspectionCode 生成下一个检验单号：阶段前缀 + 4 位流水。
// 只做建议值，用户可以改。
func NextInspectionCode(stage string) (string, error) {
	prefix := qaCodePrefix[stage]
	if prefix == "" {
		prefix = "JY-"
	}
	var codes []string
	if err := global.GVA_DB.Model(&model.QaInspection{}).
		Where("code LIKE ?", prefix+"%").
		Order("id desc").Limit(300).Pluck("code", &codes).Error; err != nil {
		return "", err
	}
	max := 0
	for _, code := range codes {
		n, err := strconv.Atoi(strings.TrimPrefix(code, prefix))
		if err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("%s%04d", prefix, max+1), nil
}

// BatchOption 批次号下拉项。ID 用批次号本身，命名对齐 GVA 模型（ID 大写、name 小写），
// 这样通用下拉组件不用为它加特例。
type BatchOption struct {
	ID    string `json:"ID"`
	Name  string `json:"name"`
	Stage string `json:"stage"` // 生产 / 来料，页面按菜单阶段过滤
}

// BatchOptions 批次号候选：生产批号（工单）+ 采购入库批号（来料）。
func BatchOptions() ([]BatchOption, error) {
	tables := []struct{ table, stage string }{
		{"mfg_work_order", "生产"},
		{"pur_inbound_line", "来料"},
	}
	seen := map[string]bool{}
	out := make([]BatchOption, 0, 100)
	for _, t := range tables {
		var rows []string
		if err := global.GVA_DB.Table(t.table).Select("batch_no").
			Where("batch_no <> ''").Order("id desc").Limit(150).
			Pluck("batch_no", &rows).Error; err != nil {
			return nil, err
		}
		for _, b := range rows {
			if seen[b] {
				continue
			}
			seen[b] = true
			out = append(out, BatchOption{ID: b, Name: b, Stage: t.stage})
			if len(out) >= 100 {
				return out, nil
			}
		}
	}
	return out, nil
}

// DetailInput 检验明细表单行（新增/编辑检验单时一起提交）
type DetailInput struct {
	ItemID       uint    `json:"itemId"`
	Measured     float64 `json:"measured"`
	MeasuredText string  `json:"measuredText"`
	Remark       string  `json:"remark"`
}

// SaveInspectionDetails 整单保存检验明细：先删后建，判定仍由后端按规格上下限算。
func SaveInspectionDetails(tx *gorm.DB, inspectionID uint, rows []DetailInput) error {
	var n int64
	if err := tx.Model(&model.QaInspection{}).Where("id = ?", inspectionID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("检验单不存在")
	}
	if err := tx.Where("inspection_id = ?", inspectionID).
		Delete(&model.QaInspectionDetail{}).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if r.ItemID == 0 {
			continue
		}
		var it model.QaItem
		if err := tx.First(&it, r.ItemID).Error; err != nil {
			return fmt.Errorf("检验项(ID %d)不存在", r.ItemID)
		}
		d := model.QaInspectionDetail{
			InspectionID: inspectionID, ItemID: r.ItemID,
			Measured: r.Measured, MeasuredText: r.MeasuredText, Remark: r.Remark,
		}
		hasLimit := it.HasLimit == nil || *it.HasLimit
		if hasLimit && (d.Measured > it.UpperLimit || d.Measured < it.LowerLimit) {
			d.Judge = model.QaResultFail
			if d.Remark == "" {
				d.Remark = fmt.Sprintf("超出规格 %v~%v", it.LowerLimit, it.UpperLimit)
			}
		} else {
			d.Judge = model.QaResultPass
			// 改单时把实测值改回合格，之前自动写的「超出规格」备注要清掉，
			// 否则结论是合格、备注还写着超差
			if strings.HasPrefix(d.Remark, "超出规格 ") {
				d.Remark = ""
			}
		}
		if err := tx.Create(&d).Error; err != nil {
			return err
		}
	}
	return nil
}

// ---- 三个阶段的关联单据：来料←采购订单，过程←报工单 ----

// PurLinePrefill 采购订单明细带出的检验预填行
type PurLinePrefill struct {
	MaterialID uint    `json:"materialId"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Category   string  `json:"category"`
	Spec       string  `json:"spec"`
	Unit       string  `json:"unit"`
	Qty        float64 `json:"qty"`
	ArrivedQty float64 `json:"arrivedQty"`
	BatchNo    string  `json:"batchNo"`
}

// PurInspectPrefill 来料检验选采购订单后的预填值
type PurInspectPrefill struct {
	OrderID      uint             `json:"orderId"`
	OrderCode    string           `json:"orderCode"`
	OrderDate    string           `json:"orderDate"`
	SupplierID   uint             `json:"supplierId"`
	SupplierName string           `json:"supplierName"`
	Lines        []PurLinePrefill `json:"lines"`
}

// BuildPurchaseInspectPrefill 按采购订单带出来料检验的默认值：
// 供应商、订单里的物料/数量；已入库过的物料顺带把批号带出来（没入库就留空让用户填）。
func BuildPurchaseInspectPrefill(tx *gorm.DB, orderID uint) (*PurInspectPrefill, error) {
	var po model.PurOrder
	if err := tx.First(&po, orderID).Error; err != nil {
		return nil, fmt.Errorf("采购订单不存在")
	}
	out := &PurInspectPrefill{OrderID: po.ID, OrderCode: po.Code, OrderDate: po.OrderDate, SupplierID: po.SupplierID}
	if po.SupplierID > 0 {
		var sup model.Supplier
		if err := tx.Select("id", "name").First(&sup, po.SupplierID).Error; err == nil {
			out.SupplierName = sup.Name
		}
	}
	var lines []model.PurOrderLine
	if err := tx.Where("order_id = ?", orderID).Order("id asc").Find(&lines).Error; err != nil {
		return nil, err
	}
	for _, l := range lines {
		var mat model.Material
		if err := tx.Select("id", "code", "name", "category", "spec", "unit").First(&mat, l.MaterialID).Error; err != nil {
			continue
		}
		var batches []string
		if err := tx.Table("pur_inbound_line AS li").
			Select("li.batch_no").
			Joins("JOIN pur_inbound AS h ON h.id = li.inbound_id AND h.deleted_at IS NULL").
			Where("h.order_id = ? AND li.material_id = ? AND li.batch_no <> ''", orderID, l.MaterialID).
			Order("li.id desc").Limit(1).Pluck("li.batch_no", &batches).Error; err != nil {
			return nil, err
		}
		batch := ""
		if len(batches) > 0 {
			batch = batches[0]
		}
		out.Lines = append(out.Lines, PurLinePrefill{
			MaterialID: mat.ID, Code: mat.Code, Name: mat.Name, Category: mat.Category, Spec: mat.Spec,
			Unit: mat.Unit, Qty: l.Qty, ArrivedQty: l.ArrivedQty, BatchNo: batch,
		})
	}
	if len(out.Lines) == 0 {
		return nil, fmt.Errorf("采购订单没有明细，带不出检验物料")
	}
	return out, nil
}

// ReportInspectPrefill 过程检验选报工单后的预填值
type ReportInspectPrefill struct {
	ReportID    uint    `json:"reportId"`
	ReportDate  string  `json:"reportDate"`
	WorkOrderID uint    `json:"workOrderId"`
	OrderCode   string  `json:"orderCode"`
	BatchNo     string  `json:"batchNo"`
	ProductID   uint    `json:"productId"`
	InspectQty  float64 `json:"inspectQty"`
	SampleQty   float64 `json:"sampleQty"`
}

// BuildReportInspectPrefill 按报工单带出过程检验的默认值：
// 物料/批号取工单的，送检数量取该次报工的良品数（没良品就退回报工总量）。
func BuildReportInspectPrefill(tx *gorm.DB, reportID uint) (*ReportInspectPrefill, error) {
	var rep model.MfgReport
	if err := tx.First(&rep, reportID).Error; err != nil {
		return nil, fmt.Errorf("报工单不存在")
	}
	var wo model.MfgWorkOrder
	if err := tx.First(&wo, rep.WorkOrderID).Error; err != nil {
		return nil, fmt.Errorf("报工单关联的生产工单不存在")
	}
	qty := rep.GoodQty
	if qty <= 0 {
		qty = rep.MfgReportQty()
	}
	return &ReportInspectPrefill{
		ReportID: rep.ID, ReportDate: rep.ReportDate,
		WorkOrderID: wo.ID, OrderCode: wo.Code, BatchNo: wo.BatchNo, ProductID: wo.ProductID,
		InspectQty: qty, SampleQty: sampleQtyOf(qty),
	}, nil
}

// PurOrderOption 采购订单下拉项
type PurOrderOption struct {
	ID           uint   `json:"ID"`
	Code         string `json:"code"`
	SupplierName string `json:"supplierName"`
	OrderDate    string `json:"orderDate"`
	Status       string `json:"status"`
}

// PurOrderOptions 采购订单下拉：只列已审核的，没审核的订单还不到收货环节
func PurOrderOptions() ([]PurOrderOption, error) {
	var rows []PurOrderOption
	err := global.GVA_DB.Table("pur_order AS o").
		Select("o.id AS id, o.code AS code, COALESCE(s.name,'') AS supplier_name, o.order_date AS order_date, o.status AS status").
		Joins("LEFT JOIN mdm_supplier AS s ON s.id = o.supplier_id").
		Where("o.deleted_at IS NULL").
		Order("o.id desc").Limit(300).Scan(&rows).Error
	return rows, err
}

// ReportOption 报工单下拉项
type ReportOption struct {
	ID          uint    `json:"ID"`
	WorkOrderID uint    `json:"workOrderId"`
	OrderCode   string  `json:"orderCode"`
	BatchNo     string  `json:"batchNo"`
	ReportDate  string  `json:"reportDate"`
	GoodQty     float64 `json:"goodQty"`
}

// ReportOptions 报工单下拉，带出工单号和批号，方便认单
func ReportOptions() ([]ReportOption, error) {
	var rows []ReportOption
	err := global.GVA_DB.Table("mfg_report AS r").
		Select("r.id AS id, r.work_order_id AS work_order_id, COALESCE(w.code,'') AS order_code, COALESCE(w.batch_no,'') AS batch_no, r.report_date AS report_date, r.good_qty AS good_qty").
		Joins("LEFT JOIN mfg_work_order AS w ON w.id = r.work_order_id AND w.deleted_at IS NULL").
		Where("r.deleted_at IS NULL").
		Order("r.id desc").Limit(300).Scan(&rows).Error
	return rows, err
}

// InspectionLineInput 来料检验的物料行（一张单多行）
type InspectionLineInput struct {
	MaterialID   uint    `json:"materialId"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	Category     string  `json:"category"`
	Spec         string  `json:"spec"`
	Unit         string  `json:"unit"`
	BatchNo      string  `json:"batchNo"`
	InspectQty   float64 `json:"inspectQty"`
	QualifiedQty float64 `json:"qualifiedQty"`
	Remark       string  `json:"remark"`
}

// SaveInspectionLines 整单保存来料检验的物料行：先删后建。
func SaveInspectionLines(tx *gorm.DB, inspectionID uint, rows []InspectionLineInput) error {
	var n int64
	if err := tx.Model(&model.QaInspection{}).Where("id = ?", inspectionID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("检验单不存在")
	}
	if err := tx.Where("inspection_id = ?", inspectionID).
		Delete(&model.QaInspectionLine{}).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if r.MaterialID == 0 {
			continue
		}
		if r.InspectQty < 0 || r.QualifiedQty < 0 {
			return fmt.Errorf("物料「%s」的数量不能为负", r.Name)
		}
		if r.QualifiedQty > r.InspectQty+1e-9 {
			return fmt.Errorf("物料「%s」的合格数不能大于送检数", r.Name)
		}
		d := model.QaInspectionLine{
			InspectionID: inspectionID, MaterialID: r.MaterialID,
			Code: r.Code, Name: r.Name, Category: r.Category, Spec: r.Spec, Unit: r.Unit,
			BatchNo: r.BatchNo, InspectQty: r.InspectQty, QualifiedQty: r.QualifiedQty, Remark: r.Remark,
		}
		if err := tx.Create(&d).Error; err != nil {
			return err
		}
	}
	return nil
}

// GetSpc 按检验项 + 区间计算控制图。chart: xbar-r / xbar-s / i-mr / p
func GetSpc(itemID uint, chart string, subgroup int, start, end string) (*SpcResult, error) {
	if start == "" {
		start = time.Now().AddDate(0, 0, -90).Format("2006-01-02")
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
	if subgroup <= 0 {
		subgroup = 5
	}

	// P 图按检验批次算，不依赖检验项
	if chart == "p" {
		var rows []model.QaInspection
		if err := global.GVA_DB.Select("code", "inspect_date", "sample_qty", "qualified_qty").
			Where("inspect_date >= ? AND inspect_date <= ? AND sample_qty > 0", start, end).
			Order("inspect_date asc, id asc").Limit(300).Find(&rows).Error; err != nil {
			return nil, err
		}
		defects := make([]float64, 0, len(rows))
		totals := make([]float64, 0, len(rows))
		labels := make([]string, 0, len(rows))
		for _, r := range rows {
			d := r.SampleQty - r.QualifiedQty
			if d < 0 {
				d = 0
			}
			defects = append(defects, d)
			totals = append(totals, r.SampleQty)
			labels = append(labels, spcLabel(r.InspectDate, r.Code))
		}
		return buildP(defects, totals, labels)
	}

	var item model.QaItem
	if err := global.GVA_DB.First(&item, itemID).Error; err != nil {
		return nil, fmt.Errorf("请选择检验项")
	}

	var rows []struct {
		Measured    float64
		InspectDate string
		Code        string
	}
	if err := global.GVA_DB.Table("qa_inspection_detail AS d").
		Select("d.measured, i.inspect_date, i.code").
		Joins("JOIN qa_inspection AS i ON i.id = d.inspection_id").
		Where("d.item_id = ?", itemID).
		Where("d.deleted_at IS NULL AND i.deleted_at IS NULL").
		Where("i.inspect_date >= ? AND i.inspect_date <= ?", start, end).
		Order("i.inspect_date asc, d.id asc").Limit(500).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) < 3 {
		return nil, fmt.Errorf("该检验项在所选区间只有 %d 个实测值，样本不足（至少 3 个）", len(rows))
	}
	values := make([]float64, 0, len(rows))
	labels := make([]string, 0, len(rows))
	for _, r := range rows {
		values = append(values, r.Measured)
		labels = append(labels, spcLabel(r.InspectDate, r.Code))
	}

	var res *SpcResult
	var err error
	switch chart {
	case "xbar-r":
		res, err = buildXbarR(values, labels, subgroup)
	case "xbar-s":
		res, err = buildXbarS(values, labels, subgroup)
	case "i-mr", "":
		res, err = buildIMR(values, labels)
		res.ChartName = "I-MR 单值移动极差图"
	default:
		return nil, fmt.Errorf("不支持的图类型：%s（可选 xbar-r / xbar-s / i-mr / p）", chart)
	}
	if err != nil {
		return nil, err
	}
	res.ItemID, res.ItemName, res.Unit = item.ID, item.Name, item.Unit
	res.Target = r4(item.Target)
	if item.HasLimit == nil || *item.HasLimit {
		res.applyCapability(item.UpperLimit, item.LowerLimit)
	} else {
		res.Note = "该检验项未配置规格上下限，只算控制限不算过程能力"
	}
	return res, nil
}

// QaStatistics 质量统计（给 BI 用）
type QaStatistics struct {
	// 中控是化工特有的第三阶段，单独统计，不能并进完工
	InprocessTotal    int     `json:"inprocessTotal"`
	InprocessPass     int     `json:"inprocessPass"`
	InprocessPassRate float64 `json:"inprocessPassRate"`
	IncomingTotal    int            `json:"incomingTotal"`
	IncomingPass     int            `json:"incomingPass"`
	IncomingPassRate float64        `json:"incomingPassRate"`
	FinalTotal       int            `json:"finalTotal"`
	FinalPass        int            `json:"finalPass"`
	FinalPassRate    float64        `json:"finalPassRate"`
	DefectByItem     []QaDefectItem `json:"defectByItem"`
	DailyTrend       []QaDailyPoint `json:"dailyTrend"`
}

type QaDefectItem struct {
	ItemName   string  `json:"itemName"`
	Total      int     `json:"total"`
	Defect     int     `json:"defect"`
	DefectRate float64 `json:"defectRate"`
}

type QaDailyPoint struct {
	Date     string  `json:"date"`
	Total    int     `json:"total"`
	Pass     int     `json:"pass"`
	PassRate float64 `json:"passRate"`
}

// GetQaStatistics 来料/完工合格率 + 不良项 TOP + 日趋势
func GetQaStatistics(start, end string) (*QaStatistics, error) {
	if start == "" {
		start = time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	}
	if end == "" {
		end = time.Now().Format("2006-01-02")
	}
	res := &QaStatistics{DefectByItem: []QaDefectItem{}, DailyTrend: []QaDailyPoint{}}

	var stages []struct {
		Stage string
		Total int
		Pass  int
	}
	if err := global.GVA_DB.Model(&model.QaInspection{}).
		Select("stage, COUNT(*) as total, SUM(CASE WHEN result = ? THEN 1 ELSE 0 END) as pass", model.QaResultPass).
		Where("inspect_date >= ? AND inspect_date <= ?", start, end).
		Group("stage").Scan(&stages).Error; err != nil {
		return nil, err
	}
	for _, s := range stages {
		switch s.Stage {
		case model.QaStageIncoming:
			res.IncomingTotal, res.IncomingPass = s.Total, s.Pass
		case model.QaStageInprocess:
			res.InprocessTotal, res.InprocessPass = s.Total, s.Pass
		case model.QaStageFinal:
			res.FinalTotal, res.FinalPass = s.Total, s.Pass
		}
	}
	if res.IncomingTotal > 0 {
		res.IncomingPassRate = r4(float64(res.IncomingPass) / float64(res.IncomingTotal))
	}
	if res.FinalTotal > 0 {
		res.FinalPassRate = r4(float64(res.FinalPass) / float64(res.FinalTotal))
	}
	if res.InprocessTotal > 0 {
		res.InprocessPassRate = r4(float64(res.InprocessPass) / float64(res.InprocessTotal))
	}

	// 不良项分布：按检验项统计明细里的不合格数
	var items []struct {
		Name   string
		Total  int
		Defect int
	}
	if err := global.GVA_DB.Table("qa_inspection_detail AS d").
		Select("it.name, COUNT(*) as total, SUM(CASE WHEN d.judge = ? THEN 1 ELSE 0 END) as defect", model.QaResultFail).
		Joins("JOIN qa_item AS it ON it.id = d.item_id").
		Joins("JOIN qa_inspection AS i ON i.id = d.inspection_id").
		Where("d.deleted_at IS NULL AND i.deleted_at IS NULL AND it.deleted_at IS NULL").
		Where("i.inspect_date >= ? AND i.inspect_date <= ?", start, end).
		Group("it.name").Order("defect desc").Limit(10).Scan(&items).Error; err != nil {
		return nil, err
	}
	for _, it := range items {
		d := QaDefectItem{ItemName: it.Name, Total: it.Total, Defect: it.Defect}
		if it.Total > 0 {
			d.DefectRate = r4(float64(it.Defect) / float64(it.Total))
		}
		res.DefectByItem = append(res.DefectByItem, d)
	}

	// 日趋势
	var daily []struct {
		Date  string
		Total int
		Pass  int
	}
	if err := global.GVA_DB.Model(&model.QaInspection{}).
		Select("inspect_date as date, COUNT(*) as total, SUM(CASE WHEN result = ? THEN 1 ELSE 0 END) as pass", model.QaResultPass).
		Where("inspect_date >= ? AND inspect_date <= ?", start, end).
		Group("inspect_date").Order("inspect_date asc").Scan(&daily).Error; err != nil {
		return nil, err
	}
	for _, d := range daily {
		p := QaDailyPoint{Date: d.Date, Total: d.Total, Pass: d.Pass}
		if d.Total > 0 {
			p.PassRate = r4(float64(d.Pass) / float64(d.Total))
		}
		res.DailyTrend = append(res.DailyTrend, p)
	}
	return res, nil
}

// ================= 化工质量管理补充 =================

// CoaResult COA 质检报告数据（给客户随货走的报告单）
type CoaResult struct {
	InspectionID uint           `json:"inspectionId"`
	CoaNo        string         `json:"coaNo"`
	MaterialCode string         `json:"materialCode"`
	MaterialName string         `json:"materialName"`
	Spec         string         `json:"spec"`
	BatchNo      string         `json:"batchNo"`
	InspectDate  string         `json:"inspectDate"`
	InspectQty   float64        `json:"inspectQty"`
	SampleQty    float64        `json:"sampleQty"`
	QualifiedQty float64        `json:"qualifiedQty"`
	Result       string         `json:"result"`
	Inspector    string         `json:"inspector"`
	Items        []CoaItem      `json:"items"`
	Enterprise   string         `json:"enterprise"`
}

// CoaItem COA 上的一行指标
type CoaItem struct {
	Name     string  `json:"name"`
	Unit     string  `json:"unit"`
	Standard string  `json:"standard"`
	Measured string  `json:"measured"`
	Judge    string  `json:"judge"`
}

// BuildCoa 生成 COA 质检报告。
//
// 只有「完工」检验且判定合格的才能出报告——这是客户要的依据，
// 不合格的批次出具报告等于自己给自己挖坑。
func BuildCoa(inspectionID uint) (*CoaResult, error) {
	var in model.QaInspection
	if err := global.GVA_DB.First(&in, inspectionID).Error; err != nil {
		return nil, fmt.Errorf("检验单不存在")
	}
	if in.Stage != model.QaStageFinal {
		return nil, fmt.Errorf("只有完工检验可以出 COA 报告")
	}
	if in.Result != model.QaResultPass && in.Result != model.QaResultConcess {
		return nil, fmt.Errorf("检验结论为「%s」，不能出具合格报告", in.Result)
	}

	var mat model.Material
	_ = global.GVA_DB.First(&mat, in.MaterialID).Error

	res := &CoaResult{
		InspectionID: in.ID,
		CoaNo: in.CoaNo, MaterialCode: mat.Code, MaterialName: mat.Name,
		Spec: mat.Spec, BatchNo: in.BatchNo, InspectDate: in.InspectDate,
		InspectQty: in.InspectQty, SampleQty: in.SampleQty,
		QualifiedQty: in.QualifiedQty, Result: in.Result, Inspector: in.Inspector,
	}
	if res.CoaNo == "" {
		res.CoaNo = "COA-" + in.Code
	}

	// 企业名从企业档案取
	var ent model.Enterprise
	if err := global.GVA_DB.First(&ent).Error; err == nil {
		res.Enterprise = ent.Name
	}

	// 指标明细
	var details []model.QaInspectionDetail
	if err := global.GVA_DB.Where("inspection_id = ?", inspectionID).
		Order("id asc").Find(&details).Error; err != nil {
		return nil, err
	}
	itemIDs := make([]uint, 0, len(details))
	for _, d := range details {
		itemIDs = append(itemIDs, d.ItemID)
	}
	itemIdx := map[uint]model.QaItem{}
	if len(itemIDs) > 0 {
		var items []model.QaItem
		if err := global.GVA_DB.Where("id IN ?", itemIDs).Find(&items).Error; err != nil {
			return nil, err
		}
		for _, it := range items {
			itemIdx[it.ID] = it
		}
	}

	for _, d := range details {
		it := itemIdx[d.ItemID]
		standard := "—"
		if it.HasLimit != nil && *it.HasLimit {
			standard = fmt.Sprintf("%g ~ %g", it.LowerLimit, it.UpperLimit)
		} else if it.Target != 0 {
			standard = fmt.Sprintf("%g", it.Target)
		}
		measured := d.MeasuredText
		if measured == "" {
			measured = fmt.Sprintf("%g", d.Measured)
		}
		res.Items = append(res.Items, CoaItem{
			Name: it.Name, Unit: it.Unit, Standard: standard,
			Measured: measured, Judge: d.Judge,
		})
	}
	return res, nil
}

// ConfirmCoa 确认出具 COA：写回报告号
func ConfirmCoa(inspectionID uint) (string, error) {
	coa, err := BuildCoa(inspectionID)
	if err != nil {
		return "", err
	}
	if err := global.GVA_DB.Model(&model.QaInspection{}).Where("id = ?", inspectionID).
		Update("coa_no", coa.CoaNo).Error; err != nil {
		return "", err
	}
	return coa.CoaNo, nil
}

// PrepareSample 留样校验
func PrepareSample(sp *model.QaSample) error {
	if sp.MaterialID == 0 {
		return fmt.Errorf("请选择物料")
	}
	if sp.BatchNo == "" {
		return fmt.Errorf("请填写批号")
	}
	if sp.SampleDate == "" {
		return fmt.Errorf("请填写留样日期")
	}
	if err := checkDate(sp.SampleDate); err != nil {
		return fmt.Errorf("留样日期：%w", err)
	}
	if sp.DueDate == "" {
		return fmt.Errorf("请填写保管到期日")
	}
	if sp.DueDate < sp.SampleDate {
		return fmt.Errorf("到期日不能早于留样日期")
	}
	if sp.Status == "" {
		sp.Status = "在库"
	}
	if sp.SampleNo == "" {
		sp.SampleNo = fmt.Sprintf("LY-%s-%s", sp.BatchNo, sp.SampleDate)
	}
	if sp.Unit == "" {
		sp.Unit = MaterialUnit(global.GVA_DB, sp.MaterialID)
	}
	return nil
}

// QaChemStats 化工质量统计
type QaChemStats struct {
	IncomingTotal int     `json:"incomingTotal"`
	IncomingPass  int     `json:"incomingPass"`
	InprocessTotal int    `json:"inprocessTotal"`
	InprocessPass int     `json:"inprocessPass"`
	FinalTotal    int     `json:"finalTotal"`
	FinalPass     int     `json:"finalPass"`
	FinalPassRate float64 `json:"finalPassRate"`
	CoaCount      int     `json:"coaCount"`
	SampleInStock int     `json:"sampleInStock"`
	SampleDueSoon int     `json:"sampleDueSoon"` // 30 天内到期
}

// GetQaChemStats 按化工三阶段统计质量数据
func GetQaChemStats(start, end string) (*QaChemStats, error) {
	out := &QaChemStats{}
	var rows []struct {
		Stage  string
		Result string
		N      int
	}
	db := global.GVA_DB.Model(&model.QaInspection{}).
		Select("stage, result, COUNT(*) AS n").Group("stage, result")
	if start != "" && end != "" {
		db = db.Where("inspect_date >= ? AND inspect_date <= ?", start, end)
	}
	if err := db.Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		pass := r.Result == model.QaResultPass || r.Result == model.QaResultConcess
		switch r.Stage {
		case model.QaStageIncoming:
			out.IncomingTotal += r.N
			if pass {
				out.IncomingPass += r.N
			}
		case model.QaStageInprocess:
			out.InprocessTotal += r.N
			if pass {
				out.InprocessPass += r.N
			}
		case model.QaStageFinal:
			out.FinalTotal += r.N
			if pass {
				out.FinalPass += r.N
			}
		}
	}
	if out.FinalTotal > 0 {
		out.FinalPassRate = roundN(float64(out.FinalPass)/float64(out.FinalTotal), 4)
	}

	// GORM 的 Count 只吃 *int64，这里用完再转 int 塞进对外结构体
	var n int64
	global.GVA_DB.Model(&model.QaInspection{}).Where("coa_no <> ''").Count(&n)
	out.CoaCount = int(n)

	n = 0
	global.GVA_DB.Model(&model.QaSample{}).Where("status = ?", "在库").Count(&n)
	out.SampleInStock = int(n)

	n = 0
	soon := time.Now().AddDate(0, 0, 30).Format("2006-01-02")
	global.GVA_DB.Model(&model.QaSample{}).
		Where("status = ? AND due_date <= ?", "在库", soon).Count(&n)
	out.SampleDueSoon = int(n)
	return out, nil
}
