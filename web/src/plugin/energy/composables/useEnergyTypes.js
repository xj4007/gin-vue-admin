import { onMounted, ref } from 'vue'
import { getDictionaryTreeListByType } from '@/api/sysDictionaryDetail'
import { ENERGY_TYPES, toOptions } from '@/plugin/energy/constants'

// 能源类型以「系统管理 → 字典管理 → energy_type」为唯一数据源。
// 页面挂载时拉一次字典；接口异常时退回内置常用值，避免表单直接空掉。
export const useEnergyTypes = () => {
  const energyTypeOptions = ref(toOptions(ENERGY_TYPES))
  const loaded = ref(false)

  onMounted(async () => {
    try {
      const res = await getDictionaryTreeListByType({ type: 'energy_type' })
      if (res.code === 0) {
        const list = res.data?.list || []
        energyTypeOptions.value = list
          .filter((item) => item && !item.disabled && item.value)
          .map((item) => ({ label: item.label || item.value, value: item.value }))
      }
    } catch {
      // 保持内置兜底值，字典接口故障不应该阻断业务表单
    } finally {
      loaded.value = true
    }
  })

  return { energyTypeOptions, loaded }
}
