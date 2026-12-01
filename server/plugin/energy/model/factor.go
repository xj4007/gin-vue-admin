package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// Factor 排放因子 + 折标煤系数，按能源类型 + 生效日期版本化
type Factor struct {
	global.GVA_MODEL
	EnergyType    string  `json:"energyType" form:"energyType" gorm:"column:energy_type;comment:能源类型;size:20;index:idx_factor_energy_date,unique"`
	CO2Factor     float64 `json:"co2Factor" form:"co2Factor" gorm:"column:co2_factor;comment:排放因子;type:decimal(14,6)"`
	CO2Unit       string  `json:"co2Unit" form:"co2Unit" gorm:"column:co2_unit;comment:排放因子单位;size:30"`
	CoalFactor    float64 `json:"coalFactor" form:"coalFactor" gorm:"column:coal_factor;comment:折标煤系数;type:decimal(14,6)"`
	CoalUnit      string  `json:"coalUnit" form:"coalUnit" gorm:"column:coal_unit;comment:折标煤系数单位;size:30"`
	Scope         string  `json:"scope" form:"scope" gorm:"column:scope;comment:排放范围;size:20"`
	Source        string  `json:"source" form:"source" gorm:"column:source;comment:数据来源;size:100"`
	EffectiveDate string  `json:"effectiveDate" form:"effectiveDate" gorm:"column:effective_date;comment:生效日期YYYY-MM-DD;size:10;index:idx_factor_energy_date,unique"`
}

func (Factor) TableName() string { return "ent_factor" }
