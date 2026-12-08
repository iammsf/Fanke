<template>
  <div class="cp-mini-ve">
    <div class="cp-mini-ve__bar">
      <button type="button" title="加粗" @mousedown.prevent @click="exec('bold')"><b>B</b></button>
      <button type="button" title="斜体" @mousedown.prevent @click="exec('italic')"><i>I</i></button>
      <button type="button" title="下划线" @mousedown.prevent @click="exec('underline')"><u>U</u></button>
      <button type="button" title="删除线" @mousedown.prevent @click="exec('strikeThrough')"><s>S</s></button>
      <button type="button" title="正文段落" @mousedown.prevent @click="exec('formatBlock', '<p>')">正文</button>
      <button type="button" title="二级标题" @mousedown.prevent @click="exec('formatBlock', '<h2>')">H2</button>
      <button type="button" title="三级标题" @mousedown.prevent @click="exec('formatBlock', '<h3>')">H3</button>
      <button type="button" title="无序列表" @mousedown.prevent @click="exec('insertUnorderedList')">• 列表</button>
      <button type="button" title="有序列表" @mousedown.prevent @click="exec('insertOrderedList')">1. 列表</button>
      <button type="button" title="引用块" @mousedown.prevent @click="exec('formatBlock', '<blockquote>')">引用</button>
      <button type="button" title="插入链接" @mousedown.prevent @click="addLink">链接</button>
      <button type="button" title="清除格式" @mousedown.prevent @click="exec('removeFormat')">清除</button>
    </div>
    <div
      ref="editableRef"
      class="cp-mini-ve__body"
      contenteditable="true"
      @input="onInput"
      @blur="onInput"
    />
  </div>
</template>

<script setup lang="ts">
const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const editableRef = ref<HTMLDivElement | null>(null)
let lastEmitted = ''

onMounted(() => {
  if (editableRef.value) {
    editableRef.value.innerHTML = props.modelValue || '<p></p>'
    lastEmitted = editableRef.value.innerHTML
  }
})

watch(
  () => props.modelValue,
  (val) => {
    if (!editableRef.value || val === lastEmitted) return
    editableRef.value.innerHTML = val || '<p></p>'
    lastEmitted = val || ''
  },
)

function onInput() {
  if (!editableRef.value) return
  const html = editableRef.value.innerHTML
  lastEmitted = html
  emit('update:modelValue', html)
}

function exec(cmd: string, value?: string) {
  editableRef.value?.focus()
  try {
    document.execCommand(cmd, false, value)
  } catch {
    /* ignore */
  }
  onInput()
}

function addLink() {
  const url = window.prompt('请输入链接地址（例如 /posts 或 https://...）', '/')
  if (!url) return
  const safe = safeHref(url, true)
  if (!safe) return
  exec('createLink', safe)
}
</script>

<style scoped>
.cp-mini-ve {
  border: 1px solid #dcdfe6;
  border-radius: 6px;
  overflow: hidden;
  background: #fff;
  width: 100%;
}
.cp-mini-ve__bar {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  padding: 5px 6px;
  border-bottom: 1px solid #ebeef5;
  background: #f8f9fb;
}
.cp-mini-ve__bar button {
  padding: 2px 7px;
  border: 1px solid #e0e3eb;
  border-radius: 4px;
  background: #fff;
  font-size: 11.5px;
  color: #303133;
  cursor: pointer;
}
.cp-mini-ve__bar button:hover {
  border-color: #409eff;
  color: #409eff;
}
.cp-mini-ve__body {
  min-height: 110px;
  max-height: 240px;
  overflow-y: auto;
  padding: 8px 10px;
  font-size: 13px;
  line-height: 1.65;
  outline: none;
}
.cp-mini-ve__body :deep(p) { margin: 0 0 0.5em; }
</style>
