package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// EnergyDaily 能源每日用量。
// dept_id / area_id / device_id 全为 0 表示全厂合计，这是当前默认数据形态；
// 非 0 表示已按真实维度录入，统计时该能源类型改用真实数据而不再分摊。
type EnergyDaily struct {
	global.GVA_MODEL
	StatDate    string  `json:"statDate" form:"statDate" gorm:"column:stat_date;comment:日期YYYY-MM-DD;size:10;index:idx_daily_date_energy"`
	EnergyType  string  `json:"energyType" form:"energyType" gorm:"column:energy_type;comment:能源类型;size:20;index:idx_daily_date_energy"`
	UsageAmount float64 `json:"usageAmount" form:"usageAmount" gorm:"column:usage_amount;comment:用量;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	DeptID      uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:部门ID,0=全厂;index"`
	AreaID      uint    `json:"areaId" form:"areaId" gorm:"column:area_id;comment:区域ID,0=全厂;index"`
	DeviceID    uint    `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:设备ID,0=全厂;index"`
	DataSource  string  `json:"dataSource" form:"dataSource" gorm:"column:data_source;comment:数据来源(手工/Excel/采集);size:20"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (EnergyDaily) TableName() string { return "ent_energy_daily" }

// PvDevice 光伏设备
type PvDevice struct {
	global.GVA_MODEL
	Code       string  `json:"code" form:"code" gorm:"column:code;comment:设备编号;size:50;uniqueIndex"`
	Name       string  `json:"name" form:"name" gorm:"column:name;comment:设备名称;size:100"`
	DeviceType string  `json:"deviceType" form:"deviceType" gorm:"column:device_type;comment:设备类型;size:50"`
	Capacity   float64 `json:"capacity" form:"capacity" gorm:"column:capacity;comment:装机容量kW;type:decimal(12,2)"`
	AreaID     uint    `json:"areaId" form:"areaId" gorm:"column:area_id;comment:所属区域ID(3D屋顶挂载);index"`
	Remark     string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (PvDevice) TableName() string { return "ent_pv_device" }

// PvDaily 光伏每日发电量
type PvDaily struct {
	global.GVA_MODEL
	StatDate     string  `json:"statDate" form:"statDate" gorm:"column:stat_date;comment:日期YYYY-MM-DD;size:10;index"`
	PvDeviceID   uint    `json:"pvDeviceId" form:"pvDeviceId" gorm:"column:pv_device_id;comment:光伏设备ID,0=全场合计;index"`
	Generation   float64 `json:"generation" form:"generation" gorm:"column:generation;comment:发电量kWh;type:decimal(14,4)"`
	SelfUse      float64 `json:"selfUse" form:"selfUse" gorm:"column:self_use;comment:自发自用kWh;type:decimal(14,4)"`
	ExportAmount float64 `json:"exportAmount" form:"exportAmount" gorm:"column:export_amount;comment:余电上网kWh;type:decimal(14,4)"`
	Remark       string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (PvDaily) TableName() string { return "ent_pv_daily" }
