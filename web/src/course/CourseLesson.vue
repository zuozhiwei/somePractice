<template>
  <div class="study-lesson">
    <RouterLink class="back-link" :to="{ name:'learn', query:{ focus:lessonId } }"><ArrowLeft /> 学习路线</RouterLink>
    <p v-if="loading && !level" class="lesson-problem" role="status">正在打开任务…</p>
    <p v-else-if="error && !level" class="lesson-problem" role="alert">{{ error }} <button type="button" @click="load">重试</button></p>
    <template v-if="level">
      <header class="task-heading">
        <p>{{ level.mapName }}<span v-if="task?.assessment"> · {{ versionCode(task.assessment.number) }}</span></p>
        <h1 ref="heading" tabindex="-1">{{ task?.title || level.name }}</h1>
        <div class="task-navigation">
          <a v-if="task" href="#task-delivery" class="mobile-jump">去提交 <ArrowDown /></a>
          <RouterLink v-if="level.nextLevel" class="next-task" :to="{ name:'learn', query:{ lesson:level.nextLevel.id } }">
            下一项 <ArrowRight />
          </RouterLink>
        </div>
      </header>
      <label v-if="tasks.length > 1" class="historical-select">
        本关任务
        <select :value="task?.id" @change="selectTask($event.target.value)">
          <option v-for="item in tasks" :key="item.id" :value="item.id">{{ item.title }}</option>
        </select>
      </label>

      <div class="task-grid">
        <article class="reading" aria-label="教程">
          <header class="reading-head">
            <h2>教程</h2>
            <button v-if="starterTemplate" type="button" :disabled="downloading" @click="downloadStarter">{{ downloading ? '正在下载…' : '下载项目骨架' }}</button>
          </header>
          <TutorialReader v-if="tutorial || task?.videoUrl" :content="tutorial" :video-url="task?.videoUrl" />
          <p v-else>教程正在准备中。</p>
          <details v-for="guide in extraGuides" :key="guide.id" class="extra-guide" :open="guideRequested(guide)">
            <summary>{{ guide.title }}</summary>
            <TutorialReader :content="guide.content" :section-anchor="route.hash" />
          </details>
        </article>

        <aside v-if="task" id="task-delivery" class="delivery" aria-labelledby="delivery-title">
          <h2 id="delivery-title">提交要求</h2>
          <TutorialReader v-if="requirements" :content="requirements" />
          <p v-if="level.archived">此任务已归档，可查阅原提交与审核意见。</p>
          <template v-else-if="task.assessment">
            <details class="criteria"><summary>测试用例与分值</summary>
              <CourseReport :assessment="task.assessment" />
            </details>
            <CourseSubmission :key="task.id" :task="task" @changed="load" />
          </template>
          <template v-else>
            <ul v-if="task.acceptanceCriteria?.length">
              <li v-for="(item,index) in task.acceptanceCriteria" :key="index">{{ item.criteria }}</li>
            </ul>
            <button v-if="task.submissionStatus !== 'APPROVED'" type="button" class="next-task" @click="openDialog('submit')">提交作业</button>
          </template>
          <p v-if="task.reviewComment" class="teacher-comment"><strong>教师意见</strong><br />{{ task.reviewComment }}</p>
          <button v-if="task.submissionStatus !== 'NONE'" type="button" class="history-button" @click="openDialog('history')">历史提交</button>
        </aside>
      </div>
      <component v-if="dialogView" :is="dialogView" ref="dialog" :task="task" @done="load" />
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowDown, ArrowLeft, ArrowRight } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import 'element-plus/es/components/message/style/css'
import { mapsApi } from '../api/maps'
import TutorialReader from '../components/TutorialReader.vue'
import CourseReport from './CourseReport.vue'
import CourseSubmission from './CourseSubmission.vue'
import { courseApi, downloadBlob, versionCode } from './courseApi'
import { awaitingReview } from '../submissionStatus'

const props = defineProps({ lessonId:{ type:String, required:true } })
const route = useRoute()
const router = useRouter()
const level = ref(null)
const loading = ref(false)
const error = ref('')
const heading = ref(null)
const downloading = ref(false)
const dialogView = shallowRef(null)
const dialog = ref(null)
const tasks = computed(() => level.value?.tasks || [])
const task = computed(() => tasks.value.find(item => String(item.id) === route.query.task)
  || tasks.value.find(item => item.submissionStatus !== 'APPROVED') || tasks.value[0])
const extraGuides = computed(() => task.value?.assessment && !route.query.guide && !route.query.guideId ? [] : level.value?.tutorials || [])
const deliveryMarker = /(?:^|\n)## 交当前完整版本\s*\n/
const requirements = computed(() => task.value?.submissionRequirements?.trim()
  || (task.value?.assessment ? task.value.description?.split(deliveryMarker)[1]?.trim() : ''))
const tutorial = computed(() => task.value?.assessment
  ? (task.value.description || '').split(deliveryMarker)[0] : task.value?.description || '')
const templateKeys = {1:'website',6:'javascript',12:'java',13:'servlet',20:'boot',25:'vue',34:'deployment'}
const starterTemplate = computed(() => templateKeys[task.value?.assessment?.number])

let generation = 0
let reviewTimer
function guideRequested(guide) {
  return route.query.guideId === String(guide.id) || (route.query.guide === '1' && extraGuides.value[0]?.id === guide.id)
}
async function load({ focus = false } = {}) {
  const current = ++generation
  if (!level.value) loading.value = true
  error.value = ''
  try {
    const { data } = await mapsApi.levelDetail(props.lessonId)
    if (generation !== current) return
    level.value = data.data
    if (focus && !route.hash) {
      await nextTick()
      heading.value?.focus({ preventScroll:true })
    }
  } catch (err) {
    if (generation === current) error.value = err.response?.data?.message || '暂时无法加载这个任务。'
  } finally {
    if (generation === current) loading.value = false
  }
}
function selectTask(id) {
  router.replace({ name:'learn', query:{ ...route.query, task:id } })
}
async function downloadStarter() {
  const key = starterTemplate.value
  if (!key || downloading.value) return
  downloading.value = true
  try {
    const { data } = await courseApi.starter(key)
    downloadBlob(data, 'course-' + key + '.zip')
  } catch { ElMessage.error('暂时无法下载项目骨架') }
  finally { downloading.value = false }
}

async function openDialog(type) {
  const history = type === 'history'
  const previousTask = task.value
  const module = await (history ? import('../components/SubmissionHistoryDialog.vue') : import('../components/TaskSubmitDialog.vue'))
  if (previousTask !== task.value) return
  dialogView.value = module.default
  await nextTick()
  if (history) dialog.value?.open(task.value)
  else dialog.value?.open()
}
onMounted(() => {
  load({ focus:true })
  reviewTimer = setInterval(() => {
    if (!document.hidden && awaitingReview(task.value?.submissionStatus)) load()
  }, 15000)
})
onBeforeUnmount(() => {
  generation++
  clearInterval(reviewTimer)
})
</script>

<style scoped>
.study-lesson { max-width:1220px; margin-inline:auto; }
.back-link { display:inline-flex; gap:6px; align-items:center; color:#3c6750; font-size:14px; text-decoration:none; margin-bottom:15px; }
.back-link:hover { text-decoration:underline; }
.back-link svg,.task-navigation svg { width:15px; height:15px; }
.task-heading { padding-block:0 18px; }
.task-heading p { margin:0 0 4px; color:var(--color-text-secondary); font-size:13px; }
.task-heading h1 { font-size:clamp(25px,4.3vw,40px); line-height:1.23; letter-spacing:-.032em; }
.task-heading h1:focus { outline:none; }
.task-navigation { display:flex; flex-wrap:wrap; gap:8px; margin-top:7px; }
.task-navigation:empty { display:none; }
.task-grid { display:grid; grid-template-columns:minmax(0,1fr) minmax(300px,360px); align-items:start; gap:20px; }
.reading,.delivery { min-width:0; padding:clamp(15px,2.6vw,27px); border:1px solid #dce4da; border-radius:15px; background:var(--color-surface,#fff); }
.delivery { background:#fbfcf9; scroll-margin-top:82px; }
.reading-head { display:flex; align-items:center; justify-content:space-between; gap:8px; padding-bottom:12px; border-bottom:1px solid #e9eee6; }
.reading h2,.delivery h2 { font-size:18px; margin:0; }
.reading :deep(.tutorial-reader h2){font-size:19px}
.reading-head button,.history-button { background:none; border:0; color:#285e45; cursor:pointer; font-size:13px; padding:4px; }
.reading-head button:hover,.history-button:hover { text-decoration:underline; }
.delivery :deep(.tutorial-reader p),.delivery :deep(.tutorial-reader li){font-size:13px; color:#526759; line-height:1.6}
.criteria { margin-top:12px; border-top:1px solid #e3ebe0; border-bottom:1px solid #e3ebe0; padding-block:8px; }
.criteria summary,.extra-guide summary { color:#3f6550; cursor:pointer; font-size:13px; font-weight:650; }
.criteria :deep(.assessment-report) { margin-bottom:0; }
.extra-guide { padding-top:13px; margin-top:15px; border-top:1px solid #e3ebe0; }
.teacher-comment { margin-top:10px; background:#f0f4ed; padding:8px 10px; border-radius:6px; font-size:13px; overflow-wrap:anywhere; }
.history-button { display:block; margin:9px 0 0; }
.next-task,.mobile-jump { display:inline-flex; align-items:center; gap:5px; color:#285e45; font:inherit; font-size:13px; border:1px solid #d1e0d3; border-radius:8px; padding:5px 9px; background:#f3f8f0; cursor:pointer; text-decoration:none; }
.mobile-jump { display:none; }
.historical-select { display:block; margin-bottom:12px; }.historical-select select{max-width:100%; padding:5px}
.lesson-problem { padding:16px 0; }
@media(max-width:790px){ .task-grid{grid-template-columns:minmax(0,1fr);gap:12px}.mobile-jump{display:inline-flex} }
</style>
