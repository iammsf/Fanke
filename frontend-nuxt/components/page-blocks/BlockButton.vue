<template>
  <div class="cp-pb-buttons" :class="`align-${align}`" :style="{ gap: `${gap}px` }">
    <template v-for="(item, idx) in items" :key="idx">
      <span
        v-if="inlineActive"
        :ref="(el) => setBtnRef(idx, el)"
        class="cp-pb-btn-item cp-pb-btn-item--editing"
        :class="[`variant-${item.variant || 'primary'}`, `size-${item.size || 'md'}`]"
        :style="btnInlineStyle(item)"
        contenteditable="true"
        @click.stop
        @input="onBtnInput(idx, $event)"
        @blur="onBtnInput(idx, $event)"
        @keydown.enter.prevent="$emit('inline-done')"
      >{{ item.text || '按钮' }}</span>
      <a
        v-else
        :href="editable ? undefined : safeHref(item.href)"
        :target="!editable && item.newTab ? '_blank' : undefined"
        :rel="!editable && item.newTab ? 'noopener noreferrer' : undefined"
        class="cp-pb-btn-item"
        :class="[`variant-${item.variant || 'primary'}`, `size-${item.size || 'md'}`]"
        :style="btnInlineStyle(item)"
        @click="editable && $event.preventDefault()"
      >
        {{ item.text || '按钮' }}
      </a>
    </template>
  </div>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock; editable?: boolean; inlineActive?: boolean }>()
const emit = defineEmits<{
  'inline-change': [data: Record<string, any>]
  'inline-done': []
}>()

const align = computed(() => props.block.style?.align || 'left')
const gap = computed(() => Number(props.block.data?.gap ?? 12))
const items = computed(() => (Array.isArray(props.block.data?.items) ? props.block.data.items : []))
const btnRefs = new Map<number, HTMLElement>()

function setBtnRef(idx: number, el: any) {
  if (el) btnRefs.set(idx, el as HTMLElement)
  else btnRefs.delete(idx)
}

watch(
  () => props.inlineActive,
  async (active) => {
    if (!active) return
    await nextTick()
    btnRefs.get(0)?.focus()
  },
)

function onBtnInput(idx: number, e: Event) {
  if (!props.inlineActive) return
  const txt = ((e.target as HTMLElement).textContent || '').trim()
  const next = items.value.map((it: any, i: number) => (i === idx ? { ...it, text: txt } : it))
  emit('inline-change', { ...(props.block.data || {}), items: next })
}

function safeHref(v: any): string {
  const s = String(v || '').trim()
  return /^(https?:\/\/|\/(?!\/)|mailto:|tel:)/i.test(s) ? s : '#'
}

function btnInlineStyle(item: any): Record<string, string> {
  const css: Record<string, string> = {}
  if (item.bgColor) css.backgroundColor = item.bgColor
  if (item.textColor) css.color = item.textColor
  if (item.bgColor && item.variant === 'outline') css.borderColor = item.bgColor
  return css
}
</script>

<style scoped>
.cp-pb-buttons {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
}
.cp-pb-buttons.align-left { justify-content: flex-start; }
.cp-pb-buttons.align-center { justify-content: center; }
.cp-pb-buttons.align-right { justify-content: flex-end; }
.cp-pb-btn-item {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  font-weight: 600;
  text-decoration: none;
  border: 1.5px solid transparent;
  cursor: pointer;
  transition: transform 0.14s ease, opacity 0.14s ease;
}
.cp-pb-btn-item--editing {
  cursor: text;
  outline: 2px dashed #7c5cff;
  outline-offset: 2px;
}
.cp-pb-btn-item:hover { transform: translateY(-1px); opacity: 0.92; }
.cp-pb-btn-item.size-sm { padding: 7px 16px; font-size: 13px; }
.cp-pb-btn-item.size-md { padding: 10px 22px; font-size: 14.5px; }
.cp-pb-btn-item.size-lg { padding: 13px 30px; font-size: 16px; }
.cp-pb-btn-item.variant-primary { background: #c89d54; color: #1c1610; }
.cp-pb-btn-item.variant-dark { background: #2c2520; color: #ffffff; }
.cp-pb-btn-item.variant-outline { background: transparent; border-color: currentColor; color: inherit; }
.cp-pb-btn-item.variant-soft { background: #f2ece1; color: #5b431f; }
</style>
