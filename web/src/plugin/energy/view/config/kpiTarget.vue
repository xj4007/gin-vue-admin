<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { KPI_TARGET_TYPES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'EnergyKpiTarget' })

  const config = {
    title: 'KPI 目标',
    api: makeCrudApi('kpiTarget'),
    columns: [
      { prop: 'year', label: '年份', width: 90, align: 'center' },
      {
        prop: 'month',
        label: '月份',
        width: 90,
        align: 'center',
        formatter: (row) => (row.month === 0 ? '全年' : `${row.month} 月`)
      },
      { prop: 'targetType', label: '目标类型', minWidth: 140 },
      { prop: 'targetValue', label: '目标值', width: 120, align: 'right' },
      { prop: 'unit', label: '单位', width: 100 }
    ],
    searchFields: [
      { prop: 'year', label: '年份', type: 'select', options: [] },
      { prop: 'targetType', label: '目标类型', type: 'select', options: toOptions(KPI_TARGET_TYPES) }
    ],
    fields: [
      { prop: 'year', label: '年份', type: 'number', precision: 0, min: 2000, required: true, span: 12, default: new Date().getFullYear() },
      { prop: 'month', label: '月份', type: 'number', precision: 0, min: 0, default: 0, span: 12 },
      { prop: 'targetType', label: '目标类型', type: 'select', options: toOptions(KPI_TARGET_TYPES), required: true, span: 12 },
      { prop: 'targetValue', label: '目标值', type: 'number', required: true, span: 12 },
      { prop: 'unit', label: '单位', span: 12, placeholder: '如 tce / kWh / tCO₂' }
    ]
  }
</script>
