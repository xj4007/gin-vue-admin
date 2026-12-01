package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// 运行时长取值来源。顺序即优先级，回退时记录实际用到的那一级。
const (
	RunSourceStatus = "status" // 设备状态流水，最准
	RunSourceReport = "report" // 报工工时，次准
	RunSourceDuty   = "duty"   // 设备日运行小时兜底
	RunSourceNone   = "none"   // 该日无任何依据，能耗按 0 计
)

// DeviceEnergy 设备日能耗计算结果。
//
// 由 service/energy_calc.go 重算落库，而不是每次查询现算，原因有两个：
//  1. 审计要能追溯：三个月后甲方问「A 厂房 3 月电费怎么来的」，要能查到当时每一台设备算了多少
//  2. 状态流水和报工会被改动，历史结果不能跟着变
//
// RunSource 说明这一天的运行小时取自哪一级数据，界面上要显示出来。
type DeviceEnergy struct {
	global.GVA_MODEL
	StatDate   string  `json:"statDate" form:"statDate" gorm:"column:stat_date;comment:日期YYYY-MM-DD;size:10;uniqueIndex:uk_dev_date"`
	DeviceID   uint    `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:设备ID;index;uniqueIndex:uk_dev_date"`
	AreaID     uint    `json:"areaId" form:"areaId" gorm:"column:area_id;comment:区域ID(冗余,便于聚合);index"`
	DeptID     uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:部门ID(冗余,便于聚合);index"`
	EnergyType string  `json:"energyType" form:"energyType" gorm:"column:energy_type;comment:能耗类型;size:20;index"`
	RunHours   float64 `json:"runHours" form:"runHours" gorm:"column:run_hours;comment:有效运行小时;type:decimal(8,2)"`
	RunSource  string  `json:"runSource" form:"runSource" gorm:"column:run_source;comment:运行时长来源status/report/duty/none;size:20"`
	Amount     float64 `json:"amount" form:"amount" gorm:"column:amount;comment:能耗量(原始单位);type:decimal(14,4)"`
	Tce        float64 `json:"tce" form:"tce" gorm:"column:tce;comment:折标煤(tce);type:decimal(14,6)"`
}

func (DeviceEnergy) TableName() string { return "ent_device_energy" }

// areaDensityByType 区域基础负荷功率密度 W/m²。
//
// 依据《建筑照明设计标准》GB 50034 的照明功率密度目标值，并叠加插座/小动力，
// 取偏保守的整数值。为什么必须有这个：办公楼、仓库、实验楼往往一台生产设备都没有，
// 只按设备功率算能耗会是 0，明显不合理。
var areaDensityByType = map[string]float64{
	"生产车间": 6,
	"办公":   10,
	"仓储":   7,
	"实验":   22,
	"动力":   3,
}

// DefaultLoadDensity 按区域类型给默认功率密度，未知类型按办公 10 处理。
func DefaultLoadDensity(areaType string) float64 {
	if v, ok := areaDensityByType[areaType]; ok {
		return v
	}
	return 10
}
