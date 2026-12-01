<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { DELIVERY_WAYS, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemSalOrder' })

  // 销售订单 → 发货通知单 → 销售出库单
  const config = {
    title: '销售订单',
    path: 'salOrder',
    actionWidth: 320,
    lineSummary: true,
    pushApi: 'salOrder/pushNotice',
    pushLabel: '下推发货',
    pushConfirm: '按订单未发货量生成发货通知单？',
    columns: [
      { prop: 'orderDate', label: '订单日期', width: 120 },
      { prop: 'customerId', label: '客户', type: 'customer', minWidth: 200 },
      { prop: 'contractNo', label: '合同号', width: 170 },
      { prop: 'salesman', label: '业务员', width: 100 },
      { prop: 'totalQty', label: '合计数量', type: 'qty', width: 120, align: 'right' },
      { prop: 'totalAmount', label: '合计金额', width: 130, align: 'right' },
      { prop: 'deliveryWay', label: '交货方式', width: 110 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号 / 合同号' },
      { prop: 'customerId', label: '客户', type: 'customer' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '订单日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'customerId', label: '客户', type: 'customer', required: true, span: 8 },
      { prop: 'orderDate', label: '订单日期', type: 'date', required: true, span: 8 },
      { prop: 'salesman', label: '业务员', span: 8 },
      { prop: 'contractNo', label: '合同号', span: 8 },
      { prop: 'deliveryWay', label: '交货方式', type: 'select', options: toOptions(DELIVERY_WAYS), span: 8 },
      { prop: 'remark', label: '备注', span: 16 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 220 },
      { prop: 'qty', label: '数量', type: 'number', width: 120, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'price', label: '单价', type: 'number', width: 120, sumPrice: true },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ]
  }
</script>
