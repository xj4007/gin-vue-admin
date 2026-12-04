<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemRequisition' })

  // 领料单：车间凭工单到仓库领料。
  // 审核只登记实领量、回写工单领料状态，不扣库存——库存是投料单审核时扣的，
  // 两张单都扣同一批料会扣两遍。
  // 可以直接新建，也可以从工单页「领料」跳过来，按配方自动带出领料明细。
  const config = {
    title: '领料单',
    path: 'mfgRequisition',
    prefill: { orderId: 'orderId' },
    actionWidth: 300,
    lineSummary: true,
    orderPrefill: (d) => ({
      header: { batchNo: d.batchNo },
      lines: (d.lines || []).map((r) => ({
        materialId: r.materialId,
        category: r.category,
        spec: r.spec,
        planQty: r.qty,
        qty: r.qty,
        unit: r.unit,
        warehouseId: r.warehouseId,
        locationId: r.locationId,
        stockQty: r.stockQty,
        batchNo: ''
      }))
    }),
    columns: [
      { prop: 'reqDate', label: '领料日期', width: 120 },
      { prop: 'batchNo', label: '生产批号', width: 170 },
      { prop: 'operator', label: '领料人', width: 100 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号 / 批号' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '领料日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'orderId', label: '生产工单', type: 'order', required: true, span: 8 },
      { prop: 'batchNo', label: '生产批号', span: 8 },
      { prop: 'reqDate', label: '领料日期', type: 'date', required: true, span: 8 },
      { prop: 'operator', label: '领料人', span: 8 },
      { prop: 'remark', label: '备注', span: 16 }
    ],
    lineFields: [
      { prop: 'materialId', label: '原料', type: 'material', category: '原料', minWidth: 200 },
      { prop: 'category', label: '类别', type: 'text', width: 80 },
      { prop: 'spec', label: '规格', type: 'text', width: 110 },
      { prop: 'planQty', label: '理论用量', type: 'number', width: 110, readonly: true },
      { prop: 'qty', label: '领料数量', type: 'number', width: 110, sumQty: true },
      { prop: 'unit', label: '单位', width: 70 },
      // 下面 4 项由工单/物料主数据自动带出，编辑时隐藏，避免用户误改；
      // 新增弹窗仍保留，方便首次开单时选择来源仓库和批号。
      { prop: 'warehouseId', label: '来源仓库', type: 'warehouse', width: 120, editHidden: true },
      { prop: 'locationId', label: '仓位', type: 'location', width: 120, editHidden: true },
      { prop: 'stockQty', label: '剩余库存', type: 'text', width: 100, editHidden: true },
      { prop: 'batchNo', label: '原料批号', width: 150, placeholder: '追溯用', editHidden: true }
    ]
  }
</script>
