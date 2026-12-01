<template>
  <qa-inspection-list
    fixed-stage="来料"
    locked-stage="来料"
    page-title="来料检验"
    :page-desc="desc"
  />
</template>

<script setup>
  import QaInspectionList from '@/plugin/energy/view/qa/inspection.vue'

  defineOptions({ name: 'QaIncoming' })

  // 来料检验：采购的原料进场前检验，不合格不能入库。
  // 检验结论会进「供应商质量报表」，合格率低的供应商采购时要留意。
  const desc =
    '来料检验：采购原料到货后、入库前的检验。必须填供应商和批号，' +
    '结论会进供应商合格率统计。不合格的批次不要入库，做采购退货。' +
    '检验结果在本页录入并判定。'
</script>
