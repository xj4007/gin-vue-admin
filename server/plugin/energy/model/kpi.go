package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// KpiTarget KPI 目标（甲方模板缺 sheet 13，由本表承载）
type KpiTarget struct {
	global.GVA_MODEL
	Year        int     `json:"year" form:"year" gorm:"column:year;comment:年份;index:idx_kpi_unique,unique"`
	Month       int     `json:"month" form:"month" gorm:"column:month;comment:月份,0=全年;index:idx_kpi_unique,unique"`
	TargetType  string  `json:"targetType" form:"targetType" gorm:"column:target_type;comment:目标类型;size:30;index:idx_kpi_unique,unique"`
	TargetValue float64 `json:"targetValue" form:"targetValue" gorm:"column:target_value;comment:目标值;type:decimal(14,4)"`
	Unit        string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
}

func (KpiTarget) TableName() string { return "ent_kpi_target" }
