<template>
  <master-crud :config="config" />
</template>

<script setup>
  import { computed } from 'vue'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'
  import { useEnergyTypes } from '@/plugin/energy/composables/useEnergyTypes'

  defineOptions({ name: 'EnergyFactor' })

  const { energyTypeOptions } = useEnergyTypes()

  // 折标煤系数是「综合能耗(tce)」的唯一来源。
  // 表里还留着排放因子列（甲方模板有），但碳排不在本项目范围内，界面不展示。
  const config = computed(() => ({
    title: '折算系数',
    api: makeCrudApi('factor'),
    batch: false,
    columns: [
      { prop: 'energyType', label: '能源类型', width: 120 },
      { prop: 'coalFactor', label: '折标煤系数', width: 130, align: 'right' },
      { prop: 'coalUnit', label: '系数单位', width: 130 },
      { prop: 'source', label: '数据来源', minWidth: 150 },
      { prop: 'effectiveDate', label: '生效日期', width: 130 }
    ],
    searchFields: [{ prop: 'energyType', label: '能源类型', type: 'select', options: energyTypeOptions.value }],
    fields: [
      {
        prop: 'energyType',
        label: '能源类型',
        type: 'select',
        options: energyTypeOptions.value,
        required: true,
        span: 12
      },
      { prop: 'coalFactor', label: '折标煤系数', type: 'number', precision: 6, required: true, span: 12 },
      {
        prop: 'coalUnit',
        label: '系数单位',
        span: 12,
        placeholder: '如 kgce/kWh、kgce/m³、kgce/kg'
      },
      { prop: 'source', label: '数据来源', span: 12, placeholder: '如 GB/T 2589-2020' },
      { prop: 'effectiveDate', label: '生效日期', type: 'date', span: 12, default: '1970-01-01' }
    ]
  }))
</script>
