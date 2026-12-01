<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemSalOutbound' })

  // 销售出库单：审核时按批次出库，弃审把货退回仓库。
  // 批号必填——卖出去的货要能回溯到哪一批、用了什么原料。
  const config = {
    title: '销售出库单',
    path: 'salOutbound',
    actionWidth: 300,
    lineSummary: true,
    columns: [
      { prop: 'outDate', label: '出库日期', width: 120 },
      { prop: 'customerId', label: '客户', type: 'customer', minWidth: 200 },
      { prop: 'vehicleNo', label: '车牌号', width: 120 },
      { prop: 'logistics', label: '物流公司', width: 150 },
      { prop: 'totalQty', label: '合计数量', type: 'qty', width: 120, align: 'right' }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号' },
      { prop: 'customerId', label: '客户', type: 'customer' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '出库日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'customerId', label: '客户', type: 'customer', required: true, span: 8 },
      { prop: 'outDate', label: '出库日期', type: 'date', required: true, span: 8 },
      { prop: 'keeper', label: '仓管员', span: 8 },
      { prop: 'vehicleNo', label: '车牌号', span: 8 },
      { prop: 'logistics', label: '物流公司', span: 16 },
      { prop: 'remark', label: '备注', span: 24 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 200 },
      { prop: 'qty', label: '出库数量', type: 'number', width: 120, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'batchNo', label: '批号', width: 160, placeholder: '必填，可追溯' },
      { prop: 'warehouseId', label: '仓库', type: 'warehouse', width: 120 },
      { prop: 'locationId', label: '仓位', type: 'location', width: 120 },
      { prop: 'price', label: '单价', type: 'number', width: 110, sumPrice: true }
    ]
  }
</script>
