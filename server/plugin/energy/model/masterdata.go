package model

import (
	"encoding/json"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 化工 MES/ERP 主数据。
//
// 命名约定：mdm_ = master data（主数据），
// 字段设计直接对齐甲方现有系统（金蝶/用友系）的习惯，减少他们换系统的阻力：
// 物料编码带着供应商区分（低沸a/k/Z/L/D）、辅助属性是化验员手填的自由文本。

// 物料类别。甲方的编码体系：LQ01=硅油类、LQ03=副产物类、LQ05=高沸类、201=外购原料
const (
	MatCategoryRaw       = "原料"
	MatCategorySemi      = "半成品"
	MatCategoryFinished  = "成品"
	MatCategoryByproduct = "副产品"
	MatCategoryAuxiliary = "辅料"
)

// MaterialCategories 全部物料类别，顺序即下拉顺序
func MaterialCategories() []string {
	return []string{MatCategoryRaw, MatCategorySemi, MatCategoryFinished, MatCategoryByproduct, MatCategoryAuxiliary}
}

// BomInputCategories 配方里可以投料的物料类别。
//
// 原料、辅料、半成品都可以进配方；成品和副产品是产出物，不能当投料。
// 前端「选择物料」弹框按这个清单筛选，后端保存配方明细时也按它校验。
func BomInputCategories() []string {
	return []string{MatCategoryRaw, MatCategoryAuxiliary, MatCategorySemi}
}

// IsBomInputCategory 判断物料类别能不能作为配方投料。
func IsBomInputCategory(category string) bool {
	for _, c := range BomInputCategories() {
		if c == category {
			return true
		}
	}
	return false
}

// Material 物料主数据
//
// 关于「辅助属性」：甲方截图里化验员填的是自由文本，格式五花八门
// （「无色透明液体无机械杂质,//98.83」「灰色油性液体,pH: 1.////7.49」）。
// 硬逼他们改格式会挨骂，所以保留 AuxAttr 自由文本存原样；
// 同时额外开 4 个结构化列（外观/纯度/pH/水分）给化验规范的单据用。
// 自由文本负责「兼容老习惯」，结构化列负责「报表能算」。
type Material struct {
	global.GVA_MODEL
	Code     string `json:"code" form:"code" gorm:"column:code;comment:物料编码;size:50;uniqueIndex"`
	Name     string `json:"name" form:"name" gorm:"column:name;comment:物料名称;size:120"`
	Category string `json:"category" form:"category" gorm:"column:category;comment:物料类别;size:20;index"`
	// MaterialRole 父项/子项/双向。对齐金蝶：父项是被生产出来的，子项是被消耗的。
	// 它和 MaterialLink 配合，构成物料主数据层面的父子结构（配方管的是带配比的版本化 BOM）。
	MaterialRole string `json:"materialRole" form:"materialRole" gorm:"column:material_role;comment:物料角色(父项/子项/双向);size:10;default:'父项'"`
	Spec         string `json:"spec" form:"spec" gorm:"column:spec;comment:规格型号;size:120"`
	// Unit 单位名称，保留中文便于单据直接显示（"吨"）
	Unit string `json:"unit" form:"unit" gorm:"column:unit;comment:基本单位名称;size:20"`
	// UnitCode 关联 mdm_unit.code（如 TON）。换算、统计都用它，Unit 只负责显示。
	UnitCode   string `json:"unitCode" form:"unitCode" gorm:"column:unit_code;comment:计量单位编码;size:50;index"`
	SupplierID uint   `json:"supplierId" form:"supplierId" gorm:"column:supplier_id;comment:默认供应商;index"`

	// 辅助属性（化验指标）
	AuxAttr    string  `json:"auxAttr" form:"auxAttr" gorm:"column:aux_attr;comment:辅助属性(自由文本);size:500"`
	Appearance string  `json:"appearance" form:"appearance" gorm:"column:appearance;comment:外观;size:200"`
	Purity     float64 `json:"purity" form:"purity" gorm:"column:purity;comment:纯度%;type:decimal(8,3)"`
	Ph         float64 `json:"ph" form:"ph" gorm:"column:ph;comment:pH值;type:decimal(6,3)"`
	Moisture   float64 `json:"moisture" form:"moisture" gorm:"column:moisture;comment:水分%;type:decimal(8,3)"`

	// 库存策略
	SafetyStock      float64 `json:"safetyStock" form:"safetyStock" gorm:"column:safety_stock;comment:安全库存;type:decimal(14,4)"`
	DefaultWarehouse uint    `json:"defaultWarehouse" form:"defaultWarehouse" gorm:"column:default_warehouse;comment:默认仓库ID;index"`
	BatchManaged     bool    `json:"batchManaged" form:"batchManaged" gorm:"column:batch_managed;comment:是否批次管理;default:true"`
	ShelfLifeDays    int     `json:"shelfLifeDays" form:"shelfLifeDays" gorm:"column:shelf_life_days;comment:保质期天数;default:0"`
	Status           string  `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;default:'启用'"`
	Remark           string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Material) TableName() string { return "mdm_material" }

// MaterialSupplier 物料-供应商关系。
// 甲方同一物料按供应商给不同编码（低沸a/k/Z/L/D），这里记录「供应商那边叫什么」。
type MaterialSupplier struct {
	global.GVA_MODEL
	MaterialID   uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:物料ID;index"`
	SupplierID   uint    `json:"supplierId" form:"supplierId" gorm:"column:supplier_id;comment:供应商ID;index"`
	SupplierCode string  `json:"supplierCode" form:"supplierCode" gorm:"column:supplier_code;comment:供应商物料编码;size:50"`
	SupplierName string  `json:"supplierName" form:"supplierName" gorm:"column:supplier_name;comment:供应商物料名称;size:120"`
	Price        float64 `json:"price" form:"price" gorm:"column:price;comment:最近采购单价;type:decimal(14,4)"`
	IsDefault    bool    `json:"isDefault" form:"isDefault" gorm:"column:is_default;comment:是否默认供应商"`
	Remark       string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MaterialSupplier) TableName() string { return "mdm_material_supplier" }

// Supplier 供应商
type Supplier struct {
	global.GVA_MODEL
	Code      string `json:"code" form:"code" gorm:"column:code;comment:供应商编码;size:50;uniqueIndex"`
	Name      string `json:"name" form:"name" gorm:"column:name;comment:供应商名称;size:160"`
	ShortName string `json:"shortName" form:"shortName" gorm:"column:short_name;comment:简称;size:60"`
	Contact   string `json:"contact" form:"contact" gorm:"column:contact;comment:联系人;size:50"`
	Phone     string `json:"phone" form:"phone" gorm:"column:phone;comment:联系电话;size:30"`
	Address   string `json:"address" form:"address" gorm:"column:address;comment:地址;size:255"`
	TaxNo     string `json:"taxNo" form:"taxNo" gorm:"column:tax_no;comment:税号;size:50"`
	Status    string `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;default:'启用'"`
	Remark    string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Supplier) TableName() string { return "mdm_supplier" }

// Customer 客户
type Customer struct {
	global.GVA_MODEL
	Code      string `json:"code" form:"code" gorm:"column:code;comment:客户编码;size:50;uniqueIndex"`
	Name      string `json:"name" form:"name" gorm:"column:name;comment:客户名称;size:160"`
	ShortName string `json:"shortName" form:"shortName" gorm:"column:short_name;comment:简称;size:60"`
	Contact   string `json:"contact" form:"contact" gorm:"column:contact;comment:联系人;size:50"`
	Phone     string `json:"phone" form:"phone" gorm:"column:phone;comment:联系电话;size:30"`
	Address   string `json:"address" form:"address" gorm:"column:address;comment:地址;size:255"`
	TaxNo     string `json:"taxNo" form:"taxNo" gorm:"column:tax_no;comment:税号;size:50"`
	Status    string `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;default:'启用'"`
	Remark    string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Customer) TableName() string { return "mdm_customer" }

// 仓库类型
const (
	WarehouseRaw      = "原料仓"
	WarehouseFinished = "成品仓"
	WarehouseSemi     = "半成品仓"
	WarehouseAux      = "辅料仓"
)

// Warehouse 仓库
type Warehouse struct {
	global.GVA_MODEL
	Code   string `json:"code" form:"code" gorm:"column:code;comment:仓库编码;size:50;uniqueIndex"`
	Name   string `json:"name" form:"name" gorm:"column:name;comment:仓库名称;size:100"`
	Type   string `json:"type" form:"type" gorm:"column:type;comment:仓库类型;size:20"`
	DeptID uint   `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:所属部门;index"`
	Remark string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Warehouse) TableName() string { return "mdm_warehouse" }

// 仓位类型：化工的仓位往往是罐
const (
	LocationShelf = "货架"
	LocationTank  = "罐区"
	LocationArea  = "堆场"
)

// Location 仓位。
// 甲方的仓位是「高沸物罐I」这种罐，不是货架，所以要带容量和当前液位。
type Location struct {
	global.GVA_MODEL
	Code        string  `json:"code" form:"code" gorm:"column:code;comment:仓位编码;size:50;uniqueIndex"`
	Name        string  `json:"name" form:"name" gorm:"column:name;comment:仓位名称;size:100"`
	WarehouseID uint    `json:"warehouseId" form:"warehouseId" gorm:"column:warehouse_id;comment:所属仓库;index"`
	Type        string  `json:"type" form:"type" gorm:"column:type;comment:仓位类型(货架/罐区/堆场);size:20"`
	CapacityM3  float64 `json:"capacityM3" form:"capacityM3" gorm:"column:capacity_m3;comment:容量m3;type:decimal(12,3)"`
	CurrentM3   float64 `json:"currentM3" form:"currentM3" gorm:"column:current_m3;comment:当前液位m3(人工录入);type:decimal(12,3)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Location) TableName() string { return "mdm_location" }

// Bom 配方头。
// 化工的 BOM 叫配方：一份产出 + 若干投料配比（原料/辅料/半成品）。
// 产出物可以是成品或半成品。
type Bom struct {
	global.GVA_MODEL
	Code       string  `json:"code" form:"code" gorm:"column:code;comment:配方编码;size:50;uniqueIndex"`
	Name       string  `json:"name" form:"name" gorm:"column:name;comment:配方名称;size:120"`
	MaterialID uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:产出物料ID;index"`
	Version    string  `json:"version" form:"version" gorm:"column:version;comment:版本;size:20;default:'V1'"`
	OutputQty  float64 `json:"outputQty" form:"outputQty" gorm:"column:output_qty;comment:标准产出量;type:decimal(14,4)"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Status     string  `json:"status" form:"status" gorm:"column:status;comment:状态(启用/停用);size:20;default:'启用'"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Bom) TableName() string { return "mdm_bom" }

// BomLine 配方行：一种投料物料（原料/辅料/半成品）+ 配比
type BomLine struct {
	global.GVA_MODEL
	BomID      uint    `json:"bomId" form:"bomId" gorm:"column:bom_id;comment:配方ID;index"`
	MaterialID uint    `json:"materialId" form:"materialId" gorm:"column:material_id;comment:投料物料ID;index"`
	Qty        float64 `json:"qty" form:"qty" gorm:"column:qty;comment:配比用量;type:decimal(14,4)"`
	Unit       string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	LossRate   float64 `json:"lossRate" form:"lossRate" gorm:"column:loss_rate;comment:损耗率0-1;type:decimal(6,4)"`
	Seq        int     `json:"seq" form:"seq" gorm:"column:seq;comment:投料顺序;default:1"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (BomLine) TableName() string { return "mdm_bom_line" }

// Route 工艺路线头。
// 化工的工艺是一串工序：投料→升温→反应→精馏→冷却→出料。
type Route struct {
	global.GVA_MODEL
	Code       string `json:"code" form:"code" gorm:"column:code;comment:工艺编码;size:50;uniqueIndex"`
	Name       string `json:"name" form:"name" gorm:"column:name;comment:工艺名称;size:120"`
	MaterialID uint   `json:"materialId" form:"materialId" gorm:"column:material_id;comment:适用物料ID;index"`
	Version    string `json:"version" form:"version" gorm:"column:version;comment:版本;size:20;default:'V1'"`
	Status     string `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;default:'启用'"`
	Remark     string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Route) TableName() string { return "mdm_route" }

// RouteParameter 将工艺参数按原文保存，兼容旧客户端提交的 JSON 数字。
type RouteParameter string

func (p *RouteParameter) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		var number json.Number
		if err := json.Unmarshal(data, &number); err != nil {
			return err
		}
		text = number.String()
	}
	*p = RouteParameter(text)
	return nil
}

const (
	RouteParameterMaxLength = 120

	// DeviceClassDictType 是「系统管理 → 字典管理 → 设备分类」的类型。
	// 设备台账的「设备分类」和工艺路线工序步骤共用这一份字典。
	DeviceClassDictType = "device_class"
	// LegacyRouteDeviceClassDictType 是旧版本工序步骤专用的字典类型，仅用于启动时迁移。
	LegacyRouteDeviceClassDictType = "route_device_class"
)

// RouteStep 工序步骤。
// 参数是工艺卡上的说明，可记录单值、区间、单位和文字。
type RouteStep struct {
	global.GVA_MODEL
	RouteID     uint           `json:"routeId" form:"routeId" gorm:"column:route_id;comment:工艺ID;index"`
	Seq         int            `json:"seq" form:"seq" gorm:"column:seq;comment:工序顺序"`
	StepName    string         `json:"stepName" form:"stepName" gorm:"column:step_name;comment:工序名称;size:80"`
	DeviceClass string         `json:"deviceClass" form:"deviceClass" gorm:"column:device_class;comment:设备分类;size:40"`
	StdHours    RouteParameter `json:"stdHours" form:"stdHours" gorm:"column:std_hours;comment:标准时长;size:120"`
	Temperature RouteParameter `json:"temperature" form:"temperature" gorm:"column:temperature;comment:工艺温度;size:120"`
	Pressure    RouteParameter `json:"pressure" form:"pressure" gorm:"column:pressure;comment:工艺压力;size:120"`
	Description string         `json:"description" form:"description" gorm:"column:description;comment:操作说明;size:500"`
}

func (RouteStep) TableName() string { return "mdm_route_step" }

// DeviceClasses 是「设备分类」字典的初始选项（化工设备分类）。
func DeviceClasses() []string {
	return []string{"反应釜", "精馏塔", "储罐", "换热器", "泵", "压缩机", "冷凝器", "过滤器", "包装机", "其他"}
}
