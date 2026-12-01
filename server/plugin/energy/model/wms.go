package model

import (
	"math"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 库存流水方向
const (
	StockIn  = "入库"
	StockOut = "出库"
)

// 流水业务类型。和库存流水一起看就知道货是怎么动起来的。
const (
	StockBizPurIn     = "采购入库"
	StockBizPurReturn = "采购退货"
	StockBizMfgIn     = "生产入库"
	StockBizFeeding   = "生产领料"
	StockBizReturn    = "生产退料"
	StockBizSalOut    = "销售出库"
	StockBizSalReturn = "销售退货"
	StockBizTransfer  = "调拨"
	StockBizCheck     = "盘点调整"
	StockBizInit      = "期初库存"
)

// Stock 库存台账。
//
// 唯一键是「物料 + 仓库 + 仓位 + 批号」：化工必须按批次管，
// 同一个物料不同批次的化验指标不同，混在一起就没法追溯。
// 同罐混批的情况靠仓位区分——一个罐一批是常态，混批才需要拆仓位。
type Stock struct {
	global.GVA_MODEL
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index;uniqueIndex:uk_stock"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index;uniqueIndex:uk_stock"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index;uniqueIndex:uk_stock"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60;uniqueIndex:uk_stock"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:库存数量;type:decimal(16,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	AvgCost     float64 `json:"avgCost" form:"avgCost" gorm:"column:avg_cost;comment:移动平均单价;type:decimal(14,4)"`
	AuxAttr     string  `json:"auxAttr" form:"auxAttr" gorm:"column:aux_attr;comment:批次辅助属性;size:500"`
	ProduceDate string  `json:"produceDate" form:"produceDate" gorm:"column:produce_date;comment:生产日期;size:10"`
	ExpireDate  string  `json:"expireDate" form:"expireDate" gorm:"column:expire_date;comment:有效期至;size:10"`
}

func (Stock) TableName() string { return "wms_stock" }

// StockLog 库存流水。
//
// 只增不改：任何库存变动都留下一条不可变的记录，
// 甲方问「这批高沸物什么时候进的、用到哪去了」时，靠这张表回答。
type StockLog struct {
	global.GVA_MODEL
	BizType     string  `json:"bizType" form:"bizType" gorm:"column:biz_type;comment:业务类型;size:30;index"`
	Direction   string  `json:"direction" form:"direction" gorm:"column:direction;comment:方向(入库/出库);size:10"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:仓库ID;index"`
	LocationID  uint    `json:"locationId" form:"locationId" gorm:"column:location_id;comment:仓位ID;index"`
	BatchNo     string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:批号;size:60;index"`
	Qty         float64 `json:"qty" form:"qty" gorm:"column:qty;comment:变动数量(正数);type:decimal(16,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	SourceType  string  `json:"sourceType" form:"sourceType" gorm:"column:source_type;comment:来源单据类型;size:30"`
	SourceID    uint    `json:"sourceId" form:"sourceId" gorm:"column:source_id;comment:来源单据ID"`
	SourceCode  string  `json:"sourceCode" form:"sourceCode" gorm:"column:source_code;comment:来源单据号;size:50;index"`
	Operator    string  `json:"operator" form:"operator" gorm:"column:operator;comment:操作人;size:50"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (StockLog) TableName() string { return "wms_stock_log" }

// Weighbridge 过磅单。
//
// 磅差 = 净重 - 实收。化工散装液体靠磅单结算，磅差超阈值要人工确认，
// 所以这里存毛重/皮重/净重三个数，不自己算，让磅单和账能对上。
type Weighbridge struct {
	global.GVA_MODEL
	WeighNo     string  `json:"weighNo" form:"weighNo" gorm:"column:weigh_no;comment:磅单号;size:50;index"`
	WeighDate   string  `json:"weighDate" form:"weighDate" gorm:"column:weigh_date;comment:过磅日期;size:10"`
	SupplierID  uint    `json:"supplierId" form:"supplierId" gorm:"column:supplier_id;comment:供应商;index"`
	MaterialID  uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料;index"`
	VehicleNo   string  `json:"vehicleNo" form:"vehicleNo" gorm:"column:vehicle_no;comment:车牌号;size:20"`
	GrossWeight float64 `json:"grossWeight" form:"grossWeight" gorm:"column:gross_weight;comment:毛重kg;type:decimal(14,2)"`
	TareWeight  float64 `json:"tareWeight" form:"tareWeight" gorm:"column:tare_weight;comment:皮重kg;type:decimal(14,2)"`
	NetWeight   float64 `json:"netWeight" form:"netWeight" gorm:"column:net_weight;comment:净重kg;type:decimal(14,2)"`
	Received    float64 `json:"received" form:"received" gorm:"column:received;comment:实收数量(吨);type:decimal(14,4)"`
	Diff        float64 `json:"diff" form:"diff" gorm:"column:diff;comment:磅差(吨);type:decimal(14,4)"`
	Operator    string  `json:"operator" form:"operator" gorm:"column:operator;comment:过磅员;size:50"`
	InboundID   uint    `json:"inboundId" form:"inboundId" gorm:"column:inbound_id;comment:关联入库单;index"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Weighbridge) TableName() string { return "wms_weighbridge" }

// CalculateDiff 算磅差：净重(kg) 换算成吨后减实收。保留 4 位避免浮点噪声。
func (w *Weighbridge) CalculateDiff() {
	// 用 math.Round 而不是 +0.5 取整：磅差可能为负，+0.5 会把负值舍错方向
	w.Diff = math.Round((w.NetWeight/1000-w.Received)*10000) / 10000
}
