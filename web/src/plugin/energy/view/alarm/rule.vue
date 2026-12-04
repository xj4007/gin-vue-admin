<template>
  <master-crud :config="config" />
</template>

<script setup>
  import { computed } from 'vue'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { alarmRuleApi } from '@/plugin/energy/api/alarm'
  import { ALARM_LEVELS, toOptions } from '@/plugin/energy/constants'
  import { useEnergyTypes } from '@/plugin/energy/composables/useEnergyTypes'

  defineOptions({ name: 'EnergyAlarmRule' })

  const { energyTypeOptions } = useEnergyTypes()

  // 设备异常类规则（功率因数/电压/电流）当前没有数据源，可以配但永远不会触发，
  // 列表里明确标出来，避免客户以为配了就生效。
  const config = computed(() => ({
    title: '提醒规则',
    api: alarmRuleApi,
    dialogWidth: '680px',
    columns: [
      { prop: 'name', label: '规则名称', minWidth: 190 },
      { prop: 'ruleType', label: '类型', width: 110 },
      { prop: 'energyType', label: '能源', width: 90 },
      { prop: 'statCycle', label: '周期', width: 80 },
      { prop: 'thresholdType', label: '条件', width: 80 },
      { prop: 'thresholdValue', label: '阈值', width: 110, align: 'right' },
      { prop: 'unit', label: '单位', width: 90 },
      {
        prop: 'level',
        label: '级别',
        width: 90,
        tagMap: { 紧急: 'danger', 重要: 'warning', 主要: 'primary', 一般: 'info' }
      },
      {
        prop: 'enabled',
        label: '启用',
        width: 80,
        formatter: (row) => (row.enabled ? '是' : '否')
      },
      {
        prop: 'tip',
        label: '说明',
        minWidth: 180,
        formatter: (row) =>
          row.ruleType === '设备异常' ? '未接入数据源，不会触发' : row.remark || '—'
      }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '规则名称' },
      {
        prop: 'ruleType',
        label: '类型',
        type: 'select',
        options: toOptions(['用能超标', '设备异常'])
      }
    ],
    fields: [
      { prop: 'name', label: '规则名称', required: true, span: 12 },
      {
        prop: 'ruleType',
        label: '规则类型',
        type: 'select',
        options: toOptions(['用能超标', '设备异常']),
        required: true,
        default: '用能超标',
        span: 12
      },
      {
        prop: 'energyType',
        label: '能源类型',
        type: 'select',
        options: energyTypeOptions.value,
        span: 12
      },
      {
        prop: 'statCycle',
        label: '统计周期',
        type: 'select',
        options: toOptions(['日', '月', '年']),
        default: '日',
        required: true,
        span: 12
      },
      {
        prop: 'thresholdType',
        label: '条件',
        type: 'select',
        options: toOptions(['上限', '下限']),
        default: '上限',
        span: 12
      },
      { prop: 'thresholdValue', label: '阈值', type: 'number', precision: 2, required: true, span: 12 },
      { prop: 'unit', label: '单位', span: 12, placeholder: '留空自动按能源类型填' },
      {
        prop: 'level',
        label: '提醒级别',
        type: 'select',
        options: toOptions(ALARM_LEVELS),
        default: '一般',
        span: 12
      },
      { prop: 'enabled', label: '启用', type: 'switch', default: true, span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }))
</script>
