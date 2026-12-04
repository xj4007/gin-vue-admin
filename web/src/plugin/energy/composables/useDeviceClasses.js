import { DEVICE_CLASSES } from '@/plugin/energy/constants'
import { useDictOptions } from './useDictOptions'

// 设备分类以「系统管理 → 字典管理 → 设备分类(device_class)」为唯一数据源：
// 设备台账的「设备分类」和工艺路线工序步骤共用这一份；字典不可用时退回内置值。
export const useDeviceClasses = () => {
  const { options: deviceClassOptions, loaded } = useDictOptions('device_class', DEVICE_CLASSES)
  return { deviceClassOptions, loaded }
}
