<template>
  <div class="cp-pb-plugin-node" :class="{ 'is-editable': editable }">
    <template v-if="editable">
      <div
        class="cp-pb-plugin-node__preview"
        title="双击编辑描述文字"
        v-html="editorHtml"
      />
      <div
        v-if="editingCaption"
        class="cp-pb-plugin-node__cap-editor"
        draggable="false"
        @click.stop
        @mousedown.stop
        @dragstart.prevent.stop
      >
        <input
          ref="capInputRef"
          v-model="draftCaption"
          type="text"
          draggable="false"
          class="cp-pb-plugin-node__cap-input"
          placeholder="输入描述文字，回车完成"
          @input="emitCaption(draftCaption)"
          @mousedown.stop
          @dragstart.prevent.stop
          @keydown.enter.prevent="finishEditCaption"
          @keydown.esc.prevent="cancelEditCaption"
        />
      </div>
      <div v-else class="cp-pb-plugin-node__bar">
        <span class="cp-pb-plugin-node__tag">{{ reg?.label || tag || '插件积木' }}</span>
        <span class="cp-pb-plugin-node__hint">双击积木或点右上角「直编」改描述</span>
      </div>
    </template>
    <template v-else>
      <div ref="renderRef" class="cp-pb-plugin-node__render" @click="onPublicClick" v-html="publicHtml" />
      <el-image-viewer
        v-if="viewerOpen"
        :url-list="viewerUrls"
        :initial-index="viewerIndex"
        teleported
        hide-on-click-modal
        @close="viewerOpen = false"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'
import { escAttr } from '~/utils/tagFallback'

const props = defineProps<{
  block: PageBlock
  editable?: boolean
  inlineActive?: boolean
}>()

const emit = defineEmits<{
  'inline-change': [nextData: Record<string, any>]
  'inline-done': []
}>()

const { nodes, ensureLoaded } = useEditorRegistry()
const iv = useImageViewer()
const sc = useSocialCard()
const fl = useFriendLinks()
const ch = useCodeHighlighter()
const fb = useTagFallbacks()
const renderRef = ref<HTMLElement>()

onMounted(() => {
  iv.load()
  sc.load()
  fl.load()
  ch.load()
  fb.load()
  if (props.editable) void ensureLoaded()
})

const tag = computed(() => String(props.block.data?.tag || '').trim().toLowerCase())
const attrs = computed<Record<string, string>>(() => {
  const raw = props.block.data?.attrs
  if (!raw || typeof raw !== 'object') return {}
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(raw)) {
    const key = String(k || '').trim().toLowerCase()
    if (!key || key.startsWith('on') || key === 'style' || key === 'srcdoc') continue
    if (!/^[a-z][a-z0-9_-]{0,47}$/.test(key)) continue
    out[key] = String(v ?? '')
  }
  return out
})
const caption = computed(() => String(props.block.data?.caption || ''))
const reg = computed(() => (tag.value ? nodes.value[tag.value] : undefined))

function escText(s: string): string {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

const rawTagHtml = computed(() => {
  const t = tag.value
  if (!t || !/^[a-z][a-z0-9]*-[a-z0-9-]+$/.test(t)) return ''
  const attrStr = Object.entries(attrs.value)
    .map(([k, v]) => ` ${k}="${escAttr(v)}"`)
    .join('')
  return `<${t}${attrStr}>${escText(caption.value)}</${t}>`
})

const editorHtml = computed(() => {
  if (!rawTagHtml.value) {
    return '<div class="cp-pb-plugin-node__empty">未指定有效插件标签</div>'
  }
  if (reg.value) {
    try {
      return reg.value.toEditor({ ...attrs.value }, caption.value)
    } catch {
      return fb.render(rawTagHtml.value)
    }
  }
  return fb.render(rawTagHtml.value)
})

const publicHtml = computed(() => {
  if (!rawTagHtml.value) return ''
  return ch.transform(fl.transform(sc.transform(iv.transform(fb.render(rawTagHtml.value)))))
})

watch(publicHtml, async () => {
  if (!import.meta.client || props.editable) return
  await nextTick()
  if (renderRef.value) ch.bindInteractions(renderRef.value)
}, { immediate: true })

// 画布双击原地编辑描述文字（走 CanvasBlockList inline-change 协议，实时同步 v-model 并禁用父级拖拽）
const editingCaption = computed(() => Boolean(props.editable && props.inlineActive))
const draftCaption = ref('')
const originalCaption = ref('')
const capInputRef = ref<HTMLInputElement>()

watch(
  editingCaption,
  async (active) => {
    if (!active) return
    originalCaption.value = caption.value
    draftCaption.value = caption.value
    await nextTick()
    capInputRef.value?.focus()
  },
  { immediate: true },
)

function emitCaption(val: string) {
  const prevData = props.block.data || {}
  const prevAttrs = prevData.attrs && typeof prevData.attrs === 'object' ? { ...prevData.attrs } : {}
  if (Object.prototype.hasOwnProperty.call(prevAttrs, 'des')) {
    prevAttrs.des = val
  }
  emit('inline-change', {
    ...prevData,
    caption: val,
    attrs: prevAttrs,
  })
}

function finishEditCaption() {
  emitCaption(draftCaption.value.trim())
  emit('inline-done')
}

function cancelEditCaption() {
  emitCaption(originalCaption.value)
  emit('inline-done')
}

// 前台点击图片支持灯箱预览
const viewerOpen = ref(false)
const viewerIndex = ref(0)
const viewerUrls = ref<string[]>([])

function onPublicClick(e: MouseEvent) {
  const target = e.target as HTMLElement
  if (target?.tagName !== 'IMG' || target.closest('.sc-card')) return
  const scope = e.currentTarget as HTMLElement
  const imgs = Array.from(scope.querySelectorAll('img')).filter((i) => i.getAttribute('src')) as HTMLImageElement[]
  if (!imgs.length) return
  viewerUrls.value = imgs.map((i) => i.getAttribute('data-orig') || (i.getAttribute('src') as string))
  viewerIndex.value = Math.max(0, imgs.indexOf(target as HTMLImageElement))
  viewerOpen.value = true
}
</script>

<style scoped>
.cp-pb-plugin-node {
  position: relative;
}
.cp-pb-plugin-node__preview {
  cursor: default;
}
.cp-pb-plugin-node__preview :deep(figure) {
  margin: 0 auto;
}
.cp-pb-plugin-node__render :deep(img) {
  cursor: zoom-in;
}
.cp-pb-plugin-node__empty {
  border: 1.5px dashed #d6d0c4;
  border-radius: 10px;
  padding: 24px 16px;
  text-align: center;
  color: #8a8275;
  font-size: 13px;
}
.cp-pb-plugin-node__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 6px;
  padding: 4px 8px;
  border-radius: 6px;
  background: rgba(31, 36, 48, 0.04);
  font-size: 12px;
  color: #6b645c;
}
.cp-pb-plugin-node__edit-btn {
  border: 1px solid #d9d3c7;
  background: #fff;
  color: #2f2a24;
  border-radius: 999px;
  padding: 2px 10px;
  font-size: 11.5px;
  cursor: pointer;
}
.cp-pb-plugin-node__edit-btn:hover {
  border-color: #409eff;
  color: #409eff;
}
.cp-pb-plugin-node__cap-editor {
  margin-top: 8px;
}
.cp-pb-plugin-node__cap-input {
  width: 100%;
  box-sizing: border-box;
  padding: 6px 10px;
  border: 1px solid #409eff;
  border-radius: 6px;
  font-size: 13px;
  outline: none;
  background: #fff;
  color: #1f1b16;
}
</style>
