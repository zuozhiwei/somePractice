<template>
  <section class="task-submit" aria-label="提交作品">
    <p v-if="task.submissionStatus === 'APPROVED' || latest?.reviewStatus === 'APPROVED'" class="passed" role="status">✓ 已通过</p>
    <p v-else-if="latest?.reviewStatus === 'PENDING'" class="pending" role="status">已送教师审核</p>
    <p v-else-if="latest?.state === 'QUEUED' || latest?.state === 'RUNNING'" class="pending" role="status">
      {{ latest.state === 'QUEUED' ? '已排队，等待运行测试…' : '正在运行测试用例…' }}
    </p>
    <p v-else-if="latest?.report?.source === 'script' && latest.report.score != null" class="failed" role="status">测试未全部通过，可修改后再交。</p>

    <details v-if="latest?.report && (latest.report.source !== 'manual' || !latest.submissionId)" open class="attempt-report">
      <summary>{{ latest.report.source === 'browser' ? '浏览器自测结果' : '最近一次验收结果' }}</summary>
      <CourseReport :assessment="spec" :report="latest.report" :state="latest.state" />
    </details>
    <p v-if="error" class="action-error" role="alert">{{ error }}</p>
    <form v-if="!accepted && !working && !alreadyWaiting" @submit.prevent="submit">
      <label v-if="!repository" class="file-label">
        <strong>上传作品</strong>
        <input type="file" :accept="spec.number === 1 ? '.html,.zip' : '.zip'" :disabled="busy" @change="pick" />
        <small>{{ spec.number === 1 ? 'index.html 或 ZIP' : 'ZIP 压缩包' }} · {{ manual ? '80 MiB' : '16 MiB' }} 以内</small>
      </label>
      <label v-for="field in (!repository ? spec.fields : [])" :key="field.key">
        {{ field.label }} <input v-model.trim="expected[field.key]" required maxlength="200" :disabled="busy" />
      </label>
      <details class="options" :open="repository || undefined">
        <summary>版本和运行信息</summary>
        <label>版本标记 <input v-model.trim="version" required maxlength="40" :disabled="busy" /></label>
        <label>起始版本 <input v-model.trim="starter" required maxlength="180" :disabled="busy" /></label>
        <label v-if="manual" class="checkbox"><input v-model="repository" type="checkbox" :disabled="busy" /> 使用固定仓库提交</label>
        <template v-if="repository">
          <label>仓库 HTTPS 地址 <input v-model.trim="repoUrl" type="url" required :disabled="busy" /></label>
          <label>40 位提交 ID <input v-model.trim="commit" pattern="[0-9a-fA-F]{40}" required :disabled="busy" /></label>
        </template>
        <label v-if="manual">运行地址 <input v-model.trim="frontendUrl" type="url" :disabled="busy" /></label>
        <label v-if="manual">运行说明 <textarea v-model.trim="note" rows="2" maxlength="2000" :disabled="busy" /></label>
      </details>
      <div v-if="localReport" class="local-preview">
        <CourseReport :assessment="spec" :report="localReport" />
        <small>自测供练习参考，通关以后台测试为准。</small>
      </div>
      <button class="primary" type="submit" :disabled="busy || !loaded || (!file && !repository)">
        {{ busy ? '请稍候…' : manual ? '提交教师审核' : '提交并运行测试' }}
      </button>
      <button v-if="spec.mode === 'browser'" type="button" class="sub-action" :disabled="busy || !file" @click="selfCheck">仅在浏览器自测</button>
    </form>

    <div v-if="latest && !accepted && !working && !alreadyWaiting" class="recovery">
      <button v-if="latest.canSubmitForReview && !latest.submissionId" class="sub-action" type="button" :disabled="busy" @click="requestReview">改为教师审核</button>
      <button v-if="canRetry" class="sub-action" type="button" :disabled="busy" @click="retry">重跑本次测试</button>
      <button v-if="!latest.submissionId" class="sub-action" type="button" :disabled="busy" @click="discard">删除这次草稿</button>
    </div>
  </section>
</template>

<script setup>
import { computed,onBeforeUnmount,onMounted,reactive,ref,watch } from 'vue'
import CourseReport from './CourseReport.vue'
import { courseApi,versionCode } from './courseApi'

const props = defineProps({ task:{ type:Object, required:true } })
const emit = defineEmits(['changed'])
const spec = computed(() => props.task.assessment)
const manual = computed(() => spec.value.mode === 'manual')
const file = ref(null)
const expected = reactive(Object.fromEntries(spec.value.fields.map(({key,example}) => [key,example])))
const attempts = ref([])
const latest = computed(() => attempts.value[0])
const version = ref(versionCode(spec.value.number) + '-v1')
const starter = ref([1,6,12].includes(spec.value.number) ? '从空目录开始' : versionCode(spec.value.number-1) + ' 或教师起始包')
const repository = ref(false)
const repoUrl = ref('')
const commit = ref('')
const frontendUrl = ref('')
const note = ref('')
const localReport = ref(null)
const error = ref('')
const busy = ref(false)
const loaded = ref(false)
const working = computed(() => ['QUEUED','RUNNING'].includes(latest.value?.state))
const accepted = computed(() => props.task.submissionStatus === 'APPROVED' || latest.value?.reviewStatus === 'APPROVED')
const alreadyWaiting = computed(() => latest.value?.reviewStatus === 'PENDING')
const canRetry = computed(() => latest.value?.state === 'READY' && !manual.value && latest.value?.artifactName &&
  !latest.value.submissionId && latest.value.report?.score == null)
let timer
let disposed = false

watch(expected, () => { localReport.value = null })
watch(() => props.task.submissionStatus, load)
function pick(event) {
  file.value = event.target.files?.[0] || null
  localReport.value = null
  error.value = ''
}
function replace(attempt) {
  attempts.value = [attempt, ...attempts.value.filter(item => item.id !== attempt.id)]
}
function versionNext() {
  const used = attempts.value.map(item => Number(/-v(\d+)$/.exec(item.delivery.version)?.[1]) || 0)
  version.value = versionCode(spec.value.number) + '-v' + (Math.max(0,...used) + 1)
}
function schedule() {
  clearTimeout(timer)
  if (!working.value || disposed) return
  timer = setTimeout(async () => {
    try {
      if (!document.hidden) {
        const { data } = await courseApi.attempt(latest.value.id)
        if (disposed) return
        replace(data.data)
        error.value = ''
        if (!working.value) emit('changed')
      }
    } catch { if (!disposed) error.value = '验收进度暂时读不到，稍后会自动刷新。' }
    schedule()
  }, 2400)
}
async function load() {
  try {
    const { data } = await courseApi.drafts(props.task.id)
    if (disposed) return
    attempts.value = data.data
    versionNext()
    loaded.value = true
    schedule()
  } catch {
    if (!disposed) {
      error.value = '读取验收记录失败，可重新进入任务重试。'
    }
  }
}
async function act(action) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try { await action() }
  catch (err) {
    if (!disposed) error.value = err.response?.data?.message || err.message || '操作失败，请稍后重试。'
  } finally { busy.value = false }
}
async function submit(event) {
  const input = event.currentTarget.querySelector('input[type=file]')
  await act(async () => {
    const delivery = {
      version:version.value, starter:starter.value, expected:{...expected},
      repoUrl:repository.value ? repoUrl.value : '', commit:repository.value ? commit.value : '',
      frontendUrl:frontendUrl.value, note:note.value,
    }
    const { data } = await courseApi.create(props.task.id,delivery,repository.value ? null : file.value)
    if (disposed) return
    replace(data.data)
    file.value = null
    if (input) input.value = ''
    localReport.value = null
    versionNext()
    if (manual.value) {
      const response = await courseApi.submit(data.data.id,false)
      if (disposed) return
      replace(response.data.data)
      emit('changed')
    } else schedule()
  })
}
function requestReview() {
  return act(async () => {
    const { data } = await courseApi.submit(latest.value.id,false)
    if (disposed) return
    replace(data.data)
    emit('changed')
  })
}
function retry() {
  return act(async () => {
    const { data } = await courseApi.retry(latest.value.id)
    if (disposed) return
    replace(data.data)
    schedule()
  })
}
function discard() {
  return act(async () => {
    const id = latest.value.id
    await courseApi.discard(id)
    if (!disposed) attempts.value = attempts.value.filter(item => item.id !== id)
  })
}
function selfCheck() {
  return act(async () => {
    if (!file.value || spec.value.fields.some(({key}) => !expected[key])) throw new Error('请选择源码文件并填好预期文字。')
    const { browserAssessment } = await import('./browserAssessment')
    const { nodes } = await browserAssessment(file.value,spec.value,expected)
    if (disposed) return
    const sum = status => nodes.reduce((total,node,index) => total + (status(node) ? spec.value.nodes[index].points : 0), 0)
    const confirmed = sum(node => node.status === 'PASSED')
    const pending = sum(node => !['PASSED','FAILED'].includes(node.status))
    localReport.value = { source:'browser', nodes, confirmed, pending, score:pending ? null : confirmed }
  })
}
onMounted(load)
onBeforeUnmount(() => { disposed = true; clearTimeout(timer) })
</script>

<style scoped>
.task-submit { margin-top:14px; }
.task-submit form { display:grid; gap:9px; }
.task-submit label { display:grid; gap:4px; margin-block:3px; color:#415f4e; font-size:13px; }
.task-submit label strong { color:var(--color-text); }
.task-submit input:not([type=checkbox]),.task-submit textarea { width:100%; min-width:0; border:1px solid #ccdacc; border-radius:7px; padding:7px 8px; font:inherit; background:white; }
.task-submit input[type=file]::file-selector-button { border:0; background:#ebf2ea; color:#275b41; border-radius:5px; padding:5px 7px; cursor:pointer; margin-right:6px; }
.task-submit .checkbox { display:flex; gap:5px; align-items:center; }
.task-submit small { color:#5d7163; }
.options,.attempt-report { color:#4c6756; font-size:12px; }
.options summary,.attempt-report summary { cursor:pointer; width:fit-content; }
.attempt-report { margin-bottom:10px; }.attempt-report :deep(.assessment-report) { padding:10px; margin-block:6px; }
.primary { padding:10px 13px; background:#255f45; color:white; border:0; border-radius:8px; font:inherit; font-weight:700; cursor:pointer; }
.primary:disabled,.sub-action:disabled { opacity:.53; cursor:default; }
.sub-action { border:0; background:none; color:#32634b; padding:4px 3px; font:inherit; font-size:13px; cursor:pointer; }
.sub-action:hover { text-decoration:underline; }
.recovery { display:flex; flex-wrap:wrap; gap:4px 8px; margin-top:7px; }
.passed,.pending,.failed,.action-error { border-radius:7px; padding:8px 9px; font-size:13px; margin:0 0 9px; }
.passed { background:#deefdf; color:#255f42; font-weight:750; }
.pending { background:#eaf0e7; color:#405c4a; }
.failed,.action-error { background:#f8e9e2; color:#8b3d31; }
</style>
