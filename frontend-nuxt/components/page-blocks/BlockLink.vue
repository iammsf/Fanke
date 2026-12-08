<template>
  <nav
    class="cp-pb-links"
    :class="[`layout-${layout}`, `align-${align}`, { 'no-underline': block.data?.underline === false }]"
    :style="{ gap: `${gap}px` }"
  >
    <template v-for="(item, idx) in items" :key="idx">
      <span v-if="inlineActive" class="cp-pb-link-item cp-pb-link-item--editing" @click.stop>
        <span
          :ref="(el) => setLinkRef(idx, el)"
          contenteditable="true"
          @input="onLinkInput(idx, $event)"
          @blur="onLinkInput(idx, $event)"
          @keydown.enter.prevent="$emit('inline-done')"
        >{{ item.label || '链接文字' }}</span>
        <span v-if="block.data?.showArrow !== false" aria-hidden="true">→</span>
      </span>
      <a
        v-else
        :href="editable ? undefined : safeHref(item.href)"
        :target="!editable && item.newTab ? '_blank' : undefined"
        :rel="!editable && item.newTab ? 'noopener noreferrer' : undefined"
        class="cp-pb-link-item"
        @click="editable && $event.preventDefault()"
      >
        <span>{{ item.label || '链接文字' }}</span>
        <span v-if="block.data?.showArrow !== false" aria-hidden="true">→</span>
      </a>
    </template>
  </nav>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock; editable?: boolean; inlineActive?: boolean }>()
const emit = defineEmits<{
  'inline-change': [data: Record<string, any>]
  'inline-done': []
}>()

const align = computed(() => props.block.style?.align || 'left')
const layout = computed(() => (props.block.data?.layout === 'column' ? 'column' : 'row'))
const gap = computed(() => Number(props.block.data?.gap ?? 16))
const items = computed(() => (Array.isArray(props.block.data?.items) ? props.block.data.items : []))
const linkRefs = new Map<number, HTMLElement>()

function setLinkRef(idx: number, el: any) {
  if (el) linkRefs.set(idx, el as HTMLElement)
  else linkRefs.delete(idx)
}

watch(
  () => props.inlineActive,
  async (active) => {
    if (!active) return
    await nextTick()
    linkRefs.get(0)?.focus()
  },
)

function onLinkInput(idx: number, e: Event) {
  if (!props.inlineActive) return
  const txt = ((e.target as HTMLElement).textContent || '').trim()
  const next = items.value.map((it: any, i: number) => (i === idx ? { ...it, label: txt } : it))
  emit('inline-change', { ...(props.block.data || {}), items: next })
}

function safeHref(v: any): string {
  const s = String(v || '').trim()
  return /^(https?:\/\/|\/(?!\/)|mailto:|tel:)/i.test(s) ? s : '#'
}
</script>

<style scoped>
.cp-pb-links { display: flex; flex-wrap: wrap; }
.cp-pb-links.layout-column { flex-direction: column; }
.cp-pb-links.align-left { justify-content: flex-start; align-items: flex-start; }
.cp-pb-links.align-center { justify-content: center; align-items: center; }
.cp-pb-links.align-right { justify-content: flex-end; align-items: flex-end; }
.cp-pb-link-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: #9c722f;
  font-weight: 600;
  font-size: inherit;
  text-decoration: underline;
  text-underline-offset: 4px;
  cursor: pointer;
}
.cp-pb-link-item--editing [contenteditable="true"] {
  outline: 1px dashed #7c5cff;
  border-radius: 4px;
  padding: 1px 5px;
  cursor: text;
}
.cp-pb-links.no-underline .cp-pb-link-item { text-decoration: none; }
.cp-pb-link-item:hover { opacity: 0.82; }
</style>
