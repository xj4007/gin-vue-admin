<template>
  <div ref="el" :style="{ height, width: '100%' }" />
</template>

<script setup>
  import * as echarts from 'echarts'
  import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

  // 极薄的 echarts 封装：只管 init / setOption / resize / dispose。
  // 页面只需要传 option，不用每页抄一遍样板代码。
  const props = defineProps({
    option: { type: Object, default: () => ({}) },
    height: { type: String, default: '320px' }
  })

  const el = ref(null)
  let chart = null

  const resize = () => chart && chart.resize()
  const render = () => {
    if (chart && props.option) chart.setOption(props.option, true)
  }

  onMounted(() => {
    chart = echarts.init(el.value)
    render()
    window.addEventListener('resize', resize)
  })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', resize)
    if (chart) chart.dispose()
    chart = null
  })

  watch(() => props.option, render, { deep: true })
</script>
