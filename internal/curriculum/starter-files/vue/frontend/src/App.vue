<script setup>
import { ref } from 'vue'

const tasks = ref([])
</script>

<template>
  <main>
    <h1>我的任务清单</h1>
    <p v-if="!tasks.length">暂无任务</p>
    <p data-testid="message" aria-live="polite"></p>
    <!-- 在任务 25 中加入三个示例与 v-for。 -->
  </main>
</template>
