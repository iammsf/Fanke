<template>
  <section class="cp-pb-cards" :class="`cols-${columns}`">
    <article v-for="(item, idx) in items" :key="idx" class="cp-pb-card">
      <div v-if="item.image" class="cp-pb-card__media">
        <img :src="item.image" :alt="item.title || ''" loading="lazy" />
      </div>
      <div class="cp-pb-card__body">
        <span v-if="item.badge" class="cp-pb-card__badge">{{ item.badge }}</span>
        <h3 class="cp-pb-card__title">{{ item.title || `卡片 ${idx + 1}` }}</h3>
        <p v-if="item.description" class="cp-pb-card__desc">{{ item.description }}</p>
        <a
          v-if="item.ctaText"
          :href="editable ? undefined : safeHref(item.href)"
          class="cp-pb-card__link"
          @click="editable && $event.preventDefault()"
        >
          {{ item.ctaText }} →
        </a>
      </div>
    </article>
  </section>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock; editable?: boolean }>()
const columns = computed(() => {
  const c = Number(props.block.data?.columns || 3)
  return c === 2 || c === 4 ? c : 3
})
const items = computed(() => (Array.isArray(props.block.data?.items) ? props.block.data.items : []))

function safeHref(v: any): string {
  const s = String(v || '').trim()
  return /^(https?:\/\/|\/(?!\/)|mailto:|tel:)/i.test(s) ? s : '#'
}
</script>

<style scoped>
.cp-pb-cards {
  display: grid;
  gap: 20px;
}
.cp-pb-cards.cols-2 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.cp-pb-cards.cols-3 { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.cp-pb-cards.cols-4 { grid-template-columns: repeat(4, minmax(0, 1fr)); }
.cp-pb-card {
  display: flex;
  flex-direction: column;
  background: var(--surface, #ffffff);
  border: 1px solid var(--border, rgba(36, 30, 24, 0.1));
  border-radius: 14px;
  overflow: hidden;
  transition: transform 0.16s ease, box-shadow 0.16s ease;
}
.cp-pb-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 12px 26px rgba(24, 20, 16, 0.08);
}
.cp-pb-card__media img {
  width: 100%;
  aspect-ratio: 16 / 10;
  object-fit: cover;
  display: block;
}
.cp-pb-card__body {
  padding: 20px;
  display: flex;
  flex-direction: column;
  flex: 1;
}
.cp-pb-card__badge {
  align-self: flex-start;
  margin-bottom: 10px;
  padding: 2px 10px;
  border-radius: 999px;
  background: #f5ebd9;
  color: #8f6828;
  font-size: 11px;
  font-weight: 600;
}
.cp-pb-card__title {
  margin: 0;
  font-size: 18px;
  line-height: 1.4;
  color: var(--text, #1f1b16);
}
.cp-pb-card__desc {
  margin: 10px 0 0;
  font-size: 14.5px;
  line-height: 1.7;
  color: var(--muted, #5c544b);
  flex: 1;
}
.cp-pb-card__link {
  margin-top: 16px;
  font-size: 14px;
  font-weight: 600;
  color: #9c722f;
  text-decoration: none;
}
@media (max-width: 960px) {
  .cp-pb-cards.cols-3,
  .cp-pb-cards.cols-4 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 640px) {
  .cp-pb-cards.cols-2,
  .cp-pb-cards.cols-3,
  .cp-pb-cards.cols-4 { grid-template-columns: 1fr; }
}
:global(.cp-pb-page--tablet) .cp-pb-cards.cols-3,
:global(.cp-pb-page--tablet) .cp-pb-cards.cols-4 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
:global(.cp-pb-page--mobile) .cp-pb-cards.cols-2,
:global(.cp-pb-page--mobile) .cp-pb-cards.cols-3,
:global(.cp-pb-page--mobile) .cp-pb-cards.cols-4 { grid-template-columns: 1fr; }
</style>
