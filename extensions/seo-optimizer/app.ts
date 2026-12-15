// 宿主注入的桥接 API（仅类型声明，编译后不产生运行时代码）
interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone: () => void
  isInit?: boolean
  [key: string]: any
}
interface Window {
  Fanke?: FankeBridge
}

// seo-optimizer 插件脚本（TypeScript 源文件，安装时自动编译为 app.js）
// 逻辑与旧版 init/index.html 内联脚本保持一致，仅做类型化整理。

const defaultConfig = {
  min_title_length: 10,
  max_title_length: 60,
  min_description_length: 50,
  max_description_length: 160,
  enable_local_check: true,
  enable_ai_analysis: true,
  enable_ai_polish: true
}

let config = { ...defaultConfig }
let editorState = { title: '', summary: '', content: '', selection: '', post_id: null }
let lastResult = null
let aiBusy = false
// 已应用的建议:记录改前原值,支持撤销;同一字段只保留一条
let appliedState: Record<'title' | 'summary', any> = { title: null, summary: null }
let fieldSuggestRows: Record<'title' | 'summary', Array<{ text: string; diffEl: HTMLElement }>> = { title: [], summary: [] }
let rewriteBusy = false
let rewriteApplied: { box: HTMLElement; btn: HTMLButtonElement } | null = null
let polishBusy = false
let polishApplied: { row: HTMLElement; btn: HTMLButtonElement; mode: 'selection' | 'full' } | null = null
let polishSource = ''

const isPanel = new URLSearchParams(location.search).get('panel') === '1'
const sameOrigin = location.origin && location.origin !== 'null' ? location.origin : ''
const targetOrigin = sameOrigin || '*'

function $(id) { return document.getElementById(id) }

function showToast(msg, ok) {
  const toast = $('toast')
  toast.textContent = msg
  toast.className = 'toast show ' + (ok ? 'ok' : 'error')
  setTimeout(() => toast.classList.remove('show'), 3000)
}

function notify(msg, ok) {
  if (isPanel) Fanke.emit('toast', { message: msg, ok: ok !== false })
  else showToast(msg, ok)
}

// 通知用户:优先走宿主 notify.send(可弹窗展示多行错误),失败再回落到本地 toast
async function notifyUser(level, title, message, scope) {
  try {
    await Fanke.callHook('notify.send', {
      level: level,
      title: title,
      message: message,
      scope: scope || 'global'
    })
    return
  } catch (e) {
    notify(message, level === 'success' || level === 'info')
  }
}

// ---------- 配置 ----------
async function loadConfig() {
  try {
    const saved = await Fanke.callHook('store.get', { key: 'seo_config' })
    if (saved.found) {
      const value = typeof saved.value === 'string' ? JSON.parse(saved.value) : saved.value
      config = { ...defaultConfig, ...value }
    }
  } catch (e) {
    notify('加载配置失败: ' + (e.message || e), false)
  }
}

function updateSettingsUI() {
  if (isPanel) return
  $('minTitleLength').value = config.min_title_length
  $('maxTitleLength').value = config.max_title_length
  $('minDescLength').value = config.min_description_length
  $('maxDescLength').value = config.max_description_length
  if ($('enableLocalCheck')) $('enableLocalCheck').checked = config.enable_local_check !== false
  if ($('enableAiAnalysis')) $('enableAiAnalysis').checked = config.enable_ai_analysis !== false
  if ($('enableAiPolish')) $('enableAiPolish').checked = config.enable_ai_polish !== false
}

function applyPanelFeatureToggles() {
  if (!isPanel) return
  const localOn = config.enable_local_check !== false
  const aiOn = config.enable_ai_analysis !== false
  const polishOn = config.enable_ai_polish !== false
  const anyOn = localOn || aiOn || polishOn

  if ($('localCheckWrap')) $('localCheckWrap').classList.toggle('hidden', !localOn)
  if ($('aiAnalysisCard')) $('aiAnalysisCard').classList.toggle('hidden', !aiOn)
  if ($('aiPolishCard')) $('aiPolishCard').classList.toggle('hidden', !polishOn)
  if ($('panelDisabledTip')) $('panelDisabledTip').classList.toggle('hidden', anyOn)
  if ($('panelFooterTip')) $('panelFooterTip').classList.toggle('hidden', !anyOn)
}

async function saveConfig() {
  const next = {
    min_title_length: Number($('minTitleLength').value),
    max_title_length: Number($('maxTitleLength').value),
    min_description_length: Number($('minDescLength').value),
    max_description_length: Number($('maxDescLength').value),
    enable_local_check: $('enableLocalCheck') ? !!$('enableLocalCheck').checked : true,
    enable_ai_analysis: $('enableAiAnalysis') ? !!$('enableAiAnalysis').checked : true,
    enable_ai_polish: $('enableAiPolish') ? !!$('enableAiPolish').checked : true
  }
  for (const key of ['min_title_length', 'max_title_length', 'min_description_length', 'max_description_length'] as const) {
    const value = next[key]
    const limit = key.includes('title') ? 100 : 500
    if (!Number.isInteger(value) || value < 1 || value > limit) throw new Error('长度必须是范围内的整数')
  }
  if (next.min_title_length > next.max_title_length || next.min_description_length > next.max_description_length) {
    throw new Error('最小长度不能大于最大长度')
  }
  await Fanke.callHook('store.save', { key: 'seo_config', value: next })
  config = next
  notify('编辑器配置已保存', true)
}

// ---------- 本地分析 ----------
const stripTags = (html) => (html || '').replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim()

function analyze() {
  const title = editorState.title || ''
  const summary = editorState.summary || ''
  const content = editorState.content || ''

  const r = {
    titleLength: Array.from(title).length,
    titleIssues: [],
    descriptionLength: Array.from(summary).length,
    descriptionIssues: [],
    h1Count: 0,
    h1Issues: [],
    totalImages: 0,
    imagesWithoutAlt: 0,
    readabilityScore: 0
  }

  if (r.titleLength < config.min_title_length) r.titleIssues.push('标题过短（' + r.titleLength + ' 字符），建议至少 ' + config.min_title_length + ' 字符')
  if (r.titleLength > config.max_title_length) r.titleIssues.push('标题过长（' + r.titleLength + ' 字符），建议不超过 ' + config.max_title_length + ' 字符')

  if (r.descriptionLength < config.min_description_length) r.descriptionIssues.push('描述过短（' + r.descriptionLength + ' 字符），建议至少 ' + config.min_description_length + ' 字符')
  if (r.descriptionLength > config.max_description_length) r.descriptionIssues.push('描述过长（' + r.descriptionLength + ' 字符），建议不超过 ' + config.max_description_length + ' 字符')

  const h1s = content.match(/<h1\b[^>]*>[\s\S]*?<\/h1\s*>/gi) || []
  r.h1Count = h1s.length
  if (!r.h1Count) r.h1Issues.push('正文缺少 H1 标题标签')
  else if (r.h1Count > 1) r.h1Issues.push('H1 标签过多（' + r.h1Count + ' 个），建议只有一个')

  const imgs = content.match(/<img[^>]*>/gi) || []
  r.totalImages = imgs.length
  for (const img of imgs) {
    if (!/alt\s*=\s*["'][^"']*["']/i.test(img)) r.imagesWithoutAlt++
  }

  const text = stripTags(content)
  const sentences = (text.match(/[。.!！?？]/g) || []).length || 1
  const avg = Array.from(text).length / sentences
  r.readabilityScore = avg > 0 ? Math.max(0, Math.round(100 - avg / 5)) : 0

  let score = 100
  if (r.titleIssues.length) score -= 15
  if (r.descriptionIssues.length) score -= 15
  if (r.h1Issues.length) score -= 10
  if (r.imagesWithoutAlt) score -= Math.min(20, r.imagesWithoutAlt * 5)
  if (r.readabilityScore < 50) score -= 10
  r.score = Math.max(0, score)
  return r
}

function makeCheck(ok, title, issues, desc) {
  const row = document.createElement('div')
  row.className = 'check'

  const icon = document.createElement('div')
  icon.className = 'check-icon ' + (ok ? 'ok' : 'warn')
  icon.textContent = ok ? '✓' : '!'

  const body = document.createElement('div')
  body.className = 'check-body'

  const t = document.createElement('div')
  t.className = 'check-title'
  t.textContent = title
  body.appendChild(t)

  if (issues && issues.length) {
    const ul = document.createElement('ul')
    ul.className = 'check-issues'
    for (const issue of issues) {
      const li = document.createElement('li')
      li.textContent = issue
      ul.appendChild(li)
    }
    body.appendChild(ul)
  } else if (desc) {
    const p = document.createElement('div')
    p.className = 'muted'
    p.textContent = desc
    body.appendChild(p)
  }

  row.appendChild(icon)
  row.appendChild(body)
  return row
}

function renderLocal() {
  const r = analyze()
  lastResult = r

  const color = r.score >= 80 ? 'var(--ok)' : r.score >= 60 ? 'var(--warn)' : 'var(--danger)'
  $('scoreCircle').style.borderColor = color
  $('scoreValue').style.color = color
  $('scoreValue').textContent = r.score
  $('scoreTip').textContent = (!r.titleIssues.length && !r.descriptionIssues.length && !r.h1Issues.length && !r.imagesWithoutAlt && r.readabilityScore >= 60)
    ? '本地检查全部通过' : '还有优化空间'

  const box = $('checks')
  box.textContent = ''
  box.appendChild(makeCheck(!r.titleIssues.length, '标题（' + r.titleLength + ' 字符）', r.titleIssues))
  box.appendChild(makeCheck(!r.descriptionIssues.length, '描述（' + r.descriptionLength + ' 字符）', r.descriptionIssues))
  box.appendChild(makeCheck(!r.h1Issues.length, 'H1 标签（' + r.h1Count + ' 个）', r.h1Issues))
  box.appendChild(makeCheck(!r.imagesWithoutAlt, '图片 Alt（共 ' + r.totalImages + ' 张）', r.imagesWithoutAlt ? ['有 ' + r.imagesWithoutAlt + ' 张图片缺少 alt 属性'] : []))
  box.appendChild(makeCheck(r.readabilityScore >= 60, '可读性评分（' + r.readabilityScore + '/100）', r.readabilityScore < 60 ? ['句子偏长，建议拆分'] : []))
}

// ---------- AI 分析 ----------
function sanitizeJsonNewlines(raw) {
  let out = ''
  let inStr = false
  let escNext = false
  for (let i = 0; i < raw.length; i++) {
    const ch = raw.charAt(i)
    if (escNext) {
      out += ch
      escNext = false
      continue
    }
    if (ch === '\\') {
      out += ch
      escNext = true
      continue
    }
    if (ch === '"') {
      inStr = !inStr
      out += ch
      continue
    }
    if (inStr) {
      if (ch === '\n') { out += '\\n'; continue }
      if (ch === '\r') { out += '\\r'; continue }
      if (ch === '\t') { out += '\\t'; continue }
    }
    out += ch
  }
  return out
}

function repairTruncatedJSON(s) {
  // 截断或未闭合时,尝试补全未闭合引号和括号栈
  let inStr = false
  let escNext = false
  const stack = []
  for (let i = 0; i < s.length; i++) {
    const ch = s.charAt(i)
    if (escNext) { escNext = false; continue }
    if (ch === '\\') { escNext = true; continue }
    if (ch === '"') { inStr = !inStr; continue }
    if (!inStr) {
      if (ch === '{' || ch === '[') stack.push(ch)
      else if (ch === '}' || ch === ']') stack.pop()
    }
  }
  let fixed = s.replace(/,\s*$/, '')
  if (inStr) fixed += '"'
  fixed = fixed.replace(/,\s*$/, '')
  while (stack.length) {
    const open = stack.pop()
    fixed += open === '{' ? '}' : ']'
  }
  return fixed
}

function parseJSON(text) {
  let s = (text || '').trim().replace(/^```(?:json)?/i, '').replace(/```$/, '').trim()
  const start = s.indexOf('{')
  if (start >= 0) s = s.slice(start)
  const end = s.lastIndexOf('}')
  const sliced = end > 0 ? s.slice(0, end + 1) : s
  const cleaned = sanitizeJsonNewlines(sliced).replace(/,\s*([}\]])/g, '$1')
  try {
    return JSON.parse(cleaned)
  } catch (err) {
    const repaired = repairTruncatedJSON(sanitizeJsonNewlines(s)).replace(/,\s*([}\]])/g, '$1')
    try {
      return JSON.parse(repaired)
    } catch {
      throw err
    }
  }
}

function strings(value) {
  return Array.isArray(value) ? value.filter(v => typeof v === 'string' && v.trim()) : []
}

function addSuggestion(parent, text, field) {
  const row = document.createElement('div')
  row.className = 'suggest'
  const main = document.createElement('div')
  main.className = 'suggest-main'
  const p = document.createElement('p')
  p.textContent = text
  const diffEl = document.createElement('div')
  diffEl.className = 'suggest-diff'
  const baseVal = appliedState[field] ? appliedState[field].base : fieldValue(field)
  diffEl.innerHTML = coarseDiffHtml(baseVal, text)
  main.appendChild(p)
  main.appendChild(diffEl)

  const btn = document.createElement('button')
  btn.textContent = '应用'
  btn.addEventListener('click', () => {
    if (appliedState[field] && appliedState[field].row === row) undoField(field)
    else applyField(field, text, row, btn)
  })
  row.appendChild(main)
  row.appendChild(btn)
  parent.appendChild(row)
  fieldSuggestRows[field].push({ text, diffEl })
}

function refreshFieldDiffs(field) {
  const baseVal = appliedState[field] ? appliedState[field].base : fieldValue(field)
  for (const item of fieldSuggestRows[field]) {
    item.diffEl.innerHTML = coarseDiffHtml(baseVal, item.text)
  }
}

function fieldValue(field) {
  return field === 'title' ? (editorState.title || '') : (editorState.summary || '')
}

function resetRow(state) {
  if (!state) return
  state.row.classList.remove('applied')
  state.btn.textContent = '应用'
}

// 应用一条建议:记录原值,按钮变为「撤销」,可继续应用另一字段的建议
function applyField(field, value, row, btn) {
  const prev = appliedState[field]
  const base = prev ? prev.base : fieldValue(field)
  if (prev) resetRow(prev)
  appliedState[field] = { field, value, base, row, btn }
  row.classList.add('applied')
  btn.textContent = '撤销'
  applyToEditor({ [field]: value })
  // 本地先同步,避免宿主回推前的重复点击取到旧值
  if (field === 'title') editorState.title = value
  else editorState.summary = value
  refreshFieldDiffs(field)
  renderAppliedBar()
}

function undoField(field) {
  const state = appliedState[field]
  if (!state) return
  applyToEditor({ [field]: state.base }, true)
  if (field === 'title') editorState.title = state.base
  else editorState.summary = state.base
  resetRow(state)
  appliedState[field] = null
  refreshFieldDiffs(field)
  renderAppliedBar()
}

function resetApplied() {
  for (const field of ['title', 'summary'] as const) {
    if (appliedState[field]) resetRow(appliedState[field])
    appliedState[field] = null
    fieldSuggestRows[field] = []
  }
  rewriteApplied = null
  renderAppliedBar()
}

function renderAppliedBar() {
  const bar = $('aiApplied')
  if (!bar) return
  bar.textContent = ''
  const active = ['title', 'summary'].filter((f) => appliedState[f])
  if (!active.length) {
    bar.classList.add('hidden')
    return
  }
  bar.classList.remove('hidden')
  const text = document.createElement('span')
  text.textContent = '已应用：' + active.map((f) => (f === 'title' ? '标题' : '摘要')).join('、') + '（可继续应用其它建议）'
  bar.appendChild(text)
  const undoAll = document.createElement('button')
  undoAll.textContent = '全部撤销'
  undoAll.addEventListener('click', () => {
    for (const field of active) undoField(field)
  })
  bar.appendChild(undoAll)
}

// ---------- AI 润色:选区段落 / 无选区全文轻度润色 + 差异对比 + 撤销 ----------
function updatePolishHint() {
  const hint = $('polishHint')
  const btn = $('polishBtn') as HTMLButtonElement | null
  if (!hint) return
  const text = (editorState.selection || '').trim()
  if (text) {
    hint.textContent = '已选中 ' + text.length + ' 字：' + text.slice(0, 40) + (text.length > 40 ? '…' : '') + '（点「润色选中内容」生成候选）'
    if (btn && !polishBusy) btn.textContent = '润色选中内容'
  } else {
    hint.textContent = '在正文里选中一段文字可局部润色；未选中时也可直接对全文做轻度润色并对比应用。'
    if (btn && !polishBusy) btn.textContent = '润色全文（无选区时）'
  }
}

// 粗粒度差异:公共前后缀之外的部分分别标删除/新增（所有文本均经 esc 转义）
function coarseDiffHtml(oldText, newText) {
  const a = String(oldText || '')
  const b = String(newText || '')
  let i = 0
  while (i < a.length && i < b.length && a.charAt(i) === b.charAt(i)) i++
  let j = 0
  while (j < a.length - i && j < b.length - i &&
    a.charAt(a.length - 1 - j) === b.charAt(b.length - 1 - j)) j++
  const esc = (s) =>
    String(s || '')
      .replace(/&/g, '&amp;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
  const prefix = a.slice(0, i)
  const oldMid = a.slice(i, a.length - j)
  const newMid = b.slice(i, b.length - j)
  const suffix = a.slice(a.length - j)
  let html = esc(prefix)
  if (oldMid) html += '<del>' + esc(oldMid) + '</del>'
  if (newMid) html += '<ins>' + esc(newMid) + '</ins>'
  html += esc(suffix)
  return html
}

function resetPolishRow(row, btn, mode) {
  if (row) row.classList.remove('applied')
  if (btn) btn.textContent = mode === 'full' ? '应用到正文' : '应用'
}

function applyPolish(value, row, btn, mode) {
  if (polishApplied) resetPolishRow(polishApplied.row, polishApplied.btn, polishApplied.mode)
  polishApplied = { row, btn, mode }
  row.classList.add('applied')
  btn.textContent = mode === 'full' ? '撤销正文修改' : '撤销'
  if (mode === 'full') applyToEditor({ content_html: value })
  else applyToEditor({ content_text: value })
}

function undoPolish() {
  if (!polishApplied) return
  window.parent.postMessage({ type: 'fanke:editor:undo' }, targetOrigin)
  resetPolishRow(polishApplied.row, polishApplied.btn, polishApplied.mode)
  polishApplied = null
}

function renderPolish(cands, mode = 'selection') {
  const box = $('polishResult')
  box.textContent = ''
  if (polishApplied) {
    resetPolishRow(polishApplied.row, polishApplied.btn, polishApplied.mode)
    polishApplied = null
  }
  if (!cands.length) {
    const p = document.createElement('p')
    p.className = 'empty-tip'
    p.textContent = 'AI 未返回可用候选，请重试。'
    box.appendChild(p)
    return
  }
  cands.forEach((value) => {
    const item = document.createElement('div')
    item.className = 'polish-item'
    const diff = document.createElement('div')
    diff.className = 'polish-diff' + (mode === 'full' ? ' rewrite-diff' : '')
    const nextText = mode === 'full' ? stripTags(value) : value
    diff.innerHTML = coarseDiffHtml(polishSource, nextText)
    const actions = document.createElement('div')
    actions.className = 'polish-actions'
    const btn = document.createElement('button')
    btn.textContent = mode === 'full' ? '应用到正文' : '应用'
    btn.addEventListener('click', () => {
      if (polishApplied && polishApplied.row === item) undoPolish()
      else applyPolish(value, item, btn, mode)
    })
    const tip = document.createElement('span')
    tip.className = 'muted'
    tip.textContent = '绿色为新增，红色为删除'
    actions.appendChild(btn)
    actions.appendChild(tip)
    item.appendChild(diff)
    item.appendChild(actions)
    box.appendChild(item)
  })
}

function extractRewrittenHtml(raw) {
  const text = String(raw || '').trim()
  if (!text) return ''
  try {
    const data = parseJSON(text)
    if (data && typeof data.content_html === 'string' && data.content_html.trim()) {
      return data.content_html.trim()
    }
  } catch {}
  const fenced = text.match(/```(?:html)?\s*([\s\S]*?)```/i)
  if (fenced && fenced[1] && fenced[1].trim()) return fenced[1].trim()
  return text
}

async function checkPolish() {
  if (polishBusy) return
  const src = (editorState.selection || '').trim()
  const isFull = !src
  if (isFull) {
    const rawHtml = (editorState.content || '').trim()
    const plain = stripTags(rawHtml)
    if (!plain) {
      notify('正文为空，请先填写文章内容', false)
      return
    }
    if (rawHtml.length > 20000) {
      notify('全文过长（超过 20000 字符），请选中单个段落润色', false)
      return
    }
    polishBusy = true
    polishSource = plain
    const btn = $('polishBtn') as HTMLButtonElement
    btn.disabled = true
    btn.textContent = '全文润色中…'
    try {
      const prompt = [
        '你是资深中文博客编辑。请对下面这篇文章的正文 HTML 做轻度润色：修正病句与口语、统一标点、提升流畅度，但严格保留原意与事实。',
        '重要要求：必须完整保留所有原有图片标签、链接、代码块及自定义标签（如 <fanke-img>、<fanke-code>、<fanke-friend-links>、<social-card>、<fanke-social-card>、<icp-overseas> 等）及其全部属性与包裹范围，严禁删除、拆分或破坏标签结构。',
        '只返回 JSON，不要额外解释：{"content_html":"润色后的完整 HTML"}',
        '原正文 HTML：',
        rawHtml
      ].join('\n')
      const res = await Fanke.callHook('ai.chat', {
        messages: [{ role: 'user', content: prompt }],
        temperature: 0.4,
        max_tokens: 24000
      })
      const rewritten = extractRewrittenHtml(res && res.content)
      renderPolish(rewritten ? [rewritten] : [], 'full')
      notify('全文润色完成，请对比后应用', true)
    } catch (e) {
      void notifyUser('error', 'AI 全文润色失败', String(e.message || e), 'modal')
    } finally {
      polishBusy = false
      btn.disabled = false
      updatePolishHint()
    }
    return
  }

  if (src.length > 4000) {
    notify('一次最多润色 4000 字，请分段选择', false)
    return
  }
  polishBusy = true
  polishSource = src
  const btn = $('polishBtn') as HTMLButtonElement
  btn.disabled = true
  btn.textContent = '润色中…'
  try {
    const prompt = [
      '你是资深中文编辑。请对下面这段文字做轻度润色：保留原意与事实，不增删信息，修正病句与口语，统一标点，保持原有换行。',
      '不要输出 Markdown 或 HTML 标签，只返回纯文本。',
      '请给出两个不同侧重的候选，只返回 JSON：{"candidates":["候选1","候选2"]}',
      '原文：',
      src
    ].join('\n')
    const res = await Fanke.callHook('ai.chat', {
      messages: [{ role: 'user', content: prompt }],
      temperature: 0.5,
      max_tokens: 8192
    })
    const data = parseJSON(res && res.content)
    renderPolish(strings(data && data.candidates), 'selection')
    notify('润色完成，请对比后应用', true)
  } catch (e) {
    void notifyUser('error', 'AI 润色失败', String(e.message || e), 'modal')
  } finally {
    polishBusy = false
    btn.disabled = false
    updatePolishHint()
  }
}

function sectionTitle(parent, text) {
  const h = document.createElement('div')
  h.className = 'check-title'
  h.style.margin = '0.75rem 0 0.375rem'
  h.textContent = text
  parent.appendChild(h)
}

function renderRewritePreview(container, label, beforePlain, rewrittenHtml) {
  container.textContent = ''
  rewriteApplied = null
  const box = document.createElement('div')
  box.className = 'rewrite-box'

  const title = document.createElement('div')
  title.className = 'rewrite-label'
  title.textContent = 'AI 改写预览：' + label

  const diff = document.createElement('div')
  diff.className = 'polish-diff rewrite-diff'
  diff.innerHTML = coarseDiffHtml(beforePlain, stripTags(rewrittenHtml))

  const actions = document.createElement('div')
  actions.className = 'polish-actions'
  const applyBtn = document.createElement('button')
  applyBtn.className = 'primary'
  applyBtn.textContent = '应用到正文'
  applyBtn.addEventListener('click', () => {
    if (rewriteApplied && rewriteApplied.box === box) {
      window.parent.postMessage({ type: 'fanke:editor:undo' }, targetOrigin)
      box.classList.remove('applied')
      applyBtn.textContent = '应用到正文'
      applyBtn.classList.add('primary')
      rewriteApplied = null
      notify('已撤销正文修改', true)
    } else {
      applyToEditor({ content_html: rewrittenHtml })
      box.classList.add('applied')
      applyBtn.textContent = '撤销正文修改'
      applyBtn.classList.remove('primary')
      rewriteApplied = { box, btn: applyBtn }
      notify('已应用改写到正文', true)
    }
  })

  const tip = document.createElement('span')
  tip.className = 'muted'
  tip.textContent = '绿色为新增，红色为删除'
  actions.appendChild(applyBtn)
  actions.appendChild(tip)

  box.appendChild(title)
  box.appendChild(diff)
  box.appendChild(actions)
  container.appendChild(box)
}

async function runContentRewrite(suggestions, label, triggerBtn, previewContainer) {
  if (rewriteBusy) return
  const rawHtml = (editorState.content || '').trim()
  const beforePlain = stripTags(rawHtml)
  if (!beforePlain) {
    notify('正文为空，请先填写文章内容', false)
    return
  }
  rewriteBusy = true
  const oldText = triggerBtn.textContent
  triggerBtn.disabled = true
  triggerBtn.textContent = '改写中…'
  try {
    const prompt = [
      '你是资深中文博客 SEO 编辑。请严格按照以下优化建议改写文章正文 HTML：',
      suggestions.map((s, i) => (i + 1) + '. ' + s).join('\n'),
      '重要要求：',
      '1. 保留文章原有核心事实、观点与代码内容，不凭空编造信息；',
      '2. 完整保留原有图片标签（<img>）、链接、代码块及自定义标签（如 <fanke-img>、<fanke-code>、<fanke-friend-links>、<social-card>、<fanke-social-card>、<icp-overseas> 等）及其全部属性与包裹范围，严禁删除、拆分或破坏标签结构；',
      '3. 只返回 JSON，不要额外解释：{"content_html":"改写后的完整 HTML"}',
      '原正文 HTML：',
      rawHtml.slice(0, 20000)
    ].join('\n')
    const res = await Fanke.callHook('ai.chat', {
      messages: [{ role: 'user', content: prompt }],
      temperature: 0.4,
      max_tokens: 4000
    })
    const rewritten = extractRewrittenHtml(res && res.content)
    if (!rewritten) throw new Error('AI 未返回有效正文 HTML')
    renderRewritePreview(previewContainer, label, beforePlain, rewritten)
    notify('AI 改写完成，请对比后应用', true)
  } catch (e) {
    void notifyUser('error', 'AI 改写失败', String(e.message || e), 'modal')
  } finally {
    rewriteBusy = false
    triggerBtn.disabled = false
    triggerBtn.textContent = oldText
  }
}

function addRewriteSuggestion(parent, text, previewContainer) {
  const row = document.createElement('div')
  row.className = 'suggest'
  const p = document.createElement('p')
  p.textContent = text
  const btn = document.createElement('button')
  btn.textContent = 'AI 改写并对比'
  btn.addEventListener('click', () => {
    void runContentRewrite([text], text.slice(0, 28) + (text.length > 28 ? '…' : ''), btn, previewContainer)
  })
  row.appendChild(p)
  row.appendChild(btn)
  parent.appendChild(row)
}

function renderAI(data) {
  const box = $('aiResult')
  box.textContent = ''
  resetApplied()
  if (!data) return

  const titles = strings(data.title_suggestions)
  if (titles.length) {
    sectionTitle(box, '标题建议')
    for (const t of titles) addSuggestion(box, t, 'title')
  }

  const descs = strings(data.description_suggestions)
  if (descs.length) {
    sectionTitle(box, '描述建议')
    for (const d of descs) addSuggestion(box, d, 'summary')
  }

  const keywords = strings(data.keywords)
  if (keywords.length) {
    sectionTitle(box, '关键词')
    const wrap = document.createElement('div')
    wrap.className = 'keywords'
    for (const k of keywords) {
      const tag = document.createElement('span')
      tag.className = 'keyword'
      tag.textContent = k
      wrap.appendChild(tag)
    }
    box.appendChild(wrap)
  }

  const contents = strings(data.content_suggestions)
  const structure = strings(data.structure_suggestions || data.details && data.details.recommendations)
  const allBodySuggestions = [...contents, ...structure]
  if (allBodySuggestions.length) {
    const rewritePreview = document.createElement('div')
    const head = document.createElement('div')
    head.className = 'section-head'
    const h = document.createElement('div')
    h.className = 'check-title'
    h.textContent = '正文与结构建议'
    const allBtn = document.createElement('button')
    allBtn.className = 'primary'
    allBtn.textContent = '综合全部正文与结构建议一键改写'
    allBtn.addEventListener('click', () => {
      void runContentRewrite(allBodySuggestions, '综合全部正文与结构建议', allBtn, rewritePreview)
    })
    head.appendChild(h)
    head.appendChild(allBtn)
    box.appendChild(head)
    box.appendChild(rewritePreview)

    if (contents.length) {
      sectionTitle(box, '正文建议')
      for (const c of contents) addRewriteSuggestion(box, c, rewritePreview)
    }
    if (structure.length) {
      sectionTitle(box, '结构建议')
      for (const s of structure) addRewriteSuggestion(box, s, rewritePreview)
    }
  }

  if (!box.childElementCount) {
    const p = document.createElement('p')
    p.className = 'empty-tip'
    p.textContent = 'AI 未返回可用建议。'
    box.appendChild(p)
  }
}

async function checkAI() {
  if (aiBusy) return
  if (!editorState.title && !editorState.content) {
    notify('请先填写标题或正文', false)
    return
  }
  aiBusy = true
  const btn = $('aiBtn')
  btn.disabled = true
  btn.textContent = '分析中…'
  $('aiHint').textContent = '正在等待 AI 返回…'
  try {
    const body = stripTags(editorState.content).slice(0, 12000)
    const prompt = [
      '你是资深中文博客 SEO 编辑。请分析下面的文章并给出可直接采用的建议。',
      '标题：' + (editorState.title || '（未填写）'),
      '摘要：' + (editorState.summary || '（未填写）'),
      '正文：' + body,
      '只返回 JSON，不要任何解释或代码块，结构为：',
      '{"title_suggestions":["..."],"description_suggestions":["..."],"keywords":["..."],"content_suggestions":["..."],"structure_suggestions":["..."]}',
      '要求：标题建议 3 条，摘要建议 2 条，关键词 3-8 个，正文与结构建议各 2-4 条；每条不超过 80 字。'
    ].join('\n')
    const res = await Fanke.callHook('ai.chat', {
      messages: [{ role: 'user', content: prompt }],
      temperature: 0.4,
      max_tokens: 16384
    })
    const data = parseJSON(res && res.content)
    renderAI(data)
    $('aiHint').textContent = 'AI 分析完成' + (res && res.model ? '（' + res.model + '）' : '') + '，请核对后应用。'
    notify('AI 分析完成', true)
  } catch (e) {
    const msg = String(e.message || e)
    $('aiHint').textContent = 'AI 分析失败：' + msg
    // 弹出通知里会带上后端聚合的每条连接失败原因(分组/模型 + 上游报错)
    void notifyUser('error', 'AI 调用失败', msg, 'modal')
  } finally {
    aiBusy = false
    btn.disabled = false
    btn.textContent = '重新分析'
  }
}

function applyToEditor(payload, allowEmpty) {
  if (!isPanel) return
  const body = Object.assign({}, payload)
  if (allowEmpty) body.allow_empty = true
  window.parent.postMessage({ type: 'fanke:editor:apply', payload: body }, targetOrigin)
}

// ---------- 消息通道 ----------
function onMessage(ev) {
  if (ev.source !== window.parent) return
  if (sameOrigin && ev.origin !== sameOrigin) return
  const d = ev.data
  if (!d || d.type !== 'fanke:editor:content' || !d.payload) return
  editorState = {
    title: String(d.payload.title || ''),
    summary: String(d.payload.summary || ''),
    content: String(d.payload.content || ''),
    selection: String(d.payload.selection || ''),
    post_id: d.payload.post_id || null
  }
  if (isPanel) {
    renderLocal()
    updatePolishHint()
    if (!appliedState.title) refreshFieldDiffs('title')
    if (!appliedState.summary) refreshFieldDiffs('summary')
    // 内容变化(包括应用建议后宿主回推)不再清空 AI 结果,
    // 否则点一条建议就会"整页重置",无法继续应用其它建议或撤销。
    const hasAI = $('aiResult').childElementCount > 0
    if (!hasAI && !appliedState.title && !appliedState.summary) {
      $('aiHint').textContent = '基于当前编辑器内容，由 AI 连接按后台设置的分组/模型执行。'
      $('aiBtn').textContent = '开始分析'
    }
  }
}

// ---------- 站长工具（GSC / 必应 / IndexNow） ----------
let wmState: any = null

function resolvedSiteOrigin() {
  if (wmState && wmState.site_url) return String(wmState.site_url).replace(/\/+$/, '')
  if (sameOrigin && /^https?:\/\//i.test(sameOrigin)) return sameOrigin.replace(/\/+$/, '')
  return ''
}

function makeBadge(text: string, cls: string) {
  const el = document.createElement('span')
  el.className = 'badge' + (cls ? ' ' + cls : '')
  el.textContent = text
  return el
}

function renderWebmasterStatus(data: any) {
  wmState = data || {}
  const cfg = wmState.config || {}
  if ($('googleFileInput')) $('googleFileInput').value = cfg.google_file || ''
  if ($('googleMetaInput')) $('googleMetaInput').value = cfg.google_meta || ''
  if ($('bingCodeInput')) $('bingCodeInput').value = cfg.bing_code || ''
  if ($('indexNowKeyInput')) $('indexNowKeyInput').value = cfg.indexnow_key || ''
  if ($('indexNowAutoChk')) $('indexNowAutoChk').checked = !!cfg.indexnow_auto

  const base = resolvedSiteOrigin()
  const sitemapUrl = base ? (base + '/sitemap.xml') : '/sitemap.xml'
  if ($('sitemapUrlCode')) $('sitemapUrlCode').textContent = sitemapUrl

  const badges = $('wmBadges')
  if (badges) {
    badges.textContent = ''
    const files = wmState.files || {}
    if (cfg.google_file) {
      badges.appendChild(makeBadge('GSC 文件: /' + cfg.google_file + (files.google_file_ready ? ' ✓' : ' (后端兜底)'), files.google_file_ready ? 'ok' : 'warn'))
    }
    if (cfg.google_meta) {
      badges.appendChild(makeBadge('GSC Meta 已配置 ✓', 'ok'))
    }
    if (cfg.bing_code) {
      badges.appendChild(makeBadge('必应 XML/Meta: /BingSiteAuth.xml' + (files.bing_file_ready ? ' ✓' : ' (后端兜底)'), files.bing_file_ready ? 'ok' : 'warn'))
    }
    if (cfg.indexnow_key) {
      badges.appendChild(makeBadge('IndexNow: /' + cfg.indexnow_key + '.txt' + (files.indexnow_file_ready ? ' ✓' : ' (后端兜底)'), files.indexnow_file_ready ? 'ok' : 'warn'))
    }
    if (!badges.childElementCount) {
      badges.appendChild(makeBadge('尚未配置站长验证项', ''))
    }
  }

  const tipParts: string[] = []
  if (wmState.web_root_synced) {
    tipParts.push('静态根目录同步：正常（已直接落盘到前端目录，无需修改 Nginx）')
  } else if (wmState.web_root_error) {
    tipParts.push('静态根目录未同步（' + wmState.web_root_error + '），将回落由后端路由直出')
  }
  if (!wmState.site_url_configured) {
    tipParts.push('提示：服务端未配置 SITE_URL 环境变量，发文自动推送 IndexNow 需先设置 SITE_URL')
  }
  if (cfg.last_push_at) {
    const t = String(cfg.last_push_at).replace('T', ' ').slice(0, 19) + ' UTC'
    tipParts.push('最近 IndexNow 推送（' + t + '，' + (cfg.last_push_count || 0) + ' 条）：' + (cfg.last_push_status === 'ok' ? '成功 - ' : '失败 - ') + (cfg.last_push_message || ''))
  }
  if ($('wmStatusTip')) {
    $('wmStatusTip').textContent = tipParts.join(' · ')
  }
}

async function loadWebmasterStatus() {
  if (isPanel) return
  try {
    const res = await Fanke.callHook('webmaster.manage', {
      action: 'status',
      site_url: sameOrigin
    })
    renderWebmasterStatus(res)
  } catch (e) {
    if ($('wmStatusTip')) $('wmStatusTip').textContent = '加载站长配置失败：' + (e.message || e)
  }
}

async function saveWebmasterUI() {
  const btn = $('saveWmBtn') as HTMLButtonElement
  btn.disabled = true
  try {
    const res = await Fanke.callHook('webmaster.manage', {
      action: 'save',
      google_file: $('googleFileInput').value,
      google_meta: $('googleMetaInput').value,
      bing_code: $('bingCodeInput').value,
      indexnow_key: $('indexNowKeyInput').value,
      indexnow_auto: !!$('indexNowAutoChk').checked,
      site_url: sameOrigin
    })
    renderWebmasterStatus(res)
    notify('站长配置已保存并同步', true)
  } catch (e) {
    notify('保存站长配置失败：' + (e.message || e), false)
  } finally {
    btn.disabled = false
  }
}

async function generateIndexNowKeyUI() {
  const btn = $('genIndexNowBtn') as HTMLButtonElement
  btn.disabled = true
  try {
    const res = await Fanke.callHook('webmaster.manage', { action: 'generate_indexnow_key' })
    if (res && res.key && $('indexNowKeyInput')) {
      $('indexNowKeyInput').value = res.key
      notify('已生成新的 IndexNow Key，请点击「保存站长配置」使其生效', true)
    }
  } catch (e) {
    notify('生成失败：' + (e.message || e), false)
  } finally {
    btn.disabled = false
  }
}

async function pushIndexNowUI() {
  const btn = $('pushIndexNowBtn') as HTMLButtonElement
  btn.disabled = true
  const oldText = btn.textContent
  btn.textContent = '推送中…'
  try {
    const res = await Fanke.callHook('webmaster.manage', {
      action: 'push_indexnow',
      site_url: sameOrigin
    })
    notify('IndexNow 推送成功：已提交 ' + (res && res.pushed ? res.pushed : 0) + ' 条链接', true)
    await loadWebmasterStatus()
  } catch (e) {
    void notifyUser('error', 'IndexNow 推送失败', String(e.message || e), 'modal')
    await loadWebmasterStatus()
  } finally {
    btn.disabled = false
    btn.textContent = oldText
  }
}

async function checkWebmasterConnectivity() {
  const btn = $('checkWmBtn') as HTMLButtonElement
  btn.disabled = true
  const oldText = btn.textContent
  btn.textContent = '检测中…'
  try {
    const cfg = (wmState && wmState.config) || {}
    const targets: Array<{ label: string; path: string; expect: string }> = [
      { label: 'Sitemap', path: '/sitemap.xml', expect: '<urlset' }
    ]
    if (cfg.google_file) {
      targets.push({ label: 'GSC 验证文件', path: '/' + cfg.google_file, expect: cfg.google_file })
    }
    if (cfg.bing_code) {
      targets.push({ label: '必应 XML', path: '/BingSiteAuth.xml', expect: cfg.bing_code })
    }
    if (cfg.indexnow_key) {
      targets.push({ label: 'IndexNow Key', path: '/' + cfg.indexnow_key + '.txt', expect: cfg.indexnow_key })
    }
    const results: string[] = []
    let allOk = true
    for (const t of targets) {
      try {
        const resp = await fetch(t.path, { cache: 'no-store' })
        const txt = await resp.text()
        const matched = resp.ok && txt.includes(t.expect)
        if (!matched) allOk = false
        results.push(t.label + ' (' + t.path + ')：' + (matched ? '正常 ✓' : '异常 (HTTP ' + resp.status + ')'))
      } catch (err) {
        allOk = false
        results.push(t.label + ' (' + t.path + ')：请求失败')
      }
    }
    if ($('wmStatusTip')) {
      $('wmStatusTip').textContent = '自检结果 — ' + results.join(' ｜ ')
    }
    notify(allOk ? '全部验证文件与 Sitemap 均可正常访问' : '部分检测项未通过，请查看下方状态详情', allOk)
  } finally {
    btn.disabled = false
    btn.textContent = oldText
  }
}

async function copySitemapUrl() {
  const url = ($('sitemapUrlCode') && $('sitemapUrlCode').textContent) || '/sitemap.xml'
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(url)
      notify('已复制 Sitemap 地址', true)
      return
    }
  } catch {}
  const ta = document.createElement('textarea')
  ta.value = url
  document.body.appendChild(ta)
  ta.select()
  try {
    document.execCommand('copy')
    notify('已复制 Sitemap 地址', true)
  } catch {
    notify('复制失败，请手动复制', false)
  }
  document.body.removeChild(ta)
}

// ---------- 启动 ----------
function boot() {
  if (!window.Fanke) {
    showToast('Fanke 环境未就绪', false)
    return
  }
  if (isPanel) {
    document.body.classList.add('panel-mode')
    $('settingsView').classList.add('hidden')
    $('panelView').classList.remove('hidden')
    window.addEventListener('message', onMessage)
    $('aiBtn').addEventListener('click', checkAI)
    $('polishBtn').addEventListener('click', checkPolish)
    updatePolishHint()
    loadConfig().then(() => {
      applyPanelFeatureToggles()
      if (config.enable_local_check !== false && (editorState.title || editorState.content)) {
        renderLocal()
      }
    })
    return
  }
  updateSettingsUI()
  $('saveBtn').addEventListener('click', () => saveConfig().catch(e => notify('保存失败: ' + (e.message || e), false)))
  $('resetBtn').addEventListener('click', async () => {
    config = { ...defaultConfig }
    updateSettingsUI()
    try { await saveConfig() } catch (e) { notify('保存失败: ' + (e.message || e), false) }
  })
  if ($('saveWmBtn')) $('saveWmBtn').addEventListener('click', () => void saveWebmasterUI())
  if ($('genIndexNowBtn')) $('genIndexNowBtn').addEventListener('click', () => void generateIndexNowKeyUI())
  if ($('pushIndexNowBtn')) $('pushIndexNowBtn').addEventListener('click', () => void pushIndexNowUI())
  if ($('checkWmBtn')) $('checkWmBtn').addEventListener('click', () => void checkWebmasterConnectivity())
  if ($('copySitemapBtn')) $('copySitemapBtn').addEventListener('click', () => void copySitemapUrl())

  if (Fanke.isInit) {
    $('saveBtn').disabled = true
    $('resetBtn').disabled = true
    if ($('saveWmBtn')) $('saveWmBtn').disabled = true
    if ($('pushIndexNowBtn')) $('pushIndexNowBtn').disabled = true
  } else {
    loadConfig().then(updateSettingsUI)
    void loadWebmasterStatus()
  }
}

if (window.Fanke) {
  boot()
} else {
  document.addEventListener('DOMContentLoaded', boot)
}
