<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'MfgWorkOrder' })

  const STATUSES = ['待生产', '生产中', '已完工', '已关闭']
  const statusTag = { 待生产: 'info', 生产中: 'primary', 已完工: 'success', 已关闭: 'danger' }

  // 进度百分比（按已报工/计划数量），完成数与不良数由报工自动回写，表单里不出现
  const pct = (row) => {
    const plan = Number(row.planQty || 0)
    const done = Number(row.doneQty || 0)
    if (plan <= 0) return '—'
    return `${((done / plan) * 100).toFixed(1)}%`
  }

  const config = {
    title: '生产工单',
    api: makeCrudApi('mfgWorkOrder'),
    dialogWidth: '720px',
    columns: [
      { prop: 'code', label: '工单号', width: 140 },
      { prop: 'productId', label: '产品', type: 'remote', source: 'mfgProduct', minWidth: 190 },
      { prop: 'planQty', label: '计划数', width: 90, align: 'right' },
      { prop: 'doneQty', label: '已报工', width: 90, align: 'right' },
      { prop: 'badQty', label: '不良', width: 80, align: 'right' },
      { prop: 'progress', label: '进度', width: 90, align: 'right', formatter: pct },
      { prop: 'deviceId', label: '主设备', type: 'device', width: 140 },
      { prop: 'deptId', label: '部门', type: 'dept', width: 120 },
      { prop: 'startDate', label: '开工日', width: 110 },
      { prop: 'dueDate', label: '交期', width: 110 },
      { prop: 'status', label: '状态', width: 100, tagMap: statusTag }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '工单号 / 班组' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES) },
      { prop: 'productId', label: '产品', type: 'remote', source: 'mfgProduct' },
      { prop: 'dateRange', label: '开工日', type: 'daterange' }
    ],
    fields: [
      { prop: 'code', label: '工单号', required: true, span: 12, placeholder: '如 GD-2026-001' },
      { prop: 'productId', label: '产品', type: 'remote', source: 'mfgProduct', required: true, span: 12 },
      { prop: 'planQty', label: '计划数量', type: 'number', required: true, span: 12 },
      { prop: 'team', label: '班组', span: 12 },
      { prop: 'planId', label: '来源计划', type: 'remote', source: 'mfgPlan', span: 12 },
      { prop: 'deviceId', label: '主设备', type: 'device', span: 12 },
      { prop: 'deptId', label: '生产部门', type: 'dept', span: 12 },
      { prop: 'startDate', label: '开工日', type: 'date', required: true, span: 12 },
      { prop: 'dueDate', label: '交期', type: 'date', span: 12 },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES), default: '待生产', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
