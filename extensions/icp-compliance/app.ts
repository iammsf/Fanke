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

void loadAll()
