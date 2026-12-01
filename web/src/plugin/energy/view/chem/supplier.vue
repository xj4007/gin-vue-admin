<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { invalidateOptions } from '@/plugin/energy/components/options'
  import { SUPPLIER_STATUS, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemSupplier' })

  const config = {
    title: '供应商',
    api: makeCrudApi('supplier'),
    actionWidth: 150,
    columns: [
      { prop: 'code', label: '供应商编码', width: 130 },
      { prop: 'name', label: '供应商名称', minWidth: 220 },
      { prop: 'shortName', label: '简称', width: 110 },
      { prop: 'contact', label: '联系人', width: 100 },
      { prop: 'phone', label: '联系电话', width: 140 },
      { prop: 'status', label: '状态', width: 80 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '编码 / 名称 / 简称' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(SUPPLIER_STATUS) }
    ],
    fields: [
      { prop: 'code', label: '供应商编码', required: true, span: 12, placeholder: '如 GYS001' },
      { prop: 'name', label: '供应商名称', required: true, span: 12 },
      { prop: 'shortName', label: '简称', span: 12 },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(SUPPLIER_STATUS), default: '启用', span: 12 },
      { prop: 'contact', label: '联系人', span: 12 },
      { prop: 'phone', label: '联系电话', span: 12 },
      { prop: 'taxNo', label: '税号', span: 12 },
      { prop: 'address', label: '地址', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    onSaved: () => invalidateOptions('supplier')
  }
</script>
