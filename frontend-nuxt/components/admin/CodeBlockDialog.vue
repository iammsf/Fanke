<script setup lang="ts">
// 通用 customEditor: 'code-block' 弹窗组件（从 PostEditor.vue 解耦）。
// 仅在插件通过 Plugin Contract v2 声明 customEditorId: 'code-block' 时由宿主按需打开。
import {
  CODE_LANGUAGES,
  CODE_THEMES,
  detectCodeLanguage,
  formatCodeByLanguage,
  renderCodeBlockHtml,
} from '~/utils/codeHighlighter'

const props = defineProps<{
  modelValue: boolean
  mode: 'insert' | 'edit'
  initial?: Record<string, any>
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  save: [payload: { mode: 'insert' | 'edit'; attrs: Record<string, string>; rawValues: Record<string, any>; code: string }]
}>()

const { push } = useToast()

const form = reactive({
  lang: 'typescript',
  title: '',
  theme: '',
  highlight: '',
  startline: '1',
  linenumbers: true,
  wrap: false,
  code: '',
})

watch(
  () => [props.modelValue, props.initial] as const,
  ([open]) => {
    if (!open) return
    const init = props.initial || {}
    form.lang = String(init.lang || 'typescript')
    form.title = String(init.title || '')
    form.theme = String(init.theme || '')
    form.highlight = String(init.highlight || '')
    form.startline = String(init.startline || '1')
    form.linenumbers = init.linenumbers !== false && init.linenumbers !== 'false'
    form.wrap = init.wrap === true || init.wrap === 'true'
    form.code = String(init.code ?? '')
  },
  { immediate: true },
)

const previewHtml = computed(() =>
  renderCodeBlockHtml(form.code || '// 在上方粘贴或输入代码…', {
    lang: form.lang || 'plaintext',
    title: form.title,
    theme: form.theme || 'enlighter',
    highlight: form.highlight,
    lineNumbers: form.linenumbers,
    startLine: parseInt(form.startline, 10) || 1,
    wrap: form.wrap,
    showToolbar: false,
    showLang: true,
  }),
)

const autoDetect = () => {
  if (!form.code.trim()) {
    push('请先输入或粘贴代码', false)
    return
  }
  const detected = detectCodeLanguage(form.code)
  form.lang = detected
  push(`已识别为 ${CODE_LANGUAGES.find((l) => l.id === detected)?.label || detected}`, true)
}

const formatCode = () => {
  if (!form.code.trim()) {
    push('请先输入或粘贴代码', false)
    return
  }
  if (!form.lang || form.lang === 'plaintext') {
    form.lang = detectCodeLanguage(form.code)
  }
  form.code = formatCodeByLanguage(form.code, form.lang, 2)
  push(`已按 ${CODE_LANGUAGES.find((l) => l.id === form.lang)?.label || form.lang} 规则格式化`, true)
}

const onTextareaKeydown = (e: KeyboardEvent) => {
  if (e.key !== 'Tab') return
  e.preventDefault()
  const el = e.target as HTMLTextAreaElement
  const start = el.selectionStart
  const end = el.selectionEnd
  form.code = form.code.slice(0, start) + '  ' + form.code.slice(end)
  nextTick(() => {
    el.selectionStart = el.selectionEnd = start + 2
  })
}

const onSave = () => {
  const attrs: Record<string, string> = {
    lang: form.lang || 'plaintext',
    linenumbers: form.linenumbers ? 'true' : 'false',
  }
  if (form.title.trim()) attrs.title = form.title.trim()
  if (form.theme.trim()) attrs.theme = form.theme.trim()
  if (form.highlight.trim()) attrs.highlight = form.highlight.trim()
  if (form.startline && form.startline !== '1') attrs.startline = String(form.startline)
  if (form.wrap) attrs.wrap = 'true'

  emit('save', {
    mode: props.mode,
    attrs,
    rawValues: {
      ...attrs,
      linenumbers: form.linenumbers,
      wrap: form.wrap,
      code: form.code,
    },
    code: form.code,
  })
  emit('update:modelValue', false)
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="mode === 'insert' ? '插入高亮代码块' : '编辑高亮代码块'"
    width="min(880px, calc(100vw - 32px))"
    top="5vh"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="code-dlg-grid">
      <div class="code-dlg-row">
        <div class="code-dlg-field">
          <label>编程语言</label>
          <el-select v-model="form.lang" filterable style="width: 170px">
            <el-option v-for="l in CODE_LANGUAGES" :key="l.id" :label="l.label" :value="l.id" />
          </el-select>
        </div>
        <div class="code-dlg-field">
          <label>配色方案（留空跟随插件默认）</label>
          <el-select v-model="form.theme" clearable placeholder="跟随默认" style="width: 190px">
            <el-option value="" label="跟随插件默认配色" />
            <el-option v-for="t in CODE_THEMES" :key="t.id" :label="`${t.label} (${t.mode === 'auto' ? '自适应' : t.mode === 'dark' ? '深' : '浅'})`" :value="t.id" />
          </el-select>
        </div>
        <div class="code-dlg-field" style="flex: 1; min-width: 160px">
          <label>标题 / 文件名（选填）</label>
          <el-input v-model="form.title" placeholder="例如 nginx.conf / main.go" />
        </div>
      </div>

      <div class="code-dlg-row">
        <div class="code-dlg-field" style="width: 170px">
          <label>重点高亮行（选填）</label>
          <el-input v-model="form.highlight" placeholder="如 2,5-7" />
        </div>
        <div class="code-dlg-field" style="width: 100px">
          <label>起始行号</label>
          <el-input v-model="form.startline" type="number" min="1" />
        </div>
        <div class="code-dlg-checks">
          <el-checkbox v-model="form.linenumbers">显示行号</el-checkbox>
          <el-checkbox v-model="form.wrap">自动换行</el-checkbox>
        </div>
        <div class="code-dlg-tools">
          <el-button size="small" @click="autoDetect">🔍 自动检测语言</el-button>
          <el-button size="small" type="primary" plain @click="formatCode">✨ 格式化代码</el-button>
        </div>
      </div>

      <textarea
        v-model="form.code"
        class="code-dlg-textarea"
        spellcheck="false"
        placeholder="在此粘贴或输入代码（支持 Tab 缩进；点击右上角可自动检测语言并按规则格式化）…"
        @keydown="onTextareaKeydown"
      />

      <div class="code-dlg-preview">
        <div class="code-dlg-preview-label">实时高亮预览</div>
        <div v-html="previewHtml" />
      </div>
    </div>

    <template #footer>
      <el-button @click="emit('update:modelValue', false)">取消</el-button>
      <el-button type="primary" @click="onSave">{{ mode === 'insert' ? '插入代码块' : '保存修改' }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.code-dlg-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.code-dlg-row {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: flex-end;
}
.code-dlg-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.code-dlg-field label {
  font-size: 12px;
  color: var(--muted, #64748b);
}
.code-dlg-checks {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 32px;
}
.code-dlg-tools {
  margin-left: auto;
  display: flex;
  gap: 8px;
  align-items: center;
}
.code-dlg-textarea {
  width: 100%;
  min-height: 220px;
  padding: 12px 14px;
  box-sizing: border-box;
  border: 1px solid #d0d7de;
  border-radius: 8px;
  background: #1e222a;
  color: #e2e8f0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 13px;
  line-height: 1.65;
  resize: vertical;
  outline: none;
}
.code-dlg-textarea:focus {
  border-color: #4a7dff;
}
.code-dlg-preview {
  max-height: 260px;
  overflow: auto;
}
.code-dlg-preview-label {
  font-size: 12px;
  color: var(--muted, #64748b);
  margin-bottom: 6px;
}
</style>
