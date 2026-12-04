<template>
  <doc-crud :config="config" />
</template>

<script setup>
  import DocCrud from '@/plugin/energy/components/docCrud/index.vue'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemMfgInbound' })

  // 生产入库单：甲方截图里的「生产入库单列表」。
  // 审核时成品入库，同时回写工单的合格产出和收率。
  const config = {
    title: '生产入库单',
    path: 'mfgInbound',
    prefill: { orderId: 'orderId' },
    // 工单「入库」跳过来：带出成品、批号、单位；
    // 该工单做过成品检验的，入库数量默认取检验单的合格数量
    prefillApi: '/energy/mfgWorkOrder/inboundPrefill',
    orderPrefill: (d) => ({
      header: {},
      lines: [
        {
          materialId: d.materialId,
          qty: d.qty,
          unit: d.unit,
          batchNo: d.batchNo,
          auxAttr: ''
        }
      ]
    }),
    actionWidth: 300,
    lineSummary: true,
    columns: [
      { prop: 'inboundDate', label: '入库日期', width: 120 },
      { prop: 'keeper', label: '保管员', width: 100 },
      { prop: 'totalQty', label: '合计数量', type: 'qty', width: 120, align: 'right' }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单据号' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['待审核', '已审核']) },
      { prop: 'dateRange', label: '入库日期', type: 'daterange' }
    ],
    headerFields: [
      { prop: 'orderId', label: '生产工单', type: 'order', span: 8 },
      { prop: 'inboundDate', label: '入库日期', type: 'date', required: true, span: 8 },
      { prop: 'keeper', label: '保管员', span: 8 },
      { prop: 'remark', label: '备注', span: 24 }
    ],
    lineFields: [
      { prop: 'materialId', label: '成品', type: 'material', category: '成品', minWidth: 200 },
      { prop: 'qty', label: '入库数量', type: 'number', width: 130, sumQty: true },
      { prop: 'unit', label: '单位', width: 80 },
      { prop: 'batchNo', label: '批号', width: 160, placeholder: '必填' },
      // 甲方不做仓储：仓库/仓位由库管在单据上手填，不引用物料主数据的默认仓库/仓位；
      // 审核时后端按填写的名称对应仓库/仓位主数据（名称不存在会自动补档），库存过账到填写的仓位
      { prop: 'warehouseName', label: '仓库', width: 120, placeholder: '手填仓库' },
      { prop: 'locationName', label: '仓位', width: 120, placeholder: '手填仓位' },
      { prop: 'auxAttr', label: '辅助属性', minWidth: 180 }
    ]
  }
</script>
