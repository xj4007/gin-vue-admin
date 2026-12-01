package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// 生产管理（化工批次）。
//
// 化工和离散制造的根本区别：一次投料一个大罐，出来的是「一批」，
// 批号 LQ0012607013-B 跟着这批货从生产到入库到销售。
// 所以生产订单必须带批号，投料要按配方算，产出要算收率。

// MfgFeeding 投料单。
// 审核时按行扣减原料库存，是化工成本「料」的那一块。
type MfgFeeding struct {
	global.GVA_MODEL
	DocFields `gorm:"embedded"`
	OrderID   uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:生产订单ID;index"`
	BatchNo   string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:生产批号;size:60;index"`
	DeviceID  uint    `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:生产设备;index"`
	DeptID    uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:车间;index"`
	FeedDate  string  `json:"feedDate" form:"feedDate" gorm:"column:feed_date;comment:投料日期;size:10"`
	Operator  string  `json:"operator" form:"operator" gorm:"column:operator;comment:投料人;size:50"`
	OutputQty float64 `json:"outputQty" form:"outputQty" gorm:"column:output_qty;comment:计划产出量;type:decimal(14,4)"`
	Remark    string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (MfgFeeding) TableName() string           { return "mfg_feeding" }
func (f *MfgFeeding) DocFieldsPtr() *DocFields { return &f.DocFields }

// MfgFeedingLine 投料行。
// TheoryQty 是按配方算出来的理论用量，ActualQty 是实际投的，
// 两者差得多说明工艺不稳或计量有问题，这是化工最关心的偏差。
type MfgFeedingLine struct {
	global.GVA_MODEL
	FeedingID   uint    `json:"feedingId" form:"feedingId" gorm:"column:feeding_id;comment:投料单ID;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:原料ID;index"`
	TheoryQty   float64 `json:"theoryQty" form:"theoryQty" gorm:"column:theory_qty;comment:理论用量(配方算);type:decimal(14,4)"`
	ActualQty   float64 `json:"actualQty" form:"actualQty" gorm:"column:actual_qty;comment:实际投料量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:原料批号(追溯用);size:60"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgFeedingLine) TableName() string { return "mfg_feeding_line" }

// MfgRequisition 领料单。
//
// 领料和投料是两件事，甲方现场分开走两张单。领料单是车间凭工单到仓库领料，
// 审核只登记实领量、回写工单领料状态；投料单是班组把料投进反应釜，审核时按行扣减原料库存。
// 所以领料单不扣库存——库存是投料单扣的，两张单都扣同一批料会扣两遍。
type MfgRequisition struct {
	global.GVA_MODEL
	DocFields `gorm:"embedded"`
	OrderID   uint   `json:"orderId" form:"orderId" gorm:"column:order_id;comment:生产工单ID;index"`
	BatchNo   string `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:生产批号;size:60;index"`
	ReqDate   string `json:"reqDate" form:"reqDate" gorm:"column:req_date;comment:领料日期;size:10;index"`
	Operator  string `json:"operator" form:"operator" gorm:"column:operator;comment:领料人;size:50"`
	Remark    string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (MfgRequisition) TableName() string           { return "mfg_requisition" }
func (r *MfgRequisition) DocFieldsPtr() *DocFields { return &r.DocFields }

// MfgRequisitionLine 领料行。PlanQty 是按配方算的理论领用量，Qty 是实领量。
type MfgRequisitionLine struct {
	global.GVA_MODEL
	RequisitionID uint    `json:"requisitionId" form:"requisitionId" gorm:"column:requisition_id;comment:领料单ID;index"`
	MaterialID    uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:原料ID;index"`
	PlanQty       float64 `json:"planQty" form:"planQty" gorm:"column:plan_qty;comment:理论用量(配方算);type:decimal(14,4)"`
	Qty           float64 `json:"qty" form:"qty" gorm:"column:qty;comment:实领数量;type:decimal(14,4)"`
	Unit          string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	WarehouseID   uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:来源仓库ID;index"`
	LocationID    uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:来源仓位ID;index"`
	BatchNo       string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:原料批号(追溯用);size:60"`
	Remark        string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgRequisitionLine) TableName() string { return "mfg_requisition_line" }

// MfgInbound 生产入库单。
// 审核时按行增加成品库存，这就是甲方截图里的「生产入库单列表」。
type MfgInbound struct {
	global.GVA_MODEL
	DocFields   `gorm:"embedded"`
	OrderID     uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:生产订单ID;index"`
	FeedingID   uint    `json:"feedingId" form:"feedingId" gorm:"column:feeding_id;comment:来源投料单;index"`
	InboundDate string  `json:"inboundDate" form:"inboundDate" gorm:"column:inbound_date;comment:入库日期;size:10"`
	DeptID      uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:车间;index"`
	Keeper      string  `json:"keeper" form:"keeper" gorm:"column:keeper;comment:保管员;size:50"`
	TotalQty    float64 `json:"totalQty" form:"totalQty" gorm:"column:total_qty;comment:合计数量;type:decimal(14,4)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (MfgInbound) TableName() string           { return "mfg_inbound" }
func (b *MfgInbound) DocFieldsPtr() *DocFields { return &b.DocFields }

// MfgInboundLine 生产入库行
type MfgInboundLine struct {
	global.GVA_MODEL
	InboundID   uint    `json:"inboundId" form:"inboundId" gorm:"column:inbound_id;comment:入库单ID;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:成品ID;index"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:入库数量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60;index"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index"`
	// 仓库/仓位只在单据上手填展示，甲方不做仓储；过账用成品默认仓库/仓位兜底
	WarehouseName string `json:"warehouseName" form:"warehouseName" gorm:"column:warehouse_name;comment:仓库(手填);size:60"`
	LocationName  string `json:"locationName" form:"locationName" gorm:"column:location_name;comment:仓位(手填);size:60"`
	AuxAttr     string  `json:"auxAttr" form:"auxAttr" gorm:"column:aux_attr;comment:辅助属性;size:500"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgInboundLine) TableName() string { return "mfg_inbound_line" }

// MfgByproduct 联副产品登记。
// 一套装置同时出精制硅油和硅油C/D，副产品也要入库、也要分摊成本。
type MfgByproduct struct {
	global.GVA_MODEL
	OrderID    uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:生产订单ID;index"`
	MaterialID uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:副产品ID;index"`
	Qty        float64 `json:"qty" form:"qty" gorm:"column:qty;comment:数量;type:decimal(14,4)"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	BatchNo    string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60"`
	ShareRatio float64 `json:"shareRatio" form:"shareRatio" gorm:"column:share_ratio;comment:成本分摊系数;type:decimal(8,4)"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgByproduct) TableName() string { return "mfg_byproduct" }

// ---- 销售 ----

// SalOrder 销售订单
type SalOrder struct {
	global.GVA_MODEL
	DocFields   `gorm:"embedded"`
	CustomerID  uint    `json:"customerId" form:"customerId" gorm:"column:customer_id;comment:客户ID;index"`
	SalDeptID   uint    `json:"salDeptId" form:"salDeptId" gorm:"column:sal_dept_id;comment:销售部门;index"`
	Salesman    string  `json:"salesman" form:"salesman" gorm:"column:salesman;comment:业务员;size:50"`
	OrderDate   string  `json:"orderDate" form:"orderDate" gorm:"column:order_date;comment:订单日期;size:10"`
	DeliveryWay string  `json:"deliveryWay" form:"deliveryWay" gorm:"column:delivery_way;comment:交货方式;size:20"`
	ContractNo  string  `json:"contractNo" form:"contractNo" gorm:"column:contract_no;comment:销售合同号;size:60"`
	TotalQty    float64 `json:"totalQty" form:"totalQty" gorm:"column:total_qty;comment:合计数量;type:decimal(14,4)"`
	TotalAmount float64 `json:"totalAmount" form:"totalAmount" gorm:"column:total_amount;comment:合计金额;type:decimal(16,2)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (SalOrder) TableName() string           { return "sal_order" }
func (o *SalOrder) DocFieldsPtr() *DocFields { return &o.DocFields }

// SalOrderLine 销售订单行
type SalOrderLine struct {
	global.GVA_MODEL
	OrderID    uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:订单ID;index"`
	MaterialID uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty        float64 `json:"qty" form:"qty" gorm:"column:qty;comment:数量;type:decimal(14,4)"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Price      float64 `json:"price" form:"price" gorm:"column:price;comment:单价;type:decimal(14,4)"`
	Amount     float64 `json:"amount" form:"amount" gorm:"column:amount;comment:金额;type:decimal(16,2)"`
	ShippedQty float64 `json:"shippedQty" form:"shippedQty" gorm:"column:shipped_qty;comment:已发货量;type:decimal(14,4)"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (SalOrderLine) TableName() string { return "sal_order_line" }

// SalDeliveryNotice 发货通知单
type SalDeliveryNotice struct {
	global.GVA_MODEL
	DocFields   `gorm:"embedded"`
	CustomerID  uint   `json:"customerId" form:"customerId" gorm:"column:customer_id;comment:客户ID;index"`
	OrderID     uint   `json:"orderId" form:"orderId" gorm:"column:order_id;comment:来源销售订单;index"`
	NoticeDate  string `json:"noticeDate" form:"noticeDate" gorm:"column:notice_date;comment:通知日期;size:10"`
	DeliverDate string `json:"deliverDate" form:"deliverDate" gorm:"column:deliver_date;comment:要求发货日;size:10"`
	Logistics   string `json:"logistics" form:"logistics" gorm:"column:logistics;comment:物流公司;size:120"`
	Address     string `json:"address" form:"address" gorm:"column:address;comment:收货地址;size:255"`
	Remark      string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (SalDeliveryNotice) TableName() string           { return "sal_delivery_notice" }
func (n *SalDeliveryNotice) DocFieldsPtr() *DocFields { return &n.DocFields }

// SalDeliveryNoticeLine 发货通知单行
type SalDeliveryNoticeLine struct {
	global.GVA_MODEL
	NoticeID   uint    `json:"noticeId" form:"noticeId" gorm:"column:notice_id;comment:通知单ID;index"`
	MaterialID uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty        float64 `json:"qty" form:"qty" gorm:"column:qty;comment:通知数量;type:decimal(14,4)"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	BatchNo    string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:指定批号;size:60"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (SalDeliveryNoticeLine) TableName() string { return "sal_delivery_notice_line" }

// SalOutbound 销售出库单
type SalOutbound struct {
	global.GVA_MODEL
	DocFields  `gorm:"embedded"`
	CustomerID uint    `json:"customerId" form:"customerId" gorm:"column:customer_id;comment:客户ID;index"`
	NoticeID   uint    `json:"noticeId" form:"noticeId" gorm:"column:notice_id;comment:来源发货通知单;index"`
	OrderID    uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:来源销售订单;index"`
	OutDate    string  `json:"outDate" form:"outDate" gorm:"column:out_date;comment:出库日期;size:10"`
	Keeper     string  `json:"keeper" form:"keeper" gorm:"column:keeper;comment:仓管员;size:50"`
	VehicleNo  string  `json:"vehicleNo" form:"vehicleNo" gorm:"column:vehicle_no;comment:车牌号;size:20"`
	Logistics  string  `json:"logistics" form:"logistics" gorm:"column:logistics;comment:物流公司;size:120"`
	TotalQty   float64 `json:"totalQty" form:"totalQty" gorm:"column:total_qty;comment:合计数量;type:decimal(14,4)"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (SalOutbound) TableName() string           { return "sal_outbound" }
func (o *SalOutbound) DocFieldsPtr() *DocFields { return &o.DocFields }

// SalOutboundLine 销售出库行
type SalOutboundLine struct {
	global.GVA_MODEL
	OutboundID  uint    `json:"outboundId" form:"outboundId" gorm:"column:outbound_id;comment:出库单ID;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:出库数量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60;index"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index"`
	Price       float64 `json:"price" form:"price" gorm:"column:price;comment:单价;type:decimal(14,4)"`
	Amount      float64 `json:"amount" form:"amount" gorm:"column:amount;comment:金额;type:decimal(16,2)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (SalOutboundLine) TableName() string { return "sal_outbound_line" }

// SalReturn 销售退货单
type SalReturn struct {
	global.GVA_MODEL
	DocFields  `gorm:"embedded"`
	CustomerID uint   `json:"customerId" form:"customerId" gorm:"column:customer_id;comment:客户ID;index"`
	OutboundID uint   `json:"outboundId" form:"outboundId" gorm:"column:outbound_id;comment:来源出库单;index"`
	ReturnDate string `json:"returnDate" form:"returnDate" gorm:"column:return_date;comment:退货日期;size:10"`
	Reason     string `json:"reason" form:"reason" gorm:"column:reason;comment:退货原因;size:255"`
	Remark     string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (SalReturn) TableName() string           { return "sal_return" }
func (r *SalReturn) DocFieldsPtr() *DocFields { return &r.DocFields }

// SalReturnLine 销售退货行
type SalReturnLine struct {
	global.GVA_MODEL
	ReturnID    uint    `json:"returnId" form:"returnId" gorm:"column:return_id;comment:退货单ID;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:退回数量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (SalReturnLine) TableName() string { return "sal_return_line" }

// ---- 批次成本 ----

// BatchCost 批次成本核算结果。
//
// 化工的核心问题：这批低沸物花多少钱买、耗多少蒸汽电、出了多少合格硅油，
// 单位成本多少。这张表把「料 + 工 + 费」攒在一起，也是能源模块挂进成本的落点。
type BatchCost struct {
	global.GVA_MODEL
	OrderID      uint    `json:"orderId" form:"orderId" gorm:"column:order_id;comment:生产订单ID;index"`
	BatchNo      string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:生产批号;size:60;index"`
	MaterialID   uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:产出物料;index"`
	OutputQty    float64 `json:"outputQty" form:"outputQty" gorm:"column:output_qty;comment:合格产出量;type:decimal(14,4)"`
	Unit         string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	MaterialCost float64 `json:"materialCost" form:"materialCost" gorm:"column:material_cost;comment:原料成本;type:decimal(16,2)"`
	EnergyCost   float64 `json:"energyCost" form:"energyCost" gorm:"column:energy_cost;comment:能源成本;type:decimal(16,2)"`
	LaborCost    float64 `json:"laborCost" form:"laborCost" gorm:"column:labor_cost;comment:人工成本;type:decimal(16,2)"`
	TotalCost    float64 `json:"totalCost" form:"totalCost" gorm:"column:total_cost;comment:总成本;type:decimal(16,2)"`
	UnitCost     float64 `json:"unitCost" form:"unitCost" gorm:"column:unit_cost;comment:单位成本;type:decimal(14,4)"`
	CalcDate     string  `json:"calcDate" form:"calcDate" gorm:"column:calc_date;comment:核算日期;size:10"`
	Remark       string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (BatchCost) TableName() string { return "cost_batch" }

// MfgReturn 生产退料单。
//
// 场景：领料领多了（配方算 117 吨实际只需 110 吨），剩下的退回仓库。
// 审核时库存增加，同时冲减该工单的领料量——所以它会影响领料状态回到「部分领料」。
type MfgReturn struct {
	global.GVA_MODEL
	DocFields   `gorm:"embedded"`
	OrderID     uint   `json:"orderId" form:"orderId" gorm:"column:order_id;comment:生产工单ID;index"`
	BatchNo     string `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:生产批号;size:60;index"`
	FeedingID   uint   `json:"feedingId" form:"feedingId" gorm:"column:feeding_id;comment:来源领料单;index"`
	ReturnDate  string `json:"returnDate" form:"returnDate" gorm:"column:return_date;comment:退料日期;size:10"`
	DeptID      uint   `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:车间;index"`
	Operator    string `json:"operator" form:"operator" gorm:"column:operator;comment:退料人;size:50"`
	Reason      string `json:"reason" form:"reason" gorm:"column:reason;comment:退料原因;size:255"`
	TotalQty    float64 `json:"totalQty" form:"totalQty" gorm:"column:total_qty;comment:合计数量;type:decimal(14,4)"`
	Remark      string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:500"`
}

func (MfgReturn) TableName() string          { return "mfg_return" }
func (r *MfgReturn) DocFieldsPtr() *DocFields { return &r.DocFields }

// MfgReturnLine 生产退料行
type MfgReturnLine struct {
	global.GVA_MODEL
	ReturnID    uint    `json:"returnId" form:"returnId" gorm:"column:return_id;comment:退料单ID;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:退料数量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:退回仓库;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:退回仓位;index"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:原料批号;size:60"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgReturnLine) TableName() string { return "mfg_return_line" }
