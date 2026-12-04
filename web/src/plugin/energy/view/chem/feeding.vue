<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemFeeding' })

  // 投料单（用料单）：班组把料投进反应釜，审核时按行扣减原料库存。
  // 和领料单是两张单：领料=车间到仓库领料，投料=班组往釜里投。
  // 可以直接新建，也可以选一张工单，按「计划产量 × 配方」自动带出理论用量。
  const config = {
    title: '投料单',
    path: 'mfgFeeding',
    prefill: { orderId: 'orderId' },
    actionWidth: 300,
    lineSummary: true,
    orderPrefill: (d) => ({
      header: { batchNo: d.batchNo, outputQty: d.planQty },
      lines: (d.lines || []).map((r) => ({
        materialId: r.materialId,
        category: r.category,
        spec: r.spec,
        theoryQty: r.qty,
        actualQty: r.qty,
        unit: r.unit,
        warehouseId: r.warehouseId,
        locationId: r.locationId,
        stockQty: r.stockQty,
        batchNo: ''
      }))
    }),
    columns: [
      { prop: 'feedDate', label: '投料日期', width: 120 },
      { prop: 'batchNo', label: '生产批号', width: 170 },
      { prop: 'outputQty', label: '计划产出', type: 'qty', width: 110, align: 'right' },
      { prop: 'operator', label: '投料人', width: 100 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号 / 批号' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '投料日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'orderId', label: '生产工单', type: 'order', required: true, span: 8 },
      { prop: 'batchNo', label: '生产批号', span: 8, placeholder: '如 LQ0012611001-A' },
      { prop: 'feedDate', label: '投料日期', type: 'date', required: true, span: 8 },
      { prop: 'outputQty', label: '计划产出量', type: 'number', span: 8 },
      { prop: 'operator', label: '投料人', span: 8 },
      { prop: 'remark', label: '备注', span: 16 }
    ],
    lineFields: [
      { prop: 'materialId', label: '原料', type: 'material', category: '原料', minWidth: 200 },
      { prop: 'category', label: '类别', type: 'text', width: 80 },
      { prop: 'spec', label: '规格', type: 'text', width: 110 },
      { prop: 'theoryQty', label: '理论用量', type: 'number', width: 110, readonly: true },
      { prop: 'actualQty', label: '实际投料', type: 'number', width: 110, sumQty: true },
      { prop: 'unit', label: '单位', width: 70 },
      // 下面 4 项由工单/物料主数据自动带出，编辑时隐藏，避免用户误改；
      // 新增弹窗仍保留，方便首次开单时选择仓库和批号。
      { prop: 'warehouseId', label: '仓库', type: 'warehouse', width: 120, editHidden: true },
      { prop: 'locationId', label: '仓位', type: 'location', width: 120, editHidden: true },
      { prop: 'stockQty', label: '库存', type: 'text', width: 90, editHidden: true },
      { prop: 'batchNo', label: '原料批号', width: 150, placeholder: '追溯用', editHidden: true }
    ]
  }
</script>
