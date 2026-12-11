// 友情链接墙编辑器注册脚本（单文件无 import）
interface FankeEditorNodeConfig {
  tag: string
  label: string
  toEditor: (attrs: Record<string, string>, caption?: string) => string
  fromEditor: (el: Element) => { attrs: Record<string, string>; caption?: string }
  panel?: {
    sections: Array<{
      title: string
      fields: Array<{
        key: string
        label: string
        type: 'text' | 'select' | 'checkbox'
        placeholder?: string
        options?: Array<{ label: string; value: string }>
        read: (el: Element) => any
        apply: (el: Element, value: any) => void
      }>
    }>
  }
}

interface Window {
  FankeEditor?: {
    registerNode: (cfg: FankeEditorNodeConfig) => void
  }
}

(function () {
  if (typeof window === 'undefined' || !window.FankeEditor || typeof window.FankeEditor.registerNode !== 'function') {
    return
  }

  function esc(s: string): string {
    return String(s || '')
      .replace(/&/g, '&amp;')
      .replace(/"/g, '&quot;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
  }

  function normCols(v: string): string {
    return ['2', '3', '4'].includes(v) ? v : '3'
  }

  function normLayout(v: string): string {
    return v === 'list' ? 'list' : 'grid'
  }

  function buildPlaceholderHtml(attrs: Record<string, string>): string {
    const title = (attrs.title || '友情链接').trim() || '友情链接'
    const group = (attrs.group || '').trim()
    const columns = normCols(attrs.columns || '3')
    const layout = normLayout(attrs.layout || 'grid')
    const showStatus = attrs.show_status === 'false' ? 'false' : 'true'
    const metaParts = [
      group ? '分组：' + group : '全部分组',
      layout === 'list' ? '列表布局' : columns + ' 列网格',
      showStatus === 'true' ? '显示状态点' : '隐藏状态点',
    ]

    return (
      '<div class="fl-editor-placeholder" contenteditable="false"' +
      ' data-fanke-node="fanke-friend-links"' +
      ' data-fl-title="' + esc(title) + '"' +
      ' data-fl-group="' + esc(group) + '"' +
      ' data-fl-columns="' + esc(columns) + '"' +
      ' data-fl-layout="' + esc(layout) + '"' +
      ' data-fl-show-status="' + esc(showStatus) + '">' +
      '<div class="fl-editor-placeholder-title">🔗 ' + esc(title) + '</div>' +
      '<div class="fl-editor-placeholder-meta">' + esc(metaParts.join(' · ')) + '</div>' +
      '</div>'
    )
  }

  function refreshPlaceholder(el: Element) {
    const title = (el.getAttribute('data-fl-title') || '友情链接').trim() || '友情链接'
    const group = (el.getAttribute('data-fl-group') || '').trim()
    const columns = normCols(el.getAttribute('data-fl-columns') || '3')
    const layout = normLayout(el.getAttribute('data-fl-layout') || 'grid')
    const showStatus = el.getAttribute('data-fl-show-status') === 'false' ? 'false' : 'true'
    const tEl = el.querySelector('.fl-editor-placeholder-title')
    const mEl = el.querySelector('.fl-editor-placeholder-meta')
    if (tEl) tEl.textContent = '🔗 ' + title
    if (mEl) {
      const metaParts = [
        group ? '分组：' + group : '全部分组',
        layout === 'list' ? '列表布局' : columns + ' 列网格',
        showStatus === 'true' ? '显示状态点' : '隐藏状态点',
      ]
      mEl.textContent = metaParts.join(' · ')
    }
  }

  window.FankeEditor.registerNode({
    tag: 'fanke-friend-links',
    label: '友情链接墙',
    toEditor(attrs) {
      return buildPlaceholderHtml(attrs || {})
    },
    fromEditor(el) {
      return {
        attrs: {
          title: el.getAttribute('data-fl-title') || '友情链接',
          group: el.getAttribute('data-fl-group') || '',
          columns: normCols(el.getAttribute('data-fl-columns') || '3'),
          layout: normLayout(el.getAttribute('data-fl-layout') || 'grid'),
          show_status: el.getAttribute('data-fl-show-status') === 'false' ? 'false' : 'true',
        },
      }
    },
    panel: {
      sections: [
        {
          title: '友链墙设置',
          fields: [
            {
              key: 'title',
              label: '区块标题',
              type: 'text',
              placeholder: '友情链接',
              read: (el) => el.getAttribute('data-fl-title') || '友情链接',
              apply: (el, val) => {
                el.setAttribute('data-fl-title', String(val || '').trim() || '友情链接')
                refreshPlaceholder(el)
              },
            },
            {
              key: 'group',
              label: '分组筛选（留空显示全部）',
              type: 'text',
              placeholder: '例如：技术 / 朋友',
              read: (el) => el.getAttribute('data-fl-group') || '',
              apply: (el, val) => {
                el.setAttribute('data-fl-group', String(val || '').trim())
                refreshPlaceholder(el)
              },
            },
            {
              key: 'layout',
              label: '展示布局',
              type: 'select',
              options: [
                { label: '网格卡片 (grid)', value: 'grid' },
                { label: '单列列表 (list)', value: 'list' },
              ],
              read: (el) => normLayout(el.getAttribute('data-fl-layout') || 'grid'),
              apply: (el, val) => {
                el.setAttribute('data-fl-layout', normLayout(String(val || 'grid')))
                refreshPlaceholder(el)
              },
            },
            {
              key: 'columns',
              label: '网格列数',
              type: 'select',
              options: [
                { label: '2 列', value: '2' },
                { label: '3 列', value: '3' },
                { label: '4 列', value: '4' },
              ],
              read: (el) => normCols(el.getAttribute('data-fl-columns') || '3'),
              apply: (el, val) => {
                el.setAttribute('data-fl-columns', normCols(String(val || '3')))
                refreshPlaceholder(el)
              },
            },
            {
              key: 'show_status',
              label: '显示连通性状态点',
              type: 'checkbox',
              read: (el) => el.getAttribute('data-fl-show-status') !== 'false',
              apply: (el, val) => {
                el.setAttribute('data-fl-show-status', val ? 'true' : 'false')
                refreshPlaceholder(el)
              },
            },
          ],
        },
      ],
    },
  })
})()
