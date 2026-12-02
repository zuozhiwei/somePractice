<template>
  <CourseLesson v-if="lessonId" :key="lessonId" :lesson-id="lessonId" />
  <div v-else class="learning-home">
    <header class="route-hero">
      <div>
        <h1>Web 全栈开发基础</h1>
        <p>从第一张网页做到自己可以发布的系统。</p>
        <RouterLink v-if="upNext" class="continue" :to="lessonLink(upNext.id)">继续学习 <ArrowRight aria-hidden="true" /></RouterLink>
      </div>
      <div v-if="total" class="course-progress">
        <div><span>课程进度</span><strong>{{ completed }} / {{ total }} 项</strong></div>
        <progress :value="completed" :max="total" aria-label="课程进度" />
      </div>
    </header>

    <p v-if="loading" class="path-state" role="status">正在加载学习路线…</p>
    <p v-else-if="error" class="path-state" role="alert">暂时无法加载学习路线。<button type="button" @click="load">重试</button></p>
    <p v-else-if="!chapters.length" class="path-state">课程尚未发布。</p>

    <section v-for="(chapter,index) in chapters" :key="chapter.id" :id="'chapter-' + chapter.id"
             class="chapter" :class="colors[index % colors.length]" :aria-labelledby="'title-' + chapter.id">
      <header class="chapter-head">
        <div>
          <p>项目 {{ index + 1 }}</p>
          <h2 :id="'title-' + chapter.id">{{ chapter.name }}</h2>
          <span v-if="chapter.description">{{ chapter.description }}</span>
        </div>
        <span class="chapter-count" :aria-label="'已完成 ' + chapter.levelsCompleted + ' 项'">{{ chapter.levelsCompleted }} / {{ chapter.levels.length }}</span>
      </header>
      <ol class="path-steps">
        <li v-for="(lesson,position) in chapter.levels" :key="lesson.id" :id="'lesson-' + lesson.id"
            :class="{ current:upNext?.id === lesson.id, done:lesson.status === 'COMPLETED', locked:lesson.status === 'LOCKED' }">
          <component :is="lesson.status === 'LOCKED' ? 'div' : RouterLink"
                     :to="lesson.status === 'LOCKED' ? undefined : lessonLink(lesson.id)" class="step">
            <span class="step-icon" aria-hidden="true">
              <Check v-if="lesson.status === 'COMPLETED'" />
              <Lock v-else-if="lesson.status === 'LOCKED'" />
              <span v-else>{{ formatNumber(lesson.levelNumber || position + 1) }}</span>
            </span>
            <span class="step-name">
              <strong>{{ lesson.name }}</strong>
              <small v-if="upNext?.id === lesson.id">下一项</small>
              <small v-else-if="lesson.status === 'LOCKED'">完成前置任务后解锁</small>
              <span v-else-if="lesson.status === 'COMPLETED'" class="sr-only">已通过</span>
            </span>
            <ArrowRight v-if="lesson.status !== 'LOCKED'" class="step-arrow" aria-hidden="true" />
          </component>
        </li>
      </ol>
    </section>

    <details v-if="!loading && !error" class="archive-entry" :open="showArchive" @toggle="showArchive = $event.currentTarget.open">
      <summary>往期课程</summary>
      <CourseArchive v-if="showArchive" />
    </details>
  </div>
</template>

<script setup>
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { ArrowRight, Check, Lock } from '@element-plus/icons-vue'
import { mapsApi } from '../api/maps'

const CourseLesson = defineAsyncComponent(() => import('../course/CourseLesson.vue'))
const CourseArchive = defineAsyncComponent(() => import('../course/CourseArchive.vue'))
const route = useRoute()
const lessonId = computed(() => typeof route.query.lesson === 'string' && /^\d+$/.test(route.query.lesson) ? route.query.lesson : null)
const chapters = ref([])
const loading = ref(false)
const error = ref(false)
const showArchive = ref(false)
const colors = ['sage', 'blue', 'amber', 'plum', 'teal']
const lessons = computed(() => chapters.value.flatMap(chapter => chapter.levels))
const total = computed(() => lessons.value.length)
const completed = computed(() => lessons.value.filter(lesson => lesson.status === 'COMPLETED').length)
const upNext = computed(() => lessons.value.find(lesson => !['LOCKED','COMPLETED'].includes(lesson.status)))
const formatNumber = n => String(n).padStart(2, '0')
const lessonLink = id => ({ name:'learn', query:{ lesson:id } })
let generation = 0

async function alignRoute() {
  await nextTick()
  if (lessonId.value) return
  const id = route.query.chapter ? 'chapter-' + route.query.chapter : route.query.focus ? 'lesson-' + route.query.focus : ''
  if (id) document.getElementById(id)?.scrollIntoView({ block:'start' })
}

async function load() {
  const job = ++generation
  loading.value = true
  error.value = false
  try {
    const { data } = await mapsApi.atlas()
    if (job === generation) chapters.value = data.data.chapters
  } catch {
    if (job === generation) error.value = true
  } finally {
    if (job === generation) {
      loading.value = false
      alignRoute()
    }
  }
}

watch(lessonId, id => { if (!id) load() }, { immediate:true })
watch(() => [route.query.chapter,route.query.focus], alignRoute)
watch(() => route.query.archive, value => { if (value === '1') showArchive.value = true }, { immediate:true })
</script>

<style scoped>
.learning-home { max-width: 850px; margin-inline:auto; padding-bottom:36px; }
.route-hero { display:flex; align-items:end; justify-content:space-between; gap:24px; margin-block:10px 30px; }
.route-hero h1 { margin:0; font-size:clamp(29px,5vw,47px); line-height:1.14; letter-spacing:-.045em; }
.route-hero p { margin-block:9px 18px; color:var(--color-text-secondary); }
.continue { display:inline-flex; align-items:center; gap:10px; padding:10px 18px; border-radius:9px; background:#235b43; color:#fff; font-weight:700; text-decoration:none; }
.continue svg,.step-arrow { width:16px; height:16px; flex:none; }
.course-progress { flex:0 1 230px; min-width:155px; background:#fff; border:1px solid #dce4da; border-radius:12px; padding:13px 15px; }
.course-progress div { display:flex; justify-content:space-between; gap:10px; font-size:13px; }
.course-progress progress { display:block; margin-top:9px; width:100%; height:8px; accent-color:#327b54; }
.chapter { --tint:#ebf1e6; --ink:#345c42; margin-bottom:23px; scroll-margin-top:88px; }
.blue { --tint:#eaf0f5; --ink:#345d75; }.amber { --tint:#f7eedc; --ink:#745425; }.plum { --tint:#f0ecf3; --ink:#64527b; }.teal { --tint:#e7f1ed; --ink:#2c6657; }
.chapter-head { color:var(--ink); background:var(--tint); border-radius:15px; display:flex; align-items:center; justify-content:space-between; gap:12px; padding:15px 20px; }
.chapter-head p { margin:0 0 2px; font-size:12px; font-weight:700; }
.chapter-head h2 { font-size:clamp(18px,2.8vw,25px); line-height:1.3; }
.chapter-head div > span { font-size:13px; }
.chapter-count { white-space:nowrap; background:#ffffffa8; border-radius:7px; padding:5px 9px; font-size:13px; font-weight:700; }
.path-steps { list-style:none; margin:9px 0 0; padding:0; }
.path-steps li { position:relative; scroll-margin-top:83px; }
.path-steps li:not(:last-child)::after { content:''; position:absolute; top:43px; bottom:-8px; width:2px; background:#dce6da; left:35px; pointer-events:none; }
.step { display:flex; align-items:center; gap:13px; position:relative; min-height:60px; padding:7px 15px; color:var(--color-text); border:1px solid transparent; border-radius:10px; text-decoration:none; }
a.step:hover,a.step:focus-visible { background:#f0f5ef; }
.step-icon { width:40px; height:40px; flex:none; display:grid; place-items:center; border:1px solid #d4ded3; border-radius:50%; background:#fff; color:#4d6254; font-size:13px; font-weight:750; z-index:1; }
.step-icon svg { width:17px; height:17px; }
.step-name { display:flex; align-items:center; flex:1; min-width:0; flex-wrap:wrap; gap:4px 9px; }
.step-name small { color:#566d5d; font-size:11px; }
.current .step { border-color:#c8d9c9; background:#f1f7ef; }
.current .step-icon { background:#286448; border-color:#286448; color:white; }
.done .step-icon { background:#e4f1e4; border-color:#c6e2cb; color:#246546; }
.locked .step-name { color:#627168; }
.archive-entry { padding-top:14px; border-top:1px solid #dee5dd; color:#576b5c; }
.archive-entry summary { cursor:pointer; }.archive-entry :deep(header) { display:none; }
.path-state { padding:16px 0; }.path-state button { margin-left:8px; }
.sr-only { position:absolute; width:1px; height:1px; overflow:hidden; clip-path:inset(50%); white-space:nowrap; }
@media(max-width:530px){ .route-hero{ align-items:stretch; flex-direction:column; gap:14px; margin-bottom:21px; }.course-progress{flex:auto}.chapter-head{padding:13px}.step{padding-inline:10px}.path-steps li:not(:last-child)::after{left:30px} }
</style>
