<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { invalidateOptions } from '@/plugin/energy/components/options'
  import { SHIFTS, TEAM_STATUS, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemTeam' })

  // 班组主数据。生产订单原来手填班组名，容易写乱（甲班/甲组/一班），
  // 改成从这里选单，产量和能耗才能按班组汇总。
  const config = {
    title: '班组',
    api: makeCrudApi('team'),
    dialogWidth: '680px',
    actionWidth: 150,
    columns: [
      { prop: 'code', label: '班组编码', width: 120 },
      { prop: 'name', label: '班组名称', minWidth: 140 },
      { prop: 'deptId', label: '所属车间', type: 'dept', width: 140 },
      {
        prop: 'shift',
        label: '班次',
        width: 100,
        tagMap: { 甲班: 'primary', 乙班: 'success', 丙班: 'warning', 白班: 'info', 夜班: 'danger' }
      },
      { prop: 'leader', label: '班组长', width: 110 },
      { prop: 'memberCount', label: '人数', width: 80, align: 'right' },
      { prop: 'phone', label: '联系电话', width: 130 },
      { prop: 'status', label: '状态', width: 80 },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '编码 / 名称 / 班组长' },
      { prop: 'deptId', label: '车间', type: 'dept' },
      { prop: 'shift', label: '班次', type: 'select', options: toOptions(SHIFTS) },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(TEAM_STATUS) }
    ],
    fields: [
      { prop: 'code', label: '班组编码', required: true, span: 12, placeholder: '如 BZ-01' },
      { prop: 'name', label: '班组名称', required: true, span: 12, placeholder: '如 硅油车间甲班' },
      { prop: 'deptId', label: '所属车间', type: 'dept', span: 12 },
      {
        prop: 'shift',
        label: '班次',
        type: 'select',
        options: toOptions(SHIFTS),
        default: '甲班',
        span: 12
      },
      { prop: 'leader', label: '班组长', span: 12 },
      { prop: 'memberCount', label: '人数', type: 'number', precision: 0, span: 12 },
      { prop: 'phone', label: '联系电话', span: 12 },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(TEAM_STATUS), default: '启用', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    onSaved: () => invalidateOptions('team')
  }
</script>
