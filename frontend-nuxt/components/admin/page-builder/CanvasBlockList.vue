<template>
  <div class="cp-cbl" :class="{ 'cp-cbl--compact': compact }">
    <div
      v-if="!blocks.length"
      class="cp-cbl__empty"
      :class="{ 'is-over': isTargetActive(0) }"
      :data-drop-parent="parentId || 'root'"
      :data-drop-slot="slotIndex"
      @dragover.prevent.stop="emitOver(0)"
      @drop.prevent.stop="emitDrop(0, $event)"
      @contextmenu.prevent.stop="emitContextSlot(0, $event)"
    >
      <span>{{ emptyText }}</span>
    </div>

    <template v-else>
      <template v-for="(block, idx) in blocks" :key="block.id">
        <div
          class="cp-drop-slot"
          :class="{ active: isTargetActive(idx) }"
          :data-drop-parent="parentId || 'root'"
          :data-drop-slot="slotIndex"
          :data-drop-index="idx"
          @dragover.prevent.stop="emitOver(idx)"
          @drop.prevent.stop="emitDrop(idx, $event)"
        />

        <div
          class="cp-canvas-item"
          :class="{
            selected: selectedId === block.id,
            'is-inline-editing': inlineEditId === block.id,
            'is-layout': block.type === 'container' || block.type === 'columns',
          }"
          :data-canvas-block-id="block.id"
          :data-canvas-block-type="block.type"
          :draggable="inlineEditId !== block.id"
          @click.stop="onClickSelf(block)"
          @dblclick.stop="onDoubleClickSelf(block)"
          @contextmenu.prevent.stop="$emit('context-block', block, $event.clientX, $event.clientY)"
          @dragstart.stop="onDragStartSelf(block.id, $event)"
          @dragover.prevent.stop="onDragOverSelf($event, idx)"
          @drop.prevent.stop="onDropOnSelf($event, idx)"
          @dragend.stop="$emit('end-drag')"
        >
          <div class="cp-canvas-item__chrome">
            <span v-if="inlineEditId === block.id" class="cp-canvas-item__label cp-canvas-item__label--editing">
              ✎ 正在直接编辑（点击空白或按 Esc 完成）
            </span>
            <span v-else class="cp-canvas-item__label">⋮⋮ {{ blockName(block.type) }}</span>
            <div class="cp-canvas-item__ops" @click.stop>
              <button v-if="inlineEditId === block.id" type="button" class="done" @click="$emit('stop-inline')">完成</button>
              <button v-else-if="isInlineEditable(block.type)" type="button" title="双击也可直接编辑文字" @click="$emit('start-inline', block.id)">
                直编
              </button>
              <button type="button" title="上移" :disabled="idx === 0" @click="$emit('move-sibling', block.id, -1)">↑</button>
              <button type="button" title="下移" :disabled="idx === blocks.length - 1" @click="$emit('move-sibling', block.id, 1)">↓</button>
              <button type="button" title="克隆" @click="$emit('duplicate', block.id)">复制</button>
              <button type="button" title="右键菜单" @click="$emit('context-block', block, $event.clientX, $event.clientY)">⋯</button>
              <button type="button" title="删除" class="danger" @click="$emit('remove', block.id)">删除</button>
            </div>
          </div>

          <div class="cp-pb-node" :style="computeSectionStyle(block.style)">
            <!-- 可自由嵌套子组件的容器 -->
            <div
              v-if="block.type === 'container'"
              class="cp-pb-container cp-canvas-container"
              :style="containerCss(block)"
            >
              <CanvasBlockList
                :blocks="block.children || []"
                :parent-id="block.id"
                :slot-index="0"
                :selected-id="selectedId"
                :inline-edit-id="inlineEditId"
                :active-drop-target="activeDropTarget"
                empty-text="拖拽组件到容器内（支持多级自由嵌套，右键可快捷操作）"
                compact
                @select="$emit('select', $event)"
                @start-inline="$emit('start-inline', $event)"
                @stop-inline="$emit('stop-inline')"
                @inline-update="$emit('inline-update', $event)"
                @drop-at="(t, e) => $emit('drop-at', t, e)"
                @drag-over-target="$emit('drag-over-target', $event)"
                @start-drag-existing="(id, e) => $emit('start-drag-existing', id, e)"
                @end-drag="$emit('end-drag')"
                @move-sibling="(id, d) => $emit('move-sibling', id, d)"
                @duplicate="$emit('duplicate', $event)"
                @remove="$emit('remove', $event)"
                @context-block="(b, x, y) => $emit('context-block', b, x, y)"
                @context-slot="(t, x, y) => $emit('context-slot', t, x, y)"
              />
            </div>

            <!-- 多列自由分栏 -->
            <div v-else-if="block.type === 'columns'" class="cp-pb-columns" :style="columnsCss(block)">
              <div
                v-for="(slotBlocks, colIdx) in block.slots || []"
                :key="colIdx"
                class="cp-canvas-col"
                :data-col-parent="block.id"
                :data-col-index="colIdx"
              >
                <div class="cp-canvas-col__label">第 {{ colIdx + 1 }} 栏</div>
                <CanvasBlockList
                  :blocks="slotBlocks"
                  :parent-id="block.id"
                  :slot-index="colIdx"
                  :selected-id="selectedId"
                  :inline-edit-id="inlineEditId"
                  :active-drop-target="activeDropTarget"
                  :empty-text="`拖入元素到第 ${colIdx + 1} 栏`"
                  compact
                  @select="$emit('select', $event)"
                  @start-inline="$emit('start-inline', $event)"
                  @stop-inline="$emit('stop-inline')"
                  @inline-update="$emit('inline-update', $event)"
                  @drop-at="(t, e) => $emit('drop-at', t, e)"
                  @drag-over-target="$emit('drag-over-target', $event)"
                  @start-drag-existing="(id, e) => $emit('start-drag-existing', id, e)"
                  @end-drag="$emit('end-drag')"
                  @move-sibling="(id, d) => $emit('move-sibling', id, d)"
                  @duplicate="$emit('duplicate', $event)"
                  @remove="$emit('remove', $event)"
                  @context-block="(b, x, y) => $emit('context-block', b, x, y)"
                  @context-slot="(t, x, y) => $emit('context-slot', t, x, y)"
                />
              </div>
            </div>

            <!-- 叶子 Vue 组件（支持双击 inlineActive 内联直接编辑） -->
            <component
              :is="LEAF_MAP[block.type]"
              v-else-if="LEAF_MAP[block.type]"
              :block="block"
              editable
              :inline-active="inlineEditId === block.id"
              @inline-change="onInlineChange(block, $event)"
              @inline-done="$emit('stop-inline')"
            />
          </div>
        </div>
      </template>

      <div
        class="cp-drop-slot cp-drop-slot--tail"
        :class="{ active: isTargetActive(blocks.length) }"
        :data-drop-parent="parentId || 'root'"
        :data-drop-slot="slotIndex"
        :data-drop-index="blocks.length"
        @dragover.prevent.stop="emitOver(blocks.length)"
        @drop.prevent.stop="emitDrop(blocks.length, $event)"
        @contextmenu.prevent.stop="emitContextSlot(blocks.length, $event)"
      >
        <span>{{ compact ? '+ 拖到末尾或右键插入' : '可继续拖拽左侧模块或内部元素到这里，双击元素可直接修改文字' }}</span>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import type { Component } from 'vue'
import { BLOCK_CATALOG, computeSectionStyle, type PageBlock, type PageBlockType } from '~/components/page-blocks/types'
import type { DropTarget } from '~/components/page-blocks/tree'
import BlockHero from '~/components/page-blocks/BlockHero.vue'
import BlockHeading from '~/components/page-blocks/BlockHeading.vue'
import BlockParagraph from '~/components/page-blocks/BlockParagraph.vue'
import BlockButton from '~/components/page-blocks/BlockButton.vue'
import BlockLink from '~/components/page-blocks/BlockLink.vue'
import BlockRichText from '~/components/page-blocks/BlockRichText.vue'
import BlockImage from '~/components/page-blocks/BlockImage.vue'
import BlockVideo from '~/components/page-blocks/BlockVideo.vue'
import BlockSplit from '~/components/page-blocks/BlockSplit.vue'
import BlockCards from '~/components/page-blocks/BlockCards.vue'
import BlockFaq from '~/components/page-blocks/BlockFaq.vue'
import BlockGallery from '~/components/page-blocks/BlockGallery.vue'
import BlockCta from '~/components/page-blocks/BlockCta.vue'
import BlockSpacer from '~/components/page-blocks/BlockSpacer.vue'
import BlockPluginNode from '~/components/page-blocks/BlockPluginNode.vue'

defineOptions({ name: 'CanvasBlockList' })

const props = withDefaults(
  defineProps<{
    blocks: PageBlock[]
    parentId: string | null
    slotIndex: number
    selectedId: string | null
    inlineEditId?: string | null
    activeDropTarget: DropTarget | null
    emptyText?: string
    compact?: boolean
  }>(),
  {
    inlineEditId: null,
    emptyText: '从左侧拖入模块或预设到这里（支持右键菜单、双击直接编辑文字）',
    compact: false,
  },
)

const emit = defineEmits<{
  select: [id: string]
  'start-inline': [id: string]
  'stop-inline': []
  'inline-update': [block: PageBlock]
  'drop-at': [target: DropTarget, event: DragEvent]
  'drag-over-target': [target: DropTarget | null]
  'start-drag-existing': [id: string, event: DragEvent]
  'end-drag': []
  'move-sibling': [id: string, delta: -1 | 1]
  duplicate: [id: string]
  remove: [id: string]
  'context-block': [block: PageBlock, x: number, y: number]
  'context-slot': [target: DropTarget, x: number, y: number]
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

const INLINE_EDITABLE_TYPES = new Set<PageBlockType>([
  'heading',
  'paragraph',
  'richtext',
  'button',
  'link',
  'hero',
  'cta',
  'split',
  'image',
  'plugin_node',
])

function isInlineEditable(type: PageBlockType): boolean {
  return INLINE_EDITABLE_TYPES.has(type)
}

const NAME_FALLBACK: Record<string, string> = {
  hero: '旧海报区',
  split: '旧图文双栏',
  cards: '旧多列卡片',
  gallery: '多图画廊',
  cta: '旧行动号召',
  plugin_node: '插件积木',
}

function blockName(type: PageBlockType): string {
  return BLOCK_CATALOG.find((c) => c.type === type)?.label || NAME_FALLBACK[type] || type
}

function isTargetActive(idx: number): boolean {
  const t = props.activeDropTarget
  return Boolean(t && t.parentId === props.parentId && t.slotIndex === props.slotIndex && t.index === idx)
}

function onClickSelf(block: PageBlock) {
  if (props.inlineEditId && props.inlineEditId !== block.id) {
    emit('stop-inline')
  }
  emit('select', block.id)
}

function onDoubleClickSelf(block: PageBlock) {
  emit('select', block.id)
  if (isInlineEditable(block.type)) {
    emit('start-inline', block.id)
  }
}

function onInlineChange(block: PageBlock, nextData: Record<string, any>) {
  emit('inline-update', {
    ...block,
    data: { ...nextData },
  })
}

function onDragStartSelf(id: string, e: DragEvent) {
  if (props.inlineEditId === id) {
    e.preventDefault()
    return
  }
  emit('start-drag-existing', id, e)
}

function emitOver(idx: number) {
  emit('drag-over-target', { parentId: props.parentId, slotIndex: props.slotIndex, index: idx })
}

function emitDrop(idx: number, e: DragEvent) {
  emit('drop-at', { parentId: props.parentId, slotIndex: props.slotIndex, index: idx }, e)
}

function emitContextSlot(idx: number, e: MouseEvent) {
  emit('context-slot', { parentId: props.parentId, slotIndex: props.slotIndex, index: idx }, e.clientX, e.clientY)
}

function onDragOverSelf(e: DragEvent, idx: number) {
  const el = e.currentTarget as HTMLElement | null
  if (!el) return
  const rect = el.getBoundingClientRect()
  const after = e.clientY > rect.top + rect.height / 2
  emitOver(after ? idx + 1 : idx)
}

function onDropOnSelf(e: DragEvent, idx: number) {
  const el = e.currentTarget as HTMLElement | null
  let targetIdx = idx
  if (el) {
    const rect = el.getBoundingClientRect()
    if (e.clientY > rect.top + rect.height / 2) targetIdx = idx + 1
  }
  emitDrop(targetIdx, e)
}

function containerCss(block: PageBlock) {
  return {
    display: 'flex',
    flexDirection: (block.data?.direction === 'row' ? 'row' : 'column') as 'row' | 'column',
    flexWrap: (block.data?.direction === 'row' ? 'wrap' : 'nowrap') as 'wrap' | 'nowrap',
    gap: `${Number(block.data?.gap ?? 12)}px`,
    alignItems: block.data?.alignItems || 'stretch',
    justifyContent: block.data?.justifyContent || 'flex-start',
  }
}

function columnsCss(block: PageBlock) {
  const slotsLen = Array.isArray(block.slots) ? block.slots.length : 2
  const count = Math.max(2, Math.min(4, Number(block.data?.columns || slotsLen || 2)))
  const ratio = block.data?.ratio || 'equal'
  let cols = `repeat(${count}, minmax(0, 1fr))`
  if (count === 2) {
    if (ratio === '1-2') cols = 'minmax(0, 1fr) minmax(0, 2fr)'
    else if (ratio === '2-1') cols = 'minmax(0, 2fr) minmax(0, 1fr)'
  } else if (count === 3 && ratio === '1-2-1') {
    cols = 'minmax(0, 1fr) minmax(0, 2fr) minmax(0, 1fr)'
  }
  return {
    display: 'grid',
    gridTemplateColumns: cols,
    gap: `${Number(block.data?.gap ?? 20)}px`,
    alignItems: block.data?.verticalAlign || 'stretch',
  }
}
</script>

<style scoped>
.cp-cbl { display: flex; flex-direction: column; gap: 6px; width: 100%; }
.cp-cbl__empty {
  border: 2px dashed #cfd6e4; border-radius: 10px; padding: 84px 20px; text-align: center;
  font-size: 13px; color: #6f7889; background: #fafbfe; transition: border-color 0.14s ease, background 0.14s ease;
}
.cp-cbl--compact .cp-cbl__empty { padding: 26px 12px; font-size: 12px; background: rgba(255, 255, 255, 0.7); }
.cp-cbl__empty.is-over { border-color: #409eff; background: #eaf4ff; color: #1f6ec9; }
.cp-drop-slot { height: 7px; border-radius: 4px; transition: all 0.12s ease; }
.cp-drop-slot.active { height: 11px; background: #409eff; }
.cp-drop-slot--tail {
  height: auto; padding: 10px; border: 1.5px dashed #d6dce8; text-align: center;
  font-size: 11.5px; color: #939cad; margin-top: 4px;
}
.cp-drop-slot--tail.active { height: auto; border-color: #409eff; background: #eaf4ff; color: #1f6ec9; }
.cp-canvas-item { position: relative; border: 1.5px solid transparent; border-radius: 10px; transition: border-color 0.14s ease; }
.cp-canvas-item.is-layout { border-color: rgba(140, 154, 180, 0.28); }
.cp-canvas-item:hover { border-color: #9ecbff; }
.cp-canvas-item.selected { border-color: #409eff; box-shadow: 0 0 0 2px rgba(64, 158, 255, 0.16); }
.cp-canvas-item.is-inline-editing { border-color: #7c5cff; box-shadow: 0 0 0 3px rgba(124, 92, 255, 0.22); }
.cp-canvas-item__chrome {
  display: none; position: absolute; top: -12px; left: 8px; right: 8px; z-index: 6;
  justify-content: space-between; align-items: center; pointer-events: none;
}
.cp-canvas-item:hover > .cp-canvas-item__chrome,
.cp-canvas-item.selected > .cp-canvas-item__chrome,
.cp-canvas-item.is-inline-editing > .cp-canvas-item__chrome { display: flex; }
.cp-canvas-item__label {
  pointer-events: auto; background: #409eff; color: #fff; font-size: 11px; font-weight: 600;
  padding: 2px 8px; border-radius: 999px; cursor: grab; white-space: nowrap;
}
.cp-canvas-item__label--editing { background: #7c5cff; cursor: default; }
.cp-canvas-item__ops {
  pointer-events: auto; display: inline-flex; gap: 2px; background: #1f2533; padding: 2px 5px; border-radius: 999px;
}
.cp-canvas-item__ops button {
  border: 0; background: transparent; color: #fff; font-size: 11px; padding: 1px 6px; border-radius: 999px; cursor: pointer;
}
.cp-canvas-item__ops button:hover:not(:disabled) { background: rgba(255, 255, 255, 0.18); }
.cp-canvas-item__ops button:disabled { opacity: 0.35; cursor: default; }
.cp-canvas-item__ops button.done { background: #7c5cff; font-weight: 600; }
.cp-canvas-item__ops button.danger:hover { background: #f56c6c; }
.cp-pb-node { width: 100%; box-sizing: border-box; }
.cp-canvas-container { min-height: 54px; }
.cp-canvas-col {
  min-width: 0; border: 1px dashed #cfd6e4; border-radius: 8px; padding: 8px; background: rgba(255, 255, 255, 0.55);
}
.cp-canvas-col__label { font-size: 11px; color: #7c8598; font-weight: 600; margin-bottom: 6px; }
:global(.cp-pb-page--mobile) .cp-pb-columns { grid-template-columns: 1fr !important; }
</style>
