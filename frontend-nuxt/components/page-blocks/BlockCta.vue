<template>
  <section class="cp-pb-cta" :class="`align-${align}`">
    <div class="cp-pb-cta__copy">
      <h2
        ref="titleRef"
        class="cp-pb-cta__title"
        :class="{ 'cp-inline-editable': inlineActive }"
        :contenteditable="inlineActive ? 'true' : undefined"
        @click="inlineActive && $event.stopPropagation()"
        @input="onField('title', $event)"
        @blur="onField('title', $event)"
        @keydown.enter.prevent="$emit('inline-done')"
      >{{ block.data?.title || '立即行动' }}</h2>
      <p
        v-if="block.data?.subtitle || inlineActive"
        class="cp-pb-cta__sub"
        :class="{ 'cp-inline-editable': inlineActive }"
        :contenteditable="inlineActive ? 'true' : undefined"
        @click="inlineActive && $event.stopPropagation()"
        @input="onField('subtitle', $event)"
        @blur="onField('subtitle', $event)"
      >{{ block.data?.subtitle || '' }}</p>
    </div>
    <div v-if="block.data?.ctaText" class="cp-pb-cta__action">
      <a
        :href="editable ? undefined : safeHref(block.data?.ctaHref)"
        class="cp-pb-cta__btn"
        @click="editable && $event.preventDefault()"
      >
        {{ block.data.ctaText }}
      </a>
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

function safeHref(v: any): string {
  const s = String(v || '').trim()
  return /^(https?:\/\/|\/(?!\/)|mailto:|tel:)/i.test(s) ? s : '#'
}
</script>

<style scoped>
.cp-pb-cta {
  padding: clamp(28px, 4vw, 48px) clamp(22px, 4vw, 48px);
  border-radius: inherit;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 20px;
}
.cp-pb-cta.align-left { flex-direction: row; justify-content: space-between; text-align: left; flex-wrap: wrap; }
.cp-pb-cta__title { margin: 0; font-size: clamp(20px, 2.5vw, 30px); line-height: 1.3; color: inherit; }
.cp-pb-cta__sub { margin: 10px 0 0; font-size: 15px; line-height: 1.65; opacity: 0.88; max-width: 620px; }
.cp-pb-cta__btn {
  display: inline-flex;
  align-items: center;
  padding: 12px 28px;
  border-radius: 999px;
  background: #c89d54;
  color: #1c1610;
  font-size: 15px;
  font-weight: 700;
  text-decoration: none;
}
.cp-inline-editable { outline: 1px dashed rgba(124, 92, 255, 0.7); border-radius: 4px; padding: 2px 6px; cursor: text; }
</style>
