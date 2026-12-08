<template>
  <div class="cp-pb-p-wrap">
    <div v-if="inlineActive" class="cp-inline-bar" @mousedown.prevent @click.stop>
      <button type="button" @click="exec('bold')"><b>B</b></button>
      <button type="button" @click="exec('italic')"><i>I</i></button>
      <button type="button" @click="exec('underline')"><u>U</u></button>
      <button type="button" @click="addLink">链接</button>
      <button type="button" @click="exec('removeFormat')">清除格式</button>
      <button type="button" class="done" @click="$emit('inline-done')">完成</button>
    </div>
    <div
      v-if="inlineActive"
      ref="bodyRef"
      class="cp-pb-paragraph cp-pb-paragraph--editing"
      :class="{ 'is-indent': Boolean(block.data?.indent) }"
      contenteditable="true"
      @click.stop
      @input="syncHtml"
      @blur="syncHtml"
    />
    <div
      v-else
      class="cp-pb-paragraph"
      :class="{ 'is-indent': Boolean(block.data?.indent) }"
      v-html="block.data?.html || '<p></p>'"
    />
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
.cp-pb-p-wrap { position: relative; }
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
.cp-inline-bar button:hover { background: rgba(255, 255, 255, 0.22); }
.cp-inline-bar button.done { background: #7c5cff; font-weight: 600; }
.cp-pb-paragraph {
  font-size: inherit;
  line-height: inherit;
  font-weight: inherit;
  letter-spacing: inherit;
  color: inherit;
  word-break: break-word;
}
.cp-pb-paragraph--editing {
  outline: 1px dashed rgba(124, 92, 255, 0.65);
  border-radius: 6px;
  padding: 6px 8px;
  cursor: text;
}
.cp-pb-paragraph :deep(p) { margin: 0 0 0.9em; }
.cp-pb-paragraph :deep(p:last-child) { margin-bottom: 0; }
.cp-pb-paragraph.is-indent :deep(p) { text-indent: 2em; }
.cp-pb-paragraph :deep(a) {
  color: #9c722f;
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
