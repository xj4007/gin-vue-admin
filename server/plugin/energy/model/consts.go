package model

// 能源类型（与 ent_factor、ent_energy_daily、ent_energy_price 共用）
//
// 氮气/空气为 2026 年全厂能耗明细表在用的能源类型，字典 energy_type 中已有对应项
// （sort=9/10）；此前常量与 DefaultUnit 缺失，导致页面「用量录入 → 批量录入」保存时
// 这两类 unit 被写成空串（见 2026-11-27 交付态漂移事件），故补齐。
const (
	EnergyElectricity = "电"
	EnergyWater       = "水"
	EnergyGas         = "天然气"
	EnergySteam       = "蒸汽"
	EnergyBiomass     = "生物质"
	EnergyDiesel      = "柴油"
	EnergyGasoline    = "汽油"
	EnergyCoal        = "原煤"
	EnergyAir         = "空气"
	EnergyNitrogen    = "氮气"
)

// 排放范围
const (
	ScopeOne   = "范围1"
	ScopeTwo   = "范围2"
	ScopeThree = "范围3"
)

// 提醒规则类型
const (
	AlarmUsage  = "用能超标"
	AlarmCarbon = "碳排超标"
	AlarmDevice = "设备异常"
)

// 提醒状态
const (
	AlarmPending   = "待确认"
	AlarmConfirmed = "已确认"
	AlarmHandled   = "已处理"
	AlarmClosed    = "已关闭"
)

// 数据来源
const (
	SourceManual = "手工"
	SourceExcel  = "Excel"
	SourceDevice = "采集"
)

// EnergyTypes 全部能源类型，顺序与前端下拉一致
func EnergyTypes() []string {
	return []string{
		EnergyElectricity, EnergyWater, EnergyGas, EnergySteam,
		EnergyBiomass, EnergyDiesel, EnergyGasoline, EnergyCoal,
		EnergyAir, EnergyNitrogen,
	}
}

// DefaultUnit 能源类型的默认计量单位，用于录入时自动带出
func DefaultUnit(energyType string) string {
	switch energyType {
	case EnergyElectricity:
		return "kWh"
	case EnergyWater:
		return "吨"
	case EnergyGas:
		return "m³"
	case EnergySteam:
		return "吨"
	case EnergyBiomass:
		return "吨"
	case EnergyDiesel, EnergyGasoline, EnergyCoal:
		return "kg"
	case EnergyAir, EnergyNitrogen:
		return "m³"
	}
	return ""
}
