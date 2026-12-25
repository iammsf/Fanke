<script setup lang="ts">
import Editor from '@tinymce/tinymce-vue'
import type { MediaItem } from '~/types'
import type { PanelSection } from '~/composables/useEditorRegistry'

const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{
  'update:modelValue': [value: string]
  /** 插入普通 <img>、原生 <video> 或多比例自适应 <video> */
  media: [mode: 'plain' | 'video' | 'adaptive-video']
  /** 插入插件节点（tag），由父组件决定弹媒体库、代码块编辑器还是属性面板 */
  'insert-node': [tag: string]
  'selection-change': [text: string]
  /** 双击插件节点：带上插件提供的面板 schema 与当前值 */
  'edit-node': [payload: { tag: string; label: string; sections: PanelSection[]; values: Record<string, any> }]
  /** 双击或工具栏编辑原生/自适应 <video> */
  'edit-video': [payload: {
    src: string
    poster: string
    srcLandscape: string
    srcPortrait: string
    srcSquare: string
    posterLandscape: string
    posterPortrait: string
    posterSquare: string
  }]
}>()

const { ensureContributions, uploadWithRetry } = useMediaUpload()
const { nodes, ensureLoaded } = useEditorRegistry()
const { styles, fallbacks } = useExtensions()
const fb = useTagFallbacks()
const core = useFankeEditorCore()
const config = useRuntimeConfig()
const editor = ref<any>(null)
const ready = ref(false)
const value = ref('')
const editorMode = ref<'visual' | 'code'>('visual')
const sourceCode = ref('')
const sourceCodeEl = ref<HTMLTextAreaElement | null>(null)
let disposed = false
let pendingNodeEl: HTMLElement | null = null
let pendingTag = ''
let pendingVideoEl: HTMLElement | null = null
let lastEmitted = ''
let userEdited = false

onBeforeUnmount(() => {
  disposed = true
})

const isEditorReady = (ed: any): boolean => !!(ed && !ed.removed && typeof ed.getBody === 'function' && ed.getBody())
const floating = useEditorFloatingToolbar(editor, isEditorReady)

const openNodeEditor = (el: HTMLElement) => {
  try {
    const tag = el.getAttribute('data-fanke-node') || ''
    const reg = nodes.value[tag]
    if (!reg || typeof reg.read !== 'function') return
    pendingNodeEl = el
    pendingTag = tag
    const payload = {
      tag,
      label: reg.label,
      sections: reg.panel?.sections || [],
      values: reg.read(el),
    }
    setTimeout(() => emit('edit-node', payload), 0)
  } catch (err) {
    console.error('[editor] 打开节点设置失败', err)
  }
}

const esc = core.escEditorAttr
const escapeHtml = core.escEditorHtml
const fragment = core.editorFragment

/** 同步插件声明的 editorStyles 到 TinyMCE iframe <head> */
const syncIframeNodeStyles = (ed: any) => {
  if (!isEditorReady(ed)) return
  const doc = ed.getDoc?.()
  const head = doc?.head
  if (!head) return
  const cssText = core.collectPluginEditorStyles(nodes.value)
  let styleEl = head.querySelector('style[data-fanke-node-styles]') as HTMLStyleElement | null
  if (!cssText) {
    styleEl?.remove()
    return
  }
  if (!styleEl) {
    styleEl = doc.createElement('style')
    styleEl.setAttribute('data-fanke-node-styles', '1')
    head.appendChild(styleEl)
  }
  if (styleEl.textContent !== cssText) styleEl.textContent = cssText
}

/** 将所有启用插件的 site.css 同步注入到 TinyMCE iframe 的 <head>，解决插件在可视化编辑器内无样式问题 */
const syncIframeStyles = (ed: any) => {
  if (!isEditorReady(ed)) return
  const doc = ed.getDoc?.()
  const head = doc?.head
  if (!head) return
  const base = (config.public.apiBase || '/api/v1').replace(/\/+$/, '')
  const active = new Set<string>(styles.value || [])
  // 移除已禁用插件的样式
  head.querySelectorAll('link[data-fanke-ext-style]').forEach((el: Element) => {
    const slug = el.getAttribute('data-fanke-ext-style') || ''
    if (!active.has(slug)) el.remove()
  })
  // 注入启用插件的样式
  for (const slug of active) {
    if (head.querySelector(`link[data-fanke-ext-style="${CSS.escape(slug)}"]`)) continue
    const link = doc.createElement('link')
    link.rel = 'stylesheet'
    link.setAttribute('data-fanke-ext-style', slug)
    link.href = `${base}/ext/${encodeURIComponent(slug)}/page/site.css`
    link.onload = () => {
      try {
        if (isEditorReady(ed)) ed.dispatch('ResizeContent')
      } catch {
        /* ignore */
      }
    }
    head.appendChild(link)
  }
}

watch(
  styles,
  () => {
    if (editor.value) syncIframeStyles(editor.value)
  },
  { deep: true },
)

const getVideoWrapper = (el: HTMLElement | null): HTMLElement | null => {
  if (!el) return null
  return el.closest?.('[data-mce-object="video"]') as HTMLElement | null
}

const findVideoElement = (node: HTMLElement | null): HTMLElement | null => {
  if (!node) return null
  if (node.nodeName === 'VIDEO') return node
  const wrapper = node.getAttribute?.('data-mce-object') === 'video'
    ? node
    : (node.closest?.('[data-mce-object="video"]') as HTMLElement | null)
  if (wrapper) {
    const inner = wrapper.querySelector('video') as HTMLElement | null
    return inner || wrapper
  }
  return node.closest?.('video') as HTMLElement | null
}

const readVideoAttr = (el: HTMLElement, wrapper: HTMLElement | null, name: string): string => {
  const direct = el.getAttribute(name)
  if (direct !== null && direct !== '') return direct
  const pDirect = el.getAttribute(`data-mce-p-${name}`)
  if (pDirect !== null && pDirect !== '') return pDirect
  const pWrap = wrapper?.getAttribute(`data-mce-p-${name}`)
  if (pWrap !== null && pWrap !== '') return pWrap
  const wDirect = wrapper?.getAttribute(name)
  if (wDirect !== null && wDirect !== '') return wDirect
  return ''
}

const openVideoEditor = (node: HTMLElement | null) => {
  const el = findVideoElement(node)
  if (!el) return
  const wrapper = getVideoWrapper(el)
  pendingVideoEl = wrapper || el
  const sourceEl = el.querySelector('source')
  const payload = {
    src: readVideoAttr(el, wrapper, 'src') || sourceEl?.getAttribute('src') || '',
    poster: readVideoAttr(el, wrapper, 'poster'),
    srcLandscape: readVideoAttr(el, wrapper, 'data-src-landscape'),
    srcPortrait: readVideoAttr(el, wrapper, 'data-src-portrait'),
    srcSquare: readVideoAttr(el, wrapper, 'data-src-square'),
    posterLandscape: readVideoAttr(el, wrapper, 'data-poster-landscape'),
    posterPortrait: readVideoAttr(el, wrapper, 'data-poster-portrait'),
    posterSquare: readVideoAttr(el, wrapper, 'data-poster-square'),
  }
  setTimeout(() => emit('edit-video', payload), 0)
}

const buildVideoHtml = (
  p: {
    src: string
    poster: string
    srcLandscape: string
    srcPortrait: string
    srcSquare: string
    posterLandscape: string
    posterPortrait: string
    posterSquare: string
  },
  forEditor: boolean,
) => {
  const attrs: string[] = ['controls', 'playsinline']
  if (forEditor) {
    attrs.push('preload="metadata"', 'data-fanke-orig-preload="none"')
  } else {
    attrs.push('preload="none"')
  }
  attrs.push(`src="${esc(p.src)}"`)
  if (p.poster) attrs.push(`poster="${esc(p.poster)}"`)
  if (p.srcLandscape) attrs.push(`data-src-landscape="${esc(p.srcLandscape)}"`)
  if (p.srcPortrait) attrs.push(`data-src-portrait="${esc(p.srcPortrait)}"`)
  if (p.srcSquare) attrs.push(`data-src-square="${esc(p.srcSquare)}"`)
  if (p.posterLandscape) attrs.push(`data-poster-landscape="${esc(p.posterLandscape)}"`)
  if (p.posterPortrait) attrs.push(`data-poster-portrait="${esc(p.posterPortrait)}"`)
  if (p.posterSquare) attrs.push(`data-poster-square="${esc(p.posterSquare)}"`)
  return `<video ${attrs.join(' ')}></video>`
}

const setVideoPreloadForEditor = (html: string): string =>
  html.replace(/<video\b([^>]*)>/gi, (_full, rawAttrs: string) => {
    let attrs = rawAttrs
    const preloadMatch = attrs.match(/\bpreload\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/i)
    const orig = preloadMatch ? (preloadMatch[1] ?? preloadMatch[2] ?? preloadMatch[3] ?? '') : ''
    if (orig.toLowerCase() === 'metadata') return `<video${attrs}>`
    if (!/\bdata-fanke-orig-preload\s*=/i.test(attrs)) {
      attrs += ` data-fanke-orig-preload="${esc(orig)}"`
    }
    if (preloadMatch) {
      attrs = attrs.replace(/\bpreload\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/i, 'preload="metadata"')
    } else {
      attrs += ' preload="metadata"'
    }
    return `<video${attrs}>`
  })

const restoreVideoPreloadFromEditor = (html: string): string =>
  html.replace(/<video\b([^>]*)>/gi, (_full, rawAttrs: string) => {
    const origMatch = rawAttrs.match(/\bdata-fanke-orig-preload\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/i)
    if (!origMatch) return `<video${rawAttrs}>`
    const orig = origMatch[1] ?? origMatch[2] ?? origMatch[3] ?? ''
    let attrs = rawAttrs.replace(/\s*\bdata-fanke-orig-preload\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/i, '')
    if (orig) {
      if (/\bpreload\s*=/i.test(attrs)) {
        attrs = attrs.replace(/\bpreload\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/i, `preload="${esc(orig)}"`)
      } else {
        attrs += ` preload="${esc(orig)}"`
      }
    } else {
      attrs = attrs.replace(/\s*\bpreload\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/i, '')
    }
    return `<video${attrs}>`
  })

// ---------- 落库 HTML ⇄ 画布 HTML（委托给 useFankeEditorCore，零硬编码插件分支） ----------
function toEditorHtml(html: string): string {
  return setVideoPreloadForEditor(core.convertToEditorHtml(html, nodes.value, fb))
}

function fromEditorHtml(html: string): string {
  return restoreVideoPreloadFromEditor(core.convertFromEditorHtml(html, nodes.value))
}

const syncValue = (ed: any) => {
  if (!isEditorReady(ed)) return
  if (editEl && !applyingEdit) applyInlineHtmlEdit(true)
  const canvas = ed.getContent()
  value.value = canvas
  const out = fromEditorHtml(canvas)
  lastEmitted = out
  emit('update:modelValue', out)
}

// 切换可视化编辑 / HTML 源码模式（借鉴 cpmember AdminRichEditor）
const switchMode = (target: 'visual' | 'code') => {
  if (target === editorMode.value) return
  if (target === 'code') {
    const ed = editor.value
    if (isEditorReady(ed)) {
      if (editEl && !applyingEdit) applyInlineHtmlEdit(true)
      const out = fromEditorHtml(ed.getContent())
      sourceCode.value = out
      lastEmitted = out
      emit('update:modelValue', out)
    } else {
      sourceCode.value = props.modelValue || ''
    }
    editorMode.value = 'code'
  } else {
    const html = sourceCode.value || ''
    lastEmitted = html
    emit('update:modelValue', html)
    editorMode.value = 'visual'
    nextTick(() => {
      const ed = editor.value
      const canvas = toEditorHtml(html)
      value.value = canvas
      if (isEditorReady(ed)) {
        ed.setContent(canvas)
        ed.dispatch('ResizeContent')
      }
    })
  }
}

const onSourceInput = () => {
  userEdited = true
  lastEmitted = sourceCode.value
  emit('update:modelValue', sourceCode.value)
}

const uploadImage = async (blobInfo: any, progress: (percent: number) => void) => {
  const media = await uploadWithRetry(
    new File([blobInfo.blob()], blobInfo.filename(), { type: blobInfo.blob().type }),
    progress,
  )
  return media.url
}

// ---------- 右键「编辑 HTML」:整块(含 p/a/img 等外层标签)在画布内变成可编辑代码 ----------
const inlineEditing = ref(false)
let pendingHtml: { html: string; first: HTMLElement; last: HTMLElement } | null = null
let editEl: HTMLElement | null = null
let editOrig = ''
let applyingEdit = false

const stripEmptyEdgeBlocks = (body: HTMLElement) => {
  const emptyP = (el: Element | null) =>
    !!el && el.tagName === 'P' && !(el.textContent || '').trim() && !el.querySelector('img,figure,table,pre,[data-fanke-node]')
  let guard = 0
  while (emptyP(body.firstElementChild) && guard++ < 10) body.firstElementChild!.remove()
  guard = 0
  while (emptyP(body.lastElementChild) && guard++ < 10) body.lastElementChild!.remove()
}

const topBlockOf = (ed: any, node: Node | null): HTMLElement | null => {
  const body = ed.getBody()
  let el: HTMLElement | null = node ? (node.nodeType === 1 ? (node as HTMLElement) : node.parentElement) : null
  if (!el || el === body) return null
  while (el.parentElement && el.parentElement !== body) el = el.parentElement
  return el
}

/** 选区起止点落在 body 上时，按 offset 解析出实际对应的顶层块（来自 cpmember） */
const resolveRngBlock = (ed: any, container: Node, offset: number, isEnd: boolean): HTMLElement | null => {
  const body = ed.getBody()
  if (container === body) {
    const idx = isEnd ? Math.max(0, offset - 1) : Math.min(offset, body.childNodes.length - 1)
    const child = body.childNodes[idx] || null
    return topBlockOf(ed, child)
  }
  return topBlockOf(ed, container)
}

const captureHtmlTarget = (ed: any, target: HTMLElement | null) => {
  if (!isEditorReady(ed)) {
    pendingHtml = null
    return
  }
  const body = ed.getBody()
  const sel = ed.selection
  let first: HTMLElement | null = null
  let last: HTMLElement | null = null
  if (sel && !sel.isCollapsed()) {
    const rng = sel.getRng()
    first = resolveRngBlock(ed, rng.startContainer, rng.startOffset, false)
    last = resolveRngBlock(ed, rng.endContainer, rng.endOffset, true) || first
  } else {
    const host = target?.closest?.('[data-fanke-node]') as HTMLElement | null
    const cur = target && target !== body && body.contains(target) ? target : (sel?.getNode?.() as HTMLElement | null)
    first = topBlockOf(ed, host || cur)
    last = first
  }
  if (!first || !last) {
    pendingHtml = null
    return
  }
  if (first.compareDocumentPosition(last) & Node.DOCUMENT_POSITION_PRECEDING) {
    const tmp = first
    first = last
    last = tmp
  }
  const parts: string[] = []
  let n: Node | null = first
  while (n) {
    if (n.nodeType === 1) parts.push(ed.serializer.serialize(n as HTMLElement, { format: 'html' }))
    if (n === last) break
    n = n.nextSibling
  }
  pendingHtml = { html: parts.join('\n'), first, last }
}

const replaceEditBlock = (ed: any, html: string) => {
  const el = editEl
  if (!el) return
  const parent = el.parentNode
  if (!parent) return
  if (!html.trim()) {
    ed.dom.remove(el)
    return
  }
  const tmp = ed.getDoc().createElement('div')
  tmp.innerHTML = html
  while (tmp.firstChild) parent.insertBefore(tmp.firstChild, el)
  ed.dom.remove(el)
  stripEmptyEdgeBlocks(ed.getBody())
}

const applyInlineHtmlEdit = (silent = false) => {
  const ed = editor.value
  if (!isEditorReady(ed) || !editEl) return
  const html = (editEl.textContent || '').trim()
  applyingEdit = true
  try {
    replaceEditBlock(ed, toEditorHtml(html))
    inlineEditing.value = false
    editEl = null
    editOrig = ''
    if (!silent) {
      userEdited = true
      syncValue(ed)
    }
  } catch {
    try {
      replaceEditBlock(ed, editOrig)
    } catch {
      /* ignore */
    }
    editEl = null
    editOrig = ''
    inlineEditing.value = false
  } finally {
    applyingEdit = false
  }
}

const cancelInlineHtmlEdit = () => {
  const ed = editor.value
  if (!isEditorReady(ed) || !editEl) return
  applyingEdit = true
  try {
    replaceEditBlock(ed, toEditorHtml(editOrig))
  } catch {
    /* ignore */
  } finally {
    editEl = null
    editOrig = ''
    inlineEditing.value = false
    applyingEdit = false
  }
}

const startInlineHtmlEdit = (ed: any) => {
  if (!pendingHtml || !isEditorReady(ed)) return
  applyInlineHtmlEdit(true)
  const p = pendingHtml
  pendingHtml = null
  const parent = p.first.parentNode
  if (!parent) return
  const el = ed.getDoc().createElement('pre')
  el.className = 'fanke-html-edit'
  el.setAttribute('contenteditable', 'true')
  const src = fromEditorHtml(p.html)
  el.textContent = src
  parent.insertBefore(el, p.first)
  let n: Node | null = p.first
  while (n) {
    const next: Node | null = n.nextSibling
    const isLast = n === p.last
    ed.dom.remove(n)
    if (isLast) break
    n = next
  }
  editEl = el
  editOrig = src
  inlineEditing.value = true
  ed.selection.setCursorLocation(el, 0)
  el.focus?.()
}

const openSourceDialog = (ed: any) => {
  if (!isEditorReady(ed)) return
  ed.windowManager.open({
    title: '源代码',
    size: 'large',
    body: { type: 'panel', items: [{ type: 'textarea', name: 'code', label: 'HTML' }] },
    buttons: [
      { type: 'cancel', text: '取消' },
      { type: 'submit', text: '应用', primary: true },
    ],
    initialData: { code: fromEditorHtml(ed.getContent()) },
    onSubmit: (api: any) => {
      const code = String(api.getData().code || '')
      api.close()
      ed.setContent(toEditorHtml(code))
      userEdited = true
      syncValue(ed)
    },
  })
}

const pluginToolbarItems = computed(() => core.collectPluginToolbarButtons(nodes.value))
const codeModeToolbarItems = computed(() => pluginToolbarItems.value.filter((item) => item.button.showInCodeMode))

const makeWrapCtx = (term?: string) => ({
  mode: editorMode.value,
  editor: editor.value,
  sourceEl: sourceCodeEl.value,
  getSource: () => sourceCode.value,
  setSource: (next: string) => {
    sourceCode.value = next
    onSourceInput()
  },
  markEdited: () => { userEdited = true },
  sync: () => {
    if (isEditorReady(editor.value)) syncValue(editor.value)
  },
  term,
})

const runWrapAction = (term?: string, targetTag?: string): boolean => {
  return core.runPluginWrapAction(nodes.value, makeWrapCtx(term), targetTag)
}

const buildCustomElements = () =>
  core.buildEditorCustomElements(
    nodes.value,
    (fallbacks.value || []).map((rec) => rec.tag),
  )

const init = computed(() => {
  const pluginButtons = pluginToolbarItems.value
  const pluginBtnIds = pluginButtons.map((b) => b.button.id).join(' ')
  const toolbarTail = pluginBtnIds ? `link fankeInsert ${pluginBtnIds} table | fankeSource removeformat` : 'link fankeInsert table | fankeSource removeformat'
  const validChildren = core.buildEditorValidChildren(nodes.value)
  return {
  license_key: 'gpl',
  base_url: '/tinymce',
  suffix: '.min',
  height: 560,
  min_height: 420,
  autoresize_bottom_margin: 32,
  resize: false,
  object_resizing: false,
  toolbar_sticky: true,
  toolbar_sticky_offset: 0,
  toolbar_mode: 'wrap',
  menubar: 'edit view insert format table tools',
  menu: {
    view: { title: '查看', items: 'visualaid' },
    tools: { title: '工具', items: 'fankeSource wordcount' },
  },
  language: 'zh_CN',
  plugins: 'autoresize codesample lists link media quickbars table wordcount',
  media_live_embeds: true,
  media_alt_source: false,
  toolbar:
    `undo redo | blocks | bold italic underline strikethrough | forecolor backcolor | alignleft aligncenter alignright | bullist numlist blockquote | ${toolbarTail}`,
  ...floating.getQuickbarsConfig(floating.isCompactViewport.value),
  branding: false,
  promotion: false,
  convert_urls: false,
  relative_urls: false,
  verify_html: false,
  custom_elements: buildCustomElements(),
  ...(validChildren ? { valid_children: validChildren } : {}),
  contextmenu: 'link table fankeHtmlEdit',
  // 允许所有插件画布节点及其 data-* / SVG / 按钮属性无损通过 TinyMCE 序列化
  extended_valid_elements: core.buildEditorExtendedValidElements(nodes.value),
  automatic_uploads: true,
  images_upload_handler: uploadImage,
  skin_url: '/tinymce/skins/ui/oxide',
  content_style: [
    'body { font-family: -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;',
    '  font-size: 16px; line-height: 1.85; color: #1a1a1a; padding: 8px 12px 40px; }',
    'img { max-width: 100%; height: auto; border-radius: 8px; }',
    'h1 { font-size: 1.9em; line-height: 1.3; } h2 { font-size: 1.5em; margin: 1.6em 0 .6em; }',
    'h3 { font-size: 1.25em; margin: 1.4em 0 .5em; }',
    'p { margin: .9em 0; }',
    'blockquote { margin: 1em 0; padding: .4em 1em; border-left: 3px solid #dcdfe6; color: #606266; background: #fafafa; }',
    'pre { padding: 12px 14px; background: #f6f8fa; border-radius: 8px; overflow: auto; }',
    'pre.fanke-html-edit { background: #1f2430; color: #e6e6e6; padding: 14px 16px; border-radius: 8px;',
    '  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12.5px;',
    '  line-height: 1.7; white-space: pre-wrap; outline: 2px solid #7c5cff; outline-offset: 1px; }',
    'code { background: #f2f3f5; padding: 1px 5px; border-radius: 4px; font-size: .92em; }',
    'table { border-collapse: collapse; width: 100%; } td,th { border: 1px solid #dcdfe6; padding: 6px 8px; }',
    '[data-fanke-node] { cursor: pointer; position: relative; }',
    '[data-fanke-node]:hover { outline: 2px dashed #4a7dff; outline-offset: 3px; border-radius: 10px; }',
    'div.fanke-fallback-box { padding: 4px 6px; margin: .9em 0; border: 1px dashed #e6a23c;',
    '  border-radius: 8px; background: #fdf6ec; }',
    'div.fanke-fallback-box figure { margin: 0; text-align: center; }',
    'div.fanke-fallback-box img { max-width: 100%; height: auto; }',
    'div.fanke-fallback-box figcaption { margin-top: 4px; font-size: 13px; color: #909399; }',
    '[data-mce-selected], figure[data-mce-selected], img[data-mce-selected] {',
    '  background: transparent !important; outline: none !important; box-shadow: none !important; }',
    'video { display: block; max-width: 100%; max-height: 420px; min-height: 120px; width: auto; height: auto;',
    '  margin: .9em auto; border-radius: 8px; background: #0f172a; border: 2px solid transparent; cursor: pointer; }',
    'span.mce-preview-object[data-mce-object="video"] { display: block; width: fit-content; max-width: 100%; margin: .9em auto; }',
    'span.mce-preview-object[data-mce-object="video"] > video { margin: 0 auto; }',
    'span.mce-preview-object[data-mce-object="video"][data-mce-p-style*="margin-right: auto"]:not([data-mce-p-style*="margin-left: auto"]) { margin-left: 0; margin-right: auto; }',
    'span.mce-preview-object[data-mce-object="video"][data-mce-p-style*="margin-left: auto"]:not([data-mce-p-style*="margin-right: auto"]) { margin-left: auto; margin-right: 0; }',
    'video:hover { border-color: #93c5fd; }',
    'video[data-mce-selected] { border-color: #4a7dff !important; background: #0f172a !important;',
    '  box-shadow: 0 0 0 3px rgba(74, 125, 255, 0.25) !important; outline: none !important; }',
    core.collectPluginEditorStyles(nodes.value),
  ].join('\n'),
  setup(ed: any) {
    editor.value = ed
    ed.ui.registry.addMenuButton('fankeInsert', {
      icon: 'image',
      text: '插入插件',
      tooltip: '插入图片 / 插件节点',
      fetch: (callback: any) => {
        const items: any[] = Object.values(nodes.value)
          .filter((r) => typeof r.toEditor === 'function')
          .map((r) => ({
            type: 'menuitem',
            text: r.insertLabel || r.label,
            onAction: () => emit('insert-node', r.tag),
          }))
        if (items.length) items.push({ type: 'separator' })
        items.push({ type: 'menuitem', text: '普通 <img>', onAction: () => emit('media', 'plain') })
        items.push({ type: 'menuitem', text: '插入视频（媒体库）', onAction: () => emit('media', 'video') })
        items.push({ type: 'menuitem', text: '插入多比例自适应视频', onAction: () => emit('media', 'adaptive-video') })
        items.push({ type: 'menuitem', text: '嵌入 B站 / YouTube', onAction: () => ed.execCommand('mceMedia') })
        callback(items)
      },
    })
    for (const item of pluginButtons) {
      ed.ui.registry.addButton(item.button.id, {
        ...(item.button.icon ? { icon: item.button.icon } : {}),
        ...(item.button.text ? { text: item.button.text } : {}),
        ...(item.button.tooltip ? { tooltip: item.button.tooltip } : {}),
        onAction: () => {
          if (item.button.action === 'insert') emit('insert-node', item.tag)
          else if (item.button.action === 'wrap') runWrapAction(undefined, item.tag)
          else if (typeof item.button.onAction === 'function') {
            item.button.onAction({ ...makeWrapCtx(), openInsert: (t: string) => emit('insert-node', t) })
          }
        },
      })
    }
    ed.ui.registry.addButton('fankeSource', {
      icon: 'sourcecode',
      tooltip: '弹窗编辑 HTML 源代码',
      onAction: () => openSourceDialog(ed),
    })
    ed.on('change input undo redo blur', () => {
      if (editEl) {
        ed.dispatch('ResizeContent')
        return
      }
      userEdited = true
      syncValue(ed)
      ed.dispatch('ResizeContent')
    })
    ed.on('SelectionChange', () => {
      if (!isEditorReady(ed)) return
      emit('selection-change', (ed.selection.getContent({ format: 'text' }) || '').trim())
    })
    floating.bindEditorFocus(ed)
    floating.registerContextToolbars(ed, {
      getNodes: () => nodes.value,
      isEditorReady,
      onEditNode: openNodeEditor,
      onMarkEdited: () => { userEdited = true },
      onSync: syncValue,
    })
    ed.ui.registry.addButton('fankeVideoEdit', {
      icon: 'edit-block',
      text: '编辑/替换视频',
      tooltip: '编辑或替换视频源与封面',
      onAction: () => {
        const node = ed.selection?.getNode?.() as HTMLElement | null
        openVideoEditor(node)
      },
    })
    ed.ui.registry.addButton('fankeVideoDelete', {
      icon: 'remove',
      text: '删除视频',
      tooltip: '删除当前视频',
      onAction: () => {
        const node = ed.selection?.getNode?.() as HTMLElement | null
        const videoEl = findVideoElement(node)
        if (!videoEl) return
        const target = getVideoWrapper(videoEl) || videoEl
        ed.undoManager.transact(() => {
          ed.dom.remove(target)
        })
        userEdited = true
        syncValue(ed)
      },
    })
    ed.ui.registry.addContextToolbar('fankeVideo', {
      predicate: (el: Element) => {
        if (!el) return false
        return el.nodeName === 'VIDEO' || el.getAttribute?.('data-mce-object') === 'video'
      },
      items: 'fankeVideoEdit fankeVideoDelete',
      position: 'node',
      scope: 'node',
    })
    // 双击插件节点 → 用插件自己的 schema 弹面板；双击 <video>（含 TinyMCE media 预览壳）→ 编辑/替换视频
    ed.on('dblclick', (e: any) => {
      const target = e.target as HTMLElement | null
      const videoEl = findVideoElement(target)
      if (videoEl) {
        e?.preventDefault?.()
        openVideoEditor(videoEl)
        return
      }
      const el = target?.closest?.('[data-fanke-node]') as HTMLElement | null
      if (!el) return
      e?.preventDefault?.()
      openNodeEditor(el)
    })
    ed.on('contextmenu', (e: any) => {
      captureHtmlTarget(ed, (e?.target as HTMLElement) || null)
    })
    ed.ui.registry.addMenuItem('fankeHtmlEdit', {
      text: '编辑 HTML',
      icon: 'code',
      onAction: () => startInlineHtmlEdit(ed),
    })
    ed.ui.registry.addMenuItem('fankeSource', {
      text: '源代码',
      icon: 'sourcecode',
      onAction: () => openSourceDialog(ed),
    })
    ed.ui.registry.addContextMenu('fankeHtmlEdit', {
      update: (el: HTMLElement) => {
        captureHtmlTarget(ed, el)
        return pendingHtml ? ['fankeHtmlEdit'] : []
      },
    })
    ed.on('keydown', (e: any) => {
      if (!editEl) return
      if (e.key === 'Escape') {
        e.preventDefault?.()
        cancelInlineHtmlEdit()
      } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
        e.preventDefault?.()
        applyInlineHtmlEdit()
      }
    })
    ed.on('click', (e: any) => {
      if (!editEl) return
      const t = e.target as HTMLElement | null
      if (!t || !editEl.contains(t)) applyInlineHtmlEdit()
    })
    ed.on('init', () => {
      syncIframeStyles(ed)
      syncIframeNodeStyles(ed)
      const onLoad = () => {
        if (isEditorReady(ed)) ed.dispatch('ResizeContent')
      }
      const handleImgError = (img: HTMLImageElement) => {
        const nodeEl = img.closest?.('[data-fanke-node]') as HTMLElement | null
        if (!nodeEl) return
        const tag = nodeEl.getAttribute('data-fanke-node') || ''
        try {
          nodes.value[tag]?.onImageError?.(nodeEl, img)
        } catch (err) {
          console.error('[editor] onImageError failed', tag, err)
        }
      }
      const onError = (ev: Event) => {
        const target = ev.target as HTMLElement | null
        if (target && target.tagName === 'IMG') handleImgError(target as HTMLImageElement)
      }
      const body = ed.getBody()
      body.addEventListener('load', onLoad, true)
      body.addEventListener('error', onError, true)
      body.querySelectorAll('[data-fanke-node] img').forEach((node: Element) => {
        const img = node as HTMLImageElement
        if (img.complete && img.naturalWidth === 0 && img.currentSrc) handleImgError(img)
      })
      ed.on('remove', () => {
        body.removeEventListener('load', onLoad, true)
        body.removeEventListener('error', onError, true)
      })
    })
  },
  }
})

/** 插入普通 <img>（不经过任何插件） */
const insertPlainImage = (m: MediaItem) => {
  if (editorMode.value === 'code') {
    sourceCode.value += `\n<img src="${esc(m.url)}" alt="${esc(m.filename)}">`
    onSourceInput()
    return
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return
  ed.insertContent(`<img src="${esc(m.url)}" alt="${esc(m.filename)}">`)
  userEdited = true
  syncValue(ed)
}

/** 插入原生 <video controls> 标签 */
const insertVideo = (m: MediaItem) => {
  const src = esc(m.url)
  const type = esc(m.mime || 'video/mp4')
  const html = `<video controls playsinline preload="metadata" src="${src}"><source src="${src}" type="${type}"></video><p>&nbsp;</p>`
  if (editorMode.value === 'code') {
    sourceCode.value += `\n${html}`
    onSourceInput()
    return
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return
  ed.insertContent(html)
  userEdited = true
  syncValue(ed)
}

/** 插入多比例自适应 <video>（不输出 <source> 子节点，落库保持 preload="none" 避免移动端双下载，编辑器内用 metadata 预览首帧） */
const insertAdaptiveVideo = (p: {
  src: string
  poster: string
  srcLandscape: string
  srcPortrait: string
  srcSquare: string
  posterLandscape: string
  posterPortrait: string
  posterSquare: string
}) => {
  if (editorMode.value === 'code') {
    sourceCode.value += `\n${buildVideoHtml(p, false)}<p>&nbsp;</p>`
    onSourceInput()
    return
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return
  ed.insertContent(`${buildVideoHtml(p, true)}<p>&nbsp;</p>`)
  userEdited = true
  syncValue(ed)
}

/** 替换当前正在编辑的 <video> 节点 */
const replaceVideo = (p: {
  src: string
  poster: string
  srcLandscape: string
  srcPortrait: string
  srcSquare: string
  posterLandscape: string
  posterPortrait: string
  posterSquare: string
}) => {
  const ed = editor.value
  if (!isEditorReady(ed) || !pendingVideoEl) {
    insertAdaptiveVideo(p)
    return
  }
  const target = pendingVideoEl
  pendingVideoEl = null
  ed.undoManager.transact(() => {
    const tmp = ed.getDoc().createElement('div')
    tmp.innerHTML = buildVideoHtml(p, true)
    const nextEl = tmp.firstElementChild
    if (nextEl && target.parentNode) {
      target.parentNode.replaceChild(nextEl, target)
      ed.selection.select(nextEl)
    }
  })
  ed.nodeChanged()
  userEdited = true
  syncValue(ed)
}

/** 插入媒体类插件节点：由父组件在媒体库选中后调用 */
const insertNode = (tag: string, media: MediaItem) => {
  const reg = nodes.value[tag]
  if (!reg) return
  const attrs = reg.attrsFromMedia
    ? reg.attrsFromMedia({ url: media.url, filename: media.filename, mime: media.mime })
    : { src: media.url }
  const merged = { ...(reg.defaultAttrs?.() || {}), ...attrs }
  insertNodeDirect(tag, merged, '')
}

/** 直接插入任意插件节点（无需经过媒体库，如 social-card / fanke-code / fanke-friend-links） */
const insertNodeDirect = (tag: string, attrs: Record<string, string>, caption = '') => {
  const reg = nodes.value[tag]
  if (editorMode.value === 'code') {
    const attrStr = Object.entries(attrs || {})
      .filter(([, v]) => v !== undefined && v !== null && String(v) !== '')
      .map(([k, v]) => ` ${k}="${esc(String(v))}"`)
      .join('')
    sourceCode.value += `\n<${tag}${attrStr}>${escapeHtml(caption || '')}</${tag}>\n`
    onSourceInput()
    return
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return
  let html = ''
  if (reg) {
    html = `${reg.toEditor(attrs || {}, caption || '')}<p>&nbsp;</p>`
  } else {
    const attrStr = Object.entries(attrs || {})
      .filter(([, v]) => v !== undefined && v !== null && String(v) !== '')
      .map(([k, v]) => ` ${k}="${esc(String(v))}"`)
      .join('')
    html = `<${tag}${attrStr}>${escapeHtml(caption || '')}</${tag}><p>&nbsp;</p>`
  }
  ed.undoManager.transact(() => {
    ed.insertContent(html)
  })
  ed.nodeChanged()
  userEdited = true
  syncValue(ed)
}

/** 属性面板保存：在 undoManager 事务内写回画布节点，并确保立即触发落库同步 */
const applyNodeSettings = (values: Record<string, any>) => {
  const ed = editor.value
  const reg = nodes.value[pendingTag]
  if (!isEditorReady(ed) || !reg || !pendingNodeEl) return
  ed.undoManager.transact(() => {
    try {
      reg.apply(pendingNodeEl!, values)
    } catch (e) {
      console.error('[editor] apply failed', pendingTag, e)
    }
  })
  ed.nodeChanged()
  userEdited = true
  syncValue(ed)
}

/** 强制刷新当前编辑器状态并同步至父组件（保存前调用） */
const flush = (): string => {
  if (editorMode.value === 'code') {
    lastEmitted = sourceCode.value
    emit('update:modelValue', sourceCode.value)
    return sourceCode.value
  }
  const ed = editor.value
  if (isEditorReady(ed)) {
    if (editEl && !applyingEdit) applyInlineHtmlEdit(true)
    const out = fromEditorHtml(ed.getContent())
    lastEmitted = out
    emit('update:modelValue', out)
    return out
  }
  return props.modelValue || ''
}

const getContent = () => flush()

const uploadImages = async () => {
  if (editorMode.value === 'code') return
  if (isEditorReady(editor.value)) {
    await editor.value.uploadImages()
    syncValue(editor.value)
  }
}

const getSelectionText = () => {
  if (editorMode.value === 'code') return ''
  const ed = editor.value
  return isEditorReady(ed) ? (ed.selection.getContent({ format: 'text' }) || '').trim() : ''
}
const insertSelectionText = (text: string) => {
  if (!text) return
  if (editorMode.value === 'code') {
    sourceCode.value += text
    onSourceInput()
    return
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return
  const html = escapeHtml(text).replace(/\n{2,}/g, '<br><br>').replace(/\n/g, '<br>')
  ed.insertContent(html)
  userEdited = true
  syncValue(ed)
}
const setContent = (html: string) => {
  if (editorMode.value === 'code') {
    sourceCode.value = html
    onSourceInput()
    return
  }
  const ed = editor.value
  if (!isEditorReady(ed)) {
    value.value = toEditorHtml(html)
    return
  }
  ed.undoManager.transact(() => {
    ed.setContent(toEditorHtml(html))
  })
  userEdited = true
  syncValue(ed)
}
const undo = () => {
  if (editorMode.value === 'code') return
  const ed = editor.value
  if (!isEditorReady(ed)) return
  ed.undoManager.undo()
  syncValue(ed)
}

// ---------- 通用临时高亮 / 定位 / 插件容器包裹（无具体插件标签硬编码） ----------
const clearHighlights = () => {
  const ed = editor.value
  if (!isEditorReady(ed)) return
  const doc = ed.getDoc?.()
  const body = ed.getBody?.()
  if (!doc || !body) return
  body.querySelectorAll('mark[data-fanke-transient-mark], mark[data-icp-mark]').forEach((el: Element) => {
    el.replaceWith(doc.createTextNode(el.textContent || ''))
  })
  body.normalize()
}

const highlightTerms = (terms: string[]): number => {
  if (editorMode.value === 'code') {
    if (terms.length) locateTerm(terms[0])
    return terms.length
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return 0
  clearHighlights()
  const re = core.buildHighlightTermRegex(terms)
  if (!re) return 0
  const doc = ed.getDoc?.()
  const body = ed.getBody?.()
  if (!doc || !body) return 0
  const skipSelector = core.buildHighlightSkipSelector(nodes.value)

  const textNodes: Text[] = []
  const walker = doc.createTreeWalker(body, NodeFilter.SHOW_TEXT, {
    acceptNode(node: Node) {
      const parent = node.parentElement
      if (!parent) return NodeFilter.FILTER_REJECT
      if (parent.closest(skipSelector)) {
        return NodeFilter.FILTER_REJECT
      }
      return (node.nodeValue || '').trim() ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT
    },
  })
  let cur: Node | null
  while ((cur = walker.nextNode())) textNodes.push(cur as Text)

  let count = 0
  let firstMark: HTMLElement | null = null
  for (const tn of textNodes) {
    const txt = tn.nodeValue || ''
    re.lastIndex = 0
    if (!re.test(txt)) continue
    re.lastIndex = 0
    const frag = doc.createDocumentFragment()
    let last = 0
    let m: RegExpExecArray | null
    while ((m = re.exec(txt)) !== null) {
      if (m.index > last) frag.appendChild(doc.createTextNode(txt.slice(last, m.index)))
      const mark = doc.createElement('mark')
      mark.className = 'fanke-transient-mark'
      mark.setAttribute('data-fanke-transient-mark', '1')
      mark.setAttribute('data-fanke-mark-term', m[0].toLowerCase())
      mark.textContent = m[0]
      if (!firstMark) firstMark = mark
      frag.appendChild(mark)
      count++
      last = m.index + m[0].length
      if (m[0].length === 0) break
    }
    if (last < txt.length) frag.appendChild(doc.createTextNode(txt.slice(last)))
    tn.parentNode?.replaceChild(frag, tn)
  }
  if (firstMark) {
    firstMark.classList.add('is-focused')
    firstMark.scrollIntoView({ behavior: 'smooth', block: 'center' })
  }
  return count
}

let lastLocateCursor = 0
let lastLocateTerm = ''

const locateTerm = (term: string): boolean => {
  const kw = String(term || '').trim()
  if (!kw) return false
  if (editorMode.value === 'code') {
    const ta = sourceCodeEl.value
    const lower = sourceCode.value.toLowerCase()
    const kwLower = kw.toLowerCase()
    const startFrom = lastLocateTerm === kwLower ? lastLocateCursor : 0
    let idx = lower.indexOf(kwLower, startFrom)
    if (idx < 0 && startFrom > 0) idx = lower.indexOf(kwLower, 0)
    if (idx < 0) return false
    lastLocateTerm = kwLower
    lastLocateCursor = idx + kw.length
    if (ta) {
      ta.focus()
      ta.setSelectionRange(idx, idx + kw.length)
      const ratio = idx / Math.max(1, sourceCode.value.length)
      ta.scrollTop = Math.max(0, ta.scrollHeight * ratio - ta.clientHeight / 3)
    }
    return true
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return false
  const body = ed.getBody?.()
  if (!body) return false
  const marks = Array.from(body.querySelectorAll('mark[data-fanke-transient-mark], mark[data-icp-mark]')) as HTMLElement[]
  const kwLower = kw.toLowerCase()
  const matched = marks.filter((m) => (m.getAttribute('data-fanke-mark-term') || m.getAttribute('data-icp-term') || '').toLowerCase() === kwLower || (m.textContent || '').toLowerCase().includes(kwLower))
  if (!matched.length) {
    highlightTerms([kw])
    return true
  }
  marks.forEach((m) => m.classList.remove('is-focused'))
  const nextIdx = lastLocateTerm === kwLower ? (lastLocateCursor % matched.length) : 0
  lastLocateTerm = kwLower
  lastLocateCursor = nextIdx + 1
  const target = matched[nextIdx]
  target.classList.add('is-focused')
  target.scrollIntoView({ behavior: 'smooth', block: 'center' })
  return true
}

defineExpose({
  insertNode,
  insertNodeDirect,
  insertPlainImage,
  insertVideo,
  insertAdaptiveVideo,
  replaceVideo,
  applyNodeSettings,
  flush,
  getContent,
  setContent,
  uploadImages,
  getSelectionText,
  insertSelectionText,
  undo,
  highlightTerms,
  locateTerm,
  clearHighlights,
  runWrapAction,
})

watch(
  () => props.modelValue,
  (next) => {
    const incoming = next || ''
    if (incoming === lastEmitted) return
    if (editorMode.value === 'code') {
      sourceCode.value = incoming
      lastEmitted = incoming
      return
    }
    if (!isEditorReady(editor.value)) {
      value.value = toEditorHtml(incoming)
      return
    }
    const canvas = toEditorHtml(incoming)
    if (canvas === editor.value.getContent()) return
    value.value = canvas
    editor.value.setContent(canvas)
    lastEmitted = incoming
  },
)

watch(
  nodes,
  () => {
    if (!isEditorReady(editor.value)) return
    syncIframeNodeStyles(editor.value)
    if (userEdited || editorMode.value === 'code') return
    const canvas = editor.value.getContent()
    const converted = toEditorHtml(fromEditorHtml(canvas))
    if (!converted.trim() || converted === canvas) return
    value.value = converted
    editor.value.setContent(converted)
  },
  { deep: false },
)

onMounted(async () => {
  void ensureContributions()
  if (!import.meta.client) return
  await ensureLoaded()
  await fb.load()
  sourceCode.value = props.modelValue || ''
  value.value = toEditorHtml(props.modelValue || '')
  await import('tinymce/tinymce')
  await Promise.all([
    import('tinymce/icons/default'),
    import('tinymce/themes/silver'),
    import('tinymce/models/dom'),
    import('tinymce/plugins/autoresize'),
    import('tinymce/plugins/codesample'),
    import('tinymce/plugins/link'),
    import('tinymce/plugins/lists'),
    import('tinymce/plugins/media'),
    import('tinymce/plugins/quickbars'),
    import('tinymce/plugins/table'),
    import('tinymce/plugins/wordcount'),
  ])
  await import('tinymce-i18n/langs7/zh_CN.js')
  if (!disposed) ready.value = true
})
</script>

<template>
  <ClientOnly>
    <div class="rich-editor">
      <div class="editor-mode-bar">
        <div class="editor-mode-tabs">
          <button
            type="button"
            class="mode-tab"
            :class="{ active: editorMode === 'visual' }"
            @click="switchMode('visual')"
          >可视化编辑</button>
          <button
            type="button"
            class="mode-tab"
            :class="{ active: editorMode === 'code' }"
            @click="switchMode('code')"
          >HTML 源码</button>
          <template v-if="editorMode === 'code'">
            <button
              v-for="item in codeModeToolbarItems"
              :key="item.button.id"
              type="button"
              class="mode-tab"
              :title="item.button.tooltip || item.reg.label"
              @click="item.button.action === 'insert' ? emit('insert-node', item.tag) : runWrapAction(undefined, item.tag)"
            >{{ item.button.text || item.reg.label }}</button>
          </template>
        </div>
        <span class="mode-hint">
          {{ editorMode === 'visual' ? '双击插件卡片/代码块可编辑属性；右键可局部编辑 HTML' : '直接编辑落库 HTML，切换回可视化时自动渲染插件效果' }}
        </span>
      </div>

      <div v-show="editorMode === 'visual'">
        <Editor
          v-if="ready"
          v-model="value"
          :init="init"
          @init="(_e: any, ed: any) => { editor = ed; syncIframeStyles(ed); syncIframeNodeStyles(ed) }"
          license-key="gpl"
        />
        <div v-else class="rich-editor-loading">编辑器加载中…</div>
      </div>

      <textarea
        v-if="editorMode === 'code'"
        ref="sourceCodeEl"
        v-model="sourceCode"
        class="source-code-area"
        spellcheck="false"
        placeholder="在此直接编辑文章 HTML 源码（支持所有已启用插件的自定义标签）…"
        @input="onSourceInput"
      />

      <div v-if="inlineEditing && editorMode === 'visual'" class="inline-hint">
        <span>正在编辑 HTML</span>
        <button type="button" class="hint-btn primary" @click="applyInlineHtmlEdit()">应用</button>
        <button type="button" class="hint-btn" @click="cancelInlineHtmlEdit()">取消</button>
        <span class="hint-tip">Ctrl+Enter 应用 · Esc 取消</span>
      </div>

      <div
        v-if="floating.mobileBarVisible.value && editorMode === 'visual'"
        class="mobile-quick-bar"
        :style="floating.mobileBarStyle.value"
        role="toolbar"
        aria-label="移动端快捷格式栏"
        @pointerdown.prevent
        @mousedown.prevent
      >
        <button
          v-for="act in floating.mobileActions"
          :key="act.id"
          type="button"
          class="mobile-quick-btn"
          :class="{ active: !!floating.activeStates[act.id] }"
          :title="act.title"
          @pointerdown.prevent
          @mousedown.prevent
          @click="floating.runMobileCommand(act.command)"
        >{{ act.label }}</button>
      </div>
    </div>
    <template #fallback><div class="rich-editor-loading">编辑器加载中…</div></template>
  </ClientOnly>
</template>

<style scoped>
.rich-editor {
  position: relative;
  width: 100%;
}
.editor-mode-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 6px 10px;
  border: 1px solid #dcdfe6;
  border-bottom: none;
  border-radius: 8px 8px 0 0;
  background: #f8fafc;
}
.editor-mode-tabs {
  display: inline-flex;
  gap: 4px;
  background: #e9eef6;
  padding: 3px;
  border-radius: 7px;
}
.mode-tab {
  border: none;
  background: transparent;
  color: #475569;
  font-size: 12.5px;
  font-weight: 500;
  padding: 4px 12px;
  border-radius: 5px;
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
}
.mode-tab.active {
  background: #fff;
  color: #1e293b;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.08);
}
.mode-hint {
  font-size: 12px;
  color: #64748b;
}
.source-code-area {
  width: 100%;
  min-height: 520px;
  padding: 14px 16px;
  box-sizing: border-box;
  border: 1px solid #dcdfe6;
  border-radius: 0 0 8px 8px;
  background: #1e222a;
  color: #e2e8f0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 13px;
  line-height: 1.7;
  resize: vertical;
  outline: none;
}
.source-code-area:focus {
  border-color: #4a7dff;
}
.rich-editor-loading {
  padding: 40px 0;
  color: var(--muted, #909399);
}
.inline-hint {
  position: absolute;
  right: 14px;
  bottom: 14px;
  z-index: 10;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-radius: 999px;
  background: rgba(31, 36, 48, 0.92);
  color: #fff;
  font-size: 12px;
}
.hint-tip {
  color: rgba(255, 255, 255, 0.6);
}
.hint-btn {
  padding: 2px 10px;
  border-radius: 999px;
  border: 1px solid rgba(255, 255, 255, 0.35);
  background: transparent;
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.hint-btn.primary {
  border-color: transparent;
  background: #7c5cff;
}
.hint-btn:hover {
  opacity: 0.9;
}
.mobile-quick-bar {
  position: fixed;
  left: 50%;
  transform: translateX(-50%);
  z-index: 1200;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  max-width: calc(100vw - 16px);
  padding: 4px 6px;
  overflow-x: auto;
  border-radius: 999px;
  background: rgba(24, 28, 36, 0.94);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.24);
  backdrop-filter: blur(8px);
}
.mobile-quick-btn {
  flex: 0 0 auto;
  min-width: 32px;
  height: 30px;
  padding: 0 7px;
  border: none;
  border-radius: 999px;
  background: transparent;
  color: #e5e7eb;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}
.mobile-quick-btn.active {
  background: #4a7dff;
  color: #fff;
}
</style>
