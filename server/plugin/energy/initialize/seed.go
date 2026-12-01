package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"go.uber.org/zap"
)

// seedFactors 首次建表后写入默认排放因子与折标煤系数。
// 因子可在「系统配置 → 排放因子」页面逐条修改，这里只在表为空时写入。
func seedFactors() {
	var cnt int64
	if err := global.GVA_DB.Model(&model.Factor{}).Count(&cnt).Error; err != nil {
		zap.L().Error("读取排放因子失败", zap.Error(err))
		return
	}
	if cnt > 0 {
		return
	}

	const d = "1970-01-01"
	factors := []model.Factor{
		{EnergyType: model.EnergyElectricity, CO2Factor: 0.5706, CO2Unit: "kgCO₂/kWh", CoalFactor: 0.1229, CoalUnit: "kgce/kWh", Scope: model.ScopeTwo, Source: "国家发改委", EffectiveDate: d},
		{EnergyType: model.EnergyWater, CO2Factor: 0.180, CO2Unit: "kgCO₂/吨", CoalFactor: 0.2571, CoalUnit: "kgce/吨", Scope: model.ScopeThree, Source: "行业平均值", EffectiveDate: d},
		{EnergyType: model.EnergyGas, CO2Factor: 2.162, CO2Unit: "kgCO₂/m³", CoalFactor: 1.3300, CoalUnit: "kgce/m³", Scope: model.ScopeOne, Source: "IPCC", EffectiveDate: d},
		// 蒸汽折标煤系数与甲方实际供汽焓值相关，需甲方确认后修改
		{EnergyType: model.EnergySteam, CO2Factor: 0.150, CO2Unit: "kgCO₂/kg", CoalFactor: 0.0985, CoalUnit: "kgce/kg", Scope: model.ScopeTwo, Source: "行业平均值", EffectiveDate: d},
		// 生物质通常按碳中和处理，此处沿用甲方模板给的因子，报表中单独列出「其中生物质」供剔除
		{EnergyType: model.EnergyBiomass, CO2Factor: 1.800, CO2Unit: "kgCO₂/吨", CoalFactor: 0.5000, CoalUnit: "kgce/kg", Scope: model.ScopeOne, Source: "行业平均值", EffectiveDate: d},
		{EnergyType: model.EnergyDiesel, CO2Factor: 3.150, CO2Unit: "kgCO₂/kg", CoalFactor: 1.4571, CoalUnit: "kgce/kg", Scope: model.ScopeOne, Source: "IPCC", EffectiveDate: d},
		{EnergyType: model.EnergyGasoline, CO2Factor: 2.950, CO2Unit: "kgCO₂/kg", CoalFactor: 1.4714, CoalUnit: "kgce/kg", Scope: model.ScopeOne, Source: "IPCC", EffectiveDate: d},
		{EnergyType: model.EnergyCoal, CO2Factor: 2.620, CO2Unit: "kgCO₂/kg", CoalFactor: 0.7143, CoalUnit: "kgce/kg", Scope: model.ScopeOne, Source: "国家发改委", EffectiveDate: d},
	}
	if err := global.GVA_DB.Create(&factors).Error; err != nil {
		zap.L().Error("写入默认排放因子失败", zap.Error(err))
	}
}
