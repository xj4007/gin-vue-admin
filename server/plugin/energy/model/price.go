package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// EnergyPrice 能源价格方案
type EnergyPrice struct {
	global.GVA_MODEL
	Code          string  `json:"code" form:"code" gorm:"column:code;comment:方案编号;size:50;uniqueIndex"`
	Name          string  `json:"name" form:"name" gorm:"column:name;comment:方案名称;size:100"`
	EnergyType    string  `json:"energyType" form:"energyType" gorm:"column:energy_type;comment:能源类型;size:20;index"`
	PriceType     string  `json:"priceType" form:"priceType" gorm:"column:price_type;comment:价格类型(单一费率/复费率);size:20"`
	Price         float64 `json:"price" form:"price" gorm:"column:price;comment:单价(单一费率时有效);type:decimal(12,4)"`
	Unit          string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	EffectiveDate string  `json:"effectiveDate" form:"effectiveDate" gorm:"column:effective_date;comment:生效日期YYYY-MM-DD;size:10;index"`
}

func (EnergyPrice) TableName() string { return "ent_energy_price" }

// PricePeriod 复费率的时段价格
type PricePeriod struct {
	global.GVA_MODEL
	PriceID    uint    `json:"priceId" form:"priceId" gorm:"column:price_id;comment:价格方案ID;index"`
	PeriodType string  `json:"periodType" form:"periodType" gorm:"column:period_type;comment:时段类型(尖峰/高峰/平段/谷段);size:20"`
	StartTime  string  `json:"startTime" form:"startTime" gorm:"column:start_time;comment:开始时间HH:mm;size:5"`
	EndTime    string  `json:"endTime" form:"endTime" gorm:"column:end_time;comment:结束时间HH:mm;size:5"`
	Price      float64 `json:"price" form:"price" gorm:"column:price;comment:时段单价;type:decimal(12,4)"`
}

func (PricePeriod) TableName() string { return "ent_price_period" }
