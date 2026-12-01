<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { PUR_INBOUND_TYPES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemPurInbound' })

  // 采购入库单：真正产生库存的那一步。
  // 审核时逐行入库存，弃审时逐行冲回。批号必填——化工靠批次追溯。
  const config = {
    title: '采购入库单',
    path: 'purInbound',
    actionWidth: 320,
    lineSummary: true,
    columns: [
      { prop: 'inboundDate', label: '入库日期', width: 120 },
      { prop: 'supplierId', label: '供应商', type: 'supplier', minWidth: 200 },
      { prop: 'inboundType', label: '单据类型', width: 140 },
      { prop: 'contractNo', label: '合同编号', width: 170 },
      { prop: 'keeper', label: '仓管员', width: 100 },
      { prop: 'totalQty', label: '合计数量', type: 'qty', width: 120, align: 'right' }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号 / 合同号' },
      { prop: 'supplierId', label: '供应商', type: 'supplier' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '入库日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'supplierId', label: '供应商', type: 'supplier', required: true, span: 8 },
      { prop: 'inboundDate', label: '入库日期', type: 'date', required: true, span: 8 },
      {
        prop: 'inboundType',
        label: '单据类型',
        type: 'select',
        options: toOptions(PUR_INBOUND_TYPES),
        default: '标准采购入库',
        span: 8
      },
      { prop: 'contractNo', label: '合同编号', span: 8 },
      { prop: 'keeper', label: '仓管员', span: 8 },
      { prop: 'logistics', label: '物流公司', span: 8 },
      { prop: 'remark', label: '备注', span: 16 }
    ],
    lineFields: [
      { prop: 'materialId', label: '物料', type: 'material', minWidth: 200 },
      { prop: 'qty', label: '实收数量', type: 'number', width: 120, sumQty: true },
      { prop: 'weighQty', label: '过磅数量', type: 'number', width: 120 },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'batchNo', label: '批号', width: 160, placeholder: '必填，如 LQ0012611001-A' },
      { prop: 'warehouseId', label: '仓库', type: 'warehouse', width: 120 },
      { prop: 'locationId', label: '仓位', type: 'location', width: 120 },
      { prop: 'price', label: '单价', type: 'number', width: 110, sumPrice: true },
      { prop: 'auxAttr', label: '辅助属性', minWidth: 160 }
    ]
  }
</script>
