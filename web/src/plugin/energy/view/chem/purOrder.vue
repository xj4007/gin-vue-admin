<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { DELIVERY_WAYS, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemPurOrder' })

  // 采购订单 → 收料通知单 → 采购入库单。
  // 订单审核后才能下推，下推时自动带「还没收完的量」。
  const config = {
    title: '采购订单',
    path: 'purOrder',
    actionWidth: 320,
    lineSummary: true,
    pushApi: 'purOrder/pushNotice',
    pushLabel: '下推收料',
    pushConfirm: '按订单未收货量生成收料通知单？',
    columns: [
      { prop: 'orderDate', label: '订单日期', width: 120 },
      { prop: 'supplierId', label: '供应商', type: 'supplier', minWidth: 200 },
      { prop: 'contractNo', label: '合同编号', width: 170 },
      { prop: 'buyer', label: '采购员', width: 100 },
      { prop: 'totalQty', label: '合计数量', type: 'qty', width: 120, align: 'right' },
      { prop: 'deliveryWay', label: '交货方式', width: 110 },
      { prop: 'logistics', label: '物流公司', width: 150 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号 / 合同号' },
      { prop: 'supplierId', label: '供应商', type: 'supplier' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '订单日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'supplierId', label: '供应商', type: 'supplier', required: true, span: 8 },
      { prop: 'orderDate', label: '订单日期', type: 'date', required: true, span: 8 },
      { prop: 'buyer', label: '采购员', span: 8 },
      { prop: 'contractNo', label: '合同编号', span: 8 },
      { prop: 'deliveryWay', label: '交货方式', type: 'select', options: toOptions(DELIVERY_WAYS), span: 8 },
      { prop: 'logistics', label: '物流公司', span: 8 },
      { prop: 'freight', label: '采购运费', type: 'number', span: 8 },
      { prop: 'remark', label: '备注', span: 16 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 220 },
      { prop: 'qty', label: '数量', type: 'number', width: 110, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'price', label: '单价', type: 'number', width: 110, sumPrice: true },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ]
  }
</script>
