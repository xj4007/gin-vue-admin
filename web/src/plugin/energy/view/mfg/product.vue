<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'MfgProduct' })

  const CATEGORIES = ['成品', '半成品', '原材料']

  const config = {
    title: '产品',
    api: makeCrudApi('mfgProduct'),
    columns: [
      { prop: 'code', label: '产品编码', width: 140 },
      { prop: 'name', label: '产品名称', minWidth: 170 },
      { prop: 'spec', label: '规格型号', minWidth: 150 },
      { prop: 'unit', label: '单位', width: 80, align: 'center' },
      { prop: 'category', label: '类别', width: 100 },
      { prop: 'stdHours', label: '标准工时(h/件)', width: 140, align: 'right' },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '编码 / 名称 / 规格' },
      { prop: 'category', label: '类别', type: 'select', options: toOptions(CATEGORIES) }
    ],
    fields: [
      { prop: 'code', label: '产品编码', required: true, span: 12, placeholder: '如 P-1001' },
      { prop: 'name', label: '产品名称', required: true, span: 12 },
      { prop: 'spec', label: '规格型号', span: 12 },
      { prop: 'unit', label: '计量单位', required: true, span: 12, placeholder: '如 台 / 件 / kg' },
      { prop: 'category', label: '类别', type: 'select', options: toOptions(CATEGORIES), default: '成品', span: 12 },
      { prop: 'stdHours', label: '标准工时(h/件)', type: 'number', precision: 4, span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
