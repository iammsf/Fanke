<script setup lang="ts">
import Editor from '@tinymce/tinymce-vue'
import type { MediaItem } from '~/types'
import type { PanelSection } from '~/composables/useEditorRegistry'

const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{
  'update:modelValue': [value: string]
  /** 插入普通 <img> */
  media: [mode: 'plain']
  /** 插入插件节点（tag），由父组件决定弹媒体库、代码块编辑器还是属性面板 */
  'insert-node': [tag: string]
  'selection-change': [text: string]
  /** 双击插件节点：带上插件提供的面板 schema 与当前值 */
  'edit-node': [payload: { tag: string; label: string; sections: PanelSection[]; values: Record<string, any> }]
}>()

const { ensureContributions, uploadWithRetry } = useMediaUpload()
const { nodes, ensureLoaded } = useEditorRegistry()
const { styles } = useExtensions()
const fb = useTagFallbacks()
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
let lastEmitted = ''
let userEdited = false

onBeforeUnmount(() => {
  disposed = true
})

const isEditorReady = (ed: any): boolean => !!(ed && !ed.removed && typeof ed.getBody === 'function' && ed.getBody())

const esc = (s: string) =>
  (s || '').replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

const attrMap = (el: Element): Record<string, string> => {
  const out: Record<string, string> = {}
  for (const a of Array.from(el.attributes)) {
    if (a.name === 'data-fanke-node') continue
    out[a.name] = a.value
  }
  return out
}

const fragment = (html: string): DocumentFragment => {
  const t = document.createElement('template')
  t.innerHTML = html
  return t.content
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

// ---------- 落库 HTML ⇄ 画布 HTML（完全交给插件自己的 toEditor/fromEditor） ----------
function toEditorHtml(html: string): string {
  if (!html) return ''
  html = fb.wrap(html, (tag) => !!nodes.value[tag])
  const doc = new DOMParser().parseFromString(`<div id="root">${html}</div>`, 'text/html')
  const root = doc.getElementById('root')
  if (!root) return html
  for (const reg of Object.values(nodes.value)) {
    root.querySelectorAll(reg.tag).forEach((el) => {
      try {
        // 代码块保留原始换行与缩进，不 trim；普通节点 trim
        const rawText = reg.tag === 'fanke-code' ? (el.textContent || '') : (el.textContent || '').trim()
        const out = reg.toEditor(attrMap(el), rawText)
        el.replaceWith(...Array.from(fragment(out).childNodes))
      } catch (e) {
        console.error('[editor] toEditor failed', reg.tag, e)
      }
    })
  }
  return root.innerHTML
}

function fromEditorHtml(html: string): string {
  if (!html) return ''
  const doc = new DOMParser().parseFromString(`<div id="root">${html}</div>`, 'text/html')
  const root = doc.getElementById('root')
  if (!root) return html
  // 自动剥离合规检查产生的临时高亮 <mark data-icp-mark="1">，绝不写入落库 HTML
  root.querySelectorAll('mark[data-icp-mark]').forEach((el) => {
    el.replaceWith(doc.createTextNode(el.textContent || ''))
  })
  root.querySelectorAll('[data-fanke-fallback]').forEach((el) => {
    const orig = el.getAttribute('data-fanke-orig') || ''
    if (!orig.trim()) {
      el.remove()
      return
    }
    el.replaceWith(...Array.from(fragment(orig).childNodes))
  })
  root.querySelectorAll('[data-fanke-node]').forEach((el) => {
    const tag = el.getAttribute('data-fanke-node') || ''
    const reg = nodes.value[tag]
    if (!reg) return
    try {
      const { attrs, caption } = reg.fromEditor(el as HTMLElement)
      const node = doc.createElement(tag)
      for (const [k, v] of Object.entries(attrs || {})) {
        if (v !== undefined && v !== null) node.setAttribute(k, String(v))
      }
      node.textContent = caption || ''
      el.replaceWith(node)
    } catch (e) {
      console.error('[editor] fromEditor failed', tag, e)
    }
  })
  return root.innerHTML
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

const buildCustomElements = () => {
  const defaults = ['fanke-img', 'social-card', 'fanke-friend-links', 'fanke-code', 'icp-overseas']
  const all = new Set<string>([...defaults, ...Object.keys(nodes.value)])
  return Array.from(all)
    // icp-overseas 不加 ~，作为块级容器元素注册，允许合法包裹 <p>/<h2>/<pre>/<social-card> 等块级节点
    .map((t) => (t === 'icp-overseas' ? t : `~${t}`))
    .join(',')
}

const init = computed(() => ({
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
  plugins: 'autoresize codesample lists link table wordcount',
  toolbar:
    'undo redo | blocks | bold italic underline strikethrough | forecolor backcolor | alignleft aligncenter alignright | bullist numlist blockquote | link fankeInsert fankeCode fankeOverseas table | fankeSource removeformat',
  branding: false,
  promotion: false,
  convert_urls: false,
  relative_urls: false,
  verify_html: false,
  custom_elements: buildCustomElements(),
  valid_children:
    '+body[icp-overseas],+icp-overseas[p|h1|h2|h3|h4|h5|h6|ul|ol|li|pre|blockquote|table|div|span|a|strong|em|code|img|fanke-img|social-card|br],+p[icp-overseas],+li[icp-overseas]',
  contextmenu: 'link table fankeHtmlEdit',
  // 允许所有插件画布节点及其 data-* / SVG / 按钮属性无损通过 TinyMCE 序列化
  extended_valid_elements:
    'div[*],span[*],figure[*],figcaption[*],pre[*],code[*],img[*],a[*],button[*],icp-overseas[*],mark[*],' +
    'svg[*],path[*],circle[*],rect[*],line[*],polyline[*],polygon[*],g[*],i[*],section[*],article[*]',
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
    'icp-overseas { display: block; padding: 10px 14px; margin: 12px 0; border: 1.5px dashed #d97706; border-radius: 8px; background: rgba(245,158,11,0.08); }',
    'icp-overseas::before { content: "🌐 仅境外可见（境内 IP 自动隐藏）"; display: inline-block; font-size: 11px; font-weight: 600; color: #b45309; background: #fef3c7; padding: 1px 7px; border-radius: 4px; margin-bottom: 6px; }',
    'p icp-overseas, li icp-overseas { display: inline; padding: 1px 6px; margin: 0 2px; }',
    'p icp-overseas::before, li icp-overseas::before { content: "🌐 仅境外 "; margin-bottom: 0; margin-right: 4px; }',
    'mark.fanke-icp-mark { background: #fef08a; color: #b91c1c; border-bottom: 2px solid #ef4444; padding: 0 2px; border-radius: 3px; }',
    'mark.fanke-icp-mark.is-focused { background: #fca5a5; color: #7f1d1d; outline: 2px solid #dc2626; }',
    'div.fanke-fallback-box { padding: 4px 6px; margin: .9em 0; border: 1px dashed #e6a23c;',
    '  border-radius: 8px; background: #fdf6ec; }',
    'div.fanke-fallback-box figure { margin: 0; text-align: center; }',
    'div.fanke-fallback-box img { max-width: 100%; height: auto; }',
    'div.fanke-fallback-box figcaption { margin-top: 4px; font-size: 13px; color: #909399; }',
    '[data-mce-selected], figure[data-mce-selected], img[data-mce-selected] {',
    '  background: transparent !important; outline: none !important; box-shadow: none !important; }',
  ].join('\n'),
  setup(ed: any) {
    editor.value = ed
    ed.ui.registry.addMenuButton('fankeInsert', {
      icon: 'image',
      text: '插入插件',
      tooltip: '插入图片 / 插件节点',
      fetch: (callback: any) => {
        const items: any[] = Object.values(nodes.value).map((r) => ({
          type: 'menuitem',
          text: r.insertLabel || r.label,
          onAction: () => emit('insert-node', r.tag),
        }))
        if (items.length) items.push({ type: 'separator' })
        items.push({ type: 'menuitem', text: '普通 <img>', onAction: () => emit('media', 'plain') })
        callback(items)
      },
    })
    ed.ui.registry.addButton('fankeCode', {
      icon: 'code-sample',
      text: '代码块',
      tooltip: '插入高亮代码块（支持自动检测语言与代码格式化）',
      onAction: () => emit('insert-node', 'fanke-code'),
    })
    ed.ui.registry.addButton('fankeOverseas', {
      text: '🌐 仅境外可见',
      tooltip: '用 <icp-overseas> 包裹选中内容（境内 IP 自动隐藏，再次点击可取消包裹）',
      onAction: () => { wrapOverseas() },
    })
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
    // 双击插件节点 → 用插件自己的 schema 弹面板
    ed.on('dblclick', (e: any) => {
      try {
        const el = (e.target as HTMLElement)?.closest?.('[data-fanke-node]') as HTMLElement | null
        if (!el) return
        e?.preventDefault?.()
        const tag = el.getAttribute('data-fanke-node') || ''
        const reg = nodes.value[tag]
        if (!reg) return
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
}))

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
const escapeHtml = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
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

// ---------- 合规检查高亮 / 定位 / 仅境外可见标签包裹 ----------
const escapeRegex = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
const isShortAsciiKw = (kw: string) => /^[a-z0-9_-]{1,4}$/i.test(kw)

const buildTermRegex = (terms: string[]): RegExp | null => {
  const cleaned = Array.from(new Set(terms.map((t) => String(t || '').trim()).filter(Boolean)))
    .sort((a, b) => b.length - a.length)
  if (!cleaned.length) return null
  const parts = cleaned.map((kw) => {
    const escKw = escapeRegex(kw)
    return isShortAsciiKw(kw) ? `(?<![A-Za-z0-9])${escKw}(?![A-Za-z0-9])` : escKw
  })
  try {
    return new RegExp(`(${parts.join('|')})`, 'gi')
  } catch {
    return new RegExp(`(${cleaned.map(escapeRegex).join('|')})`, 'gi')
  }
}

const clearHighlights = () => {
  const ed = editor.value
  if (!isEditorReady(ed)) return
  const doc = ed.getDoc?.()
  const body = ed.getBody?.()
  if (!doc || !body) return
  body.querySelectorAll('mark[data-icp-mark]').forEach((el: Element) => {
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
  const re = buildTermRegex(terms)
  if (!re) return 0
  const doc = ed.getDoc?.()
  const body = ed.getBody?.()
  if (!doc || !body) return 0

  const textNodes: Text[] = []
  const walker = doc.createTreeWalker(body, NodeFilter.SHOW_TEXT, {
    acceptNode(node: Node) {
      const parent = node.parentElement
      if (!parent) return NodeFilter.FILTER_REJECT
      if (parent.closest('icp-overseas, script, style, [data-fanke-node], mark[data-icp-mark]')) {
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
      mark.className = 'fanke-icp-mark'
      mark.setAttribute('data-icp-mark', '1')
      mark.setAttribute('data-icp-term', m[0].toLowerCase())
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
  const marks = Array.from(body.querySelectorAll('mark[data-icp-mark]')) as HTMLElement[]
  const kwLower = kw.toLowerCase()
  const matched = marks.filter((m) => (m.getAttribute('data-icp-term') || '').toLowerCase() === kwLower || (m.textContent || '').toLowerCase().includes(kwLower))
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

const wrapOverseas = (term?: string): boolean => {
  if (editorMode.value === 'code') {
    const ta = sourceCodeEl.value
    if (ta && ta.selectionStart !== ta.selectionEnd) {
      const s = ta.selectionStart
      const e = ta.selectionEnd
      const sel = sourceCode.value.slice(s, e)
      const wrapped = sel.startsWith('<icp-overseas>') && sel.endsWith('</icp-overseas>')
        ? sel.slice('<icp-overseas>'.length, -'</icp-overseas>'.length)
        : `<icp-overseas>${sel}</icp-overseas>`
      sourceCode.value = sourceCode.value.slice(0, s) + wrapped + sourceCode.value.slice(e)
      onSourceInput()
      return true
    }
    if (term) {
      const idx = sourceCode.value.toLowerCase().indexOf(term.toLowerCase())
      if (idx >= 0) {
        const orig = sourceCode.value.slice(idx, idx + term.length)
        sourceCode.value = sourceCode.value.slice(0, idx) + `<icp-overseas>${orig}</icp-overseas>` + sourceCode.value.slice(idx + term.length)
        onSourceInput()
        return true
      }
    }
    return false
  }
  const ed = editor.value
  if (!isEditorReady(ed)) return false
  const node = ed.selection?.getNode?.() as HTMLElement | null
  const existing = node?.closest?.('icp-overseas') as HTMLElement | null
  if (existing && !term) {
    ed.undoManager.transact(() => {
      const doc = ed.getDoc()
      const frag = doc.createDocumentFragment()
      while (existing.firstChild) frag.appendChild(existing.firstChild)
      existing.parentNode?.replaceChild(frag, existing)
    })
    userEdited = true
    syncValue(ed)
    return true
  }
  const selHtml = (ed.selection?.getContent?.({ format: 'html' }) || '').trim()
  if (selHtml && !term) {
    ed.undoManager.transact(() => {
      ed.selection.setContent(`<icp-overseas>${selHtml}</icp-overseas>`)
    })
    userEdited = true
    syncValue(ed)
    return true
  }
  if (term) {
    const body = ed.getBody?.()
    if (body) {
      const kwLower = term.toLowerCase()
      const mark = Array.from(body.querySelectorAll('mark[data-icp-mark]')).find(
        (m: any) => (m.textContent || '').toLowerCase().includes(kwLower),
      ) as HTMLElement | undefined
      if (mark && !mark.closest('icp-overseas')) {
        const block = mark.closest('p, li, blockquote, div') as HTMLElement | null
        const targetEl = block && block !== body ? block : mark
        ed.undoManager.transact(() => {
          const doc = ed.getDoc()
          const wrapper = doc.createElement('icp-overseas')
          if (targetEl === block) {
            wrapper.innerHTML = block.innerHTML
            block.innerHTML = ''
            block.appendChild(wrapper)
          } else {
            wrapper.textContent = mark.textContent || ''
            mark.replaceWith(wrapper)
          }
        })
        userEdited = true
        syncValue(ed)
        return true
      }
    }
    return false
  }
  // 无选区时插入占位标签，方便直接输入
  ed.undoManager.transact(() => {
    ed.insertContent('<icp-overseas>仅境外可见内容</icp-overseas>')
  })
  userEdited = true
  syncValue(ed)
  return true
}

defineExpose({
  insertNode,
  insertNodeDirect,
  insertPlainImage,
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
  wrapOverseas,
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
    if (!isEditorReady(editor.value) || userEdited || editorMode.value === 'code') return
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
          <button
            v-if="editorMode === 'code'"
            type="button"
            class="mode-tab"
            title="用 <icp-overseas> 包裹当前选中的源码（境内 IP 自动隐藏）"
            @click="wrapOverseas()"
          >🌐 仅境外可见</button>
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
          @init="(_e: any, ed: any) => { editor = ed; syncIframeStyles(ed) }"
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
        placeholder="在此直接编辑文章 HTML 源码（含 <fanke-img>、<social-card>、<fanke-code>、<icp-overseas> 等插件标签）…"
        @input="onSourceInput"
      />

      <div v-if="inlineEditing && editorMode === 'visual'" class="inline-hint">
        <span>正在编辑 HTML</span>
        <button type="button" class="hint-btn primary" @click="applyInlineHtmlEdit()">应用</button>
        <button type="button" class="hint-btn" @click="cancelInlineHtmlEdit()">取消</button>
        <span class="hint-tip">Ctrl+Enter 应用 · Esc 取消</span>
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
</style>
