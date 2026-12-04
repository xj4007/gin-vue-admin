import { DEVICE_TYPES } from '@/plugin/energy/constants'
import { useDictOptions } from './useDictOptions'

// 设备类型以「系统管理 → 字典管理 → 设备类型(device_type)」为唯一数据源：
// 页面筛选下拉、设备台账都从这里取；字典不可用时退回内置值。
export const useDeviceTypes = () => {
  const { options: deviceTypeOptions, loaded } = useDictOptions('device_type', DEVICE_TYPES)
  return { deviceTypeOptions, loaded }
}
