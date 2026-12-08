package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// 设备域：状态流水 → 维保 → 维修 → 预测性维护规则
//
// 设备状态只由人工切换（见 Device.Status），维修单不会自动改设备状态。
// 状态流水是驾驶舱算「运开率 / 故障时长」的唯一数据源，所以每次切换都必须写一条。

// 设备状态
const (
	DevStatusRunning = "运行"
	DevStatusIdle    = "待机"
	DevStatusFault   = "故障"
	DevStatusRepair  = "维保"
	DevStatusStopped = "停用"
)

// DevStatuses 全部设备状态，顺序即下拉顺序
func DevStatuses() []string {
	return []string{DevStatusRunning, DevStatusIdle, DevStatusFault, DevStatusRepair, DevStatusStopped}
}

// 维保计划状态
const (
	MaintPending = "待执行"
	MaintDone    = "已执行"
	MaintSkipped = "已跳过"
)

// 维修单状态
const (
	RepairPending = "待处理"
	RepairRunning = "维修中"
	RepairFixed   = "已修复"
	RepairClosed  = "已关闭"
)

// 预测性维护规则类型（都不需要传感器，是规则提醒而不是真预测）
const (
	PredictByCycle  = "按周期"   // 距上次维保超过 N 天
	PredictByFaults = "按故障次数" // 近 N 天内故障次数达到阈值
	PredictByIdle   = "按运行时长" // 累计运行天数达到阈值（用状态流水估）
)

// DevStatusLog 设备状态流水。一条记录表示「某时刻把设备切到了某状态」。
type DevStatusLog struct {
	global.GVA_MODEL
	DeviceID   uint   `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:设备ID;index"`
	FromStatus string `json:"fromStatus" form:"fromStatus" gorm:"column:from_status;comment:原状态;size:20"`
	ToStatus   string `json:"toStatus" form:"toStatus" gorm:"column:to_status;comment:新状态;size:20;index"`
	ChangedAt  string `json:"changedAt" form:"changedAt" gorm:"column:changed_at;comment:切换时间YYYY-MM-DD HH:mm:ss;size:19;index"`
	Operator   string `json:"operator" form:"operator" gorm:"column:operator;comment:操作人;size:50"`
	Remark     string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (DevStatusLog) TableName() string { return "dev_status_log" }

// DevMaintainPlan 维保计划。按周期（天）循环，NextDate 由系统算出来。
type DevMaintainPlan struct {
	global.GVA_MODEL
	Code      string `json:"code" form:"code" gorm:"column:code;comment:计划号;size:50;uniqueIndex"`
	Name      string `json:"name" form:"name" gorm:"column:name;comment:计划名称;size:120"`
	DeviceID  uint   `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:设备ID;index"`
	DeptID    uint   `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:车间/部门ID;index"`
	CycleDays int    `json:"cycleDays" form:"cycleDays" gorm:"column:cycle_days;comment:维保周期(天);default:0"`
	LastDate  string `json:"lastDate" form:"lastDate" gorm:"column:last_date;comment:上次执行日期YYYY-MM-DD;size:10"`
	NextDate  string `json:"nextDate" form:"nextDate" gorm:"column:next_date;comment:下次到期日期YYYY-MM-DD;size:10;index"`
	Owner     string `json:"owner" form:"owner" gorm:"column:owner;comment:负责人;size:50"`
	Content   string `json:"content" form:"content" gorm:"column:content;comment:保养内容;size:500"`
	Status    string `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;index"`
	Remark    string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (DevMaintainPlan) TableName() string { return "dev_maintain_plan" }

// DevMaintainRecord 维保执行记录。执行后会把计划的 LastDate/NextDate 往前推一个周期。
//
// Cost 用指针而不是 float64：NULL 表示「没填费用」，0 表示「填了 0 元」，
// 两者语义不同（列表上空值显示「-」，0 显示 0），非指针扫出来都是 0 分不清。
type DevMaintainRecord struct {
	global.GVA_MODEL
	PlanID      uint     `json:"planId" form:"planId" gorm:"column:plan_id;comment:计划ID;index"`
	DeviceID    uint     `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:设备ID;index"`
	ExecuteDate string   `json:"executeDate" form:"executeDate" gorm:"column:execute_date;comment:执行日期YYYY-MM-DD;size:10;index"`
	Executor    string   `json:"executor" form:"executor" gorm:"column:executor;comment:执行人;size:50"`
	Result      string   `json:"result" form:"result" gorm:"column:result;comment:执行结果;size:20"`
	Cost        *float64 `json:"cost" form:"cost" gorm:"column:cost;comment:费用元,空=未填;type:decimal(12,2)"`
	Content     string   `json:"content" form:"content" gorm:"column:content;comment:实际保养内容;size:500"`
	Remark      string   `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (DevMaintainRecord) TableName() string { return "dev_maintain_record" }

// DevRepairOrder 设备维修单
type DevRepairOrder struct {
	global.GVA_MODEL
	Code        string  `json:"code" form:"code" gorm:"column:code;comment:维修单号;size:50;uniqueIndex"`
	DeviceID    uint    `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:设备ID;index"`
	ReportAt    string  `json:"reportAt" form:"reportAt" gorm:"column:report_at;comment:报修时间YYYY-MM-DD HH:mm;size:16"`
	Reporter    string  `json:"reporter" form:"reporter" gorm:"column:reporter;comment:报修人;size:50"`
	FaultType   string  `json:"faultType" form:"faultType" gorm:"column:fault_type;comment:故障类别;size:50"`
	FaultDesc   string  `json:"faultDesc" form:"faultDesc" gorm:"column:fault_desc;comment:故障现象;size:500"`
	FaultCause  string  `json:"faultCause" form:"faultCause" gorm:"column:fault_cause;comment:故障原因;size:500"`
	Solution    string  `json:"solution" form:"solution" gorm:"column:solution;comment:处理措施;size:500"`
	Repairer    string  `json:"repairer" form:"repairer" gorm:"column:repairer;comment:维修人;size:50"`
	FixedAt     string  `json:"fixedAt" form:"fixedAt" gorm:"column:fixed_at;comment:修复时间YYYY-MM-DD HH:mm;size:16"`
	DownMinutes int     `json:"downMinutes" form:"downMinutes" gorm:"column:down_minutes;comment:停机时长(分钟);default:0"`
	Cost        float64 `json:"cost" form:"cost" gorm:"column:cost;comment:维修费用元;type:decimal(12,2)"`
	Status      string  `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;index"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (DevRepairOrder) TableName() string { return "dev_repair_order" }

// DevPredictRule 预测性维护规则。
// 不是机器学习预测，是基于「周期 / 故障次数 / 累计运行」的规则提醒，产出待办清单。
type DevPredictRule struct {
	global.GVA_MODEL
	Name       string `json:"name" form:"name" gorm:"column:name;comment:规则名称;size:120"`
	RuleType   string `json:"ruleType" form:"ruleType" gorm:"column:rule_type;comment:规则类型(按周期/按故障次数/按运行时长);size:20"`
	DeviceType string `json:"deviceType" form:"deviceType" gorm:"column:device_type;comment:适用设备类型,空=全部;size:50"`
	DeviceID   uint   `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:只针对某台设备,0=按类型;index"`
	Threshold  int    `json:"threshold" form:"threshold" gorm:"column:threshold;comment:阈值(天/次);default:0"`
	WindowDays int    `json:"windowDays" form:"windowDays" gorm:"column:window_days;comment:统计窗口天数(按故障次数时用);default:0"`
	Level      string `json:"level" form:"level" gorm:"column:level;comment:提醒级别;size:10"`
	Enabled    *bool  `json:"enabled" form:"enabled" gorm:"column:enabled;comment:是否启用;default:true"`
	Advice     string `json:"advice" form:"advice" gorm:"column:advice;comment:建议措施;size:500"`
	Remark     string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (DevPredictRule) TableName() string { return "dev_predict_rule" }

// DevCheckItem 维保检查项主数据。
// 维保计划从这里选择检查项，计划里保存一份快照，避免主数据后续改动影响历史计划。
type DevCheckItem struct {
	global.GVA_MODEL
	Name     string `json:"name" form:"name" gorm:"column:name;comment:检查项名称;size:120"`
	Standard string `json:"standard" form:"standard" gorm:"column:standard_value;comment:标准值/参考标准;size:200"`
	Unit     string `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Remark   string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (DevCheckItem) TableName() string { return "dev_check_item" }

// DevMaintainPlanItem 维保计划里的检查项明细（主数据的快照）。
type DevMaintainPlanItem struct {
	global.GVA_MODEL
	PlanID      uint   `json:"planId" form:"planId" gorm:"column:plan_id;comment:维保计划ID;index"`
	CheckItemID uint   `json:"checkItemId" form:"checkItemId" gorm:"column:check_item_id;comment:检查项ID;index"`
	Name        string `json:"name" form:"name" gorm:"column:name;comment:检查项名称;size:120"`
	Standard    string `json:"standard" form:"standard" gorm:"column:standard_value;comment:标准值/参考标准;size:200"`
	Unit        string `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Remark      string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
	Sort        int    `json:"sort" form:"sort" gorm:"column:sort;comment:排序;default:0"`
}

func (DevMaintainPlanItem) TableName() string { return "dev_maintain_plan_item" }

// DevMaintainRecordItem 实际维保时每个检查项的录入结果。
type DevMaintainRecordItem struct {
	global.GVA_MODEL
	RecordID    uint   `json:"recordId" form:"recordId" gorm:"column:record_id;comment:维保记录ID;index"`
	PlanItemID  uint   `json:"planItemId" form:"planItemId" gorm:"column:plan_item_id;comment:计划检查项ID;index"`
	CheckItemID uint   `json:"checkItemId" form:"checkItemId" gorm:"column:check_item_id;comment:检查项ID;index"`
	Name        string `json:"name" form:"name" gorm:"column:name;comment:检查项名称;size:120"`
	Standard    string `json:"standard" form:"standard" gorm:"column:standard_value;comment:标准值/参考标准;size:200"`
	Unit        string `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	ActualValue string `json:"actualValue" form:"actualValue" gorm:"column:actual_value;comment:实际值;size:200"`
	Qualified   string `json:"qualified" form:"qualified" gorm:"column:qualified;comment:是否合格(合格/不合格);size:20"`
	Remark      string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
	Sort        int    `json:"sort" form:"sort" gorm:"column:sort;comment:排序;default:0"`
}

func (DevMaintainRecordItem) TableName() string { return "dev_maintain_record_item" }
