<template>
  <section class="archive">
    <header>
      <h1>往期课程</h1>
      <p>已归档的教程和你的历史提交仍可查阅。</p>
    </header>
    <p v-if="loading" role="status">正在读取往期课程…</p>
    <p v-else-if="error" role="alert">暂时无法读取。<button type="button" @click="load">重试</button></p>
    <p v-else-if="!chapters.length">这里还没有往期课程。</p>
    <details v-for="chapter in chapters" :key="chapter.id">
      <summary>{{ chapter.name }}</summary>
      <ul>
        <li v-for="level in chapter.levels" :key="level.id">
          <RouterLink :to="'/level/' + level.id">{{ level.title }}</RouterLink>
          <span v-if="level.progress === 'COMPLETED'">已通过</span>
        </li>
      </ul>
    </details>
  </section>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import request from '../api/request'

const loading=ref(true), error=ref(false), chapters=ref([])
async function load() {
  loading.value=true
  error.value=false
  try { chapters.value=(await request.get('/course/archive')).data.data }
  catch { error.value=true }
  finally { loading.value=false }
}
onMounted(load)
</script>

<style scoped>
.archive { width:min(100%,850px); }
h1 { font-size:clamp(25px,3vw,34px); }
header p { color:var(--color-text-secondary); margin:5px 0 16px; }
details { background:var(--color-surface); border:1px solid var(--color-border); border-radius:10px; margin:7px 0; padding:12px; }
summary { font-weight:700; cursor:pointer; }
ul { list-style:none; margin:8px 0 0; padding:0; }
li { display:flex; align-items:center; gap:5px 12px; flex-wrap:wrap; padding-block:5px; }
a { color:var(--color-primary); }
li span { font-size:12px; color:var(--color-text-secondary); }
</style>
