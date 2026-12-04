package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// 生产域（MES 基础闭环）：产品主数据 → 生产计划 → 生产工单 → 完工报工
//
// 全部手工录入，不对接 ERP/MES。产品与计划是工单的来源，
// 工单的完成数量由报工累加自动回写，状态随之流转。

// MfgCategory 产品类别
const (
	MfgCategoryProduct  = "成品"
	MfgCategorySemi     = "半成品"
	MfgCategoryMaterial = "原材料"
)

// 生产计划状态
const (
	MfgPlanDraft    = "待下达"
	MfgPlanReleased = "已下达"
	MfgPlanDone     = "已完成"
	MfgPlanCanceled = "已取消"
)

// 生产工单状态
const (
	MfgOrderPending  = "待生产"
	MfgOrderRunning  = "进行中"
	MfgOrderFinished = "已完成"
	MfgOrderClosed   = "已关闭"
)

// 生产工单入库状态。
//
// 由生产入库单审核/弃审自动重算，和领料状态一样不手工维护：
//
//	未入库   ：该工单还没有已审核的生产入库
//	部分入库 ：入库量还没达到应入库量
//	完全入库 ：入库量已达到应入库量
const (
	MfgInboundNone    = "未入库"
	MfgInboundPartial = "部分入库"
	MfgInboundAll     = "完全入库"
)

// MfgInboundStates 全部入库状态
func MfgInboundStates() []string { return []string{MfgInboundNone, MfgInboundPartial, MfgInboundAll} }

// MfgProduct 产品/物料主数据。计划的工单都必须挂在一个产品上，所以它是整个生产域的地基。
type MfgProduct struct {
	global.GVA_MODEL
	Code     string  `json:"code" form:"code" gorm:"column:code;comment:产品编码;size:50;uniqueIndex"`
	Name     string  `json:"name" form:"name" gorm:"column:name;comment:产品名称;size:120"`
	Spec     string  `json:"spec" form:"spec" gorm:"column:spec;comment:规格型号;size:120"`
	Unit     string  `json:"unit" form:"unit" gorm:"column:unit;comment:计量单位;size:20"`
	Category string  `json:"category" form:"category" gorm:"column:category;comment:类别(成品/半成品/原材料);size:20"`
	StdHours float64 `json:"stdHours" form:"stdHours" gorm:"column:std_hours;comment:标准工时h/件;type:decimal(12,4)"`
	Remark   string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgProduct) TableName() string { return "mfg_product" }

// MfgPlan 生产计划
type MfgPlan struct {
	global.GVA_MODEL
	Code      string  `json:"code" form:"code" gorm:"column:code;comment:计划号;size:50;uniqueIndex"`
	ProductID uint    `json:"productId" form:"productId" gorm:"column:product_id;comment:产品ID;index"`
	PlanQty   float64 `json:"planQty" form:"planQty" gorm:"column:plan_qty;comment:计划数量;type:decimal(14,2)"`
	StartDate string  `json:"startDate" form:"startDate" gorm:"column:start_date;comment:计划开始日YYYY-MM-DD;size:10;index"`
	EndDate   string  `json:"endDate" form:"endDate" gorm:"column:end_date;comment:计划完成日YYYY-MM-DD;size:10"`
	DeptID    uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:负责部门ID;index"`
	Status    string  `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;index"`
	Remark    string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgPlan) TableName() string { return "mfg_plan" }

// MfgWorkOrder 生产工单。DoneQty / BadQty 由报工自动累加，不手工编辑。
type MfgWorkOrder struct {
	global.GVA_MODEL
	Code   string `json:"code" form:"code" gorm:"column:code;comment:工单号;size:50;uniqueIndex"`
	PlanID uint   `json:"planId" form:"planId" gorm:"column:plan_id;comment:来源计划ID,0=独立工单;index"`
	// PlanCode 来源计划号（冗余）。列表/单据上直接显示，不依赖计划表还在不在；
	// 由 PlanID 关联 mfg_plan.code 自动回填，来源计划变更时同步更新。
	PlanCode  string  `json:"planCode" form:"planCode" gorm:"column:plan_code;comment:来源计划号(冗余);size:50;index"`
	ProductID uint    `json:"productId" form:"productId" gorm:"column:product_id;comment:产品ID;index"`
	PlanQty   float64 `json:"planQty" form:"planQty" gorm:"column:plan_qty;comment:计划数量;type:decimal(14,2)"`
	DoneQty   float64 `json:"doneQty" form:"doneQty" gorm:"column:done_qty;comment:累计报工数(含不良),由报工回写;type:decimal(14,2)"`
	BadQty    float64 `json:"badQty" form:"badQty" gorm:"column:bad_qty;comment:累计不良数,由报工回写;type:decimal(14,2)"`
	DeviceID  uint    `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:主设备ID;index"`
	DeptID    uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:生产部门ID;index"`
	// Team 班组名称（冗余保留，历史单据和列表直接显示不用再查表）
	Team string `json:"team" form:"team" gorm:"column:team;comment:班组名称(冗余);size:50"`
	// TeamID 关联 mdm_team.id。金蝶口径：班组是主数据选单，不是手填
	TeamID    uint   `json:"teamId" form:"teamId" gorm:"column:team_id;comment:班组ID;index"`
	StartDate string `json:"startDate" form:"startDate" gorm:"column:start_date;comment:开工日YYYY-MM-DD;size:10;index"`
	DueDate   string `json:"dueDate" form:"dueDate" gorm:"column:due_date;comment:交期YYYY-MM-DD;size:10"`
	Status    string `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;index"`
	Remark    string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`

	// 化工批次字段
	BatchNo   string  `json:"batchNo" form:"batchNo" gorm:"column:batch_no;comment:生产批号;size:60;index"`
	BomID     uint    `json:"bomId" form:"bomId" gorm:"column:bom_id;comment:配方ID;index"`
	RouteID   uint    `json:"routeId" form:"routeId" gorm:"column:route_id;comment:工艺路线ID;index"`
	OutputQty float64 `json:"outputQty" form:"outputQty" gorm:"column:output_qty;comment:实际合格产出;type:decimal(14,4)"`
	// YieldRate 收率 = 合格产出 / 投料总量。化工最重要的效率指标。
	YieldRate float64 `json:"yieldRate" form:"yieldRate" gorm:"column:yield_rate;comment:收率0-1;type:decimal(8,4)"`

	// FeedStatus 领料状态，由领料单（投料单）的审核情况回写。
	// 金蝶工单列表上有这个字段，车间靠它一眼看出哪张工单还没领料。
	FeedStatus string `json:"feedStatus" form:"feedStatus" gorm:"column:feed_status;comment:领料状态(未领料/部分领料/已领料);size:20;default:'未领料'"`

	// InboundStatus 入库状态，由生产入库单审核/弃审自动重算。
	// 计划状态是否「已完成」也依赖它：工单都完成入库，计划才自动完成。
	InboundStatus string `json:"inboundStatus" form:"inboundStatus" gorm:"column:inbound_status;comment:入库状态(未入库/部分入库/完全入库);size:20;default:'未入库';index"`
}

func (MfgWorkOrder) TableName() string { return "mfg_work_order" }

// MfgReport 完工报工。一条报工 = 一次产量上报，会累加到工单上。
type MfgReport struct {
	global.GVA_MODEL
	WorkOrderID uint    `json:"workOrderId" form:"workOrderId" gorm:"column:work_order_id;comment:工单ID;index"`
	ReportDate  string  `json:"reportDate" form:"reportDate" gorm:"column:report_date;comment:报工日期YYYY-MM-DD;size:10;index"`
	GoodQty     float64 `json:"goodQty" form:"goodQty" gorm:"column:good_qty;comment:合格数;type:decimal(14,2)"`
	BadQty      float64 `json:"badQty" form:"badQty" gorm:"column:bad_qty;comment:不良数;type:decimal(14,2)"`
	Hours       float64 `json:"hours" form:"hours" gorm:"column:hours;comment:投入工时;type:decimal(12,2)"`
	Operator    string  `json:"operator" form:"operator" gorm:"column:operator;comment:报工人;size:50"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MfgReport) TableName() string { return "mfg_report" }

// MfgReportQty 一条报工的完工总量（含不良），多处复用，避免各算各的
func (r MfgReport) MfgReportQty() float64 { return r.GoodQty + r.BadQty }

// 领料状态。由领料单审核/弃审时按累计实投量重算，不手工维护。
const (
	FeedNone    = "未领料"
	FeedPartial = "部分领料"
	FeedAll     = "已领料"
)

// FeedStates 全部领料状态
func FeedStates() []string { return []string{FeedNone, FeedPartial, FeedAll} }
