<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'DevPredictRule' })

  // 说明：这不是机器学习预测，而是基于「周期/故障次数/累计运行」的规则提醒。
  // 当前没有振动、温度、电流等传感器数据，做不了真正的剩余寿命预测。
  const RULE_TYPES = ['按周期', '按故障次数', '按运行时长']
  const LEVELS = ['紧急', '重要', '主要', '一般']

  const config = {
    title: '预测性维护规则',
    api: makeCrudApi('devPredictRule'),
    dialogWidth: '700px',
    columns: [
      { prop: 'name', label: '规则名称', minWidth: 170 },
      { prop: 'ruleType', label: '规则类型', width: 120 },
      { prop: 'deviceType', label: '适用设备类型', width: 130 },
      { prop: 'threshold', label: '阈值', width: 90, align: 'right' },
      { prop: 'windowDays', label: '统计窗口(天)', width: 120, align: 'right' },
      {
        prop: 'level',
        label: '级别',
        width: 90,
        tagMap: { 紧急: 'danger', 重要: 'warning', 主要: 'primary', 一般: 'info' }
      },
      { prop: 'enabled', label: '启用', width: 80, formatter: (r) => (r.enabled ? '是' : '否') },
      { prop: 'advice', label: '建议措施', minWidth: 180 }
    ],
    searchFields: [
      { prop: 'keyword', label: '规则名称' },
      { prop: 'ruleType', label: '规则类型', type: 'select', options: toOptions(RULE_TYPES) }
    ],
    fields: [
      { prop: 'name', label: '规则名称', required: true, span: 12 },
      { prop: 'ruleType', label: '规则类型', type: 'select', options: toOptions(RULE_TYPES), required: true, default: '按周期', span: 12 },
      { prop: 'deviceType', label: '适用设备类型', span: 12, placeholder: '留空=全部设备' },
      { prop: 'threshold', label: '阈值', type: 'number', precision: 0, required: true, span: 12, placeholder: '按周期=天数；按故障次数=次数' },
      { prop: 'windowDays', label: '统计窗口(天)', type: 'number', precision: 0, span: 12, placeholder: '按故障次数时填，如 30' },
      { prop: 'level', label: '提醒级别', type: 'select', options: toOptions(LEVELS), default: '重要', span: 12 },
      { prop: 'enabled', label: '启用', type: 'switch', default: true, span: 12 },
      { prop: 'advice', label: '建议措施', type: 'textarea' },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
