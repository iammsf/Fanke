<template>
  <section class="cp-pb-split" :class="{ 'is-right': block.data?.imagePosition === 'right' }">
    <div class="cp-pb-split__media">
      <img
        v-if="block.data?.image"
        :src="block.data.image"
        :alt="block.data?.imageAlt || block.data?.title || ''"
        loading="lazy"
      />
      <div v-else class="cp-pb-split__placeholder">请在右侧选择配图</div>
    </div>
    <div class="cp-pb-split__body">
      <p
        v-if="block.data?.eyebrow || inlineActive"
        class="cp-pb-split__eyebrow"
        :class="{ 'cp-inline-editable': inlineActive }"
        :contenteditable="inlineActive ? 'true' : undefined"
        @click="inlineActive && $event.stopPropagation()"
        @input="onField('eyebrow', $event)"
        @blur="onField('eyebrow', $event)"
      >{{ block.data?.eyebrow || '' }}</p>
      <h2
        ref="titleRef"
        class="cp-pb-split__title"
        :class="{ 'cp-inline-editable': inlineActive }"
        :contenteditable="inlineActive ? 'true' : undefined"
        @click="inlineActive && $event.stopPropagation()"
        @input="onField('title', $event)"
        @blur="onField('title', $event)"
        @keydown.enter.prevent="$emit('inline-done')"
      >{{ block.data?.title || '图文并排标题' }}</h2>
      <div
        v-if="inlineActive"
        ref="htmlRef"
        class="cp-pb-split__html cp-inline-editable"
        contenteditable="true"
        @click.stop
        @input="onHtmlInput"
        @blur="onHtmlInput"
      />
      <div v-else class="cp-pb-split__html" v-html="block.data?.html || ''" />
      <div v-if="block.data?.ctaText" class="cp-pb-split__actions">
        <a
          :href="editable ? undefined : safeHref(block.data?.ctaHref)"
          class="cp-pb-split__btn"
          @click="editable && $event.preventDefault()"
        >
          {{ block.data.ctaText }}
        </a>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock; editable?: boolean; inlineActive?: boolean }>()
const emit = defineEmits<{
  'inline-change': [data: Record<string, any>]
  'inline-done': []
}>()

const titleRef = ref<HTMLElement | null>(null)
const htmlRef = ref<HTMLElement | null>(null)

watch(
  () => props.inlineActive,
  async (active) => {
    if (!active) return
    await nextTick()
    if (htmlRef.value) htmlRef.value.innerHTML = props.block.data?.html || '<p></p>'
    titleRef.value?.focus()
  },
)

function onField(key: string, e: Event) {
  if (!props.inlineActive) return
  const txt = ((e.target as HTMLElement).textContent || '').trimEnd()
  emit('inline-change', { ...(props.block.data || {}), [key]: txt })
}

function onHtmlInput() {
  if (!props.inlineActive || !htmlRef.value) return
  emit('inline-change', { ...(props.block.data || {}), html: htmlRef.value.innerHTML })
}

function safeHref(v: any): string {
  const s = String(v || '').trim()
  return /^(https?:\/\/|\/(?!\/)|mailto:|tel:)/i.test(s) ? s : '#'
}
</script>

<style scoped>
.cp-pb-split {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.08fr);
  gap: clamp(20px, 4vw, 44px);
  align-items: center;
}
.cp-pb-split.is-right .cp-pb-split__media { order: 2; }
.cp-pb-split.is-right .cp-pb-split__body { order: 1; }
.cp-pb-split__media img { width: 100%; height: auto; display: block; border-radius: 12px; object-fit: cover; box-shadow: 0 10px 26px rgba(24, 20, 16, 0.08); }
.cp-pb-split__placeholder {
  border: 1.5px dashed #d6d0c4; border-radius: 12px; min-height: 220px;
  display: flex; align-items: center; justify-content: center; color: #8a8275; background: #fbf9f5; font-size: 13px;
}
.cp-pb-split__eyebrow { margin: 0 0 8px; font-size: 12px; letter-spacing: 0.14em; text-transform: uppercase; color: #a17835; font-weight: 600; }
.cp-pb-split__title { margin: 0 0 12px; font-size: clamp(22px, 2.4vw, 30px); line-height: 1.3; }
.cp-pb-split__html { font-size: 15.5px; line-height: 1.8; opacity: 0.9; }
.cp-pb-split__html :deep(p) { margin: 0 0 0.8em; }
.cp-pb-split__html :deep(p:last-child) { margin-bottom: 0; }
.cp-pb-split__actions { margin-top: 20px; }
.cp-pb-split__btn { display: inline-flex; align-items: center; padding: 10px 22px; border-radius: 999px; background: #2c2520; color: #fff; text-decoration: none; font-size: 14px; font-weight: 600; }
.cp-inline-editable { outline: 1px dashed rgba(124, 92, 255, 0.65); border-radius: 4px; padding: 2px 6px; cursor: text; }
@media (max-width: 767px) {
  .cp-pb-split { grid-template-columns: 1fr; }
  .cp-pb-split.is-right .cp-pb-split__media { order: 0; }
  .cp-pb-split.is-right .cp-pb-split__body { order: 0; }
}
:global(.cp-pb-page--mobile) .cp-pb-split { grid-template-columns: 1fr; }
:global(.cp-pb-page--mobile) .cp-pb-split.is-right .cp-pb-split__media { order: 0; }
:global(.cp-pb-page--mobile) .cp-pb-split.is-right .cp-pb-split__body { order: 0; }
</style>
