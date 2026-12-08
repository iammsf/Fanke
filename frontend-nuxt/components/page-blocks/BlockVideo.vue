<template>
  <figure class="cp-pb-video">
    <div v-if="block.data?.src" class="cp-pb-video__box" :style="{ aspectRatio: ratioCss }">
      <video
        :src="block.data.src"
        :poster="block.data?.poster || undefined"
        :autoplay="Boolean(block.data?.autoplay)"
        :muted="Boolean(block.data?.autoplay)"
        :loop="Boolean(block.data?.loop)"
        controls
        playsinline
        preload="metadata"
      />
    </div>
    <div v-else class="cp-pb-video__placeholder">
      暂未配置视频地址，请在右侧填写站内视频路径（如 /uploads/...）或外部 MP4 链接
    </div>
    <figcaption v-if="block.data?.caption" class="cp-pb-video__caption">{{ block.data.caption }}</figcaption>
  </figure>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock }>()
const ratioCss = computed(() => {
  const r = props.block.data?.aspectRatio
  return r && r !== 'auto' ? r : '16 / 9'
})
</script>

<style scoped>
.cp-pb-video { margin: 0; }
.cp-pb-video__box {
  width: 100%;
  overflow: hidden;
  border-radius: inherit;
  background: #141210;
}
.cp-pb-video__box video {
  width: 100%;
  height: 100%;
  display: block;
  object-fit: cover;
}
.cp-pb-video__placeholder {
  border: 1.5px dashed #d6d0c4;
  border-radius: 12px;
  padding: 46px 16px;
  text-align: center;
  font-size: 13px;
  color: #8a8275;
  background: #fbf9f5;
}
.cp-pb-video__caption {
  margin-top: 8px;
  font-size: 13px;
  opacity: 0.72;
  text-align: center;
}
</style>
