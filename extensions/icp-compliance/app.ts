interface ICPConfig {
  enabled: boolean
  strict_mode: boolean
  disable_comments_cn: boolean
  hide_existing_comments_cn: boolean
  hide_donate_cn: boolean
  disable_search_cn: boolean
  filter_sitemap_cn: boolean
  hidden_post_ids: number[]
  hidden_categories: string[]
  hidden_tags: string[]
  hidden_post_action: string
  hidden_notice_text: string
  comment_disabled_text: string
  exempt_admin: boolean
  exempt_lan: boolean
  whitelist_ips: string[]
  force_cn_ips: string[]
  custom_scan_keywords: string[]
}

interface PostBrief {
  id: number
  slug: string
  title: string
  type: string
  categories: string[]
  tags: string[]
  published_at: string
}

interface TermItem {
  id: number
  name: string
  slug: string
  type: string
}

interface ScanHit {
  id: number
  slug: string
  title: string
  level: string
  categories: string[]
  keywords: string[]
  hidden: boolean
}

interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone?: () => void
}
declare const Fanke: FankeBridge

function invokeHook(hook: string, payload: Record<string, any> = {}): Promise<any> {
  return Fanke.callHook(hook, payload)
}

function toast(message: string, ok = true) {
  try {
    Fanke.emit('toast', { message, ok })
  } catch {
    // 忽略宿主未就绪
  }
}

window.addEventListener('message', (ev: MessageEvent) => {
  const d = ev.data
  if (!d || typeof d !== 'object') return
  if (d.theme === 'dark' || d.theme === 'light') {
    document.documentElement.setAttribute('data-theme', d.theme)
  }
})

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T

let stateConfig: ICPConfig | null = null
let allPosts: PostBrief[] = []
let allCategories: TermItem[] = []
let allTags: TermItem[] = []
let selectedPostIds = new Set<number>()
let selectedCats = new Set<string>()
let selectedTags = new Set<string>()

function splitLines(raw: string): string[] {
  return raw
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function regionLabel(region: string): string {
  switch (region) {
    case 'cn': return '中国大陆'
    case 'overseas': return '非中国大陆（海外/港澳台）'
    case 'lan': return '内网 / 局域网'
    default: return '未知'
  }
}

function renderChips(containerId: string, items: TermItem[], selected: Set<string>) {
  const box = $(containerId)
  box.innerHTML = ''
  if (!items.length) {
    box.innerHTML = '<span class="muted">暂无条目</span>'
    return
  }
  for (const item of items) {
    const btn = document.createElement('span')
    btn.className = 'chip' + (selected.has(item.slug) ? ' active' : '')
    btn.textContent = `${item.name} (${item.slug})`
    btn.onclick = () => {
      if (selected.has(item.slug)) selected.delete(item.slug)
      else selected.add(item.slug)
      btn.classList.toggle('active', selected.has(item.slug))
    }
    box.appendChild(btn)
  }
}

function renderPosts(keyword = '') {
  const box = $('postList')
  const kw = keyword.trim().toLowerCase()
  const list = kw
    ? allPosts.filter((p) => p.title.toLowerCase().includes(kw) || p.slug.toLowerCase().includes(kw))
    : allPosts
  $('hiddenPostCount').textContent = String(selectedPostIds.size)
  box.innerHTML = ''
  if (!list.length) {
    box.innerHTML = '<div class="post-row muted">没有匹配的文章</div>'
    return
  }
  for (const p of list) {
    const row = document.createElement('label')
    row.className = 'post-row'
    const cb = document.createElement('input')
    cb.type = 'checkbox'
    cb.checked = selectedPostIds.has(p.id)
    cb.onchange = () => {
      if (cb.checked) selectedPostIds.add(p.id)
      else selectedPostIds.delete(p.id)
      $('hiddenPostCount').textContent = String(selectedPostIds.size)
    }
    const title = document.createElement('span')
    title.textContent = `#${p.id} ${p.title}`
    const meta = document.createElement('span')
    meta.className = 'post-meta'
    meta.textContent = `${p.published_at}${p.type === 'page' ? ' · 页面' : ''}`
    row.append(cb, title, meta)
    box.appendChild(row)
  }
}

function applyConfigToForm(cfg: ICPConfig) {
  stateConfig = cfg
  $<HTMLInputElement>('cfgEnabled').checked = !!cfg.enabled
  $<HTMLInputElement>('cfgStrictMode').checked = !!cfg.strict_mode
  $<HTMLInputElement>('cfgDisableComments').checked = !!cfg.disable_comments_cn
  $<HTMLInputElement>('cfgHideExistingComments').checked = !!cfg.hide_existing_comments_cn
  $<HTMLInputElement>('cfgHideDonate').checked = !!cfg.hide_donate_cn
  $<HTMLInputElement>('cfgDisableSearch').checked = !!cfg.disable_search_cn
  $<HTMLInputElement>('cfgFilterSitemap').checked = !!cfg.filter_sitemap_cn
  $<HTMLSelectElement>('cfgHiddenAction').value = cfg.hidden_post_action === 'notice' ? 'notice' : '404'
  $<HTMLInputElement>('cfgCommentText').value = cfg.comment_disabled_text || ''
  $<HTMLInputElement>('cfgHiddenNotice').value = cfg.hidden_notice_text || ''
  $<HTMLInputElement>('cfgExemptAdmin').checked = !!cfg.exempt_admin
  $<HTMLInputElement>('cfgExemptLAN').checked = !!cfg.exempt_lan
  $<HTMLTextAreaElement>('cfgWhitelistIPs').value = (cfg.whitelist_ips || []).join('\n')
  $<HTMLTextAreaElement>('cfgForceCNIPs').value = (cfg.force_cn_ips || []).join('\n')
  $<HTMLTextAreaElement>('cfgCustomKeywords').value = (cfg.custom_scan_keywords || []).join('\n')

  selectedPostIds = new Set(cfg.hidden_post_ids || [])
  selectedCats = new Set(cfg.hidden_categories || [])
  selectedTags = new Set(cfg.hidden_tags || [])
  renderChips('catChips', allCategories, selectedCats)
  renderChips('tagChips', allTags, selectedTags)
  renderPosts($<HTMLInputElement>('postFilterInput').value)
  syncPresetHighlight(cfg)
}

function syncPresetHighlight(cfg: ICPConfig) {
  const mode = !cfg.enabled ? 'off' : (cfg.strict_mode ? 'strict' : 'normal')
  $('presetStrict').classList.toggle('active', mode === 'strict')
  $('presetNormal').classList.toggle('active', mode === 'normal')
  $('presetOff').classList.toggle('active', mode === 'off')
}

async function applyPreset(mode: 'strict' | 'normal' | 'off') {
  if (mode === 'strict') {
    $<HTMLInputElement>('cfgEnabled').checked = true
    $<HTMLInputElement>('cfgStrictMode').checked = true
    $<HTMLInputElement>('cfgDisableComments').checked = true
    $<HTMLInputElement>('cfgHideExistingComments').checked = true
    $<HTMLInputElement>('cfgHideDonate').checked = true
    $<HTMLInputElement>('cfgDisableSearch').checked = true
    $<HTMLInputElement>('cfgFilterSitemap').checked = true
  } else if (mode === 'normal') {
    $<HTMLInputElement>('cfgEnabled').checked = true
    $<HTMLInputElement>('cfgStrictMode').checked = false
    $<HTMLInputElement>('cfgDisableComments').checked = true
    $<HTMLInputElement>('cfgHideExistingComments').checked = false
    $<HTMLInputElement>('cfgHideDonate').checked = true
    $<HTMLInputElement>('cfgDisableSearch').checked = false
    $<HTMLInputElement>('cfgFilterSitemap').checked = true
  } else {
    $<HTMLInputElement>('cfgEnabled').checked = false
    $<HTMLInputElement>('cfgStrictMode').checked = false
  }
  await saveConfig()
}

function collectConfigFromForm(): ICPConfig {
  return {
    enabled: $<HTMLInputElement>('cfgEnabled').checked,
    strict_mode: $<HTMLInputElement>('cfgStrictMode').checked,
    disable_comments_cn: $<HTMLInputElement>('cfgDisableComments').checked,
    hide_existing_comments_cn: $<HTMLInputElement>('cfgHideExistingComments').checked,
    hide_donate_cn: $<HTMLInputElement>('cfgHideDonate').checked,
    disable_search_cn: $<HTMLInputElement>('cfgDisableSearch').checked,
    filter_sitemap_cn: $<HTMLInputElement>('cfgFilterSitemap').checked,
    hidden_post_ids: Array.from(selectedPostIds),
    hidden_categories: Array.from(selectedCats),
    hidden_tags: Array.from(selectedTags),
    hidden_post_action: $<HTMLSelectElement>('cfgHiddenAction').value || '404',
    hidden_notice_text: $<HTMLInputElement>('cfgHiddenNotice').value.trim(),
    comment_disabled_text: $<HTMLInputElement>('cfgCommentText').value.trim(),
    exempt_admin: $<HTMLInputElement>('cfgExemptAdmin').checked,
    exempt_lan: $<HTMLInputElement>('cfgExemptLAN').checked,
    whitelist_ips: splitLines($<HTMLTextAreaElement>('cfgWhitelistIPs').value),
    force_cn_ips: splitLines($<HTMLTextAreaElement>('cfgForceCNIPs').value),
    custom_scan_keywords: splitLines($<HTMLTextAreaElement>('cfgCustomKeywords').value),
  }
}

async function loadAll() {
  try {
    const data = await invokeHook('icp.manage', { action: 'get' })
    const cur = data.current_visitor || {}
    $('curIp').textContent = cur.ip || '未知'
    $('curRegion').textContent = regionLabel(cur.region || 'unknown')
    $('curRestrict').textContent = cur.restrict
      ? '受限（命中境内/严查策略）'
      : (cur.exempt ? `已豁免（${cur.exempt_reason || '白名单'}）` : '不受限')
    $('cnRangeCount').textContent = `${data.cn_range_count || 0} 段`

    const banner = $('beianBanner')
    if (data.site_icp_enabled && (data.site_icp_number || data.site_psb_number)) {
      banner.className = 'banner ok'
      const parts = [data.site_icp_number, data.site_psb_number].filter(Boolean).join(' · ')
      banner.textContent = `页脚备案开关已开启：${parts}（可在「后台 → 设置 → 站点信息」随时修改或关闭）`
    } else {
      banner.className = 'banner'
      banner.textContent = '提示：站点页脚备案开关目前未开启或未填写备案号。备案号下发后，可在「后台 → 设置 → 站点信息」一键开启并填入。'
    }

    allPosts = Array.isArray(data.posts) ? data.posts : []
    allCategories = Array.isArray(data.categories) ? data.categories : []
    allTags = Array.isArray(data.tags) ? data.tags : []
    applyConfigToForm(data.config)
  } catch (e: any) {
    toast('加载备案合规配置失败: ' + (e?.message || e), false)
  }
}

async function saveConfig() {
  const btn = $<HTMLButtonElement>('btnSave')
  btn.disabled = true
  $('saveMsg').textContent = '保存中…'
  try {
    const cfg = collectConfigFromForm()
    const res = await invokeHook('icp.manage', { action: 'save', config: cfg })
    if (res?.config) applyConfigToForm(res.config)
    $('saveMsg').textContent = '已保存并实时生效'
    toast('备案合规配置已保存', true)
  } catch (e: any) {
    $('saveMsg').textContent = '保存失败: ' + (e?.message || e)
    toast('保存失败: ' + (e?.message || e), false)
  } finally {
    btn.disabled = false
  }
}

async function testIP() {
  const ip = $<HTMLInputElement>('testIpInput').value.trim()
  const out = $('testIpResult')
  if (!ip) {
    out.textContent = '请输入要测试的 IP 地址'
    return
  }
  const btn = $<HTMLButtonElement>('btnTestIp')
  btn.disabled = true
  out.textContent = '判定中…'
  try {
    const res = await invokeHook('icp.manage', { action: 'test_ip', test_ip: ip })
    const r = res.result || {}
    const effects: string[] = []
    if (res.disable_comments) effects.push('禁用评论')
    if (res.hide_donate) effects.push('隐藏赞赏')
    if (res.disable_search) effects.push('隐藏搜索')
    if (r.restrict && res.hidden_post_count > 0) effects.push(`隐藏 ${res.hidden_post_count} 篇文章`)
    out.textContent = `判定：${regionLabel(r.region)} ｜ ${r.restrict ? '触发限制：' + (effects.join('、') || '已命中但未勾选具体项') : (r.exempt ? '已豁免（' + r.exempt_reason + '）' : '正常放行')}`
  } catch (e: any) {
    out.textContent = '测试失败: ' + (e?.message || e)
  } finally {
    btn.disabled = false
  }
}

async function scanPosts() {
  const btn = $<HTMLButtonElement>('btnScanPosts')
  const summary = $('scanSummary')
  const box = $('scanResults')
  btn.disabled = true
  summary.textContent = '正在扫描全站已发布文章…'
  box.innerHTML = ''
  try {
    const res = await invokeHook('icp.manage', { action: 'scan_posts' })
    const hits: ScanHit[] = Array.isArray(res.hits) ? res.hits : []
    summary.textContent = `已扫描 ${res.total_scanned || 0} 篇文章，命中 ${hits.length} 篇需关注内容`
    if (!hits.length) {
      box.innerHTML = '<p class="muted" style="margin-top:10px">太好了，当前已发布文章未命中常见备案敏感词。</p>'
      return
    }
    for (const h of hits) {
      const div = document.createElement('div')
      div.className = 'scan-item'
      const left = document.createElement('div')
      const badge = document.createElement('span')
      badge.className = 'badge ' + (h.level === 'high' ? 'high' : 'medium')
      badge.textContent = h.level === 'high' ? '高风险' : '需关注'
      const title = document.createElement('strong')
      title.textContent = `#${h.id} ${h.title}`
      const kwLine = document.createElement('div')
      kwLine.className = 'muted'
      kwLine.style.marginTop = '3px'
      kwLine.textContent = `维度：${(h.categories || []).join(' / ')} ｜ 命中词：${(h.keywords || []).slice(0, 8).join('、')}`
      left.append(badge, title, kwLine)

      const act = document.createElement('button')
      act.type = 'button'
      act.className = 'sm'
      const updateBtn = () => {
        const isHidden = selectedPostIds.has(h.id)
        act.textContent = isHidden ? '已在隐藏列表' : '加入境内隐藏'
        act.disabled = isHidden
      }
      updateBtn()
      act.onclick = async () => {
        selectedPostIds.add(h.id)
        renderPosts($<HTMLInputElement>('postFilterInput').value)
        updateBtn()
        await saveConfig()
      }
      div.append(left, act)
      box.appendChild(div)
    }
  } catch (e: any) {
    summary.textContent = '扫描失败: ' + (e?.message || e)
  } finally {
    btn.disabled = false
  }
}

$('btnSave').addEventListener('click', () => { void saveConfig() })
$('btnSaveAdv')?.addEventListener('click', () => { void saveConfig() })
$('presetStrict').addEventListener('click', () => { void applyPreset('strict') })
$('presetNormal').addEventListener('click', () => { void applyPreset('normal') })
$('presetOff').addEventListener('click', () => { void applyPreset('off') })
$('btnTestIp').addEventListener('click', () => { void testIP() })
$('btnScanPosts').addEventListener('click', () => { void scanPosts() })
$('postFilterInput').addEventListener('input', (ev) => {
  renderPosts((ev.target as HTMLInputElement).value)
})

// ==================== 编辑器侧边合规检查面板（?panel=1） ====================
const isPanelMode = new URLSearchParams(location.search).get('panel') === '1'
const targetOrigin = location.origin && location.origin !== 'null' ? location.origin : '*'

interface ContentHit {
  field: 'title' | 'summary' | 'content' | 'block'
  block_id?: string
  keyword: string
  category: string
  level: string
  snippet: string
  count: number
}

interface AISuggestionItem {
  field: string
  from: string
  to: string
  reason: string
  mode?: 'rewrite' | 'overseas'
}

const editorState: {
  title: string
  summary: string
  content: string
  selection: string
  post_id: number | null
  editor_mode: 'richtext' | 'builder'
  page_blocks: any
} = {
  title: '',
  summary: '',
  content: '',
  selection: '',
  post_id: null,
  editor_mode: 'richtext',
  page_blocks: null,
}

let panelHits: ContentHit[] = []
let panelAiSuggestions: AISuggestionItem[] = []
let panelAppliedCount = 0
let panelAutoChecked = false
let prevTitleSnapshot: string | null = null
let prevSummarySnapshot: string | null = null

function postToHost(msg: Record<string, any>) {
  window.parent.postMessage(msg, targetOrigin)
}

function escapeHtmlStr(s: string): string {
  return String(s || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function fieldLabel(f: string): string {
  switch (f) {
    case 'title': return '标题'
    case 'summary': return '摘要'
    case 'block': return '页面模块'
    default: return '正文'
  }
}

function highlightSnippetHtml(snippet: string, keyword: string): string {
  const safe = escapeHtmlStr(snippet)
  const kw = escapeHtmlStr(keyword)
  if (!kw) return safe
  try {
    const re = new RegExp(kw.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi')
    return safe.replace(re, (m) => `<mark>${m}</mark>`)
  } catch {
    return safe
  }
}

function updateUndoBtn() {
  const btn = $<HTMLButtonElement>('btnPanelUndo')
  if (btn) btn.disabled = panelAppliedCount <= 0
}

function renderPanelHits(hits: ContentHit[], protectedBlocks: number) {
  panelHits = hits
  $('panelProtected').textContent = `仅境外区块：${protectedBlocks}`
  const status = $('panelStatus')
  const box = $('panelHits')
  box.innerHTML = ''

  if (!hits.length) {
    status.className = 'banner ok'
    status.textContent = protectedBlocks > 0
      ? `✅ 未发现裸露的备案敏感词（已有 ${protectedBlocks} 处仅境外可见区块受保护）。`
      : '✅ 未发现常见备案风险词，当前内容合规状态良好。'
    box.innerHTML = '<span class="muted">暂无风险命中项。</span>'
    postToHost({ type: 'fanke:editor:clear-highlight' })
    return
  }

  const highCnt = hits.filter((h) => h.level === 'high').length
  status.className = 'banner'
  status.textContent = `⚠️ 共发现 ${hits.length} 处风险词（高风险 ${highCnt} 处），已在编辑器中标红。可点击下方定位、包裹为仅境外可见，或调用 AI 生成修改建议。`

  for (const h of hits) {
    const card = document.createElement('div')
    card.className = 'hit-card'

    const head = document.createElement('div')
    head.className = 'hit-head'
    const left = document.createElement('div')
    left.innerHTML = `<span class="badge ${h.level === 'high' ? 'high' : 'medium'}">${h.level === 'high' ? '高风险' : '需关注'}</span>`
      + `<strong>${escapeHtmlStr(h.keyword)}</strong> `
      + `<span class="tag-pill">${fieldLabel(h.field)}${h.count > 1 ? ` ×${h.count}` : ''}</span> `
      + `<span class="muted">${escapeHtmlStr(h.category)}</span>`

    const actions = document.createElement('div')
    actions.style.display = 'flex'
    actions.style.gap = '6px'

    const btnLocate = document.createElement('button')
    btnLocate.type = 'button'
    btnLocate.className = 'sm'
    btnLocate.textContent = '定位'
    btnLocate.onclick = () => {
      postToHost({ type: 'fanke:editor:locate', payload: { term: h.keyword, block_id: h.block_id } })
    }

    const btnWrap = document.createElement('button')
    btnWrap.type = 'button'
    btnWrap.className = 'sm'
    btnWrap.textContent = '🌐 仅境外可见'
    btnWrap.title = '用 <icp-overseas> 包裹该风险内容，对境内 IP 自动隐藏'
    btnWrap.onclick = () => {
      panelAppliedCount++
      updateUndoBtn()
      postToHost({ type: 'fanke:editor:wrap-overseas', payload: { term: h.keyword, block_id: h.block_id } })
      setTimeout(() => { void runPanelCheck() }, 350)
    }

    actions.append(btnLocate)
    if (h.field === 'content' || h.field === 'block') actions.append(btnWrap)
    head.append(left, actions)

    const snip = document.createElement('div')
    snip.className = 'hit-snippet'
    snip.innerHTML = highlightSnippetHtml(h.snippet, h.keyword)

    card.append(head, snip)
    box.appendChild(card)
  }
}

async function runPanelCheck() {
  const btn = $<HTMLButtonElement>('btnPanelCheck')
  btn.disabled = true
  $('panelStatus').className = 'banner'
  $('panelStatus').textContent = '正在扫描当前文章内容…'
  try {
    const res = await invokeHook('icp.manage', {
      action: 'check_content',
      title: editorState.title,
      summary: editorState.summary,
      content: editorState.content,
      page_blocks: editorState.editor_mode === 'builder' ? editorState.page_blocks : null,
    })
    const hits: ContentHit[] = Array.isArray(res.hits) ? res.hits : []
    const matchedKeywords: string[] = Array.isArray(res.matched_keywords) ? res.matched_keywords : []
    const blockIds = Array.from(new Set(hits.map((h) => h.block_id).filter(Boolean) as string[]))
    renderPanelHits(hits, Number(res.protected_blocks || 0))
    if (matchedKeywords.length || blockIds.length) {
      postToHost({
        type: 'fanke:editor:highlight',
        payload: { terms: matchedKeywords, block_ids: blockIds },
      })
    }
  } catch (e: any) {
    $('panelStatus').className = 'banner'
    $('panelStatus').textContent = '检查失败：' + (e?.message || e)
    toast('合规检查失败：' + (e?.message || e), false)
  } finally {
    btn.disabled = false
  }
}

function parseAIJsonSuggestions(raw: string): AISuggestionItem[] {
  const text = String(raw || '').trim()
  const fenced = text.match(/```(?:json)?\s*([\s\S]*?)```/i)
  const candidate = fenced ? fenced[1].trim() : text
  const start = candidate.indexOf('{')
  const arrStart = candidate.indexOf('[')
  let slice = candidate
  if (arrStart >= 0 && (start < 0 || arrStart < start)) {
    const end = candidate.lastIndexOf(']')
    if (end > arrStart) slice = candidate.slice(arrStart, end + 1)
  } else if (start >= 0) {
    const end = candidate.lastIndexOf('}')
    if (end > start) slice = candidate.slice(start, end + 1)
  }
  const parsed = JSON.parse(slice)
  const arr = Array.isArray(parsed) ? parsed : (Array.isArray(parsed?.items) ? parsed.items : [])
  return arr
    .filter((x: any) => x && typeof x.from === 'string' && typeof x.to === 'string' && x.from.trim() && x.from !== x.to)
    .map((x: any) => ({
      field: String(x.field || 'content'),
      from: String(x.from),
      to: String(x.to),
      reason: String(x.reason || '替换为更符合个人备案规范的表达'),
      mode: x.mode === 'overseas' ? 'overseas' : 'rewrite',
    }))
}

function applyOneSuggestion(item: AISuggestionItem) {
  panelAppliedCount++
  updateUndoBtn()
  if (item.field === 'title') {
    prevTitleSnapshot = editorState.title
    const nextTitle = editorState.title.includes(item.from)
      ? editorState.title.split(item.from).join(item.to)
      : item.to
    postToHost({ type: 'fanke:editor:apply', payload: { title: nextTitle } })
  } else if (item.field === 'summary') {
    prevSummarySnapshot = editorState.summary
    const nextSummary = editorState.summary.includes(item.from)
      ? editorState.summary.split(item.from).join(item.to)
      : item.to
    postToHost({ type: 'fanke:editor:apply', payload: { summary: nextSummary } })
  } else {
    postToHost({
      type: 'fanke:editor:apply',
      payload: { replace_pairs: [{ from: item.from, to: item.to }] },
    })
  }
  setTimeout(() => { void runPanelCheck() }, 350)
}

function renderPanelAISuggestions(items: AISuggestionItem[]) {
  panelAiSuggestions = items
  const body = $('panelAiBody')
  const btnAll = $<HTMLButtonElement>('btnPanelApplyAll')
  body.innerHTML = ''
  if (!items.length) {
    btnAll.classList.add('hidden')
    body.innerHTML = '<span class="muted">AI 未返回可应用的改写片段，可重试或直接手动使用「仅境外可见」标签包裹。</span>'
    return
  }
  btnAll.classList.remove('hidden')
  for (const item of items) {
    const card = document.createElement('div')
    card.className = 'ai-diff'

    const head = document.createElement('div')
    head.className = 'hit-head'
    head.innerHTML = `<div><span class="tag-pill">${fieldLabel(item.field)}</span> `
      + `<span class="tag-pill">${item.mode === 'overseas' ? '🌐 仅境外包裹' : '✏️ 合规改写'}</span> `
      + `<span class="muted">${escapeHtmlStr(item.reason)}</span></div>`

    const btnApply = document.createElement('button')
    btnApply.type = 'button'
    btnApply.className = 'sm primary'
    btnApply.textContent = '一键应用'
    btnApply.onclick = () => {
      applyOneSuggestion(item)
      btnApply.textContent = '已应用'
      btnApply.disabled = true
    }
    head.appendChild(btnApply)

    const oldDiv = document.createElement('div')
    oldDiv.className = 'diff-old'
    oldDiv.textContent = item.from

    const newDiv = document.createElement('div')
    newDiv.className = 'diff-new'
    newDiv.textContent = item.to

    card.append(head, oldDiv, newDiv)
    body.appendChild(card)
  }
}

async function runPanelAISuggest() {
  if (!panelHits.length) {
    await runPanelCheck()
    if (!panelHits.length) {
      toast('当前没有命中风险词，无需 AI 改写', true)
      return
    }
  }
  const btn = $<HTMLButtonElement>('btnPanelAI')
  const body = $('panelAiBody')
  btn.disabled = true
  body.innerHTML = '<span class="muted">正在调用 AI 分析风险片段并生成合规改写建议…</span>'
  try {
    const hitLines = panelHits.slice(0, 15).map((h, i) =>
      `${i + 1}. [${h.field}] 风险词="${h.keyword}"(${h.category}) 上下文：${h.snippet}`,
    ).join('\n')
    const plainContent = editorState.editor_mode === 'builder'
      ? JSON.stringify(editorState.page_blocks || {}).slice(0, 6000)
      : editorState.content.slice(0, 8000)

    const resp = await invokeHook('ai.chat', {
      temperature: 0.3,
      max_tokens: 2000,
      messages: [
        {
          role: 'system',
          content: '你是中国大陆个人备案博客的合规编辑助手。请针对检出的敏感/风险词，提出自然、克制、符合个人技术博客语气的修改方案。'
            + '规则：1) 严格输出纯 JSON 对象，格式为 {"items":[{"field":"title|summary|content|block","from":"原文中精确存在的原句或原片段","to":"改写后的合规文本，或用 <icp-overseas>原文</icp-overseas> 包裹","reason":"简短说明","mode":"rewrite|overseas"}]}；'
            + '2) from 必须是原文中逐字精确出现的子串（不要编造，不要截断 HTML 标签）；'
            + '3) 优先将翻墙/代理/敏感词改写为中性的网络技术/Linux/自建服务表达；若某段技术内容确实需要保留给海外读者，可用 mode="overseas" 并把 to 写成 <icp-overseas>原片段</icp-overseas>。',
        },
        {
          role: 'user',
          content: `文章标题：${editorState.title}\n文章摘要：${editorState.summary}\n\n检出的风险项：\n${hitLines}\n\n原文节选：\n${plainContent}`,
        },
      ],
    })
    const content = resp?.content || ''
    const items = parseAIJsonSuggestions(content)
    renderPanelAISuggestions(items)
  } catch (e: any) {
    body.innerHTML = `<span class="muted">AI 生成建议失败：${escapeHtmlStr(e?.message || String(e))}（请确认后台「AI 设置」已配置可用模型）</span>`
    toast('AI 建议生成失败：' + (e?.message || e), false)
  } finally {
    btn.disabled = false
  }
}

if (isPanelMode) {
  $('settingsView').classList.add('hidden')
  $('panelView').classList.remove('hidden')

  window.addEventListener('message', (ev: MessageEvent) => {
    const d = ev.data
    if (!d || typeof d !== 'object') return
    if (d.type === 'fanke:editor:content' && d.payload) {
      editorState.title = String(d.payload.title || '')
      editorState.summary = String(d.payload.summary || '')
      editorState.content = String(d.payload.content || '')
      editorState.selection = String(d.payload.selection || '')
      editorState.post_id = d.payload.post_id ?? null
      editorState.editor_mode = d.payload.editor_mode === 'builder' ? 'builder' : 'richtext'
      editorState.page_blocks = d.payload.page_blocks ?? null
      if (!panelAutoChecked && (editorState.title || editorState.content || editorState.page_blocks)) {
        panelAutoChecked = true
        void runPanelCheck()
      }
    }
  })

  $('btnPanelCheck').addEventListener('click', () => { void runPanelCheck() })
  $('btnPanelAI').addEventListener('click', () => { void runPanelAISuggest() })
  $('btnPanelWrap').addEventListener('click', () => {
    panelAppliedCount++
    updateUndoBtn()
    postToHost({ type: 'fanke:editor:wrap-overseas', payload: {} })
  })
  $('btnPanelClear').addEventListener('click', () => {
    postToHost({ type: 'fanke:editor:clear-highlight' })
  })
  $('btnPanelUndo').addEventListener('click', () => {
    if (prevTitleSnapshot !== null || prevSummarySnapshot !== null) {
      const payload: Record<string, any> = { allow_empty: true }
      if (prevTitleSnapshot !== null) {
        payload.title = prevTitleSnapshot
        prevTitleSnapshot = null
      }
      if (prevSummarySnapshot !== null) {
        payload.summary = prevSummarySnapshot
        prevSummarySnapshot = null
      }
      postToHost({ type: 'fanke:editor:apply', payload })
    }
    postToHost({ type: 'fanke:editor:undo' })
    panelAppliedCount = Math.max(0, panelAppliedCount - 1)
    updateUndoBtn()
    setTimeout(() => { void runPanelCheck() }, 350)
  })
  $('btnPanelApplyAll').addEventListener('click', () => {
    if (!panelAiSuggestions.length) return
    panelAppliedCount++
    updateUndoBtn()
    const pairs: Array<{ from: string; to: string }> = []
    let nextTitle: string | undefined
    let nextSummary: string | undefined
    for (const item of panelAiSuggestions) {
      if (item.field === 'title') {
        prevTitleSnapshot = editorState.title
        nextTitle = (nextTitle ?? editorState.title).split(item.from).join(item.to)
      } else if (item.field === 'summary') {
        prevSummarySnapshot = editorState.summary
        nextSummary = (nextSummary ?? editorState.summary).split(item.from).join(item.to)
      } else {
        pairs.push({ from: item.from, to: item.to })
      }
    }
    const payload: Record<string, any> = {}
    if (nextTitle !== undefined) payload.title = nextTitle
    if (nextSummary !== undefined) payload.summary = nextSummary
    if (pairs.length) payload.replace_pairs = pairs
    postToHost({ type: 'fanke:editor:apply', payload })
    setTimeout(() => { void runPanelCheck() }, 400)
  })
} else {
  void loadAll()
}
