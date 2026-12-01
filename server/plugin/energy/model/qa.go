package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// 质量域：检验项主数据 → 检验单（来料/完工）→ 检验明细 → SPC 分析
//
// 来料检验与完工检验共用一张表，用 Stage 区分：前者填供应商，后者填工单号，
// 字段是并集。这样明细、判定、SPC 的数据源都只有一份。

// 检验阶段。化工比离散制造多一道「中控」：反应过程中要从釜里取样测指标，
// 不合格要立刻调整工艺，不能等成品出来才发现。
const (
	QaStageIncoming  = "来料" // 原料到货检验
	QaStageInprocess = "过程" // 车间过程取样（报工检 / 工序检）
	QaStageFinal     = "成品" // 成品入库检验
)

// QaStages 全部阶段，顺序即下拉顺序
func QaStages() []string { return []string{QaStageIncoming, QaStageInprocess, QaStageFinal} }

// 检验项类型。外观这类只能看不能算的指标，结构化存成文本，
// 参与不了 SPC 但可以判定合格/不合格。
const (
	QaItemNumeric = "数值"
	QaItemText    = "外观"
)

// QaItemTypes 全部检验项类型
func QaItemTypes() []string { return []string{QaItemNumeric, QaItemText} }

// 检验结论
const (
	QaResultPass    = "合格"
	QaResultFail    = "不合格"
	QaResultConcess = "让步接收"
)

// QaItem 检验项（产品特性）主数据。
// 没有上下限的检验项只能人工判定，不参与 SPC 的规格能力计算。
type QaItem struct {
	global.GVA_MODEL
	Code string `json:"code" form:"code" gorm:"column:code;comment:检验项编码;size:50;uniqueIndex"`
	Name string `json:"name" form:"name" gorm:"column:name;comment:特性名称;size:120"`
	// MaterialID 指向物料主数据（化工口径）。保留 ProductID 兼容旧的离散制造数据。
	MaterialID uint `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID,0=通用;index"`
	ProductID  uint `json:"productId" form:"productId" gorm:"column:product_id;comment:产品ID(旧口径);index"`
	// ItemType 数值型参与 SPC，外观型只做合格判定
	ItemType   string  `json:"itemType" form:"itemType" gorm:"column:item_type;comment:指标类型(数值/外观);size:20;default:'数值'"`
	Stage      string  `json:"stage" form:"stage" gorm:"column:stage;comment:适用阶段(来料/完工);size:20;index"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Target     float64 `json:"target" form:"target" gorm:"column:target;comment:标准值;type:decimal(14,4)"`
	LowerLimit float64 `json:"lowerLimit" form:"lowerLimit" gorm:"column:lower_limit;comment:规格下限LSL;type:decimal(14,4)"`
	UpperLimit float64 `json:"upperLimit" form:"upperLimit" gorm:"column:upper_limit;comment:规格上限USL;type:decimal(14,4)"`
	HasLimit   *bool   `json:"hasLimit" form:"hasLimit" gorm:"column:has_limit;comment:是否有规格上下限;default:true"`
	Method     string  `json:"method" form:"method" gorm:"column:method;comment:检验方式(测量/目检/试装);size:50"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (QaItem) TableName() string { return "qa_item" }

// QaInspection 检验单。来料检验填 Supplier，完工检验填 WorkOrderID。
type QaInspection struct {
	global.GVA_MODEL
	Code        string `json:"code" form:"code" gorm:"column:code;comment:检验单号;size:50;uniqueIndex"`
	Stage       string `json:"stage" form:"stage" gorm:"column:stage;comment:阶段(来料/完工);size:20;index"`
	MaterialID  uint   `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	ProductID   uint   `json:"productId" form:"productId" gorm:"column:product_id;comment:产品ID(旧口径);index"`
	BatchNo     string `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批次号;size:60;index"`
	Supplier    string `json:"supplier" form:"supplier" gorm:"column:supplier;comment:供应商(来料);size:120"`
	WorkOrderID uint   `json:"workOrderId" form:"workOrderId" gorm:"column:work_order_id;comment:关联工单(完工);index"`
	// PurOrderID / ReportID 三个阶段的关联单据各不相同：
	// 来料 ← 采购订单，过程 ← 报工单，成品 ← 生产工单（WorkOrderID）。
	PurOrderID uint `json:"purOrderId" form:"purOrderId" gorm:"column:pur_order_id;comment:关联采购订单(来料);index"`
	// PurOrderNo 采购订单号（来料检验手工填写）。最终客户可能没有系统采购订单，
	// 所以不能强制从下拉里选 ID，保留一个可读的单号字段。
	PurOrderNo   string  `json:"purOrderNo" form:"purOrderNo" gorm:"column:pur_order_no;comment:采购订单号(手填);size:60;index"`
	ReportID     uint    `json:"reportId" form:"reportId" gorm:"column:report_id;comment:关联报工单(过程);index"`
	InspectDate  string  `json:"inspectDate" form:"inspectDate" gorm:"column:inspect_date;comment:检验日期YYYY-MM-DD;size:10;index"`
	InspectQty   float64 `json:"inspectQty" form:"inspectQty" gorm:"column:inspect_qty;comment:送检数量;type:decimal(14,2)"`
	SampleQty    float64 `json:"sampleQty" form:"sampleQty" gorm:"column:sample_qty;comment:抽检数量;type:decimal(14,2)"`
	QualifiedQty float64 `json:"qualifiedQty" form:"qualifiedQty" gorm:"column:qualified_qty;comment:合格数量;type:decimal(14,2)"`
	Result       string  `json:"result" form:"result" gorm:"column:result;comment:检验结论;size:20;index"`
	Inspector    string  `json:"inspector" form:"inspector" gorm:"column:inspector;comment:检验员;size:50"`
	// CoaNo 质检报告单号。成品检验合格后生成，发给客户随货走。
	CoaNo  string `json:"coaNo" form:"coaNo" gorm:"column:coa_no;comment:COA质检报告号;size:60;index"`
	Remark string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (QaInspection) TableName() string { return "qa_inspection" }

// QaInspectionDetail 检验明细。SPC 的实测值全部来自这里，一条 = 一个样本。
type QaInspectionDetail struct {
	global.GVA_MODEL
	InspectionID uint    `json:"inspectionId" form:"inspectionId" gorm:"column:inspection_id;comment:检验单ID;index"`
	ItemID       uint    `json:"itemId" form:"itemId" gorm:"column:item_id;comment:检验项ID;index"`
	Measured     float64 `json:"measured" form:"measured" gorm:"column:measured;comment:实测值(数值型);type:decimal(14,4)"`
	// MeasuredText 外观类指标的实测描述，如「浅黄色透明液体，无机械杂质」
	MeasuredText string `json:"measuredText" form:"measuredText" gorm:"column:measured_text;comment:实测描述(外观型);size:300"`
	Judge        string `json:"judge" form:"judge" gorm:"column:judge;comment:判定(合格/不合格);size:20"`
	Remark       string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (QaInspectionDetail) TableName() string { return "qa_inspection_detail" }

// QaInspectionLine 来料检验的物料行。
//
// 来料检验对应一张采购订单，订单里有几个物料就带出几行，
// 每行记自己的送检数/合格数（检验项结果仍是整张单一份，挂在 QaInspectionDetail）。
type QaInspectionLine struct {
	global.GVA_MODEL
	InspectionID uint    `json:"inspectionId" form:"inspectionId" gorm:"column:inspection_id;comment:检验单ID;index"`
	MaterialID   uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Code         string  `json:"code" form:"code" gorm:"column:code;comment:物料编码;size:50"`
	Name         string  `json:"name" form:"name" gorm:"column:name;comment:物料名称;size:120"`
	Category     string  `json:"category" form:"category" gorm:"column:category;comment:物料类别;size:20"`
	Spec         string  `json:"spec" form:"spec" gorm:"column:spec;comment:规格型号;size:120"`
	Unit         string  `json:"unit" form:"unit" gorm:"column:unit;comment:计量单位;size:20"`
	BatchNo      string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批次号;size:60"`
	InspectQty   float64 `json:"inspectQty" form:"inspectQty" gorm:"column:inspect_qty;comment:送检数量;type:decimal(14,2)"`
	QualifiedQty float64 `json:"qualifiedQty" form:"qualifiedQty" gorm:"column:qualified_qty;comment:合格数量;type:decimal(14,2)"`
	Remark       string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (QaInspectionLine) TableName() string { return "qa_inspection_line" }

// QaSample 留样记录。
//
// 化工必须留样：客户投诉或质量追溯时，要能拿当时的样品复检。
// 留样有保管期限，到期就销毁，所以这里有 DueDate 和 Status。
type QaSample struct {
	global.GVA_MODEL
	SampleNo     string  `json:"sampleNo" form:"sampleNo" gorm:"column:sample_no;comment:留样编号;size:60;index"`
	InspectionID uint    `json:"inspectionId" form:"inspectionId" gorm:"column:inspection_id;comment:来源检验单;index"`
	MaterialID   uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	BatchNo      string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60;index"`
	SampleDate   string  `json:"sampleDate" form:"sampleDate" gorm:"column:sample_date;comment:留样日期;size:10"`
	DueDate      string  `json:"dueDate" form:"dueDate" gorm:"column:due_date;comment:保管到期日;size:10"`
	Qty          float64 `json:"qty" form:"qty" gorm:"column:qty;comment:留样量;type:decimal(12,4)"`
	Unit         string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Location     string  `json:"location" form:"location" gorm:"column:location;comment:留样柜位置;size:100"`
	Status       string  `json:"status" form:"status" gorm:"column:status;comment:状态(在库/已销毁);size:20;default:'在库'"`
	Remark       string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (QaSample) TableName() string { return "qa_sample" }
