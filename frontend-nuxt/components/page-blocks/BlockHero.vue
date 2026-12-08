<template>
  <section class="cp-pb-hero" :class="`align-${align}`" :style="heroStyle">
    <div v-if="block.data?.bgImage" class="cp-pb-hero__overlay" :style="{ opacity: overlayOpacity }" />
    <div class="cp-pb-hero__inner">
      <p
        v-if="block.data?.eyebrow || inlineActive"
        class="cp-pb-hero__eyebrow"
        :class="{ 'cp-inline-editable': inlineActive }"
        :contenteditable="inlineActive ? 'true' : undefined"
        @click="inlineActive && $event.stopPropagation()"
        @input="onField('eyebrow', $event)"
        @blur="onField('eyebrow', $event)"
        @keydown.enter.prevent="$emit('inline-done')"
      >{{ block.data?.eyebrow || '' }}</p>
      <h1
        ref="titleRef"
        class="cp-pb-hero__title"
        :class="{ 'cp-inline-editable': inlineActive }"
        :contenteditable="inlineActive ? 'true' : undefined"
        @click="inlineActive && $event.stopPropagation()"
        @input="onField('title', $event)"
        @blur="onField('title', $event)"
        @keydown.enter.prevent="$emit('inline-done')"
      >{{ block.data?.title || '页面主标题' }}</h1>
      <p
        v-if="block.data?.subtitle || inlineActive"
        class="cp-pb-hero__sub"
        :class="{ 'cp-inline-editable': inlineActive }"
        :contenteditable="inlineActive ? 'true' : undefined"
        @click="inlineActive && $event.stopPropagation()"
        @input="onField('subtitle', $event)"
        @blur="onField('subtitle', $event)"
      >{{ block.data?.subtitle || '' }}</p>
      <div v-if="block.data?.ctaText || block.data?.secondaryText" class="cp-pb-hero__actions">
        <a
          v-if="block.data?.ctaText"
          :href="editable ? undefined : safeHref(block.data?.ctaHref)"
          class="cp-pb-btn cp-pb-btn--primary"
          @click="editable && $event.preventDefault()"
        >
          {{ block.data.ctaText }}
        </a>
        <a
          v-if="block.data?.secondaryText"
          :href="editable ? undefined : safeHref(block.data?.secondaryHref)"
          class="cp-pb-btn cp-pb-btn--ghost"
          @click="editable && $event.preventDefault()"
        >
          {{ block.data.secondaryText }}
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
const align = computed(() => props.block.style?.align || 'center')
const overlayOpacity = computed(() => {
  const pct = Number(props.block.data?.overlayOpacity ?? 45)
  return Math.max(0, Math.min(0.9, pct / 100))
})

watch(
  () => props.inlineActive,
  async (active) => {
    if (!active) return
    await nextTick()
    titleRef.value?.focus()
  },
)

function onField(key: string, e: Event) {
  if (!props.inlineActive) return
  const txt = ((e.target as HTMLElement).textContent || '').trimEnd()
  emit('inline-change', { ...(props.block.data || {}), [key]: txt })
}

const heroStyle = computed(() => {
  const style: Record<string, string> = {
    minHeight: props.block.data?.minHeight || '360px',
    backgroundColor: props.block.style?.bgColor || '#2c2520',
    color: props.block.style?.textColor || '#ffffff',
  }
  if (props.block.data?.bgImage) {
    style.backgroundImage = `url("${String(props.block.data.bgImage).replace(/"/g, '\\"')}")`
  }
  return style
})

function safeHref(v: any): string {
  const s = String(v || '').trim()
  if (!s) return '#'
  return /^(https?:\/\/|\/(?!\/)|mailto:|tel:)/i.test(s) ? s : '#'
}
</script>

<style scoped>
.cp-pb-hero {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  background-size: cover;
  background-position: center;
  padding: clamp(40px, 6vw, 84px) clamp(20px, 5vw, 56px);
  overflow: hidden;
  border-radius: inherit;
}
.cp-pb-hero.align-left { justify-content: flex-start; text-align: left; }
.cp-pb-hero.align-center { justify-content: center; text-align: center; }
.cp-pb-hero.align-right { justify-content: flex-end; text-align: right; }
.cp-pb-hero__overlay {
  position: absolute;
  inset: 0;
  background: linear-gradient(180deg, rgba(16, 13, 10, 0.55), rgba(16, 13, 10, 0.72));
  pointer-events: none;
}
.cp-pb-hero__inner { position: relative; z-index: 1; max-width: 780px; width: 100%; }
.cp-pb-hero__eyebrow {
  margin: 0 0 12px;
  font-size: 12px;
  letter-spacing: 0.16em;
  text-transform: uppercase;
  color: #e4c99b;
  font-weight: 600;
}
.cp-pb-hero__title {
  margin: 0;
  font-size: clamp(26px, 4vw, 44px);
  line-height: 1.24;
  font-weight: 700;
  color: inherit;
}
.cp-pb-hero__sub {
  margin: 16px auto 0;
  max-width: 640px;
  font-size: clamp(15px, 1.6vw, 18px);
  line-height: 1.7;
  opacity: 0.92;
}
.cp-pb-hero.align-left .cp-pb-hero__sub { margin-left: 0; }
.cp-pb-hero.align-right .cp-pb-hero__sub { margin-right: 0; }
.cp-pb-hero__actions { margin-top: 26px; display: inline-flex; flex-wrap: wrap; gap: 12px; }
.cp-pb-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 11px 24px;
  border-radius: 999px;
  font-size: 14px;
  font-weight: 600;
  text-decoration: none;
  transition: transform 0.15s ease, opacity 0.15s ease;
  cursor: pointer;
}
.cp-pb-btn:hover { transform: translateY(-1px); opacity: 0.94; }
.cp-pb-btn--primary { background: #c89d54; color: #1c1610; }
.cp-pb-btn--ghost { border: 1px solid rgba(255, 255, 255, 0.5); color: inherit; background: rgba(255, 255, 255, 0.08); }
.cp-inline-editable { outline: 1px dashed rgba(228, 201, 155, 0.75); border-radius: 4px; padding: 2px 6px; cursor: text; }
</style>
