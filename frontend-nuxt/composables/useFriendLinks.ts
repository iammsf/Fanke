// friend-links 插件的前台渲染器：启用时将 <fanke-friend-links> 转换为友链墙卡片，停用/卸载时交给回落模板。
export interface FriendLinkItem {
  id: string
  name: string
  url: string
  avatar?: string
  description?: string
  group?: string
  order?: number
  status?: 'online' | 'offline' | 'unknown' | string
  checked_at?: string
}

interface FriendLinkSettings {
  default_title?: string
  show_status?: boolean
  default_columns?: number
}

const SLUG = 'friend-links'

function buildLinkDom(doc: Document, item: FriendLinkItem, showStatus: boolean): HTMLElement | null {
  const href = safeHref(item.url, false)
  if (!href) return null

  const card = doc.createElement('a')
  card.className = 'fl-card'
  card.href = href
  card.target = '_blank'
  card.rel = 'noopener noreferrer'

  const avatarWrap = doc.createElement('span')
  avatarWrap.className = 'fl-avatar'
  const avSrc = safeHref(item.avatar, true)
  if (avSrc) {
    const img = doc.createElement('img')
    img.src = avSrc
    img.alt = item.name || ''
    img.loading = 'lazy'
    avatarWrap.appendChild(img)
  } else {
    const fallback = doc.createElement('span')
    fallback.className = 'fl-avatar-char'
    fallback.textContent = (item.name || '?').slice(0, 1).toUpperCase()
    avatarWrap.appendChild(fallback)
  }
  card.appendChild(avatarWrap)

  const meta = doc.createElement('span')
  meta.className = 'fl-meta'

  const head = doc.createElement('span')
  head.className = 'fl-name-row'

  const nameEl = doc.createElement('span')
  nameEl.className = 'fl-name'
  nameEl.textContent = item.name || href
  head.appendChild(nameEl)

  if (showStatus && (item.status === 'online' || item.status === 'offline')) {
    const dot = doc.createElement('span')
    dot.className = item.status === 'online' ? 'fl-dot fl-dot-online' : 'fl-dot fl-dot-offline'
    dot.title = item.status === 'online' ? '站点可达' : '暂不可达'
    head.appendChild(dot)
  }

  meta.appendChild(head)

  if (item.description) {
    const descEl = doc.createElement('span')
    descEl.className = 'fl-desc'
    descEl.textContent = item.description
    meta.appendChild(descEl)
  }

  card.appendChild(meta)
  return card
}

export function useFriendLinks() {
  useCoreTagRenderers().claim(SLUG === 'friend-links' ? 'fanke-friend-links' : SLUG)
  const { ensurePublic, isEnabled, syncExtensionStyles } = useExtensions()
  const { publicHook } = usePublicApi()

  const linksState = useState<FriendLinkItem[]>('ext:friend-links:links', () => [])
  const settingsState = useState<FriendLinkSettings>('ext:friend-links:settings', () => ({}))
  const loadedState = useState<boolean>('ext:friend-links:loaded', () => false)
  const rev = useState<number>('ext:friend-links:rev', () => 0)

  let pendingLoad: Promise<void> | null = null

  async function fetchLinks(): Promise<void> {
    if (!import.meta.client || !isEnabled(SLUG) || loadedState.value) return
    if (pendingLoad) return pendingLoad
    pendingLoad = (async () => {
      try {
        const res = await publicHook<{ items?: Record<string, any> }>(SLUG, 'store.get_batch', {
          keys: ['links', 'settings'],
        })
        const items = res?.items || {}
        const rawLinks = items.links
        const parsedLinks = typeof rawLinks === 'string' ? JSON.parse(rawLinks) : rawLinks
        linksState.value = Array.isArray(parsedLinks) ? parsedLinks : []
        const rawSet = items.settings
        const parsedSet = typeof rawSet === 'string' ? JSON.parse(rawSet) : rawSet
        settingsState.value = parsedSet && typeof parsedSet === 'object' ? parsedSet : {}
        loadedState.value = true
        rev.value++
      } catch {
        // 读取失败时不阻塞正文展示
      } finally {
        pendingLoad = null
      }
    })()
    return pendingLoad
  }

  async function load(): Promise<void> {
    await ensurePublic()
    syncExtensionStyles()
    await fetchLinks()
  }

  function transform(html: string): string {
    // 引用 rev 使异步加载完友链数据后自动触发 computed 重渲染
    void rev.value
    if (!html || !import.meta.client || !isEnabled(SLUG)) return html
    if (!/<fanke-friend-links\b/i.test(html)) return html

    if (!loadedState.value) {
      void fetchLinks()
    }

    const doc = new DOMParser().parseFromString(`<div>${html}</div>`, 'text/html')
    const root = doc.body.firstElementChild
    if (!root) return html

    const allLinks = [...linksState.value].sort((a, b) => Number(a.order ?? 999) - Number(b.order ?? 999))

    for (const node of Array.from(root.querySelectorAll('fanke-friend-links'))) {
      const groupFilter = (node.getAttribute('group') || '').trim()
      const title = (node.getAttribute('title') || settingsState.value.default_title || '友情链接').trim()
      const colsRaw = Number(node.getAttribute('columns') || settingsState.value.default_columns || 3)
      const columns = colsRaw >= 2 && colsRaw <= 4 ? colsRaw : 3
      const layout = (node.getAttribute('layout') || 'grid').trim().toLowerCase() === 'list' ? 'list' : 'grid'
      const showStatusAttr = node.getAttribute('show_status')
      const showStatus = showStatusAttr ? showStatusAttr !== 'false' : settingsState.value.show_status !== false

      const matched = groupFilter ? allLinks.filter((it) => (it.group || '').trim() === groupFilter) : allLinks

      const wrap = doc.createElement('section')
      wrap.className = 'fl-wall'

      if (title) {
        const head = doc.createElement('div')
        head.className = 'fl-head'
        const h = doc.createElement('h3')
        h.className = 'fl-title'
        h.textContent = title
        head.appendChild(h)
        const count = doc.createElement('span')
        count.className = 'fl-count'
        count.textContent = `${matched.length} 位伙伴`
        head.appendChild(count)
        wrap.appendChild(head)
      }

      if (!loadedState.value) {
        const tip = doc.createElement('div')
        tip.className = 'fl-empty'
        tip.textContent = '正在加载友情链接…'
        wrap.appendChild(tip)
      } else if (matched.length === 0) {
        const tip = doc.createElement('div')
        tip.className = 'fl-empty'
        tip.textContent = groupFilter ? `分组「${groupFilter}」暂无友链` : '暂未添加友情链接'
        wrap.appendChild(tip)
      } else if (groupFilter) {
        const listEl = doc.createElement('div')
        listEl.className = layout === 'list' ? 'fl-list' : `fl-grid fl-cols-${columns}`
        for (const item of matched) {
          const card = buildLinkDom(doc, item, showStatus)
          if (card) listEl.appendChild(card)
        }
        wrap.appendChild(listEl)
      } else {
        // 按分组聚合并保持分组出现顺序
        const groups = new Map<string, FriendLinkItem[]>()
        for (const it of matched) {
          const g = (it.group || '默认友链').trim() || '默认友链'
          if (!groups.has(g)) groups.set(g, [])
          groups.get(g)!.push(it)
        }
        const multiGroup = groups.size > 1
        for (const [gName, items] of groups.entries()) {
          if (multiGroup) {
            const gh = doc.createElement('div')
            gh.className = 'fl-group-title'
            gh.textContent = gName
            wrap.appendChild(gh)
          }
          const listEl = doc.createElement('div')
          listEl.className = layout === 'list' ? 'fl-list' : `fl-grid fl-cols-${columns}`
          for (const item of items) {
            const card = buildLinkDom(doc, item, showStatus)
            if (card) listEl.appendChild(card)
          }
          wrap.appendChild(listEl)
        }
      }
      node.replaceWith(wrap)
    }

    return root.innerHTML
  }

  return { load, transform, links: linksState }
}
