<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'

  defineOptions({ name: 'DevCheckItem' })

  // 维保检查项主数据：只维护检查内容，不绑定具体设备。
  // 维保计划通过选择本列表的检查项生成自己的明细。
  const config = {
    title: '检查项',
    api: makeCrudApi('devCheckItem'),
    actionWidth: 170,
    columns: [
      { prop: 'name', label: '检查项名称', minWidth: 180 },
      { prop: 'standard', label: '标准值/参考标准', minWidth: 220 },
      { prop: 'unit', label: '单位', width: 90 },
      { prop: 'remark', label: '备注', minWidth: 220 }
    ],
    searchFields: [{ prop: 'keyword', label: '关键字', placeholder: '检查项名称 / 标准 / 单位' }],
    fields: [
      { prop: 'name', label: '检查项名称', required: true, span: 12 },
      { prop: 'standard', label: '标准值/参考标准', span: 12, placeholder: '如 ≤80、0.4~0.6、无泄漏' },
      { prop: 'unit', label: '单位', span: 12, placeholder: '如 ℃、MPa、mm/s，可留空' },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
