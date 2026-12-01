package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// 单据状态。三态足够：ERP 里的「已审核」就是能过账的那一态。
const (
	DocPending = "待审核"
	DocAudited = "已审核"
	DocVoided  = "已作废"
)

// DocStates 全部单据状态，顺序即下拉顺序
func DocStates() []string {
	return []string{DocPending, DocAudited, DocVoided}
}

// DocFields 所有单据头的公共字段。
//
// 用内嵌结构体而不是给每张表重复写 code/status，是因为：
//   - 单据号的生成逻辑、审核/弃审的状态判断都是完全一样的，没必要每张表抄一遍
//   - 泛型单据模块只需要认这一个结构，不用为每张表写一套存取方法
//
// GORM 用 embedded 展开成同表的列，JSON 也自动平铺，前端看到的还是扁平字段。
type DocFields struct {
	Code   string `json:"code" gorm:"column:code;comment:单据号;size:50;index"`
	Status string `json:"status" gorm:"column:status;comment:单据状态;size:20;default:'待审核';index"`
}

// DocHeader 单据头契约。一张表要能被通用单据模块管理，只需实现这一个方法。
type DocHeader interface {
	DocFieldsPtr() *DocFields
}

// DocLineBase 明细行的公共字段。
// BillID 指向表头的 ID，具体列名由各表自己定（order_id / inbound_id …）。
type DocLineBase struct {
	BillID uint `json:"billId" gorm:"column:bill_id;comment:表头ID;index"`
}

// ---- 采购 ----

// PurOrder 采购订单
type PurOrder struct {
	global.GVA_MODEL
	DocFields   `gorm:"embedded"`
	SupplierID  uint    `json:"supplierId" form:"supplierId" gorm:"column:supplier_id;comment:供应商ID;index"`
	PurDeptID   uint    `json:"purDeptId" form:"purDeptId" gorm:"column:pur_dept_id;comment:采购部门;index"`
	Buyer       string  `json:"buyer" form:"buyer" gorm:"column:buyer;comment:采购员;size:50"`
	OrderDate   string  `json:"orderDate" form:"orderDate" gorm:"column:order_date;comment:订单日期;size:10"`
	DeliveryWay string  `json:"deliveryWay" form:"deliveryWay" gorm:"column:delivery_way;comment:交货方式;size:20"`
	ContractNo  string  `json:"contractNo" form:"contractNo" gorm:"column:contract_no;comment:采购合同编号;size:60"`
	ProjectDept uint    `json:"projectDept" form:"projectDept" gorm:"column:project_dept;comment:项目部门;index"`
	Freight     float64 `json:"freight" form:"freight" gorm:"column:freight;comment:采购运费;type:decimal(14,2)"`
	Logistics   string  `json:"logistics" form:"logistics" gorm:"column:logistics;comment:物流公司;size:120"`
	TotalQty    float64 `json:"totalQty" form:"totalQty" gorm:"column:total_qty;comment:合计数量;type:decimal(14,4)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (PurOrder) TableName() string           { return "pur_order" }
func (o *PurOrder) DocFieldsPtr() *DocFields { return &o.DocFields }

// PurOrderLine 采购订单行
type PurOrderLine struct {
	global.GVA_MODEL
	OrderID    uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:订单ID;index"`
	MaterialID uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty        float64 `json:"qty" form:"qty" gorm:"column:qty;comment:数量;type:decimal(14,4)"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Price      float64 `json:"price" form:"price" gorm:"column:price;comment:单价;type:decimal(14,4)"`
	Amount     float64 `json:"amount" form:"amount" gorm:"column:amount;comment:金额;type:decimal(16,2)"`
	ArrivedQty float64 `json:"arrivedQty" form:"arrivedQty" gorm:"column:arrived_qty;comment:已收货量;type:decimal(14,4)"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (PurOrderLine) TableName() string { return "pur_order_line" }

// PurReceiptNotice 收料通知单（到货通知，待检）
type PurReceiptNotice struct {
	global.GVA_MODEL
	DocFields   `gorm:"embedded"`
	SupplierID  uint   `json:"supplierId" form:"supplierId" gorm:"column:supplier_id;comment:供应商ID;index"`
	OrderID     uint   `json:"orderId" form:"orderId" gorm:"column:order_id;comment:来源采购订单;index"`
	ReceiveDept uint   `json:"receiveDept" form:"receiveDept" gorm:"column:receive_dept;comment:收料部门;index"`
	Keeper      string `json:"keeper" form:"keeper" gorm:"column:keeper;comment:仓管员;size:50"`
	NoticeDate  string `json:"noticeDate" form:"noticeDate" gorm:"column:notice_date;comment:到货日期;size:10"`
	ContractNo  string `json:"contractNo" form:"contractNo" gorm:"column:contract_no;comment:采购合同编号;size:60"`
	Logistics   string `json:"logistics" form:"logistics" gorm:"column:logistics;comment:物流公司;size:120"`
	Remark      string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (PurReceiptNotice) TableName() string           { return "pur_receipt_notice" }
func (n *PurReceiptNotice) DocFieldsPtr() *DocFields { return &n.DocFields }

// PurReceiptNoticeLine 收料通知单行
type PurReceiptNoticeLine struct {
	global.GVA_MODEL
	NoticeID   uint    `json:"noticeId" form:"noticeId" gorm:"column:notice_id;comment:通知单ID;index"`
	MaterialID uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty        float64 `json:"qty" form:"qty" gorm:"column:qty;comment:到货数量;type:decimal(14,4)"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (PurReceiptNoticeLine) TableName() string { return "pur_receipt_notice_line" }

// PurInbound 采购入库单
//
// 甲方的两个数量字段必须都留：实收数量（账上记的）和过磅数量（磅单读的）。
// 两者不一致就是磅差，财务要查。
type PurInbound struct {
	global.GVA_MODEL
	DocFields   `gorm:"embedded"`
	SupplierID  uint    `json:"supplierId" form:"supplierId" gorm:"column:supplier_id;comment:供应商ID;index"`
	NoticeID    uint    `json:"noticeId" form:"noticeId" gorm:"column:notice_id;comment:来源收料通知单;index"`
	OrderID     uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:来源采购订单;index"`
	InboundType string  `json:"inboundType" form:"inboundType" gorm:"column:inbound_type;comment:单据类型;size:30"`
	InboundDate string  `json:"inboundDate" form:"inboundDate" gorm:"column:inbound_date;comment:入库日期;size:10"`
	PurDeptID   uint    `json:"purDeptId" form:"purDeptId" gorm:"column:pur_dept_id;comment:采购部门;index"`
	ReceiveDept uint    `json:"receiveDept" form:"receiveDept" gorm:"column:receive_dept;comment:收料部门;index"`
	Keeper      string  `json:"keeper" form:"keeper" gorm:"column:keeper;comment:仓管员;size:50"`
	ContractNo  string  `json:"contractNo" form:"contractNo" gorm:"column:contract_no;comment:采购合同编号;size:60"`
	DeliveryWay string  `json:"deliveryWay" form:"deliveryWay" gorm:"column:delivery_way;comment:交货方式;size:20"`
	Freight     float64 `json:"freight" form:"freight" gorm:"column:freight;comment:采购运费;type:decimal(14,2)"`
	Logistics   string  `json:"logistics" form:"logistics" gorm:"column:logistics;comment:物流公司;size:120"`
	TotalQty    float64 `json:"totalQty" form:"totalQty" gorm:"column:total_qty;comment:合计数量;type:decimal(14,4)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (PurInbound) TableName() string           { return "pur_inbound" }
func (b *PurInbound) DocFieldsPtr() *DocFields { return &b.DocFields }

// PurInboundLine 采购入库单行
type PurInboundLine struct {
	global.GVA_MODEL
	InboundID   uint    `json:"inboundId" form:"inboundId" gorm:"column:inbound_id;comment:入库单ID;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:实收数量;type:decimal(14,4)"`
	WeighQty    float64 `json:"weighQty" form:"weighQty" gorm:"column:weigh_qty;comment:过磅数量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index"`
	AuxAttr     string  `json:"auxAttr" form:"auxAttr" gorm:"column:aux_attr;comment:辅助属性;size:500"`
	Price       float64 `json:"price" form:"price" gorm:"column:price;comment:单价;type:decimal(14,4)"`
	Amount      float64 `json:"amount" form:"amount" gorm:"column:amount;comment:金额;type:decimal(16,2)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (PurInboundLine) TableName() string { return "pur_inbound_line" }

// PurReturn 采购退货单
type PurReturn struct {
	global.GVA_MODEL
	DocFields  `gorm:"embedded"`
	SupplierID uint   `json:"supplierId" form:"supplierId" gorm:"column:supplier_id;comment:供应商ID;index"`
	InboundID  uint   `json:"inboundId" form:"inboundId" gorm:"column:inbound_id;comment:来源入库单;index"`
	ReturnDate string `json:"returnDate" form:"returnDate" gorm:"column:return_date;comment:退货日期;size:10"`
	Reason     string `json:"reason" form:"reason" gorm:"column:reason;comment:退货原因;size:255"`
	Remark     string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (PurReturn) TableName() string           { return "pur_return" }
func (r *PurReturn) DocFieldsPtr() *DocFields { return &r.DocFields }

// PurReturnLine 采购退货单行
type PurReturnLine struct {
	global.GVA_MODEL
	ReturnID    uint    `json:"returnId" form:"returnId" gorm:"column:return_id;comment:退货单ID;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:数量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (PurReturnLine) TableName() string { return "pur_return_line" }
