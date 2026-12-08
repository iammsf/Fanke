<template>
  <section class="cp-pb-gallery" :class="`cols-${columns}`">
    <figure v-for="(item, idx) in items" :key="idx" class="cp-pb-gallery__item">
      <img v-if="item.src" :src="item.src" :alt="item.alt || ''" loading="lazy" />
      <div v-else class="cp-pb-gallery__placeholder">待选图片 {{ idx + 1 }}</div>
      <figcaption v-if="item.caption" class="cp-pb-gallery__caption">{{ item.caption }}</figcaption>
    </figure>
  </section>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock }>()
const columns = computed(() => {
  const c = Number(props.block.data?.columns || 3)
  return c === 2 || c === 4 ? c : 3
})
const items = computed(() => (Array.isArray(props.block.data?.items) ? props.block.data.items : []))
</script>

<style scoped>
.cp-pb-gallery {
  display: grid;
  gap: 16px;
}
.cp-pb-gallery.cols-2 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.cp-pb-gallery.cols-3 { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.cp-pb-gallery.cols-4 { grid-template-columns: repeat(4, minmax(0, 1fr)); }
.cp-pb-gallery__item { margin: 0; }
.cp-pb-gallery__item img {
  width: 100%;
  aspect-ratio: 4 / 3;
  object-fit: cover;
  border-radius: 10px;
  display: block;
}
.cp-pb-gallery__placeholder {
  aspect-ratio: 4 / 3;
  border: 1.5px dashed #d6d0c4;
  border-radius: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  color: #8a8275;
  background: #fbf9f5;
}
.cp-pb-gallery__caption {
  margin-top: 8px;
  font-size: 13px;
  opacity: 0.75;
  text-align: center;
}
@media (max-width: 900px) {
  .cp-pb-gallery.cols-3,
  .cp-pb-gallery.cols-4 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 580px) {
  .cp-pb-gallery.cols-2,
  .cp-pb-gallery.cols-3,
  .cp-pb-gallery.cols-4 { grid-template-columns: 1fr; }
}
:global(.cp-pb-page--tablet) .cp-pb-gallery.cols-3,
:global(.cp-pb-page--tablet) .cp-pb-gallery.cols-4 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
:global(.cp-pb-page--mobile) .cp-pb-gallery.cols-2,
:global(.cp-pb-page--mobile) .cp-pb-gallery.cols-3,
:global(.cp-pb-page--mobile) .cp-pb-gallery.cols-4 { grid-template-columns: 1fr; }
</style>
