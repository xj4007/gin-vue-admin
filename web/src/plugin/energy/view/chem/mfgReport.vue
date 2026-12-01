<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemMfgReport' })

  // 报工日期默认今天，省得每次手选
  function today() {
    const d = new Date()
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }

  // 工单报工：车间每天报告"做了多少"，不等入库就能知道进度。
  //
  // 和金蝶一样：报工累计达到计划产量 → 工单业务状态自动变「已完成」。
  // 注意区分：
  //   done_qty   报工累计（含不良）—— 进度用
  //   output_qty 生产入库合格产出    —— 收率的分母用这个
  //
  // 报工只允许新增和删除：改错了删掉重录，避免工单累计量反复回滚。
  const config = {
    title: '工单报工',
    api: makeCrudApi('mfgReport'),
    prefill: { workOrderId: 'orderId' },
    edit: false,
    batch: false,
    dialogWidth: '680px',
    actionWidth: 150,
    columns: [
      { prop: 'workOrderId', label: '生产工单', type: 'remote', source: 'mfgWorkOrder', minWidth: 260 },
      { prop: 'reportDate', label: '报工日期', width: 120 },
      { prop: 'goodQty', label: '合格数', width: 100, align: 'right' },
      { prop: 'badQty', label: '不良数', width: 100, align: 'right' },
      { prop: 'hours', label: '工时(h)', width: 100, align: 'right' },
      { prop: 'operator', label: '报工人', width: 110 },
      { prop: 'remark', label: '备注', minWidth: 150 }
    ],
    searchFields: [
      { prop: 'workOrderId', label: '工单', type: 'remote', source: 'mfgWorkOrder' },
      { prop: 'operator', label: '报工人' },
      { prop: 'dateRange', label: '报工日期', type: 'daterange' }
    ],
    fields: [
      { prop: 'workOrderId', label: '生产工单', type: 'remote', source: 'mfgWorkOrder', required: true },
      { prop: 'reportDate', label: '报工日期', type: 'date', required: true, span: 12, default: today() },
      { prop: 'goodQty', label: '合格数', type: 'number', required: true, span: 12 },
      { prop: 'badQty', label: '不良数', type: 'number', default: 0, span: 12 },
      {
        prop: 'hours',
        label: '投入工时(h)',
        type: 'number',
        span: 12,
        tip: '填了工时，能耗模型在没有设备状态流水时可以用它当运行时长'
      },
      { prop: 'operator', label: '报工人', span: 12, placeholder: '留空自动取当前登录人' },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
