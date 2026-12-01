<template>
  <!-- 底部版权栏已不再渲染（原 Powered by / Copyright 内容已移除）。
       保留一个空根节点以满足 Vue 模板必须有一个子元素的约束。 -->
  <div v-if="false" />
</template>

<script setup>
  defineOptions({
    name: 'BottomInfo'
  })
</script>
