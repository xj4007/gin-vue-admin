<template>
  <qa-inspection-list
    fixed-stage="成品"
    locked-stage="成品"
    page-title="成品检验"
    :page-desc="desc"
  />
</template>

<script setup>
  import QaInspectionList from '@/plugin/energy/view/qa/inspection.vue'

  defineOptions({ name: 'QaFinal' })

  // 成品检验（成品入库检）：成品入库前的检验，合格才能入库和发货。
  // 结论合格的可以出 COA 质检报告给客户，同时登记留样。
  const desc =
    '成品检验（成品入库检）：成品入库前的最终检验。合格后可以出 COA 质检报告随货给客户，' +
    '并登记留样备客户投诉时复检。不合格的批次应返工，不要入库。' +
    '检验结果在本页录入并判定。'
</script>
