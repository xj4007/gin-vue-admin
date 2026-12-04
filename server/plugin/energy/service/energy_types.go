package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	systemModel "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	energyModel "github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// energyTypeValues 返回「系统管理 → 字典管理 → energy_type」里启用中的能源类型。
// 字典是业务可维护的数据源；只有字典缺失/接口异常时才退回内置常量，
// 这样新增的能源类型既能选中，也能保存、导入和出现在报表里。
func energyTypeValues() []string {
	return energyTypeValuesWithDB(global.GVA_DB)
}

// energyTypeValuesWithDB 用指定连接查能源类型。
// 导入流程本身在一个事务里，必须复用事务连接；
// 否则单连接池（如测试库）会等同一个连接而互相卡死。
func energyTypeValuesWithDB(db *gorm.DB) []string {
	fallback := energyModel.EnergyTypes()

	var details []systemModel.SysDictionaryDetail
	err := db.Model(&systemModel.SysDictionaryDetail{}).
		Joins("JOIN sys_dictionaries ON sys_dictionaries.id = sys_dictionary_details.sys_dictionary_id").
		Where("sys_dictionaries.type = ? AND sys_dictionaries.deleted_at IS NULL AND sys_dictionary_details.parent_id IS NULL", "energy_type").
		Order("sys_dictionary_details.sort, sys_dictionary_details.id").
		Find(&details).Error
	if err != nil {
		return fallback
	}

	seen := make(map[string]struct{}, len(details))
	values := make([]string, 0, len(details))
	for _, detail := range details {
		if detail.Value == "" {
			continue
		}
		if detail.Status != nil && !*detail.Status {
			continue
		}
		if _, ok := seen[detail.Value]; ok {
			continue
		}
		seen[detail.Value] = struct{}{}
		values = append(values, detail.Value)
	}
	if len(values) == 0 {
		return fallback
	}
	return values
}

func energyTypeSet() map[string]struct{} {
	values := energyTypeValues()
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	return set
}
