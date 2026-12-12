interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone: () => void
  [key: string]: any
}
interface Window {
  Fanke?: FankeBridge
}

;(function () {
  const THEMES = [
    { id: 'auto', name: '跟随主题 (Auto)', mode: '自适应', bg: '#f8fafc', dots: ['#0f62fe', '#057a55', '#d97706', '#282c34'] },
    { id: 'enlighter', name: 'Enlighter Classic', mode: '浅色', bg: '#f8fafc', dots: ['#0f62fe', '#057a55', '#b45309', '#6d28d9'] },
    { id: 'beyond', name: 'Beyond Modern', mode: '浅色', bg: '#f6f8ff', dots: ['#4f46e5', '#047857', '#d97706', '#0284c7'] },
    { id: 'github-light', name: 'GitHub Light', mode: '浅色', bg: '#ffffff', dots: ['#cf222e', '#0a3069', '#8250df', '#0550ae'] },
    { id: 'github-dark', name: 'GitHub Dark', mode: '深色', bg: '#0d1117', dots: ['#ff7b72', '#a5d6ff', '#d2a8ff', '#79c0ff'] },
    { id: 'dracula', name: 'Dracula', mode: '深色', bg: '#282a36', dots: ['#ff79c6', '#f1fa8c', '#50fa7b', '#bd93f9'] },
    { id: 'monokai', name: 'Monokai', mode: '深色', bg: '#272822', dots: ['#f92672', '#e6db74', '#a6e22e', '#ae81ff'] },
    { id: 'one-dark', name: 'One Dark Pro', mode: '深色', bg: '#282c34', dots: ['#c678dd', '#98c379', '#61afef', '#d19a66'] },
    { id: 'tokyo-night', name: 'Tokyo Night', mode: '深色', bg: '#1a1b26', dots: ['#bb9af7', '#9ece6a', '#7aa2f7', '#ff9e64'] },
  ]

  let currentTheme = 'enlighter'
  const $ = (id: string) => document.getElementById(id) as any

  function renderThemeGrid() {
    const grid = $('themeGrid')
    if (!grid) return
    grid.innerHTML = ''
    for (const t of THEMES) {
      const btn = document.createElement('button')
      btn.type = 'button'
      btn.className = 'theme-card' + (t.id === currentTheme ? ' active' : '')
      btn.innerHTML =
        '<div class="theme-head"><span>' + t.name + '</span><span class="theme-tag">' + t.mode + '</span></div>' +
        '<div class="theme-swatch" style="background:' + t.bg + ';border:1px solid rgba(128,128,128,.2)">' +
        t.dots.map((c) => '<span class="theme-dot" style="background:' + c + '"></span>').join('') +
        '</div>'
      btn.addEventListener('click', () => {
        currentTheme = t.id
        renderThemeGrid()
        renderPreview()
      })
      grid.appendChild(btn)
    }
  }

  function renderPreview() {
    const box = $('previewBox')
    if (!box) return
    const ln = !!$('lineNumbers').checked
    const wrap = !!$('wordWrap').checked
    const tb = !!$('showToolbar').checked
    const showLang = !!$('showLang').checked
    const fs = Math.min(20, Math.max(11, parseInt($('fontSize').value, 10) || 13))
    const resolvedTheme = currentTheme === 'auto' ? 'enlighter' : currentTheme

    const sampleLines = [
      '<span class="ch-t-com">// Fanke Enlighter 风格代码展示预览</span>',
      '<span class="ch-t-kw">export async function</span> <span class="ch-t-fn">deployBlog</span>(<span class="ch-t-var">host</span><span class="ch-t-op">:</span> <span class="ch-t-type">string</span>) {',
      '  <span class="ch-t-kw">const</span> <span class="ch-t-var">started</span> <span class="ch-t-op">=</span> Date.<span class="ch-t-fn">now</span>()',
      '  <span class="ch-t-kw">const</span> <span class="ch-t-var">res</span> <span class="ch-t-op">=</span> <span class="ch-t-kw">await</span> <span class="ch-t-fn">fetch</span>(<span class="ch-t-str">`https://${host}/api/v1/health`</span>)',
      '  <span class="ch-t-kw">return</span> { ok: res.ok, ms: Date.<span class="ch-t-fn">now</span>() <span class="ch-t-op">-</span> started, code: <span class="ch-t-num">200</span> }',
      '}',
    ]

    const linesHtml = sampleLines
      .map((html, idx) => {
        const num = idx + 1
        const hl = num === 4 ? ' is-hl' : ''
        const lnSpan = ln ? '<span class="ch-ln">' + num + '</span>' : ''
        return '<span class="ch-line' + hl + '">' + lnSpan + '<span class="ch-lc">' + html + '</span></span>'
      })
      .join('')

    const header =
      '<div class="ch-head">' +
      '<div class="ch-head-left">' +
      '<span class="ch-dots"><i></i><i></i><i></i></span>' +
      '<span class="ch-title">deploy.ts</span>' +
      (showLang ? '<span class="ch-lang">TypeScript</span>' : '') +
      '</div>' +
      (tb
        ? '<div class="ch-actions">' +
          '<button type="button" class="ch-btn" disabled>换行</button>' +
          '<button type="button" class="ch-btn" disabled>纯文本</button>' +
          '<button type="button" class="ch-btn" disabled>复制</button>' +
          '</div>'
        : '') +
      '</div>'

    box.innerHTML =
      '<div class="ch-block' + (ln ? ' has-ln' : '') + (wrap ? ' is-wrap' : '') + '" data-ch-theme="' + resolvedTheme + '" style="--ch-fs:' + fs + 'px">' +
      header +
      '<div class="ch-body"><pre class="ch-pre"><code>' + linesHtml + '</code></pre></div>' +
      '</div>'
  }

  ;['replacePre', 'lineNumbers', 'wordWrap', 'showToolbar', 'showLang', 'fontSize', 'tabSize'].forEach((id) => {
    const el = $(id)
    if (el) el.addEventListener('input', renderPreview)
    if (el) el.addEventListener('change', renderPreview)
  })

  function load() {
    window.Fanke?.callHook('store.get', { key: 'config' })
      .then((d: any) => {
        const v = (d && d.found && d.value) || {}
        currentTheme = v.theme || 'enlighter'
        $('replacePre').checked = v.replace_pre !== false
        $('lineNumbers').checked = v.line_numbers !== false
        $('wordWrap').checked = !!v.word_wrap
        $('showToolbar').checked = v.show_toolbar !== false
        $('showLang').checked = v.show_lang !== false
        $('fontSize').value = String(v.font_size || 13)
        $('tabSize').value = String(v.tab_size || 2)
        renderThemeGrid()
        renderPreview()
        $('stateTip').textContent = d && d.found ? '已读取已保存配置' : '尚无保存配置，当前为默认值'
      })
      .catch((e: any) => {
        window.Fanke?.emit('toast', { message: '读取失败: ' + (e?.message || e), ok: false })
      })
  }

  $('saveBtn').addEventListener('click', () => {
    const val = {
      theme: currentTheme,
      replace_pre: !!$('replacePre').checked,
      line_numbers: !!$('lineNumbers').checked,
      word_wrap: !!$('wordWrap').checked,
      show_toolbar: !!$('showToolbar').checked,
      show_lang: !!$('showLang').checked,
      font_size: Math.min(20, Math.max(11, parseInt($('fontSize').value, 10) || 13)),
      tab_size: Math.min(8, Math.max(2, parseInt($('tabSize').value, 10) || 2)),
    }
    window.Fanke?.callHook('store.save', { key: 'config', value: val })
      .then(() => {
        window.Fanke?.emit('toast', { message: '代码高亮配置已保存' })
        $('stateTip').textContent = '已保存 ' + new Date().toLocaleTimeString()
      })
      .catch((e: any) => {
        window.Fanke?.emit('toast', { message: '保存失败: ' + (e?.message || e), ok: false })
      })
  })

  $('loadBtn').addEventListener('click', load)
  renderThemeGrid()
  renderPreview()
  load()
})()
