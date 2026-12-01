<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { invalidateOptions } from '@/plugin/energy/components/options'
  import { WAREHOUSE_TYPES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemWarehouse' })

  const config = {
    title: '仓库',
    api: makeCrudApi('warehouse'),
    actionWidth: 150,
    columns: [
      { prop: 'code', label: '仓库编码', width: 130 },
      { prop: 'name', label: '仓库名称', minWidth: 180 },
      { prop: 'type', label: '类型', width: 110 },
      { prop: 'deptId', label: '所属部门', type: 'dept', width: 140 },
      { prop: 'remark', label: '备注', minWidth: 160 }
    ],
    searchFields: [{ prop: 'keyword', label: '关键字', placeholder: '编码 / 名称' }],
    fields: [
      { prop: 'code', label: '仓库编码', required: true, span: 12, placeholder: '如 WH01' },
      { prop: 'name', label: '仓库名称', required: true, span: 12, placeholder: '如 原料仓' },
      { prop: 'type', label: '仓库类型', type: 'select', options: toOptions(WAREHOUSE_TYPES), span: 12 },
      { prop: 'deptId', label: '所属部门', type: 'dept', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    onSaved: () => invalidateOptions('warehouse')
  }
</script>
