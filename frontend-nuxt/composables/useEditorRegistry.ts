// 编辑器插件注册表（Plugin Contract v2 + 兼容 v1 shim）。
//
// 核心编辑器（RichTextEditor / PostEditor）不认识任何具体插件：插件包可选提供 editor.ts，
// 安装后编译为 editor.js，由这里按启用列表注入并执行。
// - v2 推荐 API：window.FankeEditor.defineNode(...)
// - v1 兼容垫片：window.FankeEditor.registerNode(...)（保留至 P4 移除）
//
// 没装插件 → 注册表为空 → 编辑器只有「普通图片」。装了多个 → 各注册各的 tag。

import { registerBlockConverter } from '~/components/page-blocks/htmlToPageBlocks'
import {
  CODE_LANGUAGES,
  CODE_THEMES,
  detectCodeLanguage,
  formatCodeByLanguage,
  renderCodeBlockHtml,
} from '~/utils/codeHighlighter'

export type FieldType = 'text' | 'textarea' | 'number' | 'color' | 'select' | 'checkbox'

export interface PanelField {
  key: string
  label: string
  type: FieldType
  placeholder?: string
  width?: string
  options?: { label: string; value: string }[]
}

export interface PanelSection {
  title?: string
  fields: PanelField[]
}

export type EditorNodeKind = 'inline' | 'block' | 'container' | 'media'
export type EditorOpenMode = 'media' | 'panel' | 'custom'

export interface EditorWrapContext {
  mode: 'visual' | 'code'
  editor: any
  sourceEl: HTMLTextAreaElement | null
  getSource: () => string
  setSource: (next: string) => void
  markEdited: () => void
  sync: () => void
  term?: string
}

export interface EditorToolbarButton {
  id: string
  text?: string
  icon?: string
  tooltip?: string
  /** insert: 触发插入节点; wrap: 触发 wrapAction; custom: 调用自定义回调 */
  action: 'insert' | 'wrap' | 'custom'
  /** 是否在 HTML 源码模式也展示快捷按钮 */
  showInCodeMode?: boolean
  onAction?: (ctx: EditorWrapContext & { openInsert: (tag: string) => void }) => boolean | void
}

export interface EditorContextAction {
  id: string
  label: string
  icon?: string
  tooltip?: string
  onAction: (el: HTMLElement, ctx: { editor: any; tag: string; sync: () => void; markEdited: () => void }) => void
}

export interface NodeRegistration {
  /** 协议版本：defineNode 默认 2，registerNode v1 垫片默认 1 */
  version?: 1 | 2
  /** 落库的标签名，如 fanke-img */
  tag: string
  /** 面板/菜单显示名 */
  label: string
  /** 节点形态：container 在 TinyMCE custom_elements 中不加 ~，可包裹块级子元素 */
  kind?: EditorNodeKind
  /** 是否在 toEditor 转换时保留原始空白与换行（例如代码块） */
  preserveWhitespace?: boolean
  /** 显式声明插入/双击时打开的编辑器交互模式 */
  openEditor?: EditorOpenMode
  /** TinyMCE valid_children 声明（如 +body[my-container]） */
  validChildren?: string[]
  /** 注入到 TinyMCE iframe 的节点样式 CSS */
  editorStyles?: string
  /** 声明式工具栏按钮 */
  toolbarButton?: EditorToolbarButton
  /** 声明式容器包裹逻辑（供工具栏按钮与插件侧边栏面板通用调用） */
  wrapAction?: (ctx: EditorWrapContext) => boolean
  /** 插入菜单文案，默认同 label */
  insertLabel?: string
  /** 插入时的默认属性 */
  defaultAttrs?: () => Record<string, string>
  /** 从媒体库选中后构造属性（存在即视为媒体类节点） */
  attrsFromMedia?: (media: { url: string; filename: string; mime: string }) => Record<string, string>
  /** 画布 HTML：返回一个根节点，必须带 data-fanke-node="<tag>"（container 类节点可省略） */
  toEditor?: (attrs: Record<string, string>, caption: string) => string
  /** 从画布节点读回属性与图注文本（container 类节点可省略） */
  fromEditor?: (el: HTMLElement) => { attrs: Record<string, string>; caption: string }
  /** 属性面板 schema */
  panel?: { sections: PanelSection[] }
  /** 可选抓取 hook 声明（如 'link.unfurl'），供通用属性面板渲染一键抓取按钮 */
  fetchHook?: string | { hook: string; label?: string; slug?: string }
  /** @deprecated v1 字段，请改用 customEditorId */
  customEditor?: string
  /** v2 自定义弹窗编辑器标识（如 'code-block'） */
  customEditorId?: string
  /** 从画布节点读取面板值 */
  read?: (el: HTMLElement) => Record<string, any>
  /** 把面板值写回画布节点 */
  apply?: (el: HTMLElement, values: Record<string, any>) => void
  /** 可选：画布节点内图片加载失败时的兜底回调（仅替换展示，不改写节点属性） */
  onImageError?: (el: HTMLElement, img: HTMLImageElement) => void
  /** 可选：浮动上下文工具栏中的自定义扩展操作（Edit/Delete 由核心通用提供） */
  contextActions?: EditorContextAction[]
  /** 可选：本地回落模板镜像说明（运行时权威账本仍由 Go settings.tag_fallbacks 提供） */
  fallback?: string
}

const registry = new Map<string, NodeRegistration>()
const registrySlugs = new Map<string, string>()

/** Plugin Contract v2 权威注册接口 */
export function defineNode(def: NodeRegistration) {
  if (!def?.tag) return
  const normalized: NodeRegistration = {
    ...def,
    version: def.version ?? 2,
    customEditorId: def.customEditorId || def.customEditor,
  }
  // container 节点允许仅声明 validChildren / toolbarButton / wrapAction，无需强制 toEditor/fromEditor
  if (normalized.kind !== 'container' && (!normalized.toEditor || !normalized.fromEditor)) {
    return
  }
  registry.set(normalized.tag, normalized)
}

/** @deprecated Plugin Contract v1 兼容垫片（保留至 P4），内部转发至 defineNode */
export function registerNode(reg: NodeRegistration) {
  if (!reg?.tag || !reg.toEditor || !reg.fromEditor) return
  defineNode({ ...reg, version: 1 })
}

/** 宿主 API，注入到 window 供插件脚本使用 */
export function installEditorHost() {
  if (!import.meta.client) return
  ;(window as any).FankeEditor = {
    contractVersion: 2,
    defineNode,
    registerNode, // v1 shim (deprecated until P4)
    registerBlockConverter,
    codeHelper: {
      detectCodeLanguage,
      formatCodeByLanguage,
      renderCodeBlockHtml,
      themes: CODE_THEMES,
      languages: CODE_LANGUAGES,
    },
  }
}

export function useEditorRegistry() {
  const nodes = useState<Record<string, NodeRegistration>>('fanke_editor_nodes', () => ({}))
  const tagSlugs = useState<Record<string, string>>('fanke_editor_tag_slugs', () => ({}))
  const loading = useState<boolean>('fanke_editor_loading', () => false)
  const loadedOnce = useState<boolean>('fanke_editor_loaded', () => false)
  const { ensurePublic, editors, syncExtensionStyles } = useExtensions()

  function sync() {
    nodes.value = Object.fromEntries(registry.entries())
    tagSlugs.value = Object.fromEntries(registrySlugs.entries())
  }

  // 按声明了 editor.register 的在线插件注入 editor.js;拉不到的直接跳过
  // (404 视为该插件未提供编辑器能力)。插件列表复用 /ext 的共享缓存,不重复请求。
  async function ensureLoaded() {
    installEditorHost()
    if (loading.value) return
    if (loadedOnce.value) {
      sync()
      return
    }
    loading.value = true
    try {
      const base = (useRuntimeConfig().public.apiBase || '/api/v1').replace(/\/+$/, '')
      await ensurePublic()
      syncExtensionStyles()
      for (const slug of editors.value) {
        const before = new Set(registry.keys())
        await new Promise<void>((resolve) => {
          const s = document.createElement('script')
          s.src = `${base}/ext/${encodeURIComponent(slug)}/page/editor.js`
          s.async = false
          s.onload = () => resolve()
          s.onerror = () => {
            s.remove()
            resolve()
          }
          document.head.appendChild(s)
        })
        for (const tag of registry.keys()) {
          if (!before.has(tag)) registrySlugs.set(tag, slug)
        }
      }
    } catch {
      /* 插件加载失败不影响编辑器本体 */
    } finally {
      sync()
      loading.value = false
      loadedOnce.value = true
    }
  }

  return { nodes, tagSlugs, ensureLoaded, sync }
}
