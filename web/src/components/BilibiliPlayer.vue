<template>
  <div class="tutorial-video">
    <div class="video-controls">
      <button type="button" :aria-expanded="playing" :aria-controls="frameId" @click="playing = !playing">
        <span aria-hidden="true">{{ playing ? '−' : '▶' }}</span>
        {{ playing ? '收起视频' : '播放视频' }}
      </button>
      <span v-if="label" class="video-label">{{ label }}</span>
      <a :href="video.watchUrl" target="_blank" rel="noopener noreferrer">在 B 站打开 <span aria-hidden="true">↗</span></a>
    </div>
    <div :id="frameId">
      <iframe v-if="playing" :src="video.embedUrl" :title="label || 'B 站教学视频'"
              loading="lazy" allowfullscreen sandbox="allow-scripts allow-same-origin"
              referrerpolicy="no-referrer"></iframe>
    </div>
  </div>
</template>

<script setup>
import { ref, useId } from 'vue'

defineProps({
  video: { type: Object, required: true },
  label: { type: String, default: '' }
})
const playing = ref(false)
const frameId = useId()
</script>

<style scoped>
.tutorial-video {
  margin-block: 14px;
  padding: 10px;
  background: var(--color-surface, #f7faf4);
  border: 1px solid var(--color-border, #d5dfd2);
  border-radius: 10px;
}
.video-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 12px;
}
.video-controls button {
  padding: 5px 10px;
  min-height: 36px;
  border: 1px solid var(--color-border, #bfcfbe);
  border-radius: 7px;
  background: transparent;
  color: var(--color-primary, #245845);
  cursor: pointer;
  font: inherit;
  font-size: 13px;
  font-weight: 650;
}
.video-controls button span { margin-inline-end: 3px; font-size: 11px; }
.video-label { font-size: 14px; overflow-wrap: anywhere; }
.video-controls a { margin-inline-start: auto; color: var(--color-primary, #245845); font-size: 13px; text-underline-offset: 3px; }
iframe {
  display: block;
  width: 100%;
  aspect-ratio: 16 / 9;
  margin-top: 10px;
  border: 0;
  border-radius: 8px;
  background: #161d18;
}
</style>
