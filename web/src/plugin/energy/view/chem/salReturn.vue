<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemSalReturn' })

  const config = {
    title: '销售退货单',
    path: 'salReturn',
    actionWidth: 260,
    lineSummary: true,
    columns: [
      { prop: 'returnDate', label: '退货日期', width: 120 },
      { prop: 'customerId', label: '客户', type: 'customer', minWidth: 200 },
      { prop: 'reason', label: '退货原因', minWidth: 200 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号' },
      { prop: 'customerId', label: '客户', type: 'customer' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '退货日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'customerId', label: '客户', type: 'customer', required: true, span: 8 },
      { prop: 'returnDate', label: '退货日期', type: 'date', required: true, span: 8 },
      { prop: 'reason', label: '退货原因', span: 8 },
      { prop: 'remark', label: '备注', span: 24 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 200 },
      { prop: 'qty', label: '退回数量', type: 'number', width: 120, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'batchNo', label: '批号', width: 160 },
      { prop: 'warehouseId', label: '退回仓库', type: 'warehouse', width: 130 },
      { prop: 'locationId', label: '退回仓位', type: 'location', width: 130 }
    ]
  }
</script>
