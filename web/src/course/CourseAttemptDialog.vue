<template>
  <el-dialog v-model="visible" title="作品验收与提交" width="min(880px, calc(100% - 24px))" top="4dvh"
             :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy">
    <form v-if="task" class="course-delivery" @submit.prevent="save">
      <header>
        <span class="course-code">{{ versionCode(spec.number) }} · {{ modeName[spec.mode] }}</span>
        <h2>{{ task.title }}</h2>
        <p>每次验收对应一个完整版本。教师查看同一版本的源码和结果，再决定是否通过。</p>
      </header>
      <nav v-if="drafts.length" class="drafts" aria-label="待提交版本">
        <button v-for="draft in drafts" :key="draft.id" type="button"
                :aria-pressed="current?.id === draft.id" :disabled="busy"
                @click="selectDraft(draft)">{{ draft.delivery.version }} <small>{{ draft.state === 'READY' ? '待提交' : '验收中' }}</small></button>
        <button v-if="current" type="button" :disabled="busy" @click="newDraft">新建版本</button>
      </nav>
      <p v-if="error" class="delivery-error" role="alert">{{ error }}</p>
      <template v-if="current">
        <dl class="delivery-meta">
          <div><dt>当前版本</dt><dd>{{ current.delivery.version }}</dd></div>
          <div><dt>起始版本</dt><dd>{{ current.delivery.starter }}</dd></div>
          <div v-if="current.digest"><dt>源码摘要</dt><dd class="digest">{{ current.digest }}</dd></div>
          <div v-if="current.delivery.commit"><dt>仓库提交</dt><dd class="digest">{{ current.delivery.commit }}</dd></div>
        </dl>
        <CourseReport :assessment="spec" :report="current.report" :state="current.state" />
        <div class="delivery-actions">
          <button v-if="current.state !== 'RUNNING'" type="button" :disabled="busy" @click="discard">删除草稿</button>
          <button v-if="canRetry" type="button" :disabled="busy" @click="retry">重新验收</button>
          <button type="button" class="primary" :disabled="busy" @click="send(current.state !== 'READY')">
            {{ current.state === 'READY' ? '提交教师审核' : '跳过自动验收并提交教师' }}
          </button>
        </div>
      </template>
      <template v-else>
        <fieldset class="source-picker">
          <legend>交付方式</legend>
          <label><input type="radio" v-model="source" value="file" /> 上传作品</label>
          <label><input type="radio" v-model="source" value="git" /> 固定仓库版本</label>
        </fieldset>
        <div class="details-grid">
          <label>版本标记 <input v-model.trim="version" required maxlength="40" /></label>
          <label>起始版本 <input v-model.trim="starter" :placeholder="spec.starter" required maxlength="180" /></label>
          <template v-if="source === 'file'">
            <label class="wide">完整作品
              <input ref="fileInput" type="file" :accept="spec.number === 1 ? '.html,.zip' : '.zip'" @change="chooseFile" />
              <small>{{ spec.number === 1 ? '可选 index.html 或 ZIP' : '打包当前完整 ZIP' }} · {{ spec.mode === 'manual' ? '80 MiB' : '16 MiB' }} 以内</small>
            </label>
            <label v-for="field in spec.fields" :key="field.key">{{ field.label }}
              <input v-model.trim="expected[field.key]" required maxlength="200" />
            </label>
          </template>
          <template v-else>
            <label class="wide">HTTPS 仓库地址 <input v-model.trim="repoUrl" type="url" required maxlength="600" /></label>
            <label class="wide">完整提交 ID <input v-model.trim="commit" required maxlength="40" pattern="[0-9a-fA-F]{40}" /></label>
            <p class="wide">教师按此版本查看仓库。需使用自动验收时请选择上传作品。</p>
          </template>
          <label v-if="spec.number >= 13">前端运行地址 <input v-model.trim="frontendUrl" type="url" maxlength="500" placeholder="选填" /></label>
          <label v-if="spec.number >= 13 && spec.number !== 25">后端运行地址 <input v-model.trim="backendUrl" type="url" maxlength="500" placeholder="选填" /></label>
          <label v-if="spec.number >= 35" class="wide">部署版本或目录标识 <input v-model.trim="deployment" maxlength="200" placeholder="例 taskboard-t40-v1" /></label>
          <label v-if="spec.number >= 6" class="wide">运行说明 <textarea v-model.trim="note" rows="2" maxlength="2000" placeholder="可以填写启动命令或教师验收需要的操作"></textarea></label>
        </div>
        <CourseReport v-if="localReport" :assessment="spec" :report="localReport" />
        <div class="delivery-actions">
          <button v-if="spec.mode === 'browser' && source === 'file'" type="button" :disabled="busy || !file"
                  @click="runBrowser">{{ busy ? '请稍候…' : '在浏览器自测' }}</button>
          <button class="primary" type="submit" :disabled="busy || (source === 'file' && !file)">
            {{ busy ? '请稍候…' : spec.mode === 'script' && source === 'file' ? '保存并开始后台验收' : '保存当前版本' }}
          </button>
        </div>
      </template>
    </form>
  </el-dialog>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import 'element-plus/es/components/message/style/css'
import { courseApi, modeName, versionCode } from './courseApi'
import CourseReport from './CourseReport.vue'

const props = defineProps({ task:Object })
const emit = defineEmits(['done'])
const spec = computed(() => props.task.assessment)
const visible = ref(false)
const current = ref(null)
const drafts = ref([])
const busy = ref(false)
const error = ref('')
const file = ref(null)
const fileInput = ref(null)
const source = ref('file')
const version = ref('')
const starter = ref('')
const repoUrl = ref('')
const commit = ref('')
const frontendUrl = ref('')
const backendUrl = ref('')
const deployment = ref('')
const note = ref('')
const expected = ref({})
const localReport = ref(null)
let localDigest = ''
let draftRevision = 0
let timer = null

const canRetry = computed(() => current.value?.state === 'READY' && spec.value.mode === 'script'
  && !!current.value.artifactName && current.value.report?.score == null)

function clearReport() {
  localDigest = ''
  localReport.value = null
}

watch(expected,clearReport,{ deep:true, flush:'sync' })

function chooseFile(event) {
  file.value = event.target.files?.[0] || null
  error.value = ''
  clearReport()
}

function newDraft() {
  draftRevision++
  stopPolling()
  current.value = null
  source.value = 'file'
  version.value = versionCode(spec.value.number) + '-v' + (drafts.value.length + 1)
  starter.value = [1,6,12].includes(spec.value.number) ? '从空目录开始' : ''
  repoUrl.value = commit.value = frontendUrl.value = backendUrl.value = deployment.value = note.value = ''
  expected.value = Object.fromEntries(spec.value.fields.map(field => [field.key,field.example]))
  file.value = null
  if (fileInput.value) fileInput.value.value = ''
  error.value = ''
  clearReport()
}

async function open() {
  visible.value = true
  drafts.value = []
  newDraft()
  const revision = draftRevision
  try {
    const { data } = await courseApi.drafts(props.task.id)
    if (visible.value && revision === draftRevision) {
      drafts.value = data.data
      if (drafts.value.length) selectDraft(drafts.value[0])
    }
  } catch (err) {
    if (visible.value && revision === draftRevision) showError(err,'读取草稿失败')
  }
}

function stopPolling() { clearTimeout(timer); timer = null }
function selectDraft(draft) {
  draftRevision++
  stopPolling()
  current.value = draft
  error.value = ''
  poll()
}

function replaceVersion(v) {
  current.value = v
  drafts.value = [v, ...drafts.value.filter(row => row.id !== v.id)]
}

function poll() {
  if (!visible.value || !current.value || current.value.state === 'READY') return
  const id = current.value.id
  const revision = draftRevision
  timer = setTimeout(async () => {
    try {
      const { data } = await courseApi.attempt(id)
      if (visible.value && revision === draftRevision) {
        replaceVersion(data.data)
        error.value = ''
      }
    } catch {
      if (visible.value && revision === draftRevision) error.value = '暂时读不到验收进度，连接恢复后会继续刷新。'
    }
    if (revision === draftRevision) poll()
  },2500)
}
watch(visible, open => { if (!open) { draftRevision++; stopPolling() } })
onBeforeUnmount(stopPolling)

function showError(err,fallback) { error.value = err.response?.data?.message || err.message || fallback }

async function runBrowser() {
  if (!file.value || busy.value) return false
  if (spec.value.fields.some(field => !expected.value[field.key])) {
    error.value = '先填写这次自测使用的文字。'
    return false
  }
  busy.value = true
  error.value = ''
  const selected = file.value
  const input = { ...expected.value }
  try {
    const { browserAssessment } = await import('./browserAssessment')
    const tested = await browserAssessment(selected,spec.value,input)
    if (selected !== file.value || JSON.stringify(input) !== JSON.stringify(expected.value)) return false
    const nodes = tested.nodes
    localDigest = tested.digest
    let confirmed = 0
    let pending = 0
    nodes.forEach((node,index) => {
      if (node.status === 'PASSED') confirmed += spec.value.nodes[index].points
      if (!['PASSED','FAILED'].includes(node.status)) pending += spec.value.nodes[index].points
    })
    localReport.value = { source:'browser', nodes, confirmed, pending, score:pending ? null : confirmed }
    return true
  } catch (err) { showError(err,'无法读取所选网页') }
  finally { busy.value = false }
  return false
}

async function save() {
  if (busy.value || (source.value === 'file' && !file.value)) return
  error.value = ''
  if (source.value === 'file' && spec.value.mode === 'browser' && !localReport.value) {
    if (!await runBrowser()) return
  }
  const withFile = source.value === 'file'
  const data = { version:version.value, starter:starter.value,
    frontendUrl:frontendUrl.value, backendUrl:backendUrl.value, deployment:deployment.value, note:note.value,
    expected:withFile ? expected.value : undefined,
    repoUrl:withFile ? undefined : repoUrl.value, commit:withFile ? undefined : commit.value,
    digest:withFile ? localDigest : undefined, browserNodes:withFile ? localReport.value?.nodes : undefined }
  await act(async () => {
    const { data: response } = await courseApi.create(props.task.id,data,withFile ? file.value : null)
    replaceVersion(response.data)
    poll()
  },'保存失败')
}

async function retry() {
  await act(async () => {
    const { data } = await courseApi.retry(current.value.id)
    replaceVersion(data.data)
    stopPolling()
    poll()
  },'无法重试')
}

async function discard() {
  await act(async () => {
    const id=current.value.id
    await courseApi.discard(id)
    drafts.value=drafts.value.filter(row => row.id !== id)
    newDraft()
  },'无法删除草稿')
}

async function send(manual) {
  await act(async () => {
    await courseApi.submit(current.value.id,manual)
    ElMessage.success('已提交教师审核')
    visible.value=false
    emit('done')
  },'提交审核失败')
}

async function act(action,fallback) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try { await action() }
  catch (err) { showError(err,fallback) }
  finally { busy.value = false }
}

defineExpose({ open })
</script>

<style scoped>
.course-delivery { color:var(--color-text,#233e33); }
.course-delivery h2 { font-size:clamp(20px,3vw,25px); margin:4px 0 5px; }
.course-delivery header p,.details-grid small,.details-grid p { color:#596d60; font-size:13px; }
.course-code { color:#3b6553; font-weight:700; font-size:13px; }
.drafts,.delivery-actions { display:flex; gap:8px; flex-wrap:wrap; margin:14px 0 0; }
.delivery-actions { justify-content:flex-end; }
.drafts button,.delivery-actions button { padding:7px 12px; min-height:40px; border:1px solid #cbd8c9; border-radius:8px; background:#fff; color:#265742; cursor:pointer; }
.drafts small { color:#627266; margin-left:3px; }
.drafts button[aria-pressed="true"] { background:#e7f0e2; border-color:#749b85; }
.delivery-actions .primary { background:#245f46; color:#fff; border-color:#245f46; font-weight:700; }
button:disabled { opacity:.55; cursor:default; }
.source-picker { display:flex; gap:9px 18px; flex-wrap:wrap; border:0; margin-block:15px 8px; padding:0; }
.source-picker legend { font-weight:700; margin-bottom:6px; }
.details-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:10px 14px; }
.details-grid label { display:grid; gap:4px; color:#314e40; font-weight:600; }
.details-grid input,.details-grid textarea { width:100%; min-width:0; min-height:40px; border:1px solid #c8d6c8; border-radius:7px; padding:7px 9px; font:inherit; background:white; color:#263e33; }
.details-grid small { font-weight:400; }
.details-grid .wide { grid-column:1/-1; }
.delivery-error { background:#fbebe5; color:#98372b; padding:9px 11px; border-radius:8px; margin-block:10px; }
.delivery-meta { display:grid; gap:6px; margin:14px 0 0; }
.delivery-meta div { display:flex; gap:8px; flex-wrap:wrap; }
.delivery-meta dt { color:#556c5f; }
.delivery-meta dd { margin:0; overflow-wrap:anywhere; }
.digest { font-family:ui-monospace,monospace; }
@media(max-width:600px) { .details-grid { grid-template-columns:1fr; } .delivery-actions button { flex:1 1 auto; } }
</style>
