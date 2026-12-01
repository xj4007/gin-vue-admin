<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'QaSample' })

  // 留样：客户投诉或质量追溯时要能拿当时的样品复检。
  // 留样有保管期限，到期销毁，所以这里重点看「到期日」。
  const config = {
    title: '留样',
    api: makeCrudApi('qaSample'),
    dialogWidth: '680px',
    actionWidth: 150,
    columns: [
      { prop: 'sampleNo', label: '留样编号', width: 180 },
      { prop: 'batchNo', label: '批号', width: 160 },
      { prop: 'materialId', label: '物料', type: 'remote', source: 'mdmMaterial', minWidth: 180 },
      { prop: 'sampleDate', label: '留样日期', width: 120 },
      {
        prop: 'dueDate',
        label: '保管到期',
        width: 120,
        formatter: (r) => r.dueDate
      },
      { prop: 'qty', label: '留样量', width: 100, align: 'right' },
      { prop: 'unit', label: '单位', width: 70 },
      { prop: 'location', label: '留样柜位置', width: 140 },
      {
        prop: 'status',
        label: '状态',
        width: 90,
        tagMap: { 在库: 'success', 已销毁: 'info' }
      }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '留样编号 / 批号' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['在库', '已销毁']) }
    ],
    fields: [
      { prop: 'sampleNo', label: '留样编号', span: 12, placeholder: '留空自动生成' },
      { prop: 'batchNo', label: '批号', required: true, span: 12 },
      { prop: 'materialId', label: '物料', type: 'remote', source: 'mdmMaterial', required: true, span: 12 },
      { prop: 'sampleDate', label: '留样日期', type: 'date', required: true, span: 12 },
      {
        prop: 'dueDate',
        label: '保管到期日',
        type: 'date',
        required: true,
        span: 12,
        tip: '一般保留到保质期后 6 个月'
      },
      { prop: 'qty', label: '留样量', type: 'number', span: 12 },
      { prop: 'unit', label: '单位', span: 12, placeholder: '留空取物料单位' },
      { prop: 'location', label: '留样柜位置', span: 12, placeholder: '如 留样柜A-第3层' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['在库', '已销毁']), default: '在库', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
