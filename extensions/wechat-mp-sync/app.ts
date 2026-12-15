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

let stripTags: string[] = ['icp-overseas']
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

function renderStripTags() {
  const list = $('stripTagsList')
  if (list) {
    if (!stripTags.length) {
      list.innerHTML = '<span class="hint">当前为空（仅保留内置 script/style/iframe 等安全过滤）</span>'
    } else {
      list.innerHTML = stripTags
        .map(
          (t) =>
            `<span class="tag-chip">&lt;${esc(t)}&gt;<button type="button" data-remove-tag="${esc(t)}" title="移除">×</button></span>`
        )
        .join('')
      list.querySelectorAll('button[data-remove-tag]').forEach((btn: HTMLButtonElement) => {
        btn.addEventListener('click', () => {
          const target = btn.getAttribute('data-remove-tag') || ''
          stripTags = stripTags.filter((x) => x !== target)
          renderStripTags()
        })
      })
    }
  }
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

function addStripTagsFromInput(silent = false) {
  const input = $('stripTagInput') as HTMLInputElement | null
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
    if (!stripTags.includes(tag) && stripTags.length < 64) {
      stripTags.push(tag)
      added++
    }
  }
  input.value = invalid.join(', ')
  if (added > 0) renderStripTags()
  if (invalid.length && !silent) {
    showToast(`已忽略无效标签名：${invalid.join('、')}（仅支持字母开头、含数字或连字符）`, false)
  }
}

// ==================== 设置页模式 ====================
async function loadSettings() {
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
    showToast('加载配置失败: ' + (e?.message || e), false)
  }
}

async function saveSettings() {
  addStripTagsFromInput(true)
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
    showToast('配置已保存', true)
    await loadSettings()
  } catch (e: any) {
    showToast('保存失败: ' + (e?.message || e), false)
  } finally {
    btn.disabled = false
  }
}

async function testConnection() {
  const btn = $('btnTest')
  const tip = $('testResult')
  btn.disabled = true
  tip.textContent = '正在连接微信接口…'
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

async function loadPostList() {
  const box = $('postList')
  try {
    const res = await Fanke.callHook('wechat_mp.manage', { action: 'list_posts', limit: 30 })
    const posts = Array.isArray(res?.posts) ? res.posts : []
    if (!posts.length) {
      box.innerHTML = '<div class="hint">暂无已发布文章</div>'
      return
    }
    box.innerHTML = posts.map((p: any) => {
      const sync = p.sync
      let badge = '<span class="badge idle">未同步</span>'
      let info = p.cover_url ? '已有封面' : '无封面（将用首图或兜底封面）'
      if (sync?.status === 'ok' && sync?.media_id) {
        badge = '<span class="badge ok">已同步草稿</span>'
        info = `上次同步：${fmtTime(sync.synced_at)} · 图片 ${sync.image_count || 0} 张`
      } else if (sync?.status === 'error') {
        badge = '<span class="badge err">上次失败</span>'
        info = esc(sync.error || '未知错误')
      }
      return `
        <div class="post-row">
          <div class="post-meta">
            <div class="post-title">${esc(p.title)}</div>
            <div class="post-sub">${badge}<span>${info}</span></div>
          </div>
          <button class="btn sm primary" data-sync-id="${p.id}">${sync?.media_id ? '更新草稿' : '推送草稿'}</button>
        </div>
      `
    }).join('')

    box.querySelectorAll('button[data-sync-id]').forEach((b: HTMLButtonElement) => {
      b.addEventListener('click', async () => {
        const id = Number(b.getAttribute('data-sync-id'))
        b.disabled = true
        const oldText = b.textContent
        b.textContent = '推送中…'
        try {
          const r = await Fanke.callHook('wechat_mp.sync', { action: 'sync_post', post_id: id })
          const warnCount = Array.isArray(r?.warnings) ? r.warnings.length : 0
          showToast(warnCount ? `已推送草稿箱（含 ${warnCount} 条图片提示）` : '已成功推送到公众号草稿箱', true)
          await loadPostList()
        } catch (e: any) {
          showToast('推送失败: ' + (e?.message || e), false)
          await loadPostList()
        }
      })
    })
  } catch (e: any) {
    box.innerHTML = `<div class="hint">加载文章列表失败：${esc(e?.message || e)}</div>`
  }
}

// ==================== 编辑器侧边栏模式 ====================
let previewTimer: any = null

async function refreshPreview() {
  const box = $('previewBox')
  const stats = $('panelStats')
  const badge = $('panelStatus')
  const warnBox = $('panelWarn')
  try {
    const res = await Fanke.callHook('wechat_mp.sync', {
      action: 'preview',
      post_id: editorState.post_id || 0,
      title: editorState.title,
      summary: editorState.summary,
      content: editorState.content,
      theme: $('panelTheme').value
    })
    box.innerHTML = res?.html || '<div class="hint">正文为空，输入内容后自动预览</div>'
    stats.textContent = `标题 ${String(res?.title || '').length}/32 · 图片 ${res?.image_count || 0} 张 · 外链脚注 ${res?.link_count || 0} 个`
    const sync = res?.sync
    if (sync?.status === 'ok' && sync?.media_id) {
      badge.className = 'badge ok'
      badge.textContent = '已同步 ' + fmtTime(sync.synced_at)
      $('btnSyncDraft').textContent = '更新公众号草稿'
    } else if (sync?.status === 'error') {
      badge.className = 'badge err'
      badge.textContent = '上次同步失败'
    } else {
      badge.className = 'badge idle'
      badge.textContent = editorState.post_id ? '尚未同步' : '请先保存文章'
      $('btnSyncDraft').textContent = '推送到草稿箱'
    }
    if (Array.isArray(res?.warnings) && res.warnings.length) {
      warnBox.classList.remove('hidden')
      warnBox.innerHTML = res.warnings.map((w: string) => `<div>• ${esc(w)}</div>`).join('')
    } else {
      warnBox.classList.add('hidden')
    }
  } catch (e: any) {
    box.innerHTML = `<div class="hint">预览失败：${esc(e?.message || e)}</div>`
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
  btn.textContent = '正在转存图片并推送…'
  try {
    const res = await Fanke.callHook('wechat_mp.sync', {
      action: 'sync_post',
      post_id: editorState.post_id,
      force_new: forceNew,
      title: editorState.title,
      summary: editorState.summary,
      content: editorState.content
    })
    const warns = Array.isArray(res?.warnings) ? res.warnings : []
    if (warns.length) {
      $('panelWarn').classList.remove('hidden')
      $('panelWarn').innerHTML = warns.map((w: string) => `<div>• ${esc(w)}</div>`).join('')
    }
    showToast('已推送到微信公众号草稿箱！可在微信「订阅号助手」一键发表', true)
    await refreshPreview()
  } catch (e: any) {
    showToast('推送失败: ' + (e?.message || e), false)
  } finally {
    btn.disabled = false
    btn.textContent = oldText
  }
}

async function boot() {
  if (isPanel) {
    document.body.classList.add('panel-mode')
    $('panelView').classList.remove('hidden')
    $('panelTheme').addEventListener('change', refreshPreview)
    $('btnRefreshPreview').addEventListener('click', refreshPreview)
    $('btnSyncDraft').addEventListener('click', () => syncCurrentPost(false))
    $('btnSyncNew').addEventListener('click', () => syncCurrentPost(true))
    // 必须在任何 await 之前同步注册监听，避免错过宿主 iframe onload 立即发送的文章内容与 post_id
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
        if (editorState.post_id || editorState.content) {
          refreshPreview()
        }
      }
    } catch {}
  } else {
    $('settingsView').classList.remove('hidden')
    $('btnSave').addEventListener('click', saveSettings)
    $('btnTest').addEventListener('click', testConnection)
    $('btnAddStripTag').addEventListener('click', () => addStripTagsFromInput(false))
    $('btnResetStripTags').addEventListener('click', () => {
      stripTags = [...defaultStripTags]
      renderStripTags()
    })
    $('stripTagInput').addEventListener('keydown', (ev: KeyboardEvent) => {
      if (ev.key === 'Enter' || ev.key === ',' || ev.key === '，') {
        ev.preventDefault()
        addStripTagsFromInput(false)
      }
    })
    await loadSettings()
    await loadPostList()
  }
}

boot()
