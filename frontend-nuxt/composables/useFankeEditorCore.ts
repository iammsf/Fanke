// 共享编辑器核心工具（无任何具体插件硬编码）。
// 负责落库 HTML ⇄ 画布 HTML 转换、TinyMCE 动态 custom_elements / valid_children / toolbar 构建、
// 以及通用的节点打开动作分发与词边界高亮正则生成。
import type { NodeRegistration, EditorWrapContext, EditorToolbarButton } from '~/composables/useEditorRegistry'

export interface TagFallbackWrapper {
  wrap: (html: string, registered: (tag: string) => boolean) => string
}

export const escEditorAttr = (s: string): string =>
  (s || '').replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

export const escEditorHtml = (s: string): string =>
  (s || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

export const editorAttrMap = (el: Element): Record<string, string> => {
  const out: Record<string, string> = {}
  for (const a of Array.from(el.attributes)) {
    if (a.name === 'data-fanke-node') continue
    out[a.name] = a.value
  }
  return out
}

export const editorFragment = (html: string): DocumentFragment => {
  const t = document.createElement('template')
  t.innerHTML = html
  return t.content
}

/** 落库 HTML → 画布 HTML（完全由插件的 toEditor 与 fallback 账本驱动） */
export function convertToEditorHtml(
  html: string,
  nodes: Record<string, NodeRegistration>,
  fb?: TagFallbackWrapper,
): string {
  if (!html) return ''
  let working = fb ? fb.wrap(html, (tag) => !!nodes[tag]) : html
  const doc = new DOMParser().parseFromString(`<div id="root">${working}</div>`, 'text/html')
  const root = doc.getElementById('root')
  if (!root) return working
  for (const reg of Object.values(nodes)) {
    if (typeof reg.toEditor !== 'function') continue
    root.querySelectorAll(reg.tag).forEach((el) => {
      try {
        // v2: 通过插件声明的 preserveWhitespace 决定是否保留原始换行缩进，核心不判断具体 tag
        const rawText = reg.preserveWhitespace ? (el.textContent || '') : (el.textContent || '').trim()
        const out = reg.toEditor(editorAttrMap(el), rawText)
        el.replaceWith(...Array.from(editorFragment(out).childNodes))
      } catch (e) {
        console.error('[editor] toEditor failed', reg.tag, e)
      }
    })
  }
  return root.innerHTML
}

/** 画布 HTML → 落库 HTML（剥离临时高亮，拆解 fallback 信封，并调用插件 fromEditor） */
export function convertFromEditorHtml(
  html: string,
  nodes: Record<string, NodeRegistration>,
): string {
  if (!html) return ''
  const doc = new DOMParser().parseFromString(`<div id="root">${html}</div>`, 'text/html')
  const root = doc.getElementById('root')
  if (!root) return html
  // 剥离插件临时高亮标记（兼容历史 data-icp-mark）
  root.querySelectorAll('mark[data-fanke-transient-mark], mark[data-icp-mark]').forEach((el) => {
    el.replaceWith(doc.createTextNode(el.textContent || ''))
  })
  // 还原停用插件的 fallback 信封节点
  root.querySelectorAll('[data-fanke-fallback]').forEach((el) => {
    const orig = el.getAttribute('data-fanke-orig') || ''
    if (!orig.trim()) {
      el.remove()
      return
    }
    el.replaceWith(...Array.from(editorFragment(orig).childNodes))
  })
  // 插件画布节点还原为落库自定义标签
  root.querySelectorAll('[data-fanke-node]').forEach((el) => {
    const tag = el.getAttribute('data-fanke-node') || ''
    const reg = nodes[tag]
    if (!reg || typeof reg.fromEditor !== 'function') return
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

/** 根据已注册插件与回落账本动态构建 TinyMCE custom_elements（零硬编码标签清单） */
export function buildEditorCustomElements(
  nodes: Record<string, NodeRegistration>,
  fallbackTags: string[] = [],
): string {
  const entries = new Map<string, boolean>() // tag -> isContainer
  for (const tag of fallbackTags) {
    if (tag) entries.set(tag, false)
  }
  for (const reg of Object.values(nodes)) {
    if (!reg?.tag) continue
    entries.set(reg.tag, reg.kind === 'container')
  }
  return Array.from(entries.entries())
    .map(([tag, isContainer]) => (isContainer ? tag : `~${tag}`))
    .join(',')
}

/** 汇总所有已注册插件声明的 TinyMCE valid_children 规则 */
export function buildEditorValidChildren(nodes: Record<string, NodeRegistration>): string {
  const rules = new Set<string>()
  for (const reg of Object.values(nodes)) {
    for (const r of reg.validChildren || []) {
      const trimmed = String(r || '').trim()
      if (trimmed) rules.add(trimmed)
    }
  }
  return Array.from(rules).join(',')
}

/** 汇总所有已注册插件声明的 TinyMCE extended_valid_elements 补充项 */
export function buildEditorExtendedValidElements(nodes: Record<string, NodeRegistration>): string {
  const base = [
    'div[*]', 'span[*]', 'figure[*]', 'figcaption[*]', 'pre[*]', 'code[*]',
    'img[*]', 'a[*]', 'button[*]', 'mark[*]',
    'svg[*]', 'path[*]', 'circle[*]', 'rect[*]', 'line[*]', 'polyline[*]', 'polygon[*]',
    'g[*]', 'i[*]', 'section[*]', 'article[*]',
  ]
  const set = new Set<string>(base)
  for (const reg of Object.values(nodes)) {
    if (reg?.tag) set.add(`${reg.tag}[*]`)
  }
  return Array.from(set).join(',')
}

/** 收集插件声明的工具栏按钮 */
export function collectPluginToolbarButtons(
  nodes: Record<string, NodeRegistration>,
): Array<{ tag: string; reg: NodeRegistration; button: EditorToolbarButton }> {
  const out: Array<{ tag: string; reg: NodeRegistration; button: EditorToolbarButton }> = []
  for (const reg of Object.values(nodes)) {
    if (reg?.toolbarButton?.id) {
      out.push({ tag: reg.tag, reg, button: reg.toolbarButton })
    }
  }
  return out
}

/** 汇总插件声明的画布样式（用于 TinyMCE iframe content_style / 动态 <style>） */
export function collectPluginEditorStyles(nodes: Record<string, NodeRegistration>): string {
  const chunks: string[] = []
  for (const reg of Object.values(nodes)) {
    if (reg?.editorStyles && reg.editorStyles.trim()) {
      chunks.push(`/* plugin:${reg.tag} */\n${reg.editorStyles.trim()}`)
    }
  }
  return chunks.join('\n')
}

/** 构造所有需要跳过高亮扫描的容器选择器 */
export function buildHighlightSkipSelector(nodes: Record<string, NodeRegistration>): string {
  const parts = ['script', 'style', '[data-fanke-node]', 'mark[data-fanke-transient-mark]', 'mark[data-icp-mark]']
  for (const reg of Object.values(nodes)) {
    if (reg?.kind === 'container' && reg.tag) parts.push(reg.tag)
  }
  return parts.join(', ')
}

/** 解析插件节点插入/编辑时应打开的宿主 UI 类型（零具体 tag 硬编码） */
export type ResolvedNodeEditorKind = 'media' | 'custom' | 'panel'

export function resolveNodeEditorKind(reg?: NodeRegistration | null): ResolvedNodeEditorKind {
  if (!reg) return 'panel'
  if (reg.openEditor === 'custom' || reg.customEditorId || reg.customEditor) return 'custom'
  if (reg.openEditor === 'media' || typeof reg.attrsFromMedia === 'function') return 'media'
  return 'panel'
}

/** 读取自定义弹窗标识（兼容 v1 customEditor 与 v2 customEditorId） */
export function getCustomEditorId(reg?: NodeRegistration | null): string {
  return String(reg?.customEditorId || reg?.customEditor || '').trim()
}

/** 执行容器标签包裹动作（通用路由到声明了 wrapAction 的插件） */
export function runPluginWrapAction(
  nodes: Record<string, NodeRegistration>,
  ctx: EditorWrapContext,
  targetTag?: string,
): boolean {
  if (targetTag) {
    const reg = nodes[targetTag]
    if (reg?.wrapAction) return !!reg.wrapAction(ctx)
    return false
  }
  const firstWithWrap = Object.values(nodes).find((r) => typeof r.wrapAction === 'function')
  return firstWithWrap?.wrapAction ? !!firstWithWrap.wrapAction(ctx) : false
}

/** 词边界高亮正则（ASCII 短词防误命中） */
export function buildHighlightTermRegex(terms: string[]): RegExp | null {
  const escapeRegex = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const isShortAsciiKw = (kw: string) => /^[a-z0-9_-]{1,4}$/i.test(kw)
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

export function useFankeEditorCore() {
  return {
    escEditorAttr,
    escEditorHtml,
    editorAttrMap,
    editorFragment,
    convertToEditorHtml,
    convertFromEditorHtml,
    buildEditorCustomElements,
    buildEditorValidChildren,
    buildEditorExtendedValidElements,
    collectPluginToolbarButtons,
    collectPluginEditorStyles,
    buildHighlightSkipSelector,
    resolveNodeEditorKind,
    getCustomEditorId,
    runPluginWrapAction,
    buildHighlightTermRegex,
  }
}
