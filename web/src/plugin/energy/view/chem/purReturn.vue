<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemPurReturn' })

  // 采购退货：审核时出库存，把货退给供应商
  const config = {
    title: '采购退货单',
    path: 'purReturn',
    actionWidth: 260,
    lineSummary: true,
    columns: [
      { prop: 'returnDate', label: '退货日期', width: 120 },
      { prop: 'supplierId', label: '供应商', type: 'supplier', minWidth: 200 },
      { prop: 'reason', label: '退货原因', minWidth: 200 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号' },
      { prop: 'supplierId', label: '供应商', type: 'supplier' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '退货日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'supplierId', label: '供应商', type: 'supplier', required: true, span: 8 },
      { prop: 'returnDate', label: '退货日期', type: 'date', required: true, span: 8 },
      { prop: 'reason', label: '退货原因', span: 8 },
      { prop: 'remark', label: '备注', span: 24 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 200 },
      { prop: 'qty', label: '退货数量', type: 'number', width: 120, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'batchNo', label: '批号', width: 160 },
      { prop: 'warehouseId', label: '仓库', type: 'warehouse', width: 120 },
      { prop: 'locationId', label: '仓位', type: 'location', width: 120 }
    ]
  }
</script>
