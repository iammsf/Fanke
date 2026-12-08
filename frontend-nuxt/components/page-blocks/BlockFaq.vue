<template>
  <section class="cp-pb-faq">
    <h2 v-if="block.data?.heading" class="cp-pb-faq__heading">{{ block.data.heading }}</h2>
    <div class="cp-pb-faq__list">
      <div v-for="(item, idx) in items" :key="idx" class="cp-pb-faq__item" :class="{ 'is-open': isOpen(idx) }">
        <button
          type="button"
          class="cp-pb-faq__trigger"
          :aria-expanded="isOpen(idx)"
          @click="toggle(idx)"
        >
          <span class="cp-pb-faq__q">{{ item.question || `问题 ${idx + 1}` }}</span>
          <span class="cp-pb-faq__icon" aria-hidden="true">{{ isOpen(idx) ? '−' : '+' }}</span>
        </button>
        <div v-show="isOpen(idx)" class="cp-pb-faq__answer" v-html="item.answer || ''" />
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock }>()
const items = computed(() => (Array.isArray(props.block.data?.items) ? props.block.data.items : []))
const openSet = ref<Record<number, boolean>>({})

watch(
  () => [props.block.id, props.block.data?.defaultOpenFirst],
  () => {
    if (props.block.data?.defaultOpenFirst !== false && items.value.length > 0) {
      openSet.value = { 0: true }
    } else {
      openSet.value = {}
    }
  },
  { immediate: true },
)

function isOpen(idx: number): boolean {
  return Boolean(openSet.value[idx])
}

function toggle(idx: number) {
  openSet.value = { ...openSet.value, [idx]: !openSet.value[idx] }
}
</script>

<style scoped>
.cp-pb-faq__heading {
  margin: 0 0 18px;
  font-size: clamp(20px, 2.4vw, 28px);
  color: inherit;
}
.cp-pb-faq__list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.cp-pb-faq__item {
  border: 1px solid var(--border, rgba(36, 30, 24, 0.12));
  border-radius: 12px;
  background: var(--surface, #ffffff);
  overflow: hidden;
}
.cp-pb-faq__item.is-open {
  border-color: rgba(200, 157, 84, 0.7);
}
.cp-pb-faq__trigger {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 20px;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
  font-size: 16px;
  font-weight: 600;
  color: var(--text, #1f1b16);
}
.cp-pb-faq__icon {
  flex: 0 0 auto;
  width: 26px;
  height: 26px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: #f5f0e6;
  color: #8f6828;
  font-size: 16px;
  font-weight: 700;
}
.cp-pb-faq__answer {
  padding: 0 20px 18px;
  font-size: 15px;
  line-height: 1.8;
  color: var(--muted, #4b443c);
  border-top: 1px solid var(--border, rgba(36, 30, 24, 0.06));
  padding-top: 14px;
}
.cp-pb-faq__answer :deep(p) { margin: 0 0 0.7em; }
.cp-pb-faq__answer :deep(p:last-child) { margin-bottom: 0; }
</style>
