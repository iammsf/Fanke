interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone: () => void
  isInit?: boolean
}
declare const Fanke: FankeBridge

const isPanel = new URLSearchParams(location.search).get('panel') === '1'
let editorState: { title: string; summary: string; content: string; post_id: number | null } = {
  title: '',
  summary: '',
  content: '',
  post_id: null
}

function $(id: string): any {
  return document.getElementById(id)
}

function showToast(msg: string, ok = true) {
  try {
    Fanke.emit('toast', { message: msg, ok })
  } catch {}
  if (isPanel) return
  const el = $('toast')
  if (!el) return
  el.textContent = msg
  el.className = 'toast show ' + (ok ? 'ok' : 'error')
  setTimeout(() => el.classList.remove('show'), 4500)
}

function esc(s: string): string {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function fmtTime(iso?: string): string {
  if (!iso) return ''
  try {
    const d = new Date(iso)
    if (isNaN(d.getTime())) return iso
    return d.toLocaleString('zh-CN', { hour12: false })
  } catch {
    return iso
  }
}

// ==================== Strip Tags 通用逻辑 ====================
let stripTags: string[] = ['icp-overseas']
let biliStripTags: string[] = ['icp-overseas']
let defaultStripTags: string[] = ['icp-overseas']
let registeredTags: string[] = []
const TAG_NAME_RE = /^[a-z][a-z0-9-]{0,47}$/

function normalizeTagName(raw: string): string {
  const t = String(raw || '')
    .trim()
    .replace(/^<\/?/, '')
    .replace(/\/?>$/, '')
    .trim()
    .toLowerCase()
  if (!t || t.endsWith('-') || !TAG_NAME_RE.test(t)) return ''
  return t
}

function renderTagChips(listEl: HTMLElement | null, tags: string[], onRemove: (t: string) => void) {
  if (!listEl) return
  if (!tags.length) {
    listEl.innerHTML = '<span class="hint">当前为空（仅保留内置安全过滤）</span>'
    return
  }
  listEl.innerHTML = tags
    .map(
      (t) =>
        `<span class="tag-chip">&lt;${esc(t)}&gt;<button type="button" data-remove-tag="${esc(t)}" title="移除">×</button></span>`
    )
    .join('')
  listEl.querySelectorAll('button[data-remove-tag]').forEach((btn: HTMLButtonElement) => {
    btn.addEventListener('click', () => {
      onRemove(btn.getAttribute('data-remove-tag') || '')
    })
  })
}

function renderStripTags() {
  renderTagChips($('stripTagsList'), stripTags, (target) => {
    stripTags = stripTags.filter((x) => x !== target)
    renderStripTags()
  })
  const wrap = $('registeredTagsWrap')
  const bar = $('registeredTagsBar')
  if (wrap && bar) {
    const avail = registeredTags.filter((t) => !stripTags.includes(t))
    if (!avail.length) {
      wrap.classList.add('hidden')
      bar.innerHTML = ''
    } else {
      wrap.classList.remove('hidden')
      bar.innerHTML = avail
        .map((t) => `<button type="button" class="tag-chip suggest" data-add-tag="${esc(t)}">+ &lt;${esc(t)}&gt;</button>`)
        .join('')
      bar.querySelectorAll('button[data-add-tag]').forEach((btn: HTMLButtonElement) => {
        btn.addEventListener('click', () => {
          const target = normalizeTagName(btn.getAttribute('data-add-tag') || '')
          if (target && !stripTags.includes(target) && stripTags.length < 64) {
            stripTags.push(target)
            renderStripTags()
          }
        })
      })
    }
  }
}

function renderBiliStripTags() {
  renderTagChips($('biliStripTagsList'), biliStripTags, (target) => {
    biliStripTags = biliStripTags.filter((x) => x !== target)
    renderBiliStripTags()
  })
}

function addTagsFromInput(inputId: string, list: string[], render: () => void, silent = false) {
  const input = $(inputId) as HTMLInputElement | null
  if (!input) return
  const raw = input.value.trim()
  if (!raw) return
  const parts = raw.split(/[,，\s;；]+/).filter(Boolean)
  const invalid: string[] = []
  let added = 0
  for (const part of parts) {
    const tag = normalizeTagName(part)
    if (!tag) {
      invalid.push(part)
      continue
    }
    if (!list.includes(tag) && list.length < 64) {
      list.push(tag)
      added++
    }
  }
  input.value = invalid.join(', ')
  if (added > 0) render()
  if (invalid.length && !silent) {
    showToast(`已忽略无效标签名：${invalid.join('、')}`, false)
  }
}

// ==================== 设置页：Tab 切换 ====================
let biliAuthCheckedOnTab = false
function switchSettingsTab(tab: 'wechat' | 'bili') {
  document.querySelectorAll('#settingsView .tab-btn[data-tab]').forEach((el) => {
    el.classList.toggle('active', el.getAttribute('data-tab') === tab)
  })
  $('tabWechat').classList.toggle('hidden', tab !== 'wechat')
  $('tabBili').classList.toggle('hidden', tab !== 'bili')
  if (tab === 'bili' && !biliAuthCheckedOnTab) {
    biliAuthCheckedOnTab = true
    void checkBiliAuth(true)
  }
}

// ==================== 设置页：微信公众号 ====================
async function loadWeChatSettings() {
  try {
    const res = await Fanke.callHook('wechat_mp.manage', { action: 'get' })
    const cfg = res?.config || {}
    $('appId').value = cfg.app_id || ''
    $('appSecret').value = ''
    $('secretHint').textContent = cfg.has_app_secret ? '已加密保存（留空保持不变）' : '尚未配置'
    $('apiBaseUrl').value = cfg.api_base_url || ''
    $('httpProxy').value = cfg.http_proxy || ''
    $('proxyHint').textContent = cfg.has_http_proxy ? '已配置代理（留空或保持掩码不变）' : '仅用于转发请求微信公众平台接口'
    $('defaultAuthor').value = cfg.default_author || ''
    $('defaultCoverUrl').value = cfg.default_cover_url || ''
    $('theme').value = cfg.theme || 'clean'
    $('autoSyncOnPublish').checked = !!cfg.auto_sync_on_publish
    $('appendSourceFooter').checked = cfg.append_source_footer !== false
    $('needOpenComment').checked = cfg.need_open_comment !== false
    $('onlyFansCanComment').checked = !!cfg.only_fans_can_comment
    defaultStripTags = Array.isArray(res?.default_strip_tags) && res.default_strip_tags.length
      ? [...res.default_strip_tags]
      : ['icp-overseas']
    registeredTags = Array.isArray(res?.registered_tags) ? [...res.registered_tags] : []
    stripTags = Array.isArray(cfg.strip_tags) ? [...cfg.strip_tags] : [...defaultStripTags]
    renderStripTags()
  } catch (e: any) {
    showToast('加载微信配置失败: ' + (e?.message || e), false)
  }
}

async function saveWeChatSettings() {
  addTagsFromInput('stripTagInput', stripTags, renderStripTags, true)
  const btn = $('btnSave')
  btn.disabled = true
  try {
    const payload: Record<string, any> = {
      action: 'save',
      app_id: $('appId').value.trim(),
      api_base_url: $('apiBaseUrl').value.trim(),
      default_author: $('defaultAuthor').value.trim(),
      default_cover_url: $('defaultCoverUrl').value.trim(),
      theme: $('theme').value,
      auto_sync_on_publish: $('autoSyncOnPublish').checked,
      append_source_footer: $('appendSourceFooter').checked,
      need_open_comment: $('needOpenComment').checked,
      only_fans_can_comment: $('onlyFansCanComment').checked,
      strip_tags: [...stripTags]
    }
    const sec = $('appSecret').value.trim()
    if (sec) payload.app_secret = sec
    const proxy = $('httpProxy').value.trim()
    if (proxy === '') payload.clear_http_proxy = true
    else if (!proxy.includes('***')) payload.http_proxy = proxy

    await Fanke.callHook('wechat_mp.manage', payload)
    showToast('微信公众号配置已保存', true)
    await loadWeChatSettings()
  } catch (e: any) {
    showToast('保存微信配置失败: ' + (e?.message || e), false)
  } finally {
    btn.disabled = false
  }
}

async function testWeChatConnection() {
  const btn = $('btnTest')
  const tip = $('testResult')
  btn.disabled = true
  tip.textContent = '正在连接微信接口…'
  tip.style.color = '#6b7280'
  try {
    const res = await Fanke.callHook('wechat_mp.manage', { action: 'test' })
    tip.textContent = res?.message || '连接成功'
    tip.style.color = '#047857'
    showToast('微信公众平台连通性测试通过', true)
  } catch (e: any) {
    const msg = e?.message || String(e)
    tip.textContent = msg
    tip.style.color = '#b91c1c'
    showToast(msg, false)
  } finally {
    btn.disabled = false
  }
}

// ==================== 设置页：B站图文 & 扫码登录 ====================
let qrPollTimer: any = null
let activeQRKey = ''

function stopBiliQrPoll() {
  if (qrPollTimer) {
    clearTimeout(qrPollTimer)
    qrPollTimer = null
  }
  activeQRKey = ''
}

function applyBiliLoginUI(cfg: any) {
  const loggedIn = !!cfg?.logged_in
  const authExpired = !!cfg?.auth_expired
  const badge = $('biliLoginBadge')
  const uname = $('biliUname')
  const meta = $('biliMeta')
  const avatar = $('biliAvatar') as HTMLImageElement
  const btnLogout = $('btnBiliLogout')
  const btnStart = $('btnBiliQrStart')

  if (loggedIn) {
    badge.className = 'badge bili-ok'
    badge.textContent = '已登录'
    uname.textContent = cfg.uname || 'B站账号已绑定'
    meta.textContent = cfg.mid ? `UID: ${cfg.mid} · 凭据已加密保存` : '凭据已服务端加密保存'
    meta.style.color = ''
    if (cfg.face) {
      avatar.src = cfg.face
      avatar.classList.remove('hidden')
    } else {
      avatar.classList.add('hidden')
    }
    btnLogout.classList.remove('hidden')
    btnStart.textContent = '重新扫码'
  } else if (authExpired) {
    badge.className = 'badge err'
    badge.textContent = '登录已失效'
    uname.textContent = cfg.uname ? `${cfg.uname}（需重登）` : 'B站登录已失效'
    meta.textContent = 'B站登录已失效，请重新扫码登录'
    meta.style.color = '#b91c1c'
    avatar.classList.add('hidden')
    btnLogout.classList.remove('hidden')
    btnStart.textContent = '重新扫码登录'
  } else {
    badge.className = 'badge idle'
    badge.textContent = '未登录'
    uname.textContent = '请先扫码登录 B站账号'
    meta.textContent = '登录后即可自动上传图片并推送到专栏草稿箱'
    meta.style.color = ''
    avatar.classList.add('hidden')
    btnLogout.classList.add('hidden')
    btnStart.textContent = '扫码登录'
  }
}

async function loadBiliSettings() {
  try {
    const res = await Fanke.callHook('bili_article.manage', { action: 'get' })
    const cfg = res?.config || {}
    const catSelect = $('biliCategory') as HTMLSelectElement
    if (Array.isArray(res?.categories) && res.categories.length) {
      catSelect.innerHTML = res.categories
        .map((c: any) => `<option value="${Number(c.id)}">${esc(c.name)} (${Number(c.id)})</option>`)
        .join('')
    }
    catSelect.value = String(cfg.category || 17)
    $('biliDefaultCoverUrl').value = cfg.default_cover_url || ''
    $('biliTableMode').value = cfg.table_mode || 'card'
    $('biliTableTheme').value = cfg.table_theme || 'dark'
    $('biliAppendFooter').checked = cfg.append_source_footer !== false
    $('biliOriginal').checked = cfg.original !== false
    $('biliAutoSync').checked = !!cfg.auto_sync_on_publish
    biliStripTags = Array.isArray(cfg.strip_tags) ? [...cfg.strip_tags] : [...defaultStripTags]
    renderBiliStripTags()
    applyBiliLoginUI(cfg)
  } catch (e: any) {
    showToast('加载 B站配置失败: ' + (e?.message || e), false)
  }
}

async function saveBiliSettings() {
  addTagsFromInput('biliStripTagInput', biliStripTags, renderBiliStripTags, true)
  const btn = $('btnBiliSave')
  const tip = $('biliSaveResult')
  btn.disabled = true
  try {
    const res = await Fanke.callHook('bili_article.manage', {
      action: 'save',
      category: Number($('biliCategory').value) || 17,
      default_cover_url: $('biliDefaultCoverUrl').value.trim(),
      table_mode: $('biliTableMode').value,
      table_theme: $('biliTableTheme').value,
      append_source_footer: $('biliAppendFooter').checked,
      original: $('biliOriginal').checked,
      auto_sync_on_publish: $('biliAutoSync').checked,
      strip_tags: [...biliStripTags]
    })
    applyBiliLoginUI(res?.config || {})
    tip.textContent = '已保存'
    tip.style.color = '#0369a1'
    showToast('B站图文配置已保存', true)
  } catch (e: any) {
    tip.textContent = e?.message || String(e)
    tip.style.color = '#b91c1c'
    showToast('保存 B站配置失败: ' + (e?.message || e), false)
  } finally {
    btn.disabled = false
  }
}

async function startBiliQrLogin() {
  stopBiliQrPoll()
  const box = $('biliQrBox')
  const statusEl = $('biliQrStatus')
  const imgEl = $('biliQrImg') as HTMLImageElement
  box.classList.remove('hidden')
  statusEl.textContent = '正在获取官方登录二维码…'
  statusEl.style.color = '#6b7280'
  try {
    const res = await Fanke.callHook('bili_article.manage', { action: 'qr_generate' })
    if (!res?.qr_data_url || !res?.qrcode_key) {
      throw new Error('未返回二维码数据')
    }
    imgEl.src = res.qr_data_url
    activeQRKey = res.qrcode_key
    statusEl.textContent = '等待手机 B站 App 扫码 (86101)'
    pollBiliQrStep(activeQRKey)
  } catch (e: any) {
    statusEl.textContent = '获取二维码失败：' + (e?.message || e)
    statusEl.style.color = '#b91c1c'
  }
}

async function pollBiliQrStep(key: string) {
  if (!key || key !== activeQRKey) return
  const statusEl = $('biliQrStatus')
  try {
    const res = await Fanke.callHook('bili_article.manage', { action: 'qr_poll', qrcode_key: key })
    if (key !== activeQRKey) return
    const code = Number(res?.code)
    if (code === 0) {
      stopBiliQrPoll()
      $('biliQrBox').classList.add('hidden')
      applyBiliLoginUI(res?.config || {})
      showToast('B站扫码登录成功！', true)
      return
    }
    if (code === 86101) {
      statusEl.textContent = '等待手机 B站 App 扫码 (86101)'
      statusEl.style.color = '#6b7280'
    } else if (code === 86090) {
      statusEl.textContent = '已扫码，请在手机上点击确认登录 (86090)'
      statusEl.style.color = '#0369a1'
    } else if (code === 86038) {
      stopBiliQrPoll()
      statusEl.textContent = '二维码已失效 (86038)，请点击「刷新二维码」重试'
      statusEl.style.color = '#b91c1c'
      return
    } else {
      statusEl.textContent = res?.message || `等待扫码状态 (${code})`
    }
    qrPollTimer = setTimeout(() => pollBiliQrStep(key), 2500)
  } catch (e: any) {
    if (key !== activeQRKey) return
    statusEl.textContent = '轮询异常，重试中… ' + (e?.message || '')
    qrPollTimer = setTimeout(() => pollBiliQrStep(key), 3000)
  }
}

async function checkBiliAuth(silent = false) {
  try {
    const res = await Fanke.callHook('bili_article.manage', { action: 'check_auth' })
    if (res?.config) applyBiliLoginUI(res.config)
    if (res?.auth_expired) {
      showToast('B站登录已失效，请重新扫码登录', false)
      return
    }
    if (!silent) {
      showToast(res?.message || (res?.logged_in ? '登录有效' : '未登录'), !!res?.logged_in)
    }
  } catch (e: any) {
    if (!silent) showToast('检查登录态失败: ' + (e?.message || e), false)
  }
}

async function logoutBili() {
  try {
    stopBiliQrPoll()
    $('biliQrBox').classList.add('hidden')
    const res = await Fanke.callHook('bili_article.manage', { action: 'logout' })
    applyBiliLoginUI(res?.config || { logged_in: false })
    showToast('已退出 B站登录', true)
  } catch (e: any) {
    showToast('退出失败: ' + (e?.message || e), false)
  }
}

// ==================== 多平台文章列表 & 批量/分平台路由 ====================
let cachedPosts: any[] = []
const selectedPostIDs = new Set<number>()
const rowTargets = new Map<number, { wechat: boolean; bili: boolean }>()

function updateSelectedCount() {
  $('selectedCountHint').textContent = `已选 ${selectedPostIDs.size} 篇`
  const allChk = $('checkAllPosts') as HTMLInputElement
  if (allChk) {
    allChk.checked = cachedPosts.length > 0 && selectedPostIDs.size === cachedPosts.length
  }
}

function getRowTarget(id: number): { wechat: boolean; bili: boolean } {
  let t = rowTargets.get(id)
  if (!t) {
    t = { wechat: true, bili: true }
    rowTargets.set(id, t)
  }
  return t
}

async function loadPostList() {
  const box = $('postList')
  try {
    const res = await Fanke.callHook('bili_article.manage', { action: 'list_posts', limit: 50 })
    cachedPosts = Array.isArray(res?.posts) ? res.posts : []
    if (!cachedPosts.length) {
      box.innerHTML = '<div class="hint">暂无已发布文章</div>'
      updateSelectedCount()
      return
    }
    box.innerHTML = cachedPosts.map((p: any) => {
      const id = Number(p.id)
      const wx = p.wechat_sync
      const bi = p.bili_sync
      const tgt = getRowTarget(id)

      let wxBadge = '<span class="badge idle">微信：未同步</span>'
      if (wx?.status === 'ok' && wx?.media_id) {
        wxBadge = `<span class="badge ok" title="${esc(wx.synced_at || '')}">微信：已推草稿</span>`
      } else if (wx?.status === 'error') {
        wxBadge = `<span class="badge err" title="${esc(wx.error || '')}">微信：失败</span>`
      }

      let biBadge = '<span class="badge idle">B站：未同步</span>'
      if (bi?.status === 'ok' && bi?.aid) {
        biBadge = `<span class="badge bili-ok" title="${esc(bi.synced_at || '')}">B站：aid ${Number(bi.aid)}</span>`
      } else if (bi?.status === 'error') {
        biBadge = `<span class="badge err" title="${esc(bi.error || '')}">B站：失败</span>`
      }

      return `
        <div class="post-row" data-post-id="${id}">
          <div class="post-left">
            <input type="checkbox" class="row-select" data-id="${id}" ${selectedPostIDs.has(id) ? 'checked' : ''} style="margin-top:4px;">
            <div class="post-meta">
              <div class="post-title">${esc(p.title)}</div>
              <div class="post-sub">${wxBadge}${biBadge}</div>
            </div>
          </div>
          <div class="post-route">
            <label class="check wx"><input type="checkbox" class="row-plat-wx" data-id="${id}" ${tgt.wechat ? 'checked' : ''}>微信</label>
            <label class="check bili"><input type="checkbox" class="row-plat-bili" data-id="${id}" ${tgt.bili ? 'checked' : ''}>B站</label>
            <button type="button" class="btn sm" data-row-push="${id}">推送此篇</button>
          </div>
        </div>
      `
    }).join('')

    box.querySelectorAll('.row-select').forEach((chk: HTMLInputElement) => {
      chk.addEventListener('change', () => {
        const id = Number(chk.getAttribute('data-id'))
        if (chk.checked) selectedPostIDs.add(id)
        else selectedPostIDs.delete(id)
        updateSelectedCount()
      })
    })
    box.querySelectorAll('.row-plat-wx').forEach((chk: HTMLInputElement) => {
      chk.addEventListener('change', () => {
        const id = Number(chk.getAttribute('data-id'))
        getRowTarget(id).wechat = chk.checked
      })
    })
    box.querySelectorAll('.row-plat-bili').forEach((chk: HTMLInputElement) => {
      chk.addEventListener('change', () => {
        const id = Number(chk.getAttribute('data-id'))
        getRowTarget(id).bili = chk.checked
      })
    })
    box.querySelectorAll('button[data-row-push]').forEach((btn: HTMLButtonElement) => {
      btn.addEventListener('click', async () => {
        const id = Number(btn.getAttribute('data-row-push'))
        const t = getRowTarget(id)
        const platforms: string[] = []
        if (t.wechat) platforms.push('wechat')
        if (t.bili) platforms.push('bili')
        if (!platforms.length) {
          showToast('请先为该文章勾选至少一个目标平台', false)
          return
        }
        await runBatchPush([{ post_id: id, platforms }], btn)
      })
    })
    updateSelectedCount()
  } catch (e: any) {
    box.innerHTML = `<div class="hint">加载文章列表失败：${esc(e?.message || e)}</div>`
  }
}

async function runBatchPush(items: Array<{ post_id: number; platforms: string[]; force_new?: boolean }>, triggerBtn?: HTMLButtonElement) {
  if (!items.length) {
    showToast('没有可推送的文章或平台', false)
    return
  }
  const reportBox = $('batchReport')
  const oldText = triggerBtn?.textContent || ''
  if (triggerBtn) {
    triggerBtn.disabled = true
    triggerBtn.textContent = '推送中…'
  }
  reportBox.classList.remove('hidden')
  reportBox.innerHTML = `<div>正在批量推送 ${items.length} 篇文章，请稍候…</div>`
  try {
    const res = await Fanke.callHook('bili_article.sync', { action: 'batch_sync', items })
    const results = Array.isArray(res?.results) ? res.results : []
    let okCount = 0
    let errCount = 0
    const lines = results.map((r: any) => {
      const parts: string[] = []
      if (r.wechat) {
        if (r.wechat.ok) {
          okCount++
          parts.push(`<span class="badge ok">微信成功</span>`)
        } else {
          errCount++
          parts.push(`<span class="badge err">微信失败：${esc(r.wechat.error || '未知错误')}</span>`)
        }
      }
      if (r.bili) {
        if (r.bili.ok) {
          okCount++
          const tag = r.bili.updated_existing ? '更新' : '新建'
          parts.push(`<span class="badge bili-ok">B站${tag} aid=${Number(r.bili.aid)}</span>`)
        } else {
          errCount++
          parts.push(`<span class="badge err">B站失败：${esc(r.bili.error || '未知错误')}</span>`)
        }
      }
      return `<div style="display:flex;flex-wrap:wrap;gap:6px 8px;align-items:center;"><strong>#${Number(r.post_id)} ${esc(r.title || '')}</strong>${parts.join('')}</div>`
    })
    reportBox.innerHTML = `<div style="font-weight:600;margin-bottom:4px;">批量推送完成：成功 ${okCount} 项，失败 ${errCount} 项</div>` + lines.join('')
    showToast(`批量推送完成（成功 ${okCount}，失败 ${errCount}）`, errCount === 0)
    await loadPostList()
    if (results.some((r: any) => String(r?.bili?.error || '').includes('登录已失效'))) {
      await loadBiliSettings()
    }
  } catch (e: any) {
    reportBox.innerHTML = `<div style="color:#b91c1c;">批量推送出错：${esc(e?.message || e)}</div>`
    showToast('批量推送失败: ' + (e?.message || e), false)
  } finally {
    if (triggerBtn) {
      triggerBtn.disabled = false
      triggerBtn.textContent = oldText
    }
  }
}

// ==================== 编辑器侧边栏模式 ====================
let previewTimer: any = null
let panelTarget: 'both' | 'wechat' | 'bili' = 'both'
let panelPreviewTab: 'wechat' | 'bili' = 'wechat'

function updatePanelTargetUI() {
  document.querySelectorAll('#panelView .pill-btn[data-target]').forEach((b) => {
    b.classList.toggle('active', b.getAttribute('data-target') === panelTarget)
  })
  const btn = $('btnSyncDraft')
  if (panelTarget === 'wechat') {
    btn.className = 'btn primary sm'
    btn.textContent = '推送到微信公众号'
  } else if (panelTarget === 'bili') {
    btn.className = 'btn bili sm'
    btn.textContent = '推送到 B站草稿箱'
  } else {
    btn.className = 'btn dual sm'
    btn.textContent = '同时推送双平台'
  }
}

function updatePanelPreviewTabUI() {
  document.querySelectorAll('#panelView .tab-btn[data-preview]').forEach((b) => {
    b.classList.toggle('active', b.getAttribute('data-preview') === panelPreviewTab)
  })
}

async function refreshPreview() {
  const box = $('previewBox')
  const stats = $('panelStats')
  const warnBox = $('panelWarn')
  const wxBadge = $('panelWxStatus')
  const biBadge = $('panelBiliStatus')

  const [wxRes, biRes] = await Promise.all([
    Fanke.callHook('wechat_mp.sync', {
      action: 'preview',
      post_id: editorState.post_id || 0,
      title: editorState.title,
      summary: editorState.summary,
      content: editorState.content,
      theme: $('panelTheme').value
    }).catch(() => null),
    Fanke.callHook('bili_article.sync', {
      action: 'preview',
      post_id: editorState.post_id || 0,
      title: editorState.title,
      summary: editorState.summary,
      content: editorState.content
    }).catch(() => null)
  ])

  const wxSync = wxRes?.sync
  if (wxSync?.status === 'ok' && wxSync?.media_id) {
    wxBadge.className = 'badge ok'
    wxBadge.textContent = '微信：已同步 ' + fmtTime(wxSync.synced_at)
  } else if (wxSync?.status === 'error') {
    wxBadge.className = 'badge err'
    wxBadge.textContent = '微信：上次失败'
  } else {
    wxBadge.className = 'badge idle'
    wxBadge.textContent = editorState.post_id ? '微信：未同步' : '微信：请先保存'
  }

  const biSync = biRes?.sync
  if (biSync?.status === 'ok' && biSync?.aid) {
    biBadge.className = 'badge bili-ok'
    biBadge.textContent = `B站：aid ${Number(biSync.aid)}`
  } else if (biSync?.status === 'error') {
    biBadge.className = 'badge err'
    biBadge.textContent = 'B站：上次失败'
  } else {
    biBadge.className = 'badge idle'
    biBadge.textContent = editorState.post_id ? 'B站：未同步' : 'B站：请先保存'
  }

  const activeRes = panelPreviewTab === 'bili' ? biRes : wxRes
  if (!activeRes) {
    box.innerHTML = '<div class="hint">预览生成失败，请稍后重试</div>'
    return
  }
  box.innerHTML = activeRes?.html || '<div class="hint">正文为空，输入内容后自动预览</div>'
  if (panelPreviewTab === 'bili') {
    stats.textContent = `B站标题 ${activeRes.title_len || 0}/40 · 字数 ${activeRes.words || 0} · 图片 ${activeRes.image_count || 0} · 表格 ${activeRes.table_count || 0} · 外链脚注 ${activeRes.link_count || 0}`
  } else {
    stats.textContent = `微信标题 ${String(activeRes.title || '').length}/32 · 图片 ${activeRes.image_count || 0} · 外链脚注 ${activeRes.link_count || 0}`
  }

  const warns = Array.isArray(activeRes?.warnings) ? [...activeRes.warnings] : []
  if (panelPreviewTab === 'bili' && activeRes?.title_truncated) {
    warns.push('标题超过 40 字，推送 B站时将自动截断')
  }
  if (panelPreviewTab === 'bili' && Array.isArray(activeRes?.disallowed_tags) && activeRes.disallowed_tags.length) {
    warns.push('检测到非白名单标签：' + activeRes.disallowed_tags.join(', '))
  }
  if (warns.length) {
    warnBox.classList.remove('hidden')
    warnBox.innerHTML = warns.map((w: string) => `<div>• ${esc(w)}</div>`).join('')
  } else {
    warnBox.classList.add('hidden')
  }
}

async function syncCurrentPost(forceNew: boolean) {
  if (!editorState.post_id) {
    showToast('请先点击编辑器「保存」生成文章 ID 后再同步', false)
    return
  }
  const btn = forceNew ? $('btnSyncNew') : $('btnSyncDraft')
  const oldText = btn.textContent
  btn.disabled = true
  btn.textContent = '推送中…'
  const resBox = $('panelResult')
  resBox.classList.remove('hidden', 'has-err')
  const lines: string[] = []
  let hasErr = false
  const warns: string[] = []

  const doWechat = panelTarget === 'wechat' || panelTarget === 'both'
  const doBili = panelTarget === 'bili' || panelTarget === 'both'

  if (doWechat) {
    try {
      const r = await Fanke.callHook('wechat_mp.sync', {
        action: 'sync_post',
        post_id: editorState.post_id,
        force_new: forceNew,
        title: editorState.title,
        summary: editorState.summary,
        content: editorState.content
      })
      if (Array.isArray(r?.warnings)) warns.push(...r.warnings.map((w: string) => '[微信] ' + w))
      lines.push('✓ 微信公众号草稿箱推送成功')
    } catch (e: any) {
      hasErr = true
      lines.push('✗ 微信推送失败：' + (e?.message || e))
    }
  }

  if (doBili) {
    try {
      const r = await Fanke.callHook('bili_article.sync', {
        action: 'sync_post',
        post_id: editorState.post_id,
        force_new: forceNew,
        title: editorState.title,
        summary: editorState.summary,
        content: editorState.content
      })
      if (Array.isArray(r?.warnings)) warns.push(...r.warnings.map((w: string) => '[B站] ' + w))
      const aid = Number(r?.record?.aid || 0)
      const act = r?.record?.updated_existing ? '更新' : '新建'
      lines.push(`✓ B站图文草稿箱${act}成功 (aid=${aid})`)
    } catch (e: any) {
      hasErr = true
      lines.push('✗ B站推送失败：' + (e?.message || e))
    }
  }

  resBox.innerHTML = lines.map((l) => `<div>${esc(l)}</div>`).join('')
  if (hasErr) resBox.classList.add('has-err')
  if (warns.length) {
    $('panelWarn').classList.remove('hidden')
    $('panelWarn').innerHTML = warns.map((w) => `<div>• ${esc(w)}</div>`).join('')
  }
  showToast(hasErr ? '部分或全部平台推送失败，请查看详情' : '草稿箱推送完成！', !hasErr)
  btn.disabled = false
  btn.textContent = oldText
  await refreshPreview()
}

async function exportCurrentDocx() {
  if (!editorState.content && !editorState.title && !editorState.post_id) {
    showToast('当前文章内容为空，无法导出 .docx', false)
    return
  }
  const btn = $('btnExportDocx')
  const oldText = btn ? btn.textContent : '导出 .docx'
  if (btn) {
    btn.disabled = true
    btn.textContent = '导出中…'
  }
  try {
    const res = await Fanke.callHook('docx_export.generate', {
      post_id: editorState.post_id || 0,
      title: editorState.title,
      summary: editorState.summary,
      content_html: editorState.content,
      strip_tags: [...stripTags]
    })
    const b64 = String(res?.content_base64 || '')
    if (!b64) {
      throw new Error('服务端未返回 .docx 数据')
    }
    const bin = atob(b64)
    const bytes = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) {
      bytes[i] = bin.charCodeAt(i)
    }
    const mime = res?.mime || 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'
    const filename = res?.filename || 'article.docx'
    const blob = new Blob([bytes], { type: mime })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    document.body.appendChild(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)

    const warns = Array.isArray(res?.warnings) ? res.warnings : []
    const warnEl = $('panelWarn')
    if (warnEl) {
      if (warns.length) {
        warnEl.classList.remove('hidden')
        warnEl.innerHTML = warns.map((w: string) => `<div>• [DOCX] ${esc(w)}</div>`).join('')
      } else {
        warnEl.classList.add('hidden')
        warnEl.innerHTML = ''
      }
    }
    const imgCount = Number(res?.image_count || 0)
    showToast(`已导出 ${filename}（嵌入 ${imgCount} 张图片）`, true)
  } catch (e: any) {
    showToast('导出 .docx 失败: ' + (e?.message || e), false)
  } finally {
    if (btn) {
      btn.disabled = false
      btn.textContent = oldText
    }
  }
}

// ==================== 启动入口 ====================
async function boot() {
  if (isPanel) {
    document.body.classList.add('panel-mode')
    $('panelView').classList.remove('hidden')
    document.querySelectorAll('#panelView .pill-btn[data-target]').forEach((b) => {
      b.addEventListener('click', () => {
        panelTarget = (b.getAttribute('data-target') as any) || 'both'
        updatePanelTargetUI()
      })
    })
    document.querySelectorAll('#panelView .tab-btn[data-preview]').forEach((b) => {
      b.addEventListener('click', () => {
        panelPreviewTab = (b.getAttribute('data-preview') as any) || 'wechat'
        updatePanelPreviewTabUI()
        refreshPreview()
      })
    })
    $('panelTheme').addEventListener('change', refreshPreview)
    $('btnRefreshPreview').addEventListener('click', refreshPreview)
    $('btnSyncDraft').addEventListener('click', () => syncCurrentPost(false))
    $('btnSyncNew').addEventListener('click', () => syncCurrentPost(true))
    $('btnExportDocx').addEventListener('click', exportCurrentDocx)
    updatePanelTargetUI()
    updatePanelPreviewTabUI()

    // 必须在任何 await 之前同步注册监听
    window.addEventListener('message', (ev) => {
      const msg = ev.data
      if (msg && msg.type === 'fanke:editor:content' && msg.payload) {
        const pid = Number(msg.payload.post_id)
        editorState = {
          title: msg.payload.title || '',
          summary: msg.payload.summary || '',
          content: msg.payload.content || '',
          post_id: Number.isFinite(pid) && pid > 0 ? pid : null
        }
        clearTimeout(previewTimer)
        previewTimer = setTimeout(refreshPreview, 120)
      }
    })
    try {
      const cfgRes = await Fanke.callHook('wechat_mp.manage', { action: 'get' })
      if (cfgRes?.config?.theme) {
        $('panelTheme').value = cfgRes.config.theme
      }
    } catch {}
    // 编辑器侧边栏打开时自动校验 B站登录态
    try {
      const authRes = await Fanke.callHook('bili_article.manage', { action: 'check_auth' })
      if (authRes?.auth_expired) {
        $('panelWarn').classList.remove('hidden')
        $('panelWarn').innerHTML = '<div>• B站登录已失效，请前往插件设置「B站图文」页签重新扫码登录。</div>'
      }
    } catch {}
    if (editorState.post_id || editorState.content) {
      refreshPreview()
    }
  } else {
    $('settingsView').classList.remove('hidden')
    document.querySelectorAll('#settingsView .tab-btn[data-tab]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const tab = btn.getAttribute('data-tab') === 'bili' ? 'bili' : 'wechat'
        switchSettingsTab(tab)
      })
    })
    $('btnSave').addEventListener('click', saveWeChatSettings)
    $('btnTest').addEventListener('click', testWeChatConnection)
    $('btnAddStripTag').addEventListener('click', () => addTagsFromInput('stripTagInput', stripTags, renderStripTags, false))
    $('btnResetStripTags').addEventListener('click', () => {
      stripTags = [...defaultStripTags]
      renderStripTags()
    })
    $('stripTagInput').addEventListener('keydown', (ev: KeyboardEvent) => {
      if (ev.key === 'Enter' || ev.key === ',' || ev.key === '，') {
        ev.preventDefault()
        addTagsFromInput('stripTagInput', stripTags, renderStripTags, false)
      }
    })

    $('btnBiliSave').addEventListener('click', saveBiliSettings)
    $('btnBiliQrStart').addEventListener('click', startBiliQrLogin)
    $('btnBiliQrRefresh').addEventListener('click', startBiliQrLogin)
    $('btnBiliQrCancel').addEventListener('click', () => {
      stopBiliQrPoll()
      $('biliQrBox').classList.add('hidden')
    })
    $('btnBiliCheckAuth').addEventListener('click', () => { void checkBiliAuth(false) })
    $('btnBiliLogout').addEventListener('click', logoutBili)
    $('btnBiliAddStripTag').addEventListener('click', () => addTagsFromInput('biliStripTagInput', biliStripTags, renderBiliStripTags, false))
    $('btnBiliResetStripTags').addEventListener('click', () => {
      biliStripTags = [...defaultStripTags]
      renderBiliStripTags()
    })
    $('biliStripTagInput').addEventListener('keydown', (ev: KeyboardEvent) => {
      if (ev.key === 'Enter' || ev.key === ',' || ev.key === '，') {
        ev.preventDefault()
        addTagsFromInput('biliStripTagInput', biliStripTags, renderBiliStripTags, false)
      }
    })

    $('checkAllPosts').addEventListener('change', (ev: Event) => {
      const checked = (ev.target as HTMLInputElement).checked
      selectedPostIDs.clear()
      if (checked) {
        for (const p of cachedPosts) selectedPostIDs.add(Number(p.id))
      }
      document.querySelectorAll('.row-select').forEach((c: HTMLInputElement) => {
        c.checked = checked
      })
      updateSelectedCount()
    })
    $('btnBatchWechat').addEventListener('click', () => {
      if (!selectedPostIDs.size) { showToast('请先勾选至少一篇文章', false); return }
      runBatchPush(Array.from(selectedPostIDs).map((id) => ({ post_id: id, platforms: ['wechat'] })), $('btnBatchWechat'))
    })
    $('btnBatchBili').addEventListener('click', () => {
      if (!selectedPostIDs.size) { showToast('请先勾选至少一篇文章', false); return }
      runBatchPush(Array.from(selectedPostIDs).map((id) => ({ post_id: id, platforms: ['bili'] })), $('btnBatchBili'))
    })
    $('btnBatchBoth').addEventListener('click', () => {
      if (!selectedPostIDs.size) { showToast('请先勾选至少一篇文章', false); return }
      runBatchPush(Array.from(selectedPostIDs).map((id) => ({ post_id: id, platforms: ['wechat', 'bili'] })), $('btnBatchBoth'))
    })
    $('btnBatchByRow').addEventListener('click', () => {
      const targetIDs = selectedPostIDs.size ? Array.from(selectedPostIDs) : cachedPosts.map((p) => Number(p.id))
      const items = targetIDs
        .map((id) => {
          const t = getRowTarget(id)
          const platforms: string[] = []
          if (t.wechat) platforms.push('wechat')
          if (t.bili) platforms.push('bili')
          return { post_id: id, platforms }
        })
        .filter((it) => it.platforms.length > 0)
      if (!items.length) { showToast('请至少为某篇文章勾选一个目标平台', false); return }
      runBatchPush(items, $('btnBatchByRow'))
    })

    await loadWeChatSettings()
    await loadBiliSettings()
    await loadPostList()
  }
}

boot()
