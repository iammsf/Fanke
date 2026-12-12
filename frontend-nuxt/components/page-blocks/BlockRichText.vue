<template>
  <div class="cp-pb-rt-wrap">
    <div v-if="inlineActive" class="cp-inline-bar" @mousedown.prevent @click.stop>
      <button type="button" @click="exec('bold')"><b>B</b></button>
      <button type="button" @click="exec('italic')"><i>I</i></button>
      <button type="button" @click="exec('formatBlock', '<h2>')">H2</button>
      <button type="button" @click="exec('insertUnorderedList')">• 列表</button>
      <button type="button" @click="addLink">链接</button>
      <button type="button" class="done" @click="$emit('inline-done')">完成</button>
    </div>
    <div
      v-if="inlineActive"
      ref="bodyRef"
      class="cp-pb-richtext cp-pb-richtext--editing"
      :class="`align-${align}`"
      contenteditable="true"
      @click.stop
      @input="syncHtml"
      @blur="syncHtml"
    />
    <div v-else ref="viewRef" class="cp-pb-richtext" :class="`align-${align}`" v-html="renderedHtml" />
  </div>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock; inlineActive?: boolean }>()
const emit = defineEmits<{
  'inline-change': [data: Record<string, any>]
  'inline-done': []
}>()

const bodyRef = ref<HTMLDivElement | null>(null)
const viewRef = ref<HTMLDivElement | null>(null)
const align = computed(() => props.block.style?.align || 'left')
const ch = useCodeHighlighter()

onMounted(() => {
  ch.load()
})

const renderedHtml = computed(() => ch.transform(props.block.data?.html || '<p></p>'))

watch(renderedHtml, async () => {
  if (!import.meta.client || props.inlineActive) return
  await nextTick()
  if (viewRef.value) ch.bindInteractions(viewRef.value)
}, { immediate: true })

watch(
  () => props.inlineActive,
  async (active) => {
    if (!active) return
    await nextTick()
    if (bodyRef.value) {
      bodyRef.value.innerHTML = props.block.data?.html || '<p></p>'
      bodyRef.value.focus()
    }
  },
  { immediate: true },
)

function syncHtml() {
  if (!props.inlineActive || !bodyRef.value) return
  emit('inline-change', { ...(props.block.data || {}), html: bodyRef.value.innerHTML })
}

function exec(cmd: string, val?: string) {
  bodyRef.value?.focus()
  try {
    document.execCommand(cmd, false, val)
  } catch {
    /* ignore */
  }
  syncHtml()
}

function addLink() {
  const url = window.prompt('请输入链接地址（如 /posts 或 https://...）', '/')
  if (!url) return
  const safe = safeHref(url, true)
  if (!safe) return
  exec('createLink', safe)
}
</script>

<style scoped>
.cp-pb-rt-wrap { position: relative; }
.cp-inline-bar {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 6px;
  margin-bottom: 6px;
  border-radius: 6px;
  background: #1f2430;
  color: #fff;
}
.cp-inline-bar button {
  border: 0;
  background: rgba(255, 255, 255, 0.12);
  color: #fff;
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 4px;
  cursor: pointer;
}
.cp-inline-bar button.done { background: #7c5cff; font-weight: 600; }
.cp-pb-richtext {
  font-size: 16px;
  line-height: 1.85;
  color: inherit;
  word-break: break-word;
}
.cp-pb-richtext--editing {
  outline: 1px dashed rgba(124, 92, 255, 0.65);
  border-radius: 6px;
  padding: 6px 8px;
  cursor: text;
}
.cp-pb-richtext.align-center { text-align: center; }
.cp-pb-richtext.align-right { text-align: right; }
.cp-pb-richtext :deep(p) { margin: 0 0 1em; }
.cp-pb-richtext :deep(p:last-child) { margin-bottom: 0; }
.cp-pb-richtext :deep(h2) { font-size: 1.45em; margin: 1.3em 0 0.5em; }
.cp-pb-richtext :deep(h3) { font-size: 1.2em; margin: 1.1em 0 0.45em; }
.cp-pb-richtext :deep(ul),
.cp-pb-richtext :deep(ol) { margin: 0.8em 0; padding-left: 1.4em; }
.cp-pb-richtext :deep(a) { color: #9c722f; text-decoration: underline; text-underline-offset: 3px; }
.cp-pb-richtext :deep(img) { max-width: 100%; height: auto; border-radius: 10px; }
.cp-pb-richtext :deep(blockquote) {
  margin: 1em 0;
  padding: 0.6em 1em;
  border-left: 3px solid #c89d54;
  background: rgba(200, 157, 84, 0.08);
  border-radius: 0 8px 8px 0;
}
</style>
