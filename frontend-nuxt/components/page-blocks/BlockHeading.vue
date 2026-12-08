<template>
  <header class="cp-pb-heading" :class="[`align-${align}`, { 'is-inline': inlineActive }]">
    <p
      v-if="block.data?.eyebrow || inlineActive"
      class="cp-pb-heading__eyebrow"
      :class="{ 'cp-inline-editable': inlineActive }"
      :contenteditable="inlineActive ? 'true' : undefined"
      data-placeholder="眉标（可选）"
      @click="inlineActive && $event.stopPropagation()"
      @input="onFieldInput('eyebrow', $event)"
      @blur="onFieldInput('eyebrow', $event)"
      @keydown.enter.prevent="$emit('inline-done')"
    >{{ block.data?.eyebrow || '' }}</p>
    <component
      :is="tag"
      ref="titleRef"
      class="cp-pb-heading__title"
      :class="{ 'cp-inline-editable': inlineActive }"
      :style="titleStyle"
      :contenteditable="inlineActive ? 'true' : undefined"
      @click="inlineActive && $event.stopPropagation()"
      @input="onFieldInput('title', $event)"
      @blur="onFieldInput('title', $event)"
      @keydown.enter.prevent="$emit('inline-done')"
    >{{ block.data?.title || '章节标题' }}</component>
    <p
      v-if="block.data?.subtitle || inlineActive"
      class="cp-pb-heading__sub"
      :class="{ 'cp-inline-editable': inlineActive }"
      :contenteditable="inlineActive ? 'true' : undefined"
      data-placeholder="副标题说明（可选）"
      @click="inlineActive && $event.stopPropagation()"
      @input="onFieldInput('subtitle', $event)"
      @blur="onFieldInput('subtitle', $event)"
      @keydown.enter.prevent="$emit('inline-done')"
    >{{ block.data?.subtitle || '' }}</p>
    <div v-if="block.data?.divider" class="cp-pb-heading__bar" />
  </header>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock; inlineActive?: boolean }>()
const emit = defineEmits<{
  'inline-change': [data: Record<string, any>]
  'inline-done': []
}>()

const titleRef = ref<HTMLElement | null>(null)
const align = computed(() => props.block.style?.align || 'center')
const allowedTags = new Set(['h1', 'h2', 'h3', 'h4', 'h5'])
const tag = computed(() => {
  const lv = String(props.block.data?.level || 'h2')
  return allowedTags.has(lv) ? lv : 'h2'
})
const titleStyle = computed(() => {
  const css: Record<string, string> = {}
  if (props.block.style?.fontSize) css.fontSize = `${props.block.style.fontSize}px`
  if (props.block.style?.fontWeight) css.fontWeight = props.block.style.fontWeight
  if (props.block.style?.lineHeight) css.lineHeight = String(props.block.style.lineHeight)
  return css
})

watch(
  () => props.inlineActive,
  async (active) => {
    if (!active) return
    await nextTick()
    titleRef.value?.focus()
  },
)

function onFieldInput(key: string, e: Event) {
  if (!props.inlineActive) return
  const el = e.target as HTMLElement
  const val = (el.textContent || '').replace(/\u00a0/g, ' ').trimEnd()
  emit('inline-change', { ...(props.block.data || {}), [key]: val })
}
</script>

<style scoped>
.cp-pb-heading.align-left { text-align: left; }
.cp-pb-heading.align-center { text-align: center; }
.cp-pb-heading.align-right { text-align: right; }
.cp-pb-heading__eyebrow {
  margin: 0 0 8px;
  font-size: 12px;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  color: #a17835;
  font-weight: 600;
}
.cp-pb-heading__title {
  margin: 0;
  line-height: 1.28;
  color: inherit;
  font-weight: 700;
}
h1.cp-pb-heading__title { font-size: clamp(28px, 3.8vw, 42px); }
h2.cp-pb-heading__title { font-size: clamp(22px, 2.8vw, 32px); }
h3.cp-pb-heading__title { font-size: clamp(18px, 2.2vw, 24px); }
h4.cp-pb-heading__title { font-size: 18px; }
h5.cp-pb-heading__title { font-size: 16px; }
.cp-pb-heading__sub {
  margin: 10px auto 0;
  max-width: 680px;
  font-size: 15px;
  line-height: 1.7;
  opacity: 0.8;
}
.cp-pb-heading.align-left .cp-pb-heading__sub { margin-left: 0; }
.cp-pb-heading.align-right .cp-pb-heading__sub { margin-right: 0; }
.cp-pb-heading__bar {
  width: 52px;
  height: 3px;
  background: #c89d54;
  border-radius: 999px;
  margin: 14px auto 0;
}
.cp-pb-heading.align-left .cp-pb-heading__bar { margin-left: 0; }
.cp-pb-heading.align-right .cp-pb-heading__bar { margin-right: 0; }
.cp-inline-editable {
  outline: 1px dashed rgba(124, 92, 255, 0.55);
  border-radius: 4px;
  padding: 2px 6px;
  min-height: 1.2em;
  cursor: text;
}
.cp-inline-editable:empty::before {
  content: attr(data-placeholder);
  opacity: 0.4;
}
</style>
