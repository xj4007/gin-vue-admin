import { ENERGY_TYPES } from '@/plugin/energy/constants'
import { useDictOptions } from './useDictOptions'

// 能源类型以「系统管理 → 字典管理 → energy_type」为唯一数据源。
// 页面挂载时拉一次字典；接口异常时退回内置常用值，避免表单直接空掉。
export const useEnergyTypes = () => {
  const { options: energyTypeOptions, loaded } = useDictOptions('energy_type', ENERGY_TYPES)
  return { energyTypeOptions, loaded }
}
