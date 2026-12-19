// social-card 插件的前台渲染器：插件在线时将 <social-card> 渲染为平台信息卡，
// 停用/卸载时交由 useTagFallbacks 按 info.json 的 fallback 模板回落渲染。
const PLATFORM_BADGES: Record<string, string> = {
  github: 'GitHub',
  coolapk: '酷安',
  bilibili: 'B站',
  weibo: '微博',
  wechat: '公众号',
  x: 'X',
  facebook: 'Facebook',
  web: 'Web',
}

const SVG_NS = 'http://www.w3.org/2000/svg'

type SvgSpec = { viewBox: string; paths: Array<{ tag: string; attrs: Record<string, string> }> }
const PLATFORM_ICONS: Record<string, SvgSpec> = {
  github: {
    viewBox: '0 0 24 24',
    paths: [{
      tag: 'path',
      attrs: {
        fill: 'currentColor',
        d: 'M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z',
      },
    }],
  },
  coolapk: {
    viewBox: '0 0 24 24',
    paths: [
      { tag: 'path', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '2', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', d: 'M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3Z' } },
      { tag: 'path', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '2', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', d: 'M14.5 9.5a3.5 3.5 0 1 0 0 5' } },
    ],
  },
  bilibili: {
    viewBox: '0 0 24 24',
    paths: [
      { tag: 'path', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.9', 'stroke-linecap': 'round', d: 'M8 4l2.5 2.5M16 4l-2.5 2.5M8.5 11.5v2M15.5 11.5v2' } },
      { tag: 'rect', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.9', x: '3', y: '6.5', width: '18', height: '12.5', rx: '3' } },
    ],
  },
  weibo: {
    viewBox: '0 0 24 24',
    paths: [
      { tag: 'path', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', d: 'M10 19c4.4 0 8-2.3 8-5.2 0-1.9-1.5-3.4-3.7-4.1-.3-.1-.2-.5.1-.7.7-.5 1.1-1.3.8-2-.4-.8-1.5-1-2.6-.6-.4.1-.7-.1-.7-.5C11.9 4.8 11 4 9.7 4 6.7 4 3 7.5 3 12.3 3 16.2 6.1 19 10 19Z' } },
      { tag: 'circle', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', cx: '9.5', cy: '13.5', r: '2' } },
    ],
  },
  wechat: {
    viewBox: '0 0 24 24',
    paths: [
      { tag: 'path', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', d: 'M9.5 16.5c-3.6 0-6.5-2.3-6.5-5.2S5.9 6 9.5 6s6.5 2.3 6.5 5.3c0 1.2-.5 2.3-1.3 3.2l.8 2.2-2.4-.9c-1.1.4-2.3.7-3.6.7Z' } },
      { tag: 'path', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', d: 'M15.5 11.5c2.9 0 5.5 1.9 5.5 4.3 0 1-.4 1.9-1.1 2.6l.6 1.8-2-.7c-.9.3-1.9.5-3 .5-2.1 0-3.9-.8-4.8-2' } },
    ],
  },
  x: {
    viewBox: '0 0 24 24',
    paths: [{
      tag: 'path',
      attrs: {
        fill: 'currentColor',
        d: 'M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231 5.45-6.231Zm-1.161 17.52h1.833L7.084 4.126H5.117L17.083 19.77Z',
      },
    }],
  },
  facebook: {
    viewBox: '0 0 24 24',
    paths: [{
      tag: 'path',
      attrs: {
        fill: 'currentColor',
        d: 'M14 13.5h2.5l1-4H14v-2c0-1.03 0-2 2-2h1.5V2.14c-.326-.043-1.557-.14-2.857-.14C11.928 2 10 3.657 10 6.7v2.8H7v4h3V22h4v-8.5Z',
      },
    }],
  },
  web: {
    viewBox: '0 0 24 24',
    paths: [
      { tag: 'circle', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', cx: '12', cy: '12', r: '9' } },
      { tag: 'path', attrs: { fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', d: 'M3.6 9h16.8M3.6 15h16.8M12 3a14.5 14.5 0 0 1 0 18M12 3a14.5 14.5 0 0 0 0 18' } },
    ],
  },
}

function createPlatformSvg(doc: Document, platform: string): SVGElement {
  const spec = PLATFORM_ICONS[platform] || PLATFORM_ICONS.web
  const svg = doc.createElementNS(SVG_NS, 'svg')
  svg.setAttribute('viewBox', spec.viewBox)
  svg.setAttribute('aria-hidden', 'true')
  for (const p of spec.paths) {
    const child = doc.createElementNS(SVG_NS, p.tag)
    for (const [k, v] of Object.entries(p.attrs)) child.setAttribute(k, v)
    svg.appendChild(child)
  }
  return svg
}

const boundFallbackDocs = new WeakSet<Document>()

const DEFAULT_CUSTOM_ICONS: Record<string, string> = {
  'pixpin.com': '/uploads/2026/12/icon-pixpin.png',
}

function matchCustomIcon(
  rawURL: string,
  title: string,
  subtitle: string,
  icons: Record<string, string>,
): string {
  let host = ''
  if (rawURL) {
    try {
      host = new URL(rawURL, 'https://placeholder.local').hostname.toLowerCase().replace(/^www\./, '')
    } catch {
      host = ''
    }
  }
  if (host && host !== 'placeholder.local') {
    if (icons[host]) return icons[host]
    let bestLen = 0
    let bestVal = ''
    for (const [k, v] of Object.entries(icons)) {
      if (!v || !k.includes('.')) continue
      const norm = k.toLowerCase().trim().replace(/^\*\./, '')
      if (norm && (host === norm || host.endsWith(`.${norm}`)) && norm.length > bestLen) {
        bestLen = norm.length
        bestVal = v
      }
    }
    if (bestVal) return bestVal
  }
  const hay = `${rawURL} ${title} ${subtitle}`.toLowerCase()
  for (const [k, v] of Object.entries(icons)) {
    if (!v || k.includes('.')) continue
    const kw = k.toLowerCase().trim()
    if (kw && hay.includes(kw)) return v
  }
  return ''
}

function replaceBrokenAvatar(img: HTMLImageElement) {
  if (img.dataset.scFallbackDone === '1') return
  const avBox = img.closest('.sc-avatar')
  const card = img.closest('.sc-card')
  if (!avBox || !card) return
  const customAlt = img.getAttribute('data-sc-custom-icon') || ''
  if (customAlt && img.dataset.scCustomTried !== '1') {
    img.dataset.scCustomTried = '1'
    img.setAttribute('src', customAlt)
    return
  }
  img.dataset.scFallbackDone = '1'
  const rawPlatform = (card.getAttribute('data-platform') || 'web').trim().toLowerCase()
  const platform = PLATFORM_BADGES[rawPlatform] ? rawPlatform : 'web'
  const ownerDoc = img.ownerDocument || document
  avBox.replaceChildren(createPlatformSvg(ownerDoc, platform))
}

function ensureAvatarFallback(doc: Document = document) {
  if (!import.meta.client || boundFallbackDocs.has(doc)) return
  boundFallbackDocs.add(doc)
  // 捕获阶段监听 <img> 加载失败（error 事件不冒泡），防盗链或失效时自动回落为平台 SVG 图标
  doc.addEventListener(
    'error',
    (ev: Event) => {
      const target = ev.target as Element | null
      if (!target || target.tagName !== 'IMG') return
      replaceBrokenAvatar(target as HTMLImageElement)
    },
    true,
  )
  for (const img of Array.from(doc.querySelectorAll<HTMLImageElement>('.sc-card .sc-avatar img'))) {
    if (img.complete && img.naturalWidth === 0 && img.currentSrc) {
      replaceBrokenAvatar(img)
    }
  }
}

export function useSocialCard() {
  useCoreTagRenderers().claim('social-card')
  const { ensurePublic, isEnabled } = useExtensions()
  const customIcons = useState<Record<string, string>>('social-card-icons', () => ({ ...DEFAULT_CUSTOM_ICONS }))
  const iconsLoaded = useState<boolean>('social-card-icons-loaded', () => false)
  const config = useRuntimeConfig()
  if (import.meta.client) {
    ensureAvatarFallback(document)
  }

  async function load() {
    await ensurePublic()
    if (!import.meta.client || iconsLoaded.value || !isEnabled('social-card')) return
    iconsLoaded.value = true
    try {
      const apiBase = String(config.public?.apiBase || '/api/v1').replace(/\/+$/, '')
      const res = await fetch(`${apiBase}/ext/social-card/hook/social_card.icons`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}',
      })
      if (res.ok) {
        const data = await res.json()
        const remote = data?.custom_icons || data?.data?.custom_icons
        if (remote && typeof remote === 'object') {
          customIcons.value = { ...DEFAULT_CUSTOM_ICONS, ...remote }
        }
      }
    } catch {
      // 保留内置默认映射
    }
  }

  function transform(html: string): string {
    if (!html || !import.meta.client || !isEnabled('social-card')) return html
    if (!/<social-card\b/i.test(html)) return html

    const doc = new DOMParser().parseFromString(`<div>${html}</div>`, 'text/html')
    const root = doc.body.firstElementChild
    if (!root) return html

    for (const node of Array.from(root.querySelectorAll('social-card'))) {
      const rawPlatform = (node.getAttribute('platform') || 'web').trim().toLowerCase()
      const platform = PLATFORM_BADGES[rawPlatform] ? rawPlatform : 'web'
      const href = safeHref(node.getAttribute('url'), true)
      const title = (node.getAttribute('title') || '').trim() || '查看链接'
      const subtitle = (node.getAttribute('subtitle') || '').trim()
      const desc = (node.getAttribute('description') || node.getAttribute('desc') || node.textContent || '').trim()
      const matchedCustom = safeHref(matchCustomIcon(href, title, subtitle, customIcons.value), true)
      const explicitAvatar = safeHref(node.getAttribute('avatar'), true)
      const avatar = explicitAvatar || matchedCustom
      const badge = (node.getAttribute('badge') || '').trim() || PLATFORM_BADGES[platform]
      const stat1 = (node.getAttribute('stat1') || '').trim()
      const stat2 = (node.getAttribute('stat2') || '').trim()

      const card = doc.createElement(href ? 'a' : 'div')
      card.className = 'sc-card'
      card.setAttribute('data-platform', platform)
      if (href) {
        card.setAttribute('href', href)
        card.setAttribute('target', '_blank')
        card.setAttribute('rel', 'noopener noreferrer')
      }

      const inner = doc.createElement('span')
      inner.className = 'sc-inner'

      const avBox = doc.createElement('span')
      avBox.className = 'sc-avatar'
      if (avatar) {
        const img = doc.createElement('img')
        img.setAttribute('src', avatar)
        img.setAttribute('alt', title)
        img.setAttribute('loading', 'lazy')
        img.setAttribute('decoding', 'async')
        img.setAttribute('referrerpolicy', 'no-referrer')
        if (explicitAvatar && matchedCustom && explicitAvatar !== matchedCustom) {
          img.setAttribute('data-sc-custom-icon', matchedCustom)
        }
        avBox.appendChild(img)
      } else {
        avBox.appendChild(createPlatformSvg(doc, platform))
      }

      const body = doc.createElement('span')
      body.className = 'sc-body'

      const head = doc.createElement('span')
      head.className = 'sc-head'
      const titleEl = doc.createElement('span')
      titleEl.className = 'sc-title'
      titleEl.textContent = title
      const badgeEl = doc.createElement('span')
      badgeEl.className = 'sc-badge'
      badgeEl.textContent = badge
      head.append(titleEl, badgeEl)
      body.appendChild(head)

      if (subtitle) {
        const subEl = doc.createElement('span')
        subEl.className = 'sc-sub'
        subEl.textContent = subtitle
        body.appendChild(subEl)
      }
      if (desc) {
        const descEl = doc.createElement('span')
        descEl.className = 'sc-desc'
        descEl.textContent = desc
        body.appendChild(descEl)
      }
      if (stat1 || stat2) {
        const statsEl = doc.createElement('span')
        statsEl.className = 'sc-stats'
        for (const st of [stat1, stat2]) {
          if (!st) continue
          const sEl = doc.createElement('span')
          sEl.className = 'sc-stat'
          sEl.textContent = st
          statsEl.appendChild(sEl)
        }
        body.appendChild(statsEl)
      }

      const ext = doc.createElement('span')
      ext.className = 'sc-ext'
      ext.setAttribute('aria-hidden', 'true')
      ext.textContent = '↗'

      inner.append(avBox, body)
      card.append(inner, ext)
      node.replaceWith(card)
    }

    return root.innerHTML
  }

  return { load, transform }
}
