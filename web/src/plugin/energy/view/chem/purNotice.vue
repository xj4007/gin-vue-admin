<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemPurNotice' })

  // 收料通知单：货到了、通知仓库来收。审核后才能下推入库单。
  const config = {
    title: '收料通知单',
    path: 'purReceiptNotice',
    actionWidth: 320,
    lineSummary: true,
    pushApi: 'purReceiptNotice/pushInbound',
    pushLabel: '下推入库',
    pushConfirm: '按通知单数量生成采购入库单？批号和仓位需要入库时再填。',
    columns: [
      { prop: 'noticeDate', label: '到货日期', width: 120 },
      { prop: 'supplierId', label: '供应商', type: 'supplier', minWidth: 200 },
      { prop: 'contractNo', label: '合同编号', width: 170 },
      { prop: 'keeper', label: '仓管员', width: 100 },
      { prop: 'logistics', label: '物流公司', width: 150 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号 / 合同号' },
      { prop: 'supplierId', label: '供应商', type: 'supplier' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '到货日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'supplierId', label: '供应商', type: 'supplier', required: true, span: 8 },
      { prop: 'noticeDate', label: '到货日期', type: 'date', required: true, span: 8 },
      { prop: 'keeper', label: '仓管员', span: 8 },
      { prop: 'contractNo', label: '合同编号', span: 8 },
      { prop: 'logistics', label: '物流公司', span: 8 },
      { prop: 'receiveDept', label: '收料部门', span: 8 },
      { prop: 'remark', label: '备注', span: 16 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 220 },
      { prop: 'qty', label: '到货数量', type: 'number', width: 120, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ]
  }
</script>
