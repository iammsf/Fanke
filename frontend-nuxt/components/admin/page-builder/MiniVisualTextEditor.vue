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
      <button type="button" title="插入代码块（自动检测语言与格式化）" @mousedown.prevent @click="openCodeModal">&lt;/&gt; 代码</button>
      <button type="button" title="包裹/取消仅境外可见标签（境内 IP 自动隐藏）" @mousedown.prevent @click="toggleOverseas">🌐 仅境外</button>
      <button type="button" title="清除格式" @mousedown.prevent @click="exec('removeFormat')">清除</button>
    </div>
    <div
      ref="editableRef"
      class="cp-mini-ve__body"
      contenteditable="true"
      @input="onInput"
      @blur="onInput"
    />

    <el-dialog v-model="codeModalOpen" title="插入代码块" width="min(620px, calc(100vw - 32px))" append-to-body>
      <div class="cp-mini-code-dlg">
        <div class="cp-mini-code-bar">
          <el-select v-model="codeLang" filterable size="small" style="width: 150px">
            <el-option v-for="l in CODE_LANGUAGES" :key="l.id" :label="l.label" :value="l.id" />
          </el-select>
          <el-input v-model="codeTitle" size="small" placeholder="标题/文件名（选填）" style="flex: 1" />
          <el-button size="small" @click="detectLang">🔍 检测</el-button>
          <el-button size="small" type="primary" plain @click="formatCode">✨ 格式化</el-button>
        </div>
        <textarea
          v-model="codeText"
          class="cp-mini-code-ta"
          spellcheck="false"
          placeholder="粘贴或输入代码…"
        />
      </div>
      <template #footer>
        <el-button size="small" @click="codeModalOpen = false">取消</el-button>
        <el-button size="small" type="primary" @click="insertCodeBlock">插入</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { CODE_LANGUAGES, detectCodeLanguage, formatCodeByLanguage } from '~/utils/codeHighlighter'

const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const editableRef = ref<HTMLDivElement | null>(null)
let lastEmitted = ''

const codeModalOpen = ref(false)
const codeLang = ref('typescript')
const codeTitle = ref('')
const codeText = ref('')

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

function openCodeModal() {
  codeText.value = ''
  codeTitle.value = ''
  codeLang.value = 'typescript'
  codeModalOpen.value = true
}

function detectLang() {
  if (!codeText.value.trim()) return
  codeLang.value = detectCodeLanguage(codeText.value)
}

function formatCode() {
  if (!codeText.value.trim()) return
  if (!codeLang.value || codeLang.value === 'plaintext') {
    codeLang.value = detectCodeLanguage(codeText.value)
  }
  codeText.value = formatCodeByLanguage(codeText.value, codeLang.value, 2)
}

function escHtml(s: string): string {
  return String(s || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function insertCodeBlock() {
  if (!codeText.value.trim()) {
    codeModalOpen.value = false
    return
  }
  const lang = codeLang.value || detectCodeLanguage(codeText.value)
  const titleAttr = codeTitle.value.trim() ? ` data-title="${escHtml(codeTitle.value.trim())}"` : ''
  const html = `<pre data-lang="${escHtml(lang)}"${titleAttr}><code class="language-${escHtml(lang)}">${escHtml(codeText.value)}</code></pre><p><br></p>`
  editableRef.value?.focus()
  try {
    document.execCommand('insertHTML', false, html)
  } catch {
    if (editableRef.value) editableRef.value.innerHTML += html
  }
  onInput()
  codeModalOpen.value = false
}

function toggleOverseas() {
  const el = editableRef.value
  if (!el) return
  el.focus()
  const sel = window.getSelection()
  if (!sel || sel.rangeCount === 0) return
  const range = sel.getRangeAt(0)
  let cur: Node | null = range.commonAncestorContainer
  while (cur && cur !== el) {
    if (cur.nodeType === 1 && (cur as HTMLElement).tagName.toLowerCase() === 'icp-overseas') {
      const parent = cur.parentNode
      if (parent) {
        while (cur.firstChild) parent.insertBefore(cur.firstChild, cur)
        parent.removeChild(cur)
        onInput()
      }
      return
    }
    cur = cur.parentNode
  }
  if (range.collapsed) {
    document.execCommand('insertHTML', false, '<icp-overseas>仅境外可见内容</icp-overseas>')
  } else {
    const frag = range.extractContents()
    const wrapper = document.createElement('icp-overseas')
    wrapper.appendChild(frag)
    range.insertNode(wrapper)
  }
  onInput()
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
.cp-mini-ve__body :deep(icp-overseas) {
  display: inline;
  padding: 1px 6px;
  border: 1px dashed #d97706;
  border-radius: 4px;
  background: rgba(245, 158, 11, 0.1);
}
.cp-mini-ve__body :deep(icp-overseas)::before {
  content: '🌐仅境外 ';
  font-size: 11px;
  color: #b45309;
  font-weight: 600;
}
.cp-mini-ve__body :deep(p) { margin: 0 0 0.5em; }
.cp-mini-code-dlg {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.cp-mini-code-bar {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
}
.cp-mini-code-ta {
  width: 100%;
  min-height: 180px;
  padding: 10px 12px;
  box-sizing: border-box;
  border: 1px solid #d0d7de;
  border-radius: 6px;
  background: #1e222a;
  color: #e2e8f0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.6;
  resize: vertical;
}
</style>
