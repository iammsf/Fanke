interface FankeEditorApi {
  defineNode?: (reg: any) => void
  registerNode: (reg: any) => void
  registerBlockConverter?: (tag: string, fn: (el: HTMLElement) => any) => void
  codeHelper?: {
    detectCodeLanguage: (code: string) => string
    formatCodeByLanguage: (code: string, lang: string, tabSize?: number) => string
    renderCodeBlockHtml: (code: string, opts?: any) => string
    getLangLabel: (lang: string) => string
    themes: { id: string; label: string }[]
    languages: { id: string; label: string }[]
  }
}
interface Window {
  FankeEditor?: FankeEditorApi
}

;(function () {
  const host = window.FankeEditor
  if (!host || typeof host.registerNode !== 'function') return

  const LANG_OPTIONS = [
    { value: 'plaintext', label: 'Plain Text' },
    { value: 'typescript', label: 'TypeScript' },
    { value: 'javascript', label: 'JavaScript' },
    { value: 'vue', label: 'Vue' },
    { value: 'html', label: 'HTML / XML' },
    { value: 'css', label: 'CSS / SCSS' },
    { value: 'go', label: 'Go' },
    { value: 'python', label: 'Python' },
    { value: 'rust', label: 'Rust' },
    { value: 'java', label: 'Java' },
    { value: 'cpp', label: 'C / C++' },
    { value: 'bash', label: 'Bash / Shell' },
    { value: 'sql', label: 'SQL' },
    { value: 'json', label: 'JSON' },
    { value: 'yaml', label: 'YAML' },
    { value: 'dockerfile', label: 'Dockerfile' },
    { value: 'nginx', label: 'Nginx' },
    { value: 'php', label: 'PHP' },
    { value: 'markdown', label: 'Markdown' },
    { value: 'diff', label: 'Diff' },
  ]

  const THEME_OPTIONS = [
    { value: '', label: '跟随插件默认配色' },
    { value: 'auto', label: '跟随主题 (Auto)' },
    { value: 'enlighter', label: 'Enlighter Classic (浅)' },
    { value: 'beyond', label: 'Beyond Modern (浅)' },
    { value: 'github-light', label: 'GitHub Light (浅)' },
    { value: 'github-dark', label: 'GitHub Dark (深)' },
    { value: 'dracula', label: 'Dracula (深)' },
    { value: 'monokai', label: 'Monokai (深)' },
    { value: 'one-dark', label: 'One Dark Pro (深)' },
    { value: 'tokyo-night', label: 'Tokyo Night (深)' },
  ]

  function escapeHtml(s: string): string {
    return String(s || '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
  }

  function decodeCode(raw: string): string {
    return String(raw || '').replace(/\r\n/g, '\n')
  }

  function buildEditorHtml(attrs: Record<string, string>, code: string): string {
    const lang = String(attrs.lang || '').trim().toLowerCase() || 'plaintext'
    const title = String(attrs.title || '').trim()
    const theme = String(attrs.theme || '').trim()
    const highlight = String(attrs.highlight || '').trim()
    const linenumbers = attrs.linenumbers !== undefined && attrs.linenumbers !== '' ? String(attrs.linenumbers) : 'true'
    const startline = String(attrs.startline || '').trim()
    const wrap = String(attrs.wrap || '').trim()
    const cleanCode = decodeCode(code)

    const helper = host.codeHelper
    let innerHtml = ''
    if (helper && typeof helper.renderCodeBlockHtml === 'function') {
      innerHtml = helper.renderCodeBlockHtml(cleanCode, {
        lang,
        title,
        theme: theme || 'enlighter',
        highlight,
        lineNumbers: linenumbers !== 'false',
        startLine: parseInt(startline, 10) || 1,
        wrap: wrap === 'true',
        showToolbar: false,
        showLang: true,
      })
    } else {
      const langLabel = LANG_OPTIONS.find((l) => l.value === lang)?.label || lang.toUpperCase()
      const lines = (cleanCode || ' ').split('\n')
      const bodyLines = lines
        .map((line, i) => {
          const num = (parseInt(startline, 10) || 1) + i
          return (
            '<span class="ch-line">' +
            (linenumbers !== 'false' ? '<span class="ch-ln">' + num + '</span>' : '') +
            '<span class="ch-lc">' + (escapeHtml(line) || '&nbsp;') + '</span></span>'
          )
        })
        .join('')
      innerHtml =
        '<div class="ch-block' + (linenumbers !== 'false' ? ' has-ln' : '') + (wrap === 'true' ? ' is-wrap' : '') + '" data-ch-theme="' + escapeHtml(theme || 'enlighter') + '">' +
        '<div class="ch-head"><div class="ch-head-left">' +
        '<span class="ch-dots"><i></i><i></i><i></i></span>' +
        (title ? '<span class="ch-title">' + escapeHtml(title) + '</span>' : '') +
        '<span class="ch-lang">' + escapeHtml(langLabel) + '</span>' +
        '</div></div>' +
        '<div class="ch-body"><pre class="ch-pre"><code>' + bodyLines + '</code></pre></div>' +
        '</div>'
    }

    const parser = new DOMParser()
    const doc = parser.parseFromString(
      '<div class="fanke-code-node" data-fanke-node="fanke-code" contenteditable="false"></div>',
      'text/html',
    )
    const root = doc.body.firstElementChild as HTMLElement
    root.setAttribute('data-lang', lang)
    if (title) root.setAttribute('data-title', title)
    if (theme) root.setAttribute('data-theme', theme)
    if (highlight) root.setAttribute('data-highlight', highlight)
    if (linenumbers) root.setAttribute('data-linenumbers', linenumbers)
    if (startline) root.setAttribute('data-startline', startline)
    if (wrap) root.setAttribute('data-wrap', wrap)
    // 用 base64/URI 安全的 data-code 保留原始代码，避免 TinyMCE 清洗换行或实体
    root.setAttribute('data-code', cleanCode)
    root.innerHTML = innerHtml
    return root.outerHTML
  }

  function readAttrsFromEl(el: HTMLElement): Record<string, string> {
    const out: Record<string, string> = {
      lang: el.getAttribute('data-lang') || 'plaintext',
      title: el.getAttribute('data-title') || '',
      theme: el.getAttribute('data-theme') || '',
      highlight: el.getAttribute('data-highlight') || '',
      linenumbers: el.getAttribute('data-linenumbers') || 'true',
      startline: el.getAttribute('data-startline') || '',
      wrap: el.getAttribute('data-wrap') || '',
    }
    for (const k of Object.keys(out)) {
      if (!out[k] && k !== 'lang') delete out[k]
    }
    return out
  }

  function readCodeFromEl(el: HTMLElement): string {
    const dataCode = el.getAttribute('data-code')
    if (dataCode !== null) return dataCode
    const rawPre = el.querySelector('.ch-raw, pre code, code')
    return rawPre ? (rawPre.textContent || '') : ''
  }

  const define = typeof host.defineNode === 'function' ? host.defineNode : host.registerNode
  define({
    tag: 'fanke-code',
    label: '高亮代码块',
    insertLabel: '高亮代码块',
    kind: 'block',
    preserveWhitespace: true,
    openEditor: 'custom',
    customEditorId: 'code-block',
    customEditor: 'code-block',
    toolbarButton: {
      id: 'fankeCode',
      icon: 'code-sample',
      text: '代码块',
      tooltip: '插入高亮代码块（支持自动检测语言与代码格式化）',
      action: 'insert',
    },
    defaultAttrs: () => ({
      lang: 'typescript',
      title: '',
      theme: '',
      highlight: '',
      linenumbers: 'true',
      startline: '1',
      wrap: 'false',
    }),
    toEditor(attrs: Record<string, string>, caption: string) {
      return buildEditorHtml(attrs || {}, caption || '')
    },
    fromEditor(el: HTMLElement) {
      return {
        attrs: readAttrsFromEl(el),
        caption: readCodeFromEl(el),
      }
    },
    panel: {
      sections: [
        {
          title: '代码块设置',
          fields: [
            { key: 'lang', label: '编程语言', type: 'select', options: LANG_OPTIONS },
            { key: 'title', label: '标题 / 文件名', type: 'text', placeholder: '例如 main.go / docker-compose.yml' },
            { key: 'theme', label: '配色方案', type: 'select', options: THEME_OPTIONS },
            { key: 'highlight', label: '重点高亮行', type: 'text', placeholder: '例如 2,5-7' },
            { key: 'startline', label: '起始行号', type: 'number', placeholder: '1' },
            { key: 'linenumbers', label: '显示行号', type: 'checkbox' },
            { key: 'wrap', label: '自动换行', type: 'checkbox' },
          ],
        },
        {
          title: '代码内容',
          fields: [
            { key: 'code', label: '代码', type: 'textarea', placeholder: '粘贴或输入代码...' },
          ],
        },
      ],
    },
    read(el: HTMLElement) {
      return {
        lang: el.getAttribute('data-lang') || 'plaintext',
        title: el.getAttribute('data-title') || '',
        theme: el.getAttribute('data-theme') || '',
        highlight: el.getAttribute('data-highlight') || '',
        startline: el.getAttribute('data-startline') || '1',
        linenumbers: el.getAttribute('data-linenumbers') !== 'false',
        wrap: el.getAttribute('data-wrap') === 'true',
        code: readCodeFromEl(el),
      }
    },
    apply(el: HTMLElement, values: Record<string, any>) {
      const attrs: Record<string, string> = {
        lang: String(values.lang || 'plaintext').trim() || 'plaintext',
        title: String(values.title || '').trim(),
        theme: String(values.theme || '').trim(),
        highlight: String(values.highlight || '').trim(),
        linenumbers: values.linenumbers === false || values.linenumbers === 'false' ? 'false' : 'true',
        startline: String(values.startline || '').trim(),
        wrap: values.wrap === true || values.wrap === 'true' ? 'true' : 'false',
      }
      const code = String(values.code ?? readCodeFromEl(el))
      const freshHtml = buildEditorHtml(attrs, code)
      const doc = new DOMParser().parseFromString(freshHtml, 'text/html')
      const fresh = doc.body.firstElementChild as HTMLElement | null
      if (!fresh) return
      // 同步属性并重建内部视觉 DOM
      for (const attr of Array.from(el.attributes)) {
        if (attr.name.startsWith('data-') && attr.name !== 'data-fanke-node') {
          el.removeAttribute(attr.name)
        }
      }
      for (const attr of Array.from(fresh.attributes)) {
        el.setAttribute(attr.name, attr.value)
      }
      el.innerHTML = fresh.innerHTML
    },
  })
})()
