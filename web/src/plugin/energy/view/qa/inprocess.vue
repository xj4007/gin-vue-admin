<template>
  <qa-inspection-list
    fixed-stage="过程"
    locked-stage="过程"
    page-title="过程检验"
    :page-desc="desc"
  />
</template>

<script setup>
  import QaInspectionList from '@/plugin/energy/view/qa/inspection.vue'

  defineOptions({ name: 'QaInprocess' })

  // 过程检验（报工检 / 工序检）：生产过程中从釜里取样测指标。
  // 化工特有的环节——不合格要当场调工艺，不能等整釜出完才发现报废。
  const desc =
    '过程检验（报工检 / 工序检）：生产过程中取样检测，必须关联生产工单和批号。' +
    '发现指标偏离要立即调整工艺参数，避免整批报废。' +
    '检验结果在本页录入并判定。'
</script>
