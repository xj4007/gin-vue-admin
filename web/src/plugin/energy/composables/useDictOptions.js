import { onMounted, ref } from 'vue'
import { getDictionaryTreeListByType } from '@/api/sysDictionaryDetail'
import { toOptions } from '@/plugin/energy/constants'

// 业务下拉的字典取值：按「系统管理 → 字典管理」里的 type 拉一次详情。
// 接口异常时保住页面给的兜底值，字典故障不应该让表单/筛选直接空掉。
export const useDictOptions = (type, fallback = []) => {
  const options = ref(toOptions(fallback))
  const loaded = ref(false)

  onMounted(async () => {
    try {
      const res = await getDictionaryTreeListByType({ type })
      if (res.code === 0) {
        const list = res.data?.list || []
        const next = list
          .filter((item) => item && !item.disabled && item.value)
          .map((item) => ({ label: item.label || item.value, value: item.value }))
        // 字典里一条可用值都没有时保留兜底值，避免新增/编辑表单的下拉直接空掉
        if (next.length) options.value = next
      }
    } catch {
      // 保持内置兜底值
    } finally {
      loaded.value = true
    }
  })

  return { options, loaded }
}
