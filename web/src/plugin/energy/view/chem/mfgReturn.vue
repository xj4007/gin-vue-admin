<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemMfgReturn' })

  // 生产退料：领多了用不完，退回仓库。
  // 审核时原料回库，并冲减该工单的领料量——所以领料状态可能从「已领料」退回「部分领料」。
  const config = {
    title: '退料单',
    path: 'mfgReturn',
    prefill: { orderId: 'orderId' },
    actionWidth: 280,
    lineSummary: true,
    columns: [
      { prop: 'returnDate', label: '退料日期', width: 120 },
      { prop: 'batchNo', label: '生产批号', width: 165 },
      { prop: 'operator', label: '退料人', width: 100 },
      { prop: 'reason', label: '退料原因', minWidth: 160 },
      { prop: 'totalQty', label: '合计数量', type: 'qty', width: 120, align: 'right' }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号 / 批号' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '退料日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'orderId', label: '生产工单', type: 'order', required: true, span: 8 },
      { prop: 'batchNo', label: '生产批号', span: 8 },
      { prop: 'returnDate', label: '退料日期', type: 'date', required: true, span: 8 },
      { prop: 'operator', label: '退料人', span: 8 },
      { prop: 'reason', label: '退料原因', span: 16 },
      { prop: 'remark', label: '备注', span: 24 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', category: '原料', minWidth: 200 },
      { prop: 'qty', label: '退料数量', type: 'number', width: 120, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'warehouseId', label: '退回仓库', type: 'warehouse', width: 130 },
      { prop: 'locationId', label: '退回仓位', type: 'location', width: 130 },
      { prop: 'batchNo', label: '原料批号', width: 160 }
    ]
  }
</script>
