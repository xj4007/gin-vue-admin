<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'

  defineOptions({ name: 'ChemByproduct' })

  // 联副产品：一套装置同时产出多个产品，副牌货也要入库、也要分摊成本。
  // 量小，不做单据，直接一行记录。
  const config = {
    title: '联副产品',
    api: makeCrudApi('mfgByproduct'),
    actionWidth: 150,
    // 「成本分摊系数」带说明问号，110px 的标签宽会把 6 个汉字挤成两行
    labelWidth: '132px',
    columns: [
      { prop: 'orderId', label: '生产订单', type: 'remote', source: 'mfgWorkOrder', minWidth: 220 },
      { prop: 'materialId', label: '副产品', type: 'remote', source: 'mdmMaterial', minWidth: 200 },
      { prop: 'qty', label: '数量', width: 110, align: 'right' },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'batchNo', label: '批号', width: 170 },
      { prop: 'shareRatio', label: '成本分摊系数', width: 130, align: 'right' }
    ],
    searchFields: [{ prop: 'batchNo', label: '批号', placeholder: '精确匹配' }],
    fields: [
      { prop: 'orderId', label: '生产订单', type: 'remote', source: 'mfgWorkOrder', required: true, span: 12 },
      { prop: 'materialId', label: '副产品', type: 'remote', source: 'mdmMaterial', required: true, span: 12 },
      { prop: 'qty', label: '数量', type: 'number', required: true, span: 12 },
      { prop: 'unit', label: '单位', span: 12, placeholder: '吨' },
      { prop: 'batchNo', label: '批号', span: 12 },
      {
        prop: 'shareRatio',
        label: '成本分摊系数',
        type: 'number',
        span: 24,
        tip: '主产品和副产品之间怎么分成本，比如主产品 0.85、副产品 0.15'
      },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
