<template>
  <section class="assessment-report" :aria-label="heading">
    <header class="report-heading">
      <div>
        <h3>{{ heading }}</h3>
        <p v-if="source" class="report-source">{{ modeName[source] }}<span v-if="report?.environment"> · {{ report.environment }}</span></p>
      </div>
      <strong v-if="report?.score != null" class="score">{{ report.score }}<span> / 10 分</span></strong>
    </header>
    <p v-if="state === 'QUEUED'" class="report-summary" role="status">正在排队，关闭窗口后仍会继续。</p>
    <p v-else-if="state === 'RUNNING'" class="report-summary" role="status">验收器正在运行当前版本。</p>
    <p v-else-if="report && report.score == null && source !== 'manual'" class="report-summary" role="status">
      已确认 {{ report.confirmed }} 分<span v-if="report.pending">，另 {{ report.pending }} 分待验收</span>
    </p>
    <ol class="rubric-list">
      <li v-for="(node,index) in assessment.nodes" :key="index">
        <div class="node-title">
          <strong>{{ node.name }}</strong>
          <span class="node-points">{{ node.points }} 分</span>
          <span v-if="report?.nodes?.[index]" class="node-status" :class="report.nodes[index].status.toLowerCase()">{{ statuses[report.nodes[index].status] }}</span>
        </div>
        <template v-if="report?.nodes?.[index] && source !== 'manual'">
          <p>{{ report.nodes[index].evidence }}</p>
        </template>
        <template v-else>
          <p>{{ node.action }}</p>
          <p class="expected">{{ node.expected }}</p>
        </template>
      </li>
    </ol>
    <p v-if="report?.regression" class="regression">{{ report.regression }}</p>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { modeName } from './courseApi'
const props = defineProps({ assessment: { type:Object, required:true }, report: Object, state: String })
const source = computed(() => props.report?.source || props.assessment.mode)
const heading = computed(() => props.report?.source === 'manual' ? '人工验收要点' : props.report ? '功能完成度' : '公开验收标准')
const statuses = { PASSED:'通过', FAILED:'功能失败', ENVIRONMENT_BLOCKED:'环境阻塞',
  PREREQUISITE_BLOCKED:'前置阻塞', NOT_RUN:'未完成验收' }
</script>

<style scoped>
.assessment-report { margin-block: 16px; border:1px solid #d9e2d3; background:#f7f9f2; border-radius:12px; padding:15px; min-width:0; }
.report-heading { display:flex; align-items:flex-start; justify-content:space-between; gap:8px 12px; flex-wrap:wrap; }
.report-heading h3 { margin:0; font-size:16px; color:var(--color-text,#233e33); }
.report-source { margin:3px 0 0; font-size:12px; color:#596d60; }
.score { font-size:24px; color:#25624b; line-height:1.2; }
.score span { font-size:13px; font-weight:500; }
.report-summary { padding-block:8px 0; color:#4b6456; }
.rubric-list { display:grid; gap:7px; list-style:none; padding:0; margin:13px 0 0; }
.rubric-list li { border-top:1px solid #e1e6dc; padding:10px 0 1px; overflow-wrap:anywhere; }
.node-title { display:flex; gap:5px 9px; align-items:center; flex-wrap:wrap; font-size:13px; }
.node-points { color:#607067; font-size:12px; }
.node-status { background:#ecefe7; color:#4c6356; border-radius:6px; font-size:12px; padding:2px 7px; }
.node-status.passed { color:#246044; background:#e1efe3; }
.node-status.failed { color:#9a3327; background:#f8e7df; }
.node-status.environment_blocked,.node-status.prerequisite_blocked { color:#745522; background:#f6edd7; }
.rubric-list p,.regression { color:#4e6359; font-size:13px; line-height:1.58; margin:4px 0 0; }
.expected { font-weight:600; }
</style>
