<template>
  <div v-if="record" class="course-evidence">
    <h3>交付版本</h3>
    <dl>
      <div><dt>任务 / 版本</dt><dd>{{ versionCode(record.attempt.assessment.number) }} · {{ record.attempt.delivery.version }}</dd></div>
      <div><dt>起始版本</dt><dd>{{ record.attempt.delivery.starter }}</dd></div>
      <div v-if="record.attempt.artifactName">
        <dt>源码包</dt><dd><button type="button" class="link" :disabled="downloading" @click="download">{{ record.attempt.artifactName }}</button></dd>
      </div>
      <div v-if="record.attempt.digest"><dt>SHA-256</dt><dd class="mono">{{ record.attempt.digest }}</dd></div>
      <div v-if="record.attempt.delivery.repoUrl">
        <dt>仓库</dt>
        <dd><a :href="record.attempt.delivery.repoUrl" rel="noopener noreferrer" target="_blank">{{ record.attempt.delivery.repoUrl }}</a></dd>
      </div>
      <div v-if="record.attempt.delivery.commit"><dt>固定提交</dt><dd class="mono">{{ record.attempt.delivery.commit }}</dd></div>
      <div v-if="record.attempt.delivery.frontendUrl"><dt>前端地址</dt><dd>{{ record.attempt.delivery.frontendUrl }}</dd></div>
      <div v-if="record.attempt.delivery.backendUrl"><dt>后端地址</dt><dd>{{ record.attempt.delivery.backendUrl }}</dd></div>
      <div v-if="record.attempt.delivery.deployment"><dt>部署标识</dt><dd>{{ record.attempt.delivery.deployment }}</dd></div>
      <div v-if="record.attempt.delivery.note"><dt>运行说明</dt><dd>{{ record.attempt.delivery.note }}</dd></div>
      <div><dt>验收记录</dt><dd class="mono">{{ record.attempt.id }} · {{ record.attempt.report?.ruleVersion }}</dd></div>
    </dl>
    <p v-if="error" role="alert">{{ error }}</p>
    <CourseReport :assessment="record.attempt.assessment" :report="record.attempt.report" :state="record.attempt.state" />
    <details v-if="record.reviewerGuide">
      <summary>教师审核要点</summary>
      <TutorialReader :content="record.reviewerGuide" />
    </details>
  </div>
  <p v-else-if="error" role="alert">{{ error }}
    <button type="button" class="link" @click="load">重试</button>
  </p>
</template>

<script setup>
import { ref,watch } from 'vue'
import { courseApi,downloadBlob,versionCode } from './courseApi'
import CourseReport from './CourseReport.vue'
import TutorialReader from '../components/TutorialReader.vue'

const props = defineProps({ submissionId:Number })
const record = ref(null)
const error = ref('')
const downloading = ref(false)
let requestNumber = 0

async function load() {
  const revision = ++requestNumber
  record.value = null
  error.value = ''
  if (!props.submissionId) return
  try {
    const { data } = await courseApi.evidence(props.submissionId)
    if (revision === requestNumber) record.value = data.data
  } catch (err) {
    if (revision === requestNumber && err.response?.status !== 404) error.value = '无法加载本次验收证据'
  }
}

async function download() {
  const item = record.value.attempt
  downloading.value = true
  error.value = ''
  try {
    const { data } = await courseApi.download(item.id)
    downloadBlob(data,item.artifactName)
  } catch { error.value = '暂时无法下载此版本的源码包' }
  finally { downloading.value = false }
}
watch(() => props.submissionId,load,{ immediate:true })
</script>

<style scoped>
.course-evidence { padding:12px 0; min-width:0; }
h3 { font-size:15px; color:#2f5142; margin:0 0 8px; }
dl { display:grid; gap:4px; margin:0; }
dl div { display:grid; grid-template-columns:92px minmax(0,1fr); gap:6px; }
dt { color:#5c7365; }
dd { margin:0; overflow-wrap:anywhere; white-space:pre-wrap; }
.mono { font:12px/1.6 ui-monospace,monospace; }
summary { color:var(--color-primary,#245e47); cursor:pointer; font-weight:700; }
.link,a { border:0; background:none; padding:0; font:inherit; color:var(--color-primary,#245e47); text-decoration:underline; cursor:pointer; overflow-wrap:anywhere; text-align:left; }
</style>
