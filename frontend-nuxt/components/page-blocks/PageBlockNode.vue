<template>
  <div class="cp-pb-node" :style="sectionStyle">
    <!-- 自由容器（递归 children） -->
    <div v-if="block.type === 'container'" class="cp-pb-container" :style="containerCss">
      <PageBlockNode v-for="child in block.children || []" :key="child.id" :block="child" :editable="editable" />
    </div>

    <!-- 多列分栏（递归 slots） -->
    <div
      v-else-if="block.type === 'columns'"
      class="cp-pb-columns"
      :class="`ratio-${block.data?.ratio || 'equal'}`"
      :style="columnsCss"
    >
      <div v-for="(slotBlocks, colIdx) in block.slots || []" :key="colIdx" class="cp-pb-col">
        <PageBlockNode v-for="child in slotBlocks" :key="child.id" :block="child" :editable="editable" />
      </div>
    </div>

    <!-- 叶子组件 -->
    <component :is="leafComp" v-else-if="leafComp" :block="block" :editable="editable" />
  </div>
</template>

<script setup lang="ts">
import type { Component } from 'vue'
import { computeSectionStyle, type PageBlock, type PageBlockType } from './types'
import BlockHero from './BlockHero.vue'
import BlockHeading from './BlockHeading.vue'
import BlockParagraph from './BlockParagraph.vue'
import BlockButton from './BlockButton.vue'
import BlockLink from './BlockLink.vue'
import BlockRichText from './BlockRichText.vue'
import BlockImage from './BlockImage.vue'
import BlockVideo from './BlockVideo.vue'
import BlockSplit from './BlockSplit.vue'
import BlockCards from './BlockCards.vue'
import BlockFaq from './BlockFaq.vue'
import BlockGallery from './BlockGallery.vue'
import BlockCta from './BlockCta.vue'
import BlockSpacer from './BlockSpacer.vue'
import BlockPluginNode from './BlockPluginNode.vue'

defineOptions({ name: 'PageBlockNode' })

const props = defineProps<{
  block: PageBlock
  editable?: boolean
}>()

const LEAF_MAP: Partial<Record<PageBlockType, Component>> = {
  hero: BlockHero,
  heading: BlockHeading,
  paragraph: BlockParagraph,
  button: BlockButton,
  link: BlockLink,
  richtext: BlockRichText,
  image: BlockImage,
  video: BlockVideo,
  split: BlockSplit,
  cards: BlockCards,
  faq: BlockFaq,
  gallery: BlockGallery,
  cta: BlockCta,
  spacer: BlockSpacer,
  plugin_node: BlockPluginNode,
}

const leafComp = computed(() => LEAF_MAP[props.block.type] || null)
const sectionStyle = computed(() => computeSectionStyle(props.block.style))

const containerCss = computed(() => ({
  display: 'flex',
  flexDirection: (props.block.data?.direction === 'row' ? 'row' : 'column') as 'row' | 'column',
  flexWrap: (props.block.data?.direction === 'row' ? 'wrap' : 'nowrap') as 'wrap' | 'nowrap',
  gap: `${Number(props.block.data?.gap ?? 14)}px`,
  alignItems: props.block.data?.alignItems || 'stretch',
  justifyContent: props.block.data?.justifyContent || 'flex-start',
}))

const columnsCss = computed(() => {
  const slotsLen = Array.isArray(props.block.slots) ? props.block.slots.length : 2
  const count = Math.max(2, Math.min(4, Number(props.block.data?.columns || slotsLen || 2)))
  const ratio = props.block.data?.ratio || 'equal'
  let cols = `repeat(${count}, minmax(0, 1fr))`
  if (count === 2) {
    if (ratio === '1-2') cols = 'minmax(0, 1fr) minmax(0, 2fr)'
    else if (ratio === '2-1') cols = 'minmax(0, 2fr) minmax(0, 1fr)'
  } else if (count === 3 && ratio === '1-2-1') {
    cols = 'minmax(0, 1fr) minmax(0, 2fr) minmax(0, 1fr)'
  }
  return {
    '--cp-cols-tpl': cols,
    gap: `${Number(props.block.data?.gap ?? 24)}px`,
    alignItems: props.block.data?.verticalAlign || 'stretch',
  }
})
</script>

<style scoped>
.cp-pb-node {
  width: 100%;
  box-sizing: border-box;
}
.cp-pb-container {
  width: 100%;
}
.cp-pb-columns {
  display: grid;
  grid-template-columns: var(--cp-cols-tpl, repeat(2, minmax(0, 1fr)));
  width: 100%;
}
.cp-pb-col {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
@media (max-width: 767px) {
  .cp-pb-columns {
    grid-template-columns: 1fr !important;
  }
}
:global(.cp-pb-page--mobile) .cp-pb-columns {
  grid-template-columns: 1fr !important;
}
</style>
