// icp-compliance 插件的编辑器能力注册（Plugin Contract v2）。
// 将 <icp-overseas> 容器标签、TinyMCE valid_children、画布样式、工具栏按钮与包裹动作
// 全部内聚在本插件内，核心编辑器（RichTextEditor / PostEditor）不含任何 icp-overseas 硬编码。
interface FankeEditorWrapCtx {
  mode: 'visual' | 'code'
  editor: any
  sourceEl: HTMLTextAreaElement | null
  getSource: () => string
  setSource: (next: string) => void
  markEdited: () => void
  sync: () => void
  term?: string
}

interface FankeEditorApi {
  defineNode: (reg: any) => void
}
interface Window {
  FankeEditor?: FankeEditorApi
}

;(function () {
  const host = window.FankeEditor
  if (!host || typeof host.defineNode !== 'function') return

  const TAG = 'icp-overseas'
  const OPEN_TAG = `<${TAG}>`
  const CLOSE_TAG = `</${TAG}>`

  function wrapOverseas(ctx: FankeEditorWrapCtx): boolean {
    const term = ctx.term
    if (ctx.mode === 'code') {
      const ta = ctx.sourceEl
      const src = ctx.getSource()
      if (ta && ta.selectionStart !== ta.selectionEnd) {
        const s = ta.selectionStart
        const e = ta.selectionEnd
        const sel = src.slice(s, e)
        const wrapped = sel.startsWith(OPEN_TAG) && sel.endsWith(CLOSE_TAG)
          ? sel.slice(OPEN_TAG.length, -CLOSE_TAG.length)
          : `${OPEN_TAG}${sel}${CLOSE_TAG}`
        ctx.setSource(src.slice(0, s) + wrapped + src.slice(e))
        ctx.markEdited()
        return true
      }
      if (term) {
        const idx = src.toLowerCase().indexOf(term.toLowerCase())
        if (idx >= 0) {
          const orig = src.slice(idx, idx + term.length)
          ctx.setSource(src.slice(0, idx) + `${OPEN_TAG}${orig}${CLOSE_TAG}` + src.slice(idx + term.length))
          ctx.markEdited()
          return true
        }
      }
      return false
    }

    const ed = ctx.editor
    if (!ed || ed.removed || typeof ed.getBody !== 'function' || !ed.getBody()) return false
    const node = ed.selection?.getNode?.() as HTMLElement | null
    const existing = node?.closest?.(TAG) as HTMLElement | null
    if (existing && !term) {
      ed.undoManager.transact(() => {
        const doc = ed.getDoc()
        const frag = doc.createDocumentFragment()
        while (existing.firstChild) frag.appendChild(existing.firstChild)
        existing.parentNode?.replaceChild(frag, existing)
      })
      ctx.markEdited()
      ctx.sync()
      return true
    }
    const selHtml = (ed.selection?.getContent?.({ format: 'html' }) || '').trim()
    if (selHtml && !term) {
      ed.undoManager.transact(() => {
        ed.selection.setContent(`${OPEN_TAG}${selHtml}${CLOSE_TAG}`)
      })
      ctx.markEdited()
      ctx.sync()
      return true
    }
    if (term) {
      const body = ed.getBody?.()
      if (body) {
        const kwLower = term.toLowerCase()
        const mark = Array.from(body.querySelectorAll('mark[data-fanke-transient-mark], mark[data-icp-mark]')).find(
          (m: any) => (m.textContent || '').toLowerCase().includes(kwLower),
        ) as HTMLElement | undefined
        if (mark && !mark.closest(TAG)) {
          const block = mark.closest('p, li, blockquote, div') as HTMLElement | null
          const targetEl = block && block !== body ? block : mark
          ed.undoManager.transact(() => {
            const doc = ed.getDoc()
            const wrapper = doc.createElement(TAG)
            if (targetEl === block) {
              wrapper.innerHTML = block.innerHTML
              block.innerHTML = ''
              block.appendChild(wrapper)
            } else {
              wrapper.textContent = mark.textContent || ''
              mark.replaceWith(wrapper)
            }
          })
          ctx.markEdited()
          ctx.sync()
          return true
        }
      }
      return false
    }
    // 无选区时插入占位标签，方便直接输入
    ed.undoManager.transact(() => {
      ed.insertContent(`${OPEN_TAG}仅境外可见内容${CLOSE_TAG}`)
    })
    ctx.markEdited()
    ctx.sync()
    return true
  }

  host.defineNode({
    tag: TAG,
    label: '仅境外可见区块',
    kind: 'container',
    validChildren: [
      `+body[${TAG}]`,
      `+${TAG}[p|h1|h2|h3|h4|h5|h6|ul|ol|li|pre|blockquote|table|div|span|a|strong|em|code|img|fanke-img|social-card|br]`,
      `+p[${TAG}]`,
      `+li[${TAG}]`,
    ],
    editorStyles: [
      `${TAG} { display: block; padding: 10px 14px; margin: 12px 0; border: 1.5px dashed #d97706; border-radius: 8px; background: rgba(245,158,11,0.08); }`,
      `${TAG}::before { content: "🌐 仅境外可见（境内 IP 自动隐藏）"; display: inline-block; font-size: 11px; font-weight: 600; color: #b45309; background: #fef3c7; padding: 1px 7px; border-radius: 4px; margin-bottom: 6px; }`,
      `p ${TAG}, li ${TAG} { display: inline; padding: 1px 6px; margin: 0 2px; }`,
      `p ${TAG}::before, li ${TAG}::before { content: "🌐 仅境外 "; margin-bottom: 0; margin-right: 4px; }`,
      `mark.fanke-transient-mark, mark.fanke-icp-mark { background: #fef08a; color: #b91c1c; border-bottom: 2px solid #ef4444; padding: 0 2px; border-radius: 3px; }`,
      `mark.fanke-transient-mark.is-focused, mark.fanke-icp-mark.is-focused { background: #fca5a5; color: #7f1d1d; outline: 2px solid #dc2626; }`,
    ].join('\n'),
    toolbarButton: {
      id: 'fankeOverseas',
      text: '🌐 仅境外可见',
      tooltip: '用 <icp-overseas> 包裹选中内容（境内 IP 自动隐藏，再次点击可取消包裹）',
      action: 'wrap',
      showInCodeMode: true,
    },
    wrapAction: wrapOverseas,
  })
})()
