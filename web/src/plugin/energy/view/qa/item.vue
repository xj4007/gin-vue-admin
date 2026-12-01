<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'QaItem' })

  // 化工三阶段：来料 / 过程 / 成品。
  // 「过程」是化工特有的——反应过程中从釜里取样测指标，不合格要当场调工艺，
  // 不能等成品出来才发现整釜报废。
  const STAGES = ['来料', '过程', '成品']
  const TYPES = ['数值', '外观']
  const METHODS = ['测量', '目检', '试装', '称重', '色谱分析', '滴定']

  const stageTag = { 来料: 'warning', 过程: 'info', 成品: 'primary' }

  const config = {
    title: '检验项',
    api: makeCrudApi('qaItem'),
    dialogWidth: '720px',
    actionWidth: 150,
    columns: [
      { prop: 'code', label: '检验项编码', width: 130 },
      { prop: 'name', label: '特性名称', minWidth: 150 },
      { prop: 'materialId', label: '适用物料', type: 'remote', source: 'mdmMaterial', minWidth: 180 },
      { prop: 'stage', label: '阶段', width: 80, tagMap: stageTag },
      { prop: 'itemType', label: '指标类型', width: 90 },
      { prop: 'unit', label: '单位', width: 70, align: 'center' },
      { prop: 'target', label: '标准值', width: 90, align: 'right' },
      {
        prop: 'limit',
        label: '规格上下限',
        width: 150,
        formatter: (r) => (r.hasLimit ? `${r.lowerLimit} ~ ${r.upperLimit}` : '无（人工判定）')
      },
      { prop: 'method', label: '检验方式', width: 110 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '编码 / 名称' },
      { prop: 'stage', label: '阶段', type: 'select', options: toOptions(STAGES) }
    ],
    fields: [
      { prop: 'code', label: '检验项编码', required: true, span: 12, placeholder: '如 QI-PURITY' },
      { prop: 'name', label: '特性名称', required: true, span: 12, placeholder: '如 纯度 / 外观' },
      { prop: 'stage', label: '适用阶段', type: 'select', options: toOptions(STAGES), default: '成品', span: 12 },
      {
        prop: 'itemType',
        label: '指标类型',
        type: 'select',
        options: toOptions(TYPES),
        default: '数值',
        span: 12,
        tip: '数值型参与 SPC 过程能力分析；外观型只能人工判定，录的是文字描述'
      },
      { prop: 'materialId', label: '适用物料', type: 'remote', source: 'mdmMaterial', span: 12 },
      { prop: 'unit', label: '单位', span: 12, placeholder: '% / pH / ppm' },
      { prop: 'target', label: '标准值', type: 'number', span: 12 },
      { prop: 'lowerLimit', label: '规格下限', type: 'number', span: 12 },
      { prop: 'upperLimit', label: '规格上限', type: 'number', span: 12 },
      {
        prop: 'hasLimit',
        label: '有规格上下限',
        type: 'switch',
        default: true,
        span: 12,
        tip: '外观类一般关掉：没有上下限的项不会进 SPC'
      },
      { prop: 'method', label: '检验方式', type: 'select', options: toOptions(METHODS), span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
