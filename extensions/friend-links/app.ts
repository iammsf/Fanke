// 友情链接墙后台脚本（单文件无 import）
interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit?: (name: string, payload?: unknown) => void
  initDone?: () => void
  isInit?: boolean
}
interface Window {
  Fanke?: FankeBridge
}

interface FriendLinkItem {
  id: string
  name: string
  url: string
  avatar: string
  description: string
  group: string
  order: number
  status?: 'online' | 'offline' | 'unknown'
  checked_at?: string
}

interface FriendLinkSettings {
  default_title: string
  show_status: boolean
  default_columns: number
}

(function () {
  let links: FriendLinkItem[] = []
  let settings: FriendLinkSettings = {
    default_title: '友情链接',
    show_status: true,
    default_columns: 3,
  }
  let editingId = ''

  function $(id: string): HTMLElement {
    return document.getElementById(id) as HTMLElement
  }

  function showToast(msg: string, ok = true) {
    const el = $('toast')
    el.textContent = msg
    el.className = 'toast show' + (ok ? '' : ' err')
    setTimeout(() => el.classList.remove('show'), 2600)
  }

  function parseVal<T>(raw: any, fallback: T): T {
    if (!raw || !raw.found) return fallback
    try {
      return typeof raw.value === 'string' ? JSON.parse(raw.value) : raw.value
    } catch {
      return fallback
    }
  }

  function sortLinks() {
    links.sort((a, b) => (a.order ?? 10) - (b.order ?? 10) || a.name.localeCompare(b.name))
  }

  function renderList() {
    sortLinks()
    $('linkCount').textContent = String(links.length)
    const box = $('linkList')
    box.textContent = ''
    if (!links.length) {
      const p = document.createElement('p')
      p.className = 'muted'
      p.style.margin = '4px 0 0'
      p.textContent = '暂无友链，请在上方表单添加。'
      box.appendChild(p)
      return
    }

    for (const item of links) {
      const row = document.createElement('div')
      row.className = 'item'

      const av = document.createElement('div')
      av.className = 'av'
      if (item.avatar) {
        const img = document.createElement('img')
        img.src = item.avatar
        img.alt = item.name
        av.appendChild(img)
      } else {
        av.textContent = (item.name || '?').slice(0, 1).toUpperCase()
      }

      const info = document.createElement('div')
      info.className = 'info'

      const titleLine = document.createElement('div')
      titleLine.className = 'title-line'

      const dot = document.createElement('span')
      dot.className = 'dot' + (item.status === 'online' ? ' online' : item.status === 'offline' ? ' offline' : '')
      dot.title = item.status === 'online' ? '在线' : item.status === 'offline' ? '不可达' : '未检测'
      titleLine.appendChild(dot)

      const strong = document.createElement('strong')
      strong.textContent = item.name
      titleLine.appendChild(strong)

      if (item.group) {
        const badge = document.createElement('span')
        badge.className = 'badge'
        badge.textContent = item.group
        titleLine.appendChild(badge)
      }

      const orderBadge = document.createElement('span')
      orderBadge.className = 'muted'
      orderBadge.textContent = '#' + String(item.order ?? 10)
      titleLine.appendChild(orderBadge)

      const urlEl = document.createElement('div')
      urlEl.className = 'url-text'
      urlEl.textContent = item.url

      info.appendChild(titleLine)
      info.appendChild(urlEl)
      if (item.description) {
        const desc = document.createElement('div')
        desc.className = 'muted'
        desc.textContent = item.description
        info.appendChild(desc)
      }

      const ops = document.createElement('div')
      ops.className = 'row'

      const editBtn = document.createElement('button')
      editBtn.type = 'button'
      editBtn.textContent = '编辑'
      editBtn.addEventListener('click', () => startEdit(item))

      const delBtn = document.createElement('button')
      delBtn.type = 'button'
      delBtn.className = 'danger'
      delBtn.textContent = '删除'
      delBtn.addEventListener('click', () => void removeLink(item.id))

      ops.appendChild(editBtn)
      ops.appendChild(delBtn)

      row.appendChild(av)
      row.appendChild(info)
      row.appendChild(ops)
      box.appendChild(row)
    }
  }

  function resetForm() {
    editingId = ''
    $('formTitle').textContent = '新增友链'
    $('submitBtn').textContent = '保存友链'
    $('cancelEditBtn').classList.add('hidden')
    ;($('fName') as HTMLInputElement).value = ''
    ;($('fUrl') as HTMLInputElement).value = ''
    ;($('fAvatar') as HTMLInputElement).value = ''
    ;($('fGroup') as HTMLInputElement).value = ''
    ;($('fDesc') as HTMLInputElement).value = ''
    ;($('fOrder') as HTMLInputElement).value = '10'
  }

  function startEdit(item: FriendLinkItem) {
    editingId = item.id
    $('formTitle').textContent = '编辑友链'
    $('submitBtn').textContent = '更新友链'
    $('cancelEditBtn').classList.remove('hidden')
    ;($('fName') as HTMLInputElement).value = item.name
    ;($('fUrl') as HTMLInputElement).value = item.url
    ;($('fAvatar') as HTMLInputElement).value = item.avatar || ''
    ;($('fGroup') as HTMLInputElement).value = item.group || ''
    ;($('fDesc') as HTMLInputElement).value = item.description || ''
    ;($('fOrder') as HTMLInputElement).value = String(item.order ?? 10)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  async function saveLinks() {
    if (!window.Fanke) return
    sortLinks()
    await window.Fanke.callHook('store.save', { key: 'links', value: links })
  }

  async function removeLink(id: string) {
    links = links.filter((x) => x.id !== id)
    if (editingId === id) resetForm()
    try {
      await saveLinks()
      renderList()
      showToast('已删除友链')
    } catch (e: any) {
      showToast('删除失败：' + (e?.message || e), false)
    }
  }

  async function onSubmit(ev: Event) {
    ev.preventDefault()
    const name = ($('fName') as HTMLInputElement).value.trim()
    const url = ($('fUrl') as HTMLInputElement).value.trim()
    const avatar = ($('fAvatar') as HTMLInputElement).value.trim()
    const group = ($('fGroup') as HTMLInputElement).value.trim()
    const description = ($('fDesc') as HTMLInputElement).value.trim()
    const order = Number(($('fOrder') as HTMLInputElement).value) || 0
    if (!name || !url) {
      showToast('请填写名称与链接 URL', false)
      return
    }
    if (editingId) {
      links = links.map((x) =>
        x.id === editingId ? { ...x, name, url, avatar, group, description, order } : x,
      )
    } else {
      links.push({
        id: 'fl_' + Date.now().toString(36) + '_' + Math.random().toString(36).slice(2, 6),
        name,
        url,
        avatar,
        group,
        description,
        order,
        status: 'unknown',
      })
    }
    try {
      await saveLinks()
      resetForm()
      renderList()
      showToast('友链已保存')
    } catch (e: any) {
      showToast('保存失败：' + (e?.message || e), false)
    }
  }

  async function checkAll() {
    if (!window.Fanke) return
    if (!links.length) {
      showToast('当前没有可检测的友链', false)
      return
    }
    const btn = $('checkAllBtn') as HTMLButtonElement
    btn.disabled = true
    btn.textContent = '检测中…'
    try {
      const urls = Array.from(new Set(links.map((x) => x.url).filter(Boolean))).slice(0, 100)
      const res = await window.Fanke.callHook('http.check_url', { urls })
      const reachable = (res && res.reachable) || {}
      const now = new Date().toISOString()
      let okCount = 0
      let failCount = 0
      links = links.map((item) => {
        if (Object.prototype.hasOwnProperty.call(reachable, item.url)) {
          const isOk = !!reachable[item.url]
          if (isOk) okCount++
          else failCount++
          return { ...item, status: isOk ? 'online' : 'offline', checked_at: now }
        }
        return item
      })
      await saveLinks()
      renderList()
      $('checkSummary').textContent = '最近检测：在线 ' + okCount + ' / 离线 ' + failCount
      showToast('连通性检测完成：在线 ' + okCount + '，离线 ' + failCount)
    } catch (e: any) {
      showToast('检测失败：' + (e?.message || e), false)
    } finally {
      btn.disabled = false
      btn.textContent = '一键检测连通性'
    }
  }

  function applySettingsUI() {
    ;($('sDefaultTitle') as HTMLInputElement).value = settings.default_title || '友情链接'
    ;($('sDefaultCols') as HTMLSelectElement).value = String(settings.default_columns || 3)
    ;($('sShowStatus') as HTMLInputElement).checked = settings.show_status !== false
  }

  async function saveSettings() {
    if (!window.Fanke) return
    settings = {
      default_title: ($('sDefaultTitle') as HTMLInputElement).value.trim() || '友情链接',
      default_columns: Number(($('sDefaultCols') as HTMLSelectElement).value) || 3,
      show_status: ($('sShowStatus') as HTMLInputElement).checked,
    }
    try {
      await window.Fanke.callHook('store.save', { key: 'settings', value: settings })
      showToast('默认设置已保存')
    } catch (e: any) {
      showToast('保存设置失败：' + (e?.message || e), false)
    }
  }

  async function loadAll() {
    if (!window.Fanke) return
    try {
      const [linksRes, settingsRes] = await Promise.all([
        window.Fanke.callHook('store.get', { key: 'links' }),
        window.Fanke.callHook('store.get', { key: 'settings' }),
      ])
      const loadedLinks = parseVal<FriendLinkItem[]>(linksRes, [])
      links = Array.isArray(loadedLinks) ? loadedLinks : []
      const loadedSettings = parseVal<Partial<FriendLinkSettings>>(settingsRes, {})
      settings = { ...settings, ...loadedSettings }
      applySettingsUI()
      renderList()
    } catch (e: any) {
      showToast('加载数据失败：' + (e?.message || e), false)
    }
  }

  async function runInit() {
    if (!window.Fanke) return
    const btn = $('initBtn') as HTMLButtonElement
    btn.disabled = true
    btn.textContent = '初始化中…'
    try {
      await window.Fanke.callHook('store.ensure_table', {})
      if (typeof window.Fanke.initDone === 'function') window.Fanke.initDone()
      showToast('数据表初始化成功')
    } catch (e: any) {
      showToast('初始化失败：' + (e?.message || e), false)
      btn.disabled = false
      btn.textContent = '初始化数据表'
    }
  }

  function boot() {
    $('linkForm').addEventListener('submit', (ev) => void onSubmit(ev))
    $('cancelEditBtn').addEventListener('click', resetForm)
    $('checkAllBtn').addEventListener('click', () => void checkAll())
    $('saveSettingsBtn').addEventListener('click', () => void saveSettings())
    $('copyCodeBtn').addEventListener('click', async () => {
      const code = '<fanke-friend-links group="" columns="3" layout="grid" title="友情链接" show_status="true"></fanke-friend-links>'
      try {
        await navigator.clipboard.writeText(code)
        showToast('已复制短代码')
      } catch {
        showToast('复制失败，请手动复制上方代码', false)
      }
    })
    $('initBtn').addEventListener('click', () => void runInit())

    if (!window.Fanke) {
      showToast('Fanke 环境未就绪', false)
      return
    }
    if (window.Fanke.isInit) {
      $('initBtn').classList.remove('hidden')
      ;($('submitBtn') as HTMLButtonElement).disabled = true
      ;($('checkAllBtn') as HTMLButtonElement).disabled = true
      ;($('saveSettingsBtn') as HTMLButtonElement).disabled = true
      return
    }
    void loadAll()
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot)
  else boot()
})()
