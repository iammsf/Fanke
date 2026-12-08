<template>
  <div class="cp-pb-spacer" :style="{ height: `${heightPx}px` }" aria-hidden="true">
    <span v-if="block.data?.showLine" class="cp-pb-spacer__line" :style="lineCss" />
  </div>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock }>()
const heightPx = computed(() => {
  const n = Number(props.block.data?.height ?? 32)
  return Math.max(4, Math.min(180, Number.isFinite(n) ? n : 32))
})
const lineCss = computed(() => {
  const w = Math.max(1, Math.min(8, Number(props.block.data?.lineWidth ?? 1)))
  const len = Math.max(10, Math.min(100, Number(props.block.data?.lineLength ?? 100)))
  const st = props.block.data?.lineStyle || 'solid'
  const col = props.block.data?.lineColor || 'rgba(36, 30, 24, 0.16)'
  return {
    width: `${len}%`,
    borderTop: `${w}px ${st} ${col}`,
  }
})
</script>

<style scoped>
.cp-pb-spacer {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
}
.cp-pb-spacer__line {
  display: block;
  height: 0;
}
</style>
