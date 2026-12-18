interface FankeEditorApi {
  registerNode: (reg: any) => void
}
interface Window {
  FankeEditor?: FankeEditorApi
}

;(function () {
  const host = window.FankeEditor
  if (!host || typeof host.registerNode !== 'function') return

  const PLATFORMS = [
    { value: 'github', label: 'GitHub', badge: 'GitHub' },
    { value: 'coolapk', label: '酷安', badge: '酷安' },
    { value: 'bilibili', label: 'Bilibili', badge: 'B站' },
    { value: 'weibo', label: '微博', badge: '微博' },
    { value: 'wechat', label: '微信公众号', badge: '公众号' },
    { value: 'x', label: 'X / Twitter', badge: 'X' },
    { value: 'facebook', label: 'Facebook', badge: 'Facebook' },
    { value: 'web', label: '通用网页', badge: 'Web' },
  ] as const

  const PLATFORM_SET = new Set<string>(PLATFORMS.map((p) => p.value))
  const DEFAULT_BADGE: Record<string, string> = Object.fromEntries(PLATFORMS.map((p) => [p.value, p.badge]))

  const ICON_SVG: Record<string, string> = {
    github: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"/></svg>',
    coolapk: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3Z"/><path d="M14.5 9.5a3.5 3.5 0 1 0 0 5"/></svg>',
    bilibili: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M8 4l2.5 2.5M16 4l-2.5 2.5"/><rect x="3" y="6.5" width="18" height="12.5" rx="3"/><path d="M8.5 11.5v2M15.5 11.5v2"/></svg>',
    weibo: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M10 19c4.4 0 8-2.3 8-5.2 0-1.9-1.5-3.4-3.7-4.1-.3-.1-.2-.5.1-.7.7-.5 1.1-1.3.8-2-.4-.8-1.5-1-2.6-.6-.4.1-.7-.1-.7-.5C11.9 4.8 11 4 9.7 4 6.7 4 3 7.5 3 12.3 3 16.2 6.1 19 10 19Z"/><circle cx="9.5" cy="13.5" r="2"/></svg>',
    wechat: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 16.5c-3.6 0-6.5-2.3-6.5-5.2S5.9 6 9.5 6s6.5 2.3 6.5 5.3c0 1.2-.5 2.3-1.3 3.2l.8 2.2-2.4-.9c-1.1.4-2.3.7-3.6.7Z"/><path d="M15.5 11.5c2.9 0 5.5 1.9 5.5 4.3 0 1-.4 1.9-1.1 2.6l.6 1.8-2-.7c-.9.3-1.9.5-3 .5-2.1 0-3.9-.8-4.8-2"/></svg>',
    x: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231 5.45-6.231Zm-1.161 17.52h1.833L7.084 4.126H5.117L17.083 19.77Z"/></svg>',
    facebook: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M14 13.5h2.5l1-4H14v-2c0-1.03 0-2 2-2h1.5V2.14c-.326-.043-1.557-.14-2.857-.14C11.928 2 10 3.657 10 6.7v2.8H7v4h3V22h4v-8.5Z"/></svg>',
    web: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8M12 3a14.5 14.5 0 0 1 0 18M12 3a14.5 14.5 0 0 0 0 18"/></svg>',
  }

  function normPlatform(raw: string): string {
    const p = String(raw || '').trim().toLowerCase()
    return PLATFORM_SET.has(p) ? p : 'web'
  }

  function safeUrl(raw: string, allowRelative = false): string {
    const s = String(raw || '').trim()
    if (!s || /[\u0000-\u001f\u007f]/.test(s)) return ''
    if (allowRelative && s.startsWith('/') && !s.startsWith('//') && !s.startsWith('/\\')) return s
    if (/^https?:\/\//i.test(s)) return s
    return ''
  }

  function buildEditorHtml(attrs: Record<string, string>, caption: string): string {
    const platform = normPlatform(attrs.platform)
    const url = safeUrl(attrs.url, true)
    const title = String(attrs.title || '').trim() || '未命名链接'
    const subtitle = String(attrs.subtitle || '').trim()
    const desc = String(attrs.description || attrs.desc || caption || '').trim()
    const avatar = safeUrl(attrs.avatar, true)
    const badge = String(attrs.badge || '').trim() || DEFAULT_BADGE[platform] || 'Web'
    const stat1 = String(attrs.stat1 || '').trim()
    const stat2 = String(attrs.stat2 || '').trim()

    const parser = new DOMParser()
    const doc = parser.parseFromString('<div class="sc-card" data-fanke-node="social-card" contenteditable="false"></div>', 'text/html')
    const root = doc.body.firstElementChild as HTMLElement
    root.setAttribute('data-platform', platform)
    if (url) root.setAttribute('data-url', url)
    root.setAttribute('data-title', title)
    if (subtitle) root.setAttribute('data-subtitle', subtitle)
    if (desc) root.setAttribute('data-description', desc)
    if (avatar) root.setAttribute('data-avatar', avatar)
    if (attrs.badge) root.setAttribute('data-badge', String(attrs.badge))
    if (stat1) root.setAttribute('data-stat1', stat1)
    if (stat2) root.setAttribute('data-stat2', stat2)

    const inner = doc.createElement('div')
    inner.className = 'sc-inner'

    const avBox = doc.createElement('div')
    avBox.className = 'sc-avatar'
    if (avatar) {
      const img = doc.createElement('img')
      img.setAttribute('src', avatar)
      img.setAttribute('alt', title)
      img.setAttribute('referrerpolicy', 'no-referrer')
      img.setAttribute('decoding', 'async')
      avBox.appendChild(img)
    } else {
      avBox.innerHTML = ICON_SVG[platform] || ICON_SVG.web
    }

    const body = doc.createElement('div')
    body.className = 'sc-body'

    const head = doc.createElement('div')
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
      const subEl = doc.createElement('div')
      subEl.className = 'sc-sub'
      subEl.textContent = subtitle
      body.appendChild(subEl)
    }
    if (desc) {
      const descEl = doc.createElement('div')
      descEl.className = 'sc-desc'
      descEl.textContent = desc
      body.appendChild(descEl)
    }
    if (stat1 || stat2) {
      const statsEl = doc.createElement('div')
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
    root.append(inner, ext)
    return root.outerHTML
  }

  function readAttrsFromEl(el: HTMLElement): Record<string, string> {
    const out: Record<string, string> = {
      platform: normPlatform(el.getAttribute('data-platform') || 'web'),
      url: el.getAttribute('data-url') || '',
      title: el.getAttribute('data-title') || '',
      subtitle: el.getAttribute('data-subtitle') || '',
      description: el.getAttribute('data-description') || el.getAttribute('data-desc') || '',
      avatar: el.getAttribute('data-avatar') || '',
      badge: el.getAttribute('data-badge') || '',
      stat1: el.getAttribute('data-stat1') || '',
      stat2: el.getAttribute('data-stat2') || '',
    }
    for (const k of Object.keys(out)) {
      if (!out[k] && k !== 'platform') delete out[k]
    }
    return out
  }

  host.registerNode({
    tag: 'social-card',
    label: '社交信息卡',
    insertLabel: '社交信息卡',
    fetchHook: 'link.unfurl',
    defaultAttrs: () => ({
      platform: 'github',
      url: 'https://github.com/iammsf/fanke',
      title: 'Fanke',
      subtitle: 'iammsf/fanke',
      description: '现代化全栈博客与可视化内容创作系统。',
      badge: 'GitHub',
      stat1: 'Go + Nuxt',
    }),
    toEditor(attrs: Record<string, string>, caption: string) {
      return buildEditorHtml(attrs || {}, caption || '')
    },
    fromEditor(el: HTMLElement) {
      const attrs = readAttrsFromEl(el)
      return { attrs, caption: attrs.description || '' }
    },
    panel: {
      sections: [
        {
          title: '基本信息',
          fields: [
            {
              key: 'platform',
              label: '平台类型',
              type: 'select',
              options: PLATFORMS.map((p) => ({ label: p.label, value: p.value })),
            },
            { key: 'url', label: '目标链接', type: 'text', placeholder: 'https://...' },
            { key: 'title', label: '卡片标题', type: 'text', placeholder: '项目名 / 账号名 / 文章标题' },
            { key: 'subtitle', label: '副标题', type: 'text', placeholder: '@handle / owner/repo / 域名' },
            { key: 'description', label: '简介（最多2行）', type: 'text', placeholder: '一句话介绍' },
          ],
        },
        {
          title: '头像与数据点缀',
          fields: [
            { key: 'avatar', label: '头像/封面 URL（可选）', type: 'text', placeholder: '留空自动显示平台图标' },
            { key: 'badge', label: '徽标文字（可选）', type: 'text', placeholder: '如 GitHub / 官方 / 认证' },
            { key: 'stat1', label: '数据胶囊 1（可选）', type: 'text', placeholder: '如 ★ 1.2k' },
            { key: 'stat2', label: '数据胶囊 2（可选）', type: 'text', placeholder: '如 TypeScript' },
          ],
        },
      ],
    },
    read(el: HTMLElement) {
      return {
        platform: normPlatform(el.getAttribute('data-platform') || 'web'),
        url: el.getAttribute('data-url') || '',
        title: el.getAttribute('data-title') || '',
        subtitle: el.getAttribute('data-subtitle') || '',
        description: el.getAttribute('data-description') || el.getAttribute('data-desc') || '',
        avatar: el.getAttribute('data-avatar') || '',
        badge: el.getAttribute('data-badge') || '',
        stat1: el.getAttribute('data-stat1') || '',
        stat2: el.getAttribute('data-stat2') || '',
      }
    },
    apply(el: HTMLElement, values: Record<string, any>) {
      const attrs: Record<string, string> = {
        platform: normPlatform(values.platform || 'web'),
        url: String(values.url ?? '').trim(),
        title: String(values.title ?? '').trim(),
        subtitle: String(values.subtitle ?? '').trim(),
        description: String(values.description ?? '').trim(),
        avatar: String(values.avatar ?? '').trim(),
        badge: String(values.badge ?? '').trim(),
        stat1: String(values.stat1 ?? '').trim(),
        stat2: String(values.stat2 ?? '').trim(),
      }
      const freshHtml = buildEditorHtml(attrs, attrs.description)
      const doc = new DOMParser().parseFromString(freshHtml, 'text/html')
      const fresh = doc.body.firstElementChild as HTMLElement | null
      if (!fresh) return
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
    onImageError(el: HTMLElement, img: HTMLImageElement) {
      const avBox = img.closest('.sc-avatar')
      if (!avBox || !el.contains(avBox)) return
      const platform = normPlatform(el.getAttribute('data-platform') || 'web')
      avBox.innerHTML = ICON_SVG[platform] || ICON_SVG.web
    },
  })
})()
