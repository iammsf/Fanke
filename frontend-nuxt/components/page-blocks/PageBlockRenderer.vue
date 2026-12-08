<template>
  <div
    class="cp-pb-page"
    :class="viewportClass"
    :style="{
      backgroundColor: doc?.theme?.bgColor || undefined,
      '--cp-pb-max': doc?.theme?.maxWidth || '1120px',
    }"
  >
    <div class="cp-pb-flow">
      <PageBlockNode v-for="block in doc?.blocks || []" :key="block.id" :block="block" :editable="editable" />
    </div>
  </div>
</template>

<script setup lang="ts">
import type { PageLayoutDoc } from './types'
import PageBlockNode from './PageBlockNode.vue'

const props = defineProps<{
  doc: PageLayoutDoc
  editable?: boolean
  viewport?: 'desktop' | 'tablet' | 'mobile'
}>()

const viewportClass = computed(() => {
  if (props.viewport === 'mobile') return 'cp-pb-page--mobile'
  if (props.viewport === 'tablet') return 'cp-pb-page--tablet'
  return ''
})
</script>

<style scoped>
.cp-pb-page {
  width: 100%;
  color: var(--text, #211d18);
  font-family: var(--font, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif);
}
.cp-pb-flow {
  width: min(100%, var(--cp-pb-max, 1120px));
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
</style>
