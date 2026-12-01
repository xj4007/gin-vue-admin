<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemSalNotice' })

  // 发货通知单：甲方截图里的「发货通知单列表」
  const config = {
    title: '发货通知单',
    path: 'salDeliveryNotice',
    actionWidth: 320,
    lineSummary: true,
    pushApi: 'salDeliveryNotice/pushOutbound',
    pushLabel: '下推出库',
    pushConfirm: '按通知单数量生成销售出库单？批号和仓位需要出库时再填。',
    columns: [
      { prop: 'noticeDate', label: '通知日期', width: 120 },
      { prop: 'customerId', label: '客户', type: 'customer', minWidth: 200 },
      { prop: 'deliverDate', label: '要求发货日', width: 130 },
      { prop: 'logistics', label: '物流公司', width: 150 },
      { prop: 'address', label: '收货地址', minWidth: 200 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号' },
      { prop: 'customerId', label: '客户', type: 'customer' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '通知日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'customerId', label: '客户', type: 'customer', required: true, span: 8 },
      { prop: 'noticeDate', label: '通知日期', type: 'date', required: true, span: 8 },
      { prop: 'deliverDate', label: '要求发货日', type: 'date', span: 8 },
      { prop: 'logistics', label: '物流公司', span: 12 },
      { prop: 'address', label: '收货地址', span: 12 },
      { prop: 'remark', label: '备注', span: 24 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 220 },
      { prop: 'qty', label: '通知数量', type: 'number', width: 120, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'batchNo', label: '指定批号', width: 170, placeholder: '可留空由库管选' }
    ]
  }
</script>
