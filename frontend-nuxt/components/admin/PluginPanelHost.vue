<script setup lang="ts">
// 通用编辑器插件面板宿主:后端只告诉有哪些插件声明了 addEditorPanel,
// 具体 UI 与逻辑全在插件 index.html?panel=1 内,通过 postMessage 与宿主通信。
import { ElMessageBox } from 'element-plus'
import type { EditorPanel } from '~/composables/useEditorPanels'

const props = defineProps<{
  title: string
  summary: string
  content: string
  selection?: string
  postId?: number
  editorMode?: 'richtext' | 'builder'
  pageBlocks?: any
  size?: 'small' | 'default' | 'large'
}>()

const emit = defineEmits<{
  apply: [payload: { title?: string; summary?: string }]
  'apply-content': [text: string]
  'apply-content-html': [html: string]
  'apply-page-blocks': [blocks: any]
  'apply-replacements': [pairs: Array<{ from: string; to: string; block_id?: string }>]
  'undo-content': []
  highlight: [payload: { terms: string[]; block_ids?: string[] }]
  locate: [payload: { term: string; block_id?: string }]
  'clear-highlight': []
  'wrap-overseas': [payload: { term?: string; block_id?: string }]
}>()

const { api, apiBase } = useAuth()
const { push } = useToast()
const { run } = useBusy()
const { panels, load } = useEditorPanels()
// 插件 notify.send:全局通知/区域内提示/弹出框
const { inline: notices, show: showNotice, dismiss: dismissNotice } = usePluginNotify()

const active = ref<EditorPanel | null>(null)
const open = ref(false)
const iframeEl = ref<HTMLIFrameElement>()
const WRITE_HOOKS = new Set(['store.ensure_table', 'store.save', 'store.import', 'store.dedup', 'store.delete'])

onMounted(() => { void load() })

const iframeSrc = computed(() => {
  if (!active.value) return ''
  return `${apiBase}/ext/${active.value.plugin_slug}/page?panel=1`
})

const openPanel = (panel: EditorPanel) => {
  active.value = panel
  open.value = true
}

const sendContent = () => {
  const win = iframeEl.value?.contentWindow
  if (!win) return
  // 沙箱 iframe 移除 allow-same-origin 后拥有 opaque origin ('null'),发往它需使用 '*'
  win.postMessage({
    type: 'fanke:editor:content',
    payload: {
      title: props.title,
      summary: props.summary,
      content: props.content,
      selection: props.selection || '',
      post_id: props.postId ?? null,
      editor_mode: props.editorMode || 'richtext',
      page_blocks: props.pageBlocks ?? null,
    },
  }, '*')
}

watch([() => props.title, () => props.summary, () => props.content, () => props.selection], sendContent)
watch(() => props.pageBlocks, sendContent, { deep: true })
watch(open, (v) => {
  if (!v) emit('clear-highlight')
})

const onMessage = async (ev: MessageEvent) => {
  // 严格通过 ev.source === iframeEl.value.contentWindow 绑定来源;沙箱去 allow-same-origin 后 ev.origin 为 'null'
  if (!iframeEl.value || ev.source !== iframeEl.value.contentWindow) return
  if (ev.origin !== 'null' && ev.origin !== location.origin) return
  const replyOrigin = ev.origin && ev.origin !== 'null' ? ev.origin : '*'
  const d: any = ev.data
  if (!d || typeof d !== 'object' || !active.value) return

  if (d.type === 'fanke:hook') {
    const { id, hook, payload } = d
    const source = ev.source as Window
    const currentSlug = active.value.plugin_slug
    const currentName = active.value.name || currentSlug
    // 建表属于有副作用的写操作,必须经用户弹窗确认,防止面板模式下插件静默建表。
    if (hook === 'store.ensure_table') {
      try {
        await ElMessageBox.confirm(
          `插件「${currentName}」申请创建专属数据表(ext_data_${currentSlug.replace(/-/g, '_')})。该表仅本插件可读写,用于存储其运行数据。是否允许?`,
          '插件数据权限申请',
          { type: 'warning', confirmButtonText: '允许并建表', cancelButtonText: '拒绝' },
        )
      } catch {
        if (iframeEl.value?.contentWindow === source && active.value?.plugin_slug === currentSlug) {
          source.postMessage({ type: 'fanke:hook:result', id, ok: false, data: null, error: '用户拒绝建表' }, replyOrigin)
        }
        return
      }
    }
    let ok = true
    let data: any = null
    let errorMsg = ''
    try {
      const call = () => api<{ ok: boolean; data: any }>(
        `/admin/extensions/${currentSlug}/hook/${encodeURIComponent(hook)}`,
        { method: 'POST', body: JSON.stringify(payload ?? {}) },
      )
      const res = WRITE_HOOKS.has(hook) ? await run('保存中…', call) : await call()
      data = res.data
      // 通知类 hook:由宿主渲染(后端只做参数校验与透传)
      if (hook === 'notify.send') showNotice(data || payload)
    } catch (e: any) {
      ok = false
      errorMsg = e.message || 'hook 调用失败'
    }
    if (iframeEl.value?.contentWindow === source && active.value?.plugin_slug === currentSlug) {
      source.postMessage({ type: 'fanke:hook:result', id, ok, data, error: errorMsg }, replyOrigin)
    }
    return
  }

  if (d.type === 'fanke:editor:apply') {
    const p = d.payload || {}
    // 插件撤销时允许回填空串(allow_empty),普通应用仍要求非空
    const allowEmpty = p.allow_empty === true
    const out: { title?: string; summary?: string } = {}
    for (const key of ['title', 'summary'] as const) {
      if (typeof p[key] !== 'string') continue
      const v = p[key].trim()
      if (v || allowEmpty) out[key] = v
    }
    if (out.title !== undefined || out.summary !== undefined) {
      emit('apply', out)
      push('插件建议已同步到编辑器,请检查后保存', true)
    }
    // 正文润色:把选中的文本替换为插件返回的纯文本
    if (typeof p.content_text === 'string' && p.content_text.trim()) {
      emit('apply-content', p.content_text.trim())
      push('已用润色结果替换选中内容,可保存或撤销', true)
    }
    // 整篇正文替换:用于 AI 根据 SEO/合规建议改写整篇正文,可保存或撤销
    if (typeof p.content_html === 'string' && (p.content_html.trim() || allowEmpty)) {
      emit('apply-content-html', p.content_html)
      push('已将改写后的正文应用到编辑器,可保存或撤销', true)
    }
    // 精准片段替换:避免覆盖整篇复杂 HTML 或页面搭建器结构
    if (Array.isArray(p.replace_pairs) && p.replace_pairs.length) {
      emit('apply-replacements', p.replace_pairs)
    }
    // 可视化搭建器整页数据替换
    if (p.page_blocks && typeof p.page_blocks === 'object') {
      emit('apply-page-blocks', p.page_blocks)
      push('已更新可视化页面内容,可保存或撤销', true)
    }
    return
  }

  if (d.type === 'fanke:editor:highlight') {
    const p = d.payload || {}
    emit('highlight', {
      terms: Array.isArray(p.terms) ? p.terms.map((s: any) => String(s || '')).filter(Boolean) : [],
      block_ids: Array.isArray(p.block_ids) ? p.block_ids.map((s: any) => String(s || '')).filter(Boolean) : [],
    })
    return
  }

  if (d.type === 'fanke:editor:locate') {
    const p = d.payload || {}
    emit('locate', {
      term: String(p.term || ''),
      block_id: p.block_id ? String(p.block_id) : undefined,
    })
    return
  }

  if (d.type === 'fanke:editor:clear-highlight') {
    emit('clear-highlight')
    return
  }

  if (d.type === 'fanke:editor:wrap-overseas') {
    const p = d.payload || {}
    emit('wrap-overseas', {
      term: p.term ? String(p.term) : undefined,
      block_id: p.block_id ? String(p.block_id) : undefined,
    })
    return
  }

  if (d.type === 'fanke:editor:undo') {
    emit('undo-content')
    push('已撤销编辑器中的上一处改动', true)
    return
  }

  if (d.type === 'fanke:emit') {
    if (d.ev === 'toast' && d.detail?.message) push(String(d.detail.message), d.detail.ok !== false)
  }
}
onMounted(() => window.addEventListener('message', onMessage))
onBeforeUnmount(() => window.removeEventListener('message', onMessage))
</script>

<template>
  <div v-if="panels.length" class="plugin-panels">
    <el-button
      v-for="panel in panels"
      :key="panel.plugin_slug"
      :size="size"
      @click="openPanel(panel)"
    >
      {{ panel.name }}
    </el-button>

    <el-drawer v-model="open" :title="active?.name || '插件工具'" direction="rtl" size="min(560px, 100vw)">
      <div v-if="notices.length" class="plugin-notices">
        <el-alert
          v-for="n in notices"
          :key="n.id"
          :title="n.title || undefined"
          :description="n.message"
          :type="n.level"
          show-icon
          closable
          @close="dismissNotice(n.id)"
        />
      </div>
      <iframe
        v-if="active"
        ref="iframeEl"
        class="plugin-frame"
        :src="iframeSrc"
        sandbox="allow-scripts allow-forms allow-downloads"
        :title="active.name || '插件工具'"
        @load="sendContent"
      />
    </el-drawer>
  </div>
</template>

<style scoped>
.plugin-panels { display: contents; }
.plugin-notices { display: flex; flex-direction: column; gap: 8px; margin-bottom: 10px; }
.plugin-frame {
  width: 100%;
  height: calc(100vh - 140px);
  border: 0;
  display: block;
  background: transparent;
}
</style>
