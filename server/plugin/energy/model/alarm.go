package model

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// AlarmRule 提醒规则
type AlarmRule struct {
	global.GVA_MODEL
	Name           string  `json:"name" form:"name" gorm:"column:name;comment:规则名称;size:100"`
	RuleType       string  `json:"ruleType" form:"ruleType" gorm:"column:rule_type;comment:规则类型(用能超标/碳排超标/设备异常);size:20;index"`
	EnergyType     string  `json:"energyType" form:"energyType" gorm:"column:energy_type;comment:能源类型(用能超标时有效);size:20"`
	StatCycle      string  `json:"statCycle" form:"statCycle" gorm:"column:stat_cycle;comment:统计周期(日/月/年);size:10"`
	ThresholdType  string  `json:"thresholdType" form:"thresholdType" gorm:"column:threshold_type;comment:阈值类型(上限/下限);size:10"`
	ThresholdValue float64 `json:"thresholdValue" form:"thresholdValue" gorm:"column:threshold_value;comment:阈值;type:decimal(14,4)"`
	Unit           string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Level          string  `json:"level" form:"level" gorm:"column:level;comment:提醒级别;size:10"`
	Enabled        *bool   `json:"enabled" form:"enabled" gorm:"column:enabled;comment:是否启用;default:true"`
	NotifyUsers    string  `json:"notifyUsers" form:"notifyUsers" gorm:"column:notify_users;comment:通知人sys_users.id逗号分隔;size:255"`
	Remark         string  `json:"remark" form:"remark" gorm:"column:remark;comment:说明;size:255"`
}

func (AlarmRule) TableName() string { return "ent_alarm_rule" }

// AlarmRecord 提醒记录（规则字段做快照，规则改动不影响历史）
type AlarmRecord struct {
	global.GVA_MODEL
	RuleID         uint       `json:"ruleId" form:"ruleId" gorm:"column:rule_id;comment:规则ID;index"`
	RuleName       string     `json:"ruleName" form:"ruleName" gorm:"column:rule_name;comment:规则名称快照;size:100"`
	AlarmType      string     `json:"alarmType" form:"alarmType" gorm:"column:alarm_type;comment:提醒类型快照;size:20;index"`
	Level          string     `json:"level" form:"level" gorm:"column:level;comment:提醒级别快照;size:10"`
	PeriodDesc     string     `json:"periodDesc" form:"periodDesc" gorm:"column:period_desc;comment:触发周期描述;size:50;index"`
	ActualValue    float64    `json:"actualValue" form:"actualValue" gorm:"column:actual_value;comment:实际值;type:decimal(14,4)"`
	ThresholdValue float64    `json:"thresholdValue" form:"thresholdValue" gorm:"column:threshold_value;comment:阈值快照;type:decimal(14,4)"`
	Unit           string     `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	TriggeredAt    time.Time  `json:"triggeredAt" form:"triggeredAt" gorm:"column:triggered_at;comment:触发时间"`
	Status         string     `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;index"`
	HandleBy       string     `json:"handleBy" form:"handleBy" gorm:"column:handle_by;comment:处理人;size:50"`
	HandleAt       *time.Time `json:"handleAt" form:"handleAt" gorm:"column:handle_at;comment:处理时间"`
	HandleRemark   string     `json:"handleRemark" form:"handleRemark" gorm:"column:handle_remark;comment:处理说明;size:255"`
}

func (AlarmRecord) TableName() string { return "ent_alarm_record" }
