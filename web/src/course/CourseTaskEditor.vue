<template>
  <section class="management" aria-label="课程任务编辑">
    <aside class="catalog">
      <label for="course-task-search">查找任务</label>
      <input id="course-task-search" v-model.trim="search" type="search" placeholder="任务编号或标题" />
      <p v-if="loadingCatalog" role="status">正在读取课程…</p>
      <p v-else-if="catalogError" role="alert">
        {{ catalogError }} <button type="button" class="text-button" @click="loadCatalog">重试</button>
      </p>
      <p v-else-if="!groups.length">{{ search ? '没找到匹配的任务' : '当前还没有课程任务' }}</p>
      <div v-else class="catalog-list">
        <div v-for="{ unit, tasks } in groups" :key="unit" class="catalog-group">
          <h2>{{ unit }}</h2>
          <button v-for="task in tasks" :key="task.id" type="button" class="catalog-task"
                  :aria-current="task.id === selectedId ? 'true' : undefined" :disabled="saving"
                  @click="choose(task.id)">
            <strong>{{ versionCode(task.number) }}</strong>
            <span>{{ task.title }}</span>
          </button>
        </div>
      </div>
    </aside>

    <div v-if="loadingTask" class="editor" role="status">正在读取任务…</div>
    <div v-else-if="taskError" class="editor" role="alert">
      {{ taskError }}
      <button type="button" class="text-button" @click="loadTask(selectedId)">重试</button>
    </div>
    <form v-else-if="current" class="editor" @submit.prevent="save">
      <header class="editor-head">
        <div>
          <p>{{ versionCode(current.number) }} · {{ modeName[current.assessment.mode] }}</p>
          <h2>编辑课程任务</h2>
        </div>
        <div class="save-state">
          <span role="status">{{ dirty ? '有未保存的修改' : saved ? '已保存' : '' }}</span>
          <button type="submit" class="button button-primary" :disabled="saving || !dirty">
            {{ saving ? '正在保存…' : '保存修改' }}
          </button>
        </div>
      </header>
      <p v-if="editError" class="error" role="alert">{{ editError }}</p>

      <label class="field" for="course-task-title">
        <strong>任务标题</strong>
        <input id="course-task-title" v-model="draft.title" required maxlength="120" :disabled="saving" />
      </label>

      <section class="field" aria-labelledby="course-tutorial-label">
        <div class="field-heading">
          <label id="course-tutorial-label" for="course-task-tutorial">图文教程</label>
          <div class="text-actions">
            <button type="button" class="text-button" :aria-expanded="showImageField" :disabled="saving"
                    @click="toggleImageField">{{ showImageField ? '收起图片地址' : '插入图片' }}</button>
            <button type="button" class="text-button" :aria-expanded="showPreview"
                    @click="showPreview = !showPreview">{{ showPreview ? '收起预览' : '预览教程' }}</button>
          </div>
        </div>
        <div v-if="showImageField" class="inline-image">
          <input v-model.trim="imageURL" type="text" inputmode="url" aria-label="图片地址" placeholder="https://…"
                 :disabled="saving" @keydown.enter.prevent="imageURL && insertImage()" />
          <button type="button" class="button" :disabled="!imageURL || saving" @click="insertImage">插入</button>
        </div>
        <p v-if="showImageField && imageError" class="error" role="alert">{{ imageError }}</p>
        <textarea id="course-task-tutorial" ref="tutorialInput" v-model="draft.tutorial" rows="15" required
                  :disabled="saving" spellcheck="false" />
      </section>

      <label class="field" for="course-task-video">
        <strong>B 站视频 <small>可选</small></strong>
        <input id="course-task-video" v-model.trim="draft.videoUrl" type="url" :disabled="saving" maxlength="800"
               placeholder="https://www.bilibili.com/video/BV…" />
      </label>
      <p class="helper">也可以把视频地址单独放在教程的一行。复制 B 站视频页的完整地址即可。</p>
      <section v-if="showPreview" class="preview" aria-label="教程预览">
        <TutorialReader :content="draft.tutorial" :video-url="draft.videoUrl" />
      </section>

      <label class="field" for="course-task-requirements">
        <strong>学生提交要求</strong>
        <textarea id="course-task-requirements" v-model="draft.submissionRequirements" rows="5"
                  :disabled="saving" maxlength="12000" placeholder="写明提交什么、文件命名和注意事项" />
      </label>

      <details class="criteria">
        <summary>查看验收标准 <small>{{ current.assessment.nodes.length }} 项</small></summary>
        <ol>
          <li v-for="(node, index) in current.assessment.nodes" :key="index">
            <strong>{{ node.name }} · {{ node.points }} 分</strong>
            <p>{{ node.action }}</p>
            <p>{{ node.expected }}</p>
          </li>
        </ol>
      </details>
    </form>
  </section>
</template>

<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { ElMessageBox } from 'element-plus'
import 'element-plus/es/components/message-box/style/css'
import { adminApi } from '../api/admin'
import TutorialReader from '../components/TutorialReader.vue'
import { bilibiliVideo } from '../components/bilibiliVideo'
import { modeName, versionCode } from './courseApi'

const search = ref('')
const catalog = ref([])
const loadingCatalog = ref(false)
const catalogError = ref('')
const selectedId = ref(null)
const current = ref(null)
const draft = ref(null)
const loadingTask = ref(false)
const taskError = ref('')
const editError = ref('')
const saving = ref(false)
const saved = ref(false)
const showPreview = ref(false)
const showImageField = ref(false)
const imageURL = ref('')
const imageError = ref('')
const tutorialInput = ref(null)
let requestVersion = 0

const groups = computed(() => {
  const query = search.value.toLowerCase()
  const byUnit = new Map()
  for (const task of catalog.value) {
    if (query && ![task.title.toLowerCase(), task.unit.toLowerCase(), versionCode(task.number).toLowerCase(), String(task.number)]
      .some(value => value.includes(query))) continue
    if (!byUnit.has(task.unit)) byUnit.set(task.unit, [])
    byUnit.get(task.unit).push(task)
  }
  return Array.from(byUnit, ([unit, tasks]) => ({ unit, tasks }))
})
const dirty = computed(() => draft.value && Object.keys(draft.value).some(field => draft.value[field] !== current.value?.[field]))

function setCurrent(task) {
  current.value = task
  draft.value = {
    title: task.title, tutorial: task.tutorial, videoUrl: task.videoUrl, submissionRequirements: task.submissionRequirements,
  }
}

async function loadCatalog() {
  loadingCatalog.value = true
  catalogError.value = ''
  try {
    catalog.value = (await adminApi.listCourseTasks()).data.data
    const first = catalog.value[0]
    if (first && selectedId.value == null) await loadTask(first.id)
  } catch (error) {
    catalogError.value = error.response?.data?.message || '课程列表加载失败'
  } finally {
    loadingCatalog.value = false
  }
}

async function choose(id) {
  if (id === selectedId.value || saving.value) return
  if (dirty.value) {
    try {
      await ElMessageBox.confirm('这项任务还有未保存的修改。', '切换任务', {
        confirmButtonText: '放弃修改并切换', cancelButtonText: '继续编辑', type: 'warning',
      })
    } catch { return }
  }
  await loadTask(id)
}

async function loadTask(id) {
  const version = ++requestVersion
  selectedId.value = id
  loadingTask.value = true
  taskError.value = ''
  editError.value = ''
  showPreview.value = false
  showImageField.value = false
  imageURL.value = ''
  imageError.value = ''
  saved.value = false
  current.value = null
  draft.value = null
  try {
    const res = await adminApi.getCourseTask(id)
    if (version === requestVersion) setCurrent(res.data.data)
  } catch (error) {
    if (version === requestVersion) taskError.value = error.response?.data?.message || '任务读取失败'
  } finally {
    if (version === requestVersion) loadingTask.value = false
  }
}

async function save() {
  if (!dirty.value || saving.value) return
  editError.value = ''
  if (draft.value.videoUrl && !bilibiliVideo(draft.value.videoUrl)) {
    editError.value = '请复制 B 站视频页的完整 HTTPS 地址。'
    return
  }
  saving.value = true
  try {
    const res = await adminApi.updateCourseTask(selectedId.value, draft.value)
    const task = res.data.data
    setCurrent(task)
    const summary = catalog.value.find(row => row.id === task.id)
    if (summary) summary.title = task.title
    saved.value = true
  } catch (error) {
    editError.value = error.response?.data?.message || '保存失败，请重试。'
  } finally {
    saving.value = false
  }
}

function toggleImageField() {
  showImageField.value = !showImageField.value
  imageError.value = ''
}

async function insertImage() {
  imageError.value = ''
  let url
  try { url = new URL(imageURL.value) } catch { /* Report invalid URLs below. */ }
  if (!url || !['https:', 'http:'].includes(url.protocol) || url.username || url.password) {
    imageError.value = '请填写可访问的图片地址。'
    return
  }
  const input = tutorialInput.value
  const start = input.selectionStart
  const end = input.selectionEnd
  const description = '图片说明'
  const markdown = '\n\n![' + description + '](<' + url.href + '>)\n\n'
  const text = draft.value.tutorial
  draft.value.tutorial = text.slice(0, start) + markdown + text.slice(end)
  imageURL.value = ''
  showImageField.value = false
  await nextTick()
  input.focus()
  input.setSelectionRange(start + 4, start + 4 + description.length)
}

onMounted(loadCatalog)
</script>

<style scoped>
.management {
  display: grid;
  grid-template-columns: minmax(205px, 1fr) minmax(0, 3fr);
  gap: 24px;
  align-items: start;
}
.catalog, .editor {
  min-width: 0;
  border: 1px solid var(--color-border, #d8dfd7);
  border-radius: 16px;
  background: var(--color-surface, #fff);
  padding: 18px;
}
.catalog > label, .field strong, .field-heading > label { font-weight: 650; }
input, textarea {
  box-sizing: border-box;
  border: 1px solid #bccac2;
  border-radius: 9px;
  width: 100%;
  padding: 9px 11px;
  color: #172d22;
  background: #fff;
  font: inherit;
}
#course-task-search { margin-block: 8px 12px; }
textarea { resize: vertical; line-height: 1.65; }
textarea:focus, input:focus { outline: 2px solid #1a7b5d; outline-offset: 1px; }
.catalog-list { max-height: 69vh; overflow-y: auto; padding-right: 5px; }
.catalog-group + .catalog-group { margin-top: 20px; }
.catalog-group h2 { margin: 8px 0; font-size: 12px; color: #4d6559; }
.catalog-task {
  display: flex;
  align-items: baseline;
  gap: 8px;
  width: 100%;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: inherit;
  padding: 8px 7px;
  text-align: left;
  cursor: pointer;
  font-size: 13px;
}
.catalog-task strong { flex: none; font-size: 11px; color: #3f6655; }
.catalog-task:hover { background: #f2f6f2; }
.catalog-task[aria-current] { background: #e9f2ec; color: #174632; }
.editor { display: grid; gap: 18px; padding: clamp(16px, 3vw, 28px); }
.editor-head, .field-heading, .inline-image, .save-state, .text-actions {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
}
.editor-head, .field-heading { justify-content: space-between; }
.editor-head h2 { margin: 2px 0 0; font-size: clamp(20px, 2vw, 27px); }
.editor-head p, .save-state span, .helper, small { color: #4d6559; font-size: 12px; margin: 0; }
.button, .text-button { cursor: pointer; border-radius: 8px; padding: 7px 11px; font: inherit; }
.button { border: 1px solid #bccac2; background: #fff; color: #174632; }
.button-primary { background: #176a50; color: #fff; border-color: #176a50; font-weight: 650; }
.button:disabled, .text-button:disabled { opacity: .65; cursor: default; }
.text-button { border: 0; background: #f0f6f1; color: #174632; font-size: 13px; }
.field { display: grid; gap: 7px; }
.inline-image input { flex: 1 1 190px; }
.helper { margin-top: -10px; }
.preview, .criteria {
  border: 1px solid #d4e3d9;
  border-radius: 12px;
  background: #f7faf7;
  padding: 12px;
}
.criteria summary { cursor: pointer; font-weight: 600; }
.criteria ol { padding-left: 22px; }
.criteria li + li { margin-top: 10px; }
.criteria p { color: #4d6559; margin: 4px 0; font-size: 13px; }
.error { margin: 0; color: #992421; }
@container staff (max-width: 730px) {
  .management { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .catalog-list { max-height: 230px; }
}
</style>
