import { createBlock, type PageBlock, type PageLayoutDoc } from './types'

export interface LegacyArticleHtmlInput {
  title?: string
  excerpt?: string
  coverUrl?: string
  bodyHtml?: string
  preprocessHtml?: (html: string) => string
  registeredTags?: Set<string>
}

export type BlockConverterFn = (el: Element) => PageBlock | PageBlock[] | null

const blockConverters = new Map<string, BlockConverterFn>()

/** 注册插件自定义标签到可视化积木的转换钩子（第 2 层扩展机制）。 */
export function registerBlockConverter(tag: string, fn: BlockConverterFn): void {
  const key = String(tag || '').trim().toLowerCase()
  if (!key || typeof fn !== 'function') return
  blockConverters.set(key, fn)
}

export function unregisterBlockConverter(tag: string): void {
  blockConverters.delete(String(tag || '').trim().toLowerCase())
}

export function hasBlockConverter(tag: string): boolean {
  return blockConverters.has(String(tag || '').trim().toLowerCase())
}

const NOISE_SELECTOR = [
  'script',
  'style',
  'noscript',
  'svg',
  'form',
  'input',
  'textarea',
  'select',
  'meta',
  'link',
  'iframe',
  '.elementor-screen-only',
  '.screen-reader-text',
  '[aria-hidden="true"]',
].join(',')

const BLOCK_LEVEL_TAGS = new Set([
  'address',
  'article',
  'aside',
  'blockquote',
  'dd',
  'div',
  'dl',
  'dt',
  'figcaption',
  'figure',
  'footer',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'header',
  'hr',
  'li',
  'main',
  'nav',
  'ol',
  'p',
  'pre',
  'section',
  'table',
  'ul',
  'video',
])

const INLINE_ALLOWED_TAGS = new Set(['strong', 'b', 'em', 'i', 'u', 's', 'del', 'a', 'code', 'br', 'sub', 'sup'])
const BLOCK_ALLOWED_TAGS = new Set([
  'p', 'ul', 'ol', 'li', 'blockquote', 'pre', 'code', 'table', 'thead', 'tbody', 'tr', 'th', 'td',
  'strong', 'b', 'em', 'i', 'u', 's', 'del', 'a', 'br', 'sub', 'sup', 'h3', 'h4', 'h5',
])

function safeHref(raw: string | null | undefined): string {
  const s = String(raw || '').trim()
  if (/^(https?:\/\/|\/(?!\/)|mailto:|tel:|#)/i.test(s)) return s
  return ''
}

function safeMediaSrc(raw: string | null | undefined): string {
  const s = String(raw || '').trim()
  if (!s || /^data:image\/svg/i.test(s) || /^javascript:/i.test(s)) return ''
  return s
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function cleanNodeHtml(node: Node, allowBlocks = false, registeredTags?: Set<string>): string {
  if (node.nodeType === Node.TEXT_NODE) {
    return escapeHtml((node.textContent || '').replace(/\u00a0/g, ' '))
  }
  if (node.nodeType !== Node.ELEMENT_NODE) return ''
  const el = node as HTMLElement
  const tag = el.tagName.toLowerCase()
  if (tag === 'br') return '<br>'
  if (isExtractableMediaNode(el, registeredTags)) return ''

  const inner = Array.from(el.childNodes).map((c) => cleanNodeHtml(c, allowBlocks, registeredTags)).join('')
  const allowed = allowBlocks ? BLOCK_ALLOWED_TAGS : INLINE_ALLOWED_TAGS

  if (tag === 'a') {
    const href = safeHref(el.getAttribute('href'))
    if (!inner.trim()) return ''
    if (!href) return inner
    const target = el.getAttribute('target') === '_blank' ? ' target="_blank" rel="noopener noreferrer"' : ''
    return `<a href="${escapeHtml(href)}"${target}>${inner}</a>`
  }

  if (tag === 'h6') {
    return inner.trim() ? `<p><strong>${inner}</strong></p>` : ''
  }

  if (allowed.has(tag)) {
    return `<${tag}>${inner}</${tag}>`
  }

  return inner
}

function sanitizeInlineHtml(el: Element, registeredTags?: Set<string>): string {
  const raw = Array.from(el.childNodes).map((c) => cleanNodeHtml(c, false, registeredTags)).join('').trim()
  return raw.replace(/^(<br>\s*)+|(\s*<br>)+$/g, '')
}

function sanitizeRichBlockHtml(el: Element, registeredTags?: Set<string>): string {
  const tag = el.tagName.toLowerCase()
  if (tag === 'ul' || tag === 'ol' || tag === 'blockquote' || tag === 'table' || tag === 'pre') {
    const inner = Array.from(el.childNodes).map((c) => cleanNodeHtml(c, true, registeredTags)).join('').trim()
    return inner ? `<${tag}>${inner}</${tag}>` : ''
  }
  const clean = sanitizeInlineHtml(el, registeredTags)
  return clean ? `<p>${clean}</p>` : ''
}

function isCustomElementTag(tag: string): boolean {
  return tag.includes('-')
}

function getMediaSrcAttr(el: Element): string {
  return safeMediaSrc(
    el.getAttribute('data-orig')
    || el.getAttribute('src')
    || el.getAttribute('data-src')
    || el.getAttribute('data-lazy-src')
    || el.getAttribute('data-original'),
  )
}

function isExtractableMediaNode(el: Element, registeredTags?: Set<string>): boolean {
  const tag = el.tagName.toLowerCase()
  if (tag === 'img' || blockConverters.has(tag) || registeredTags?.has(tag)) return true
  return isCustomElementTag(tag) && Boolean(getMediaSrcAttr(el))
}

function extractCustomMediaCaption(el: Element): string {
  return (
    el.getAttribute('des')
    || el.getAttribute('data-caption')
    || el.getAttribute('caption')
    || el.textContent
    || ''
  ).replace(/\s+/g, ' ').trim()
}

function extractImageData(img: Element): { src: string; alt: string; caption: string } | null {
  const src = getMediaSrcAttr(img)
  if (!src) return null
  const w = Number(img.getAttribute('width') || 0)
  const h = Number(img.getAttribute('height') || 0)
  if ((w > 0 && w <= 4) || (h > 0 && h <= 4)) return null
  const tag = img.tagName.toLowerCase()
  const caption = isCustomElementTag(tag)
    ? extractCustomMediaCaption(img)
    : (img.getAttribute('des') || img.getAttribute('data-caption') || '').replace(/\s+/g, ' ').trim()
  return { src, alt: (img.getAttribute('alt') || '').trim(), caption }
}

function findExtractableMediaNodes(root: Element, registeredTags?: Set<string>): Element[] {
  const out: Element[] = []
  const walk = (el: Element) => {
    for (const child of Array.from(el.children)) {
      if (isExtractableMediaNode(child, registeredTags)) {
        out.push(child)
      } else {
        walk(child)
      }
    }
  }
  walk(root)
  return out
}

function makeImageBlock(src: string, alt = '', caption = '', href = ''): PageBlock {
  const b = createBlock('image')
  b.data = {
    ...b.data,
    src,
    alt,
    caption,
    href: safeHref(href),
    widthMode: 'full',
  }
  return b
}

function makeHeadingBlock(title: string, level: 'h1' | 'h2' | 'h3' | 'h4' | 'h5', subtitle = ''): PageBlock {
  const b = createBlock('heading')
  b.data = {
    eyebrow: '',
    title: title.trim(),
    subtitle: subtitle.trim(),
    level,
    divider: false,
  }
  b.style = { paddingTop: 8, paddingBottom: 6, align: 'left' }
  return b
}

function makeParagraphBlock(html: string): PageBlock {
  const b = createBlock('paragraph')
  b.data = { html, indent: false }
  return b
}

function makeRichTextBlock(html: string): PageBlock {
  const b = createBlock('richtext')
  b.data = { html }
  return b
}

function isPureButtonLink(el: Element): boolean {
  if (el.tagName.toLowerCase() !== 'a') return false
  const cls = el.className || ''
  return /\b(elementor-button|wp-block-button__link|btn|cp-btn)\b/.test(cls)
}

const PLUGIN_URL_ATTRS = new Set(['src', 'href', 'poster', 'data-orig', 'data-src', 'data-lazy-src', 'data-original'])

function makePluginNodeBlock(el: Element, fallbackCaption = ''): PageBlock {
  const tag = el.tagName.toLowerCase()
  const attrs: Record<string, string> = {}
  const rawList: Array<[string, string]> = el.attributes
    ? Array.from(el.attributes).map((a) => [a.name, a.value])
    : Object.entries(((el as any)._attrs || {}) as Record<string, string>)

  for (const [rawK, rawV] of rawList) {
    const k = String(rawK || '').trim().toLowerCase()
    if (!k || k.startsWith('on') || k === 'style' || k === 'srcdoc') continue
    if (!/^[a-z][a-z0-9_-]{0,47}$/.test(k)) continue
    let v = String(rawV ?? '')
    if (PLUGIN_URL_ATTRS.has(k)) {
      v = k === 'href' ? safeHref(v) : safeMediaSrc(v)
      if (!v) continue
    }
    attrs[k] = v
  }
  const caption = (fallbackCaption || el.getAttribute('des') || el.textContent || '').replace(/\s+/g, ' ').trim()
  const b = createBlock('plugin_node')
  b.data = { tag, attrs, caption }
  return b
}

function hasBlockChild(el: Element, registeredTags?: Set<string>): boolean {
  return Array.from(el.children).some((c) => {
    const tag = c.tagName.toLowerCase()
    return BLOCK_LEVEL_TAGS.has(tag) || isExtractableMediaNode(c, registeredTags) || isCustomElementTag(tag) || isPureButtonLink(c) || hasBlockChild(c, registeredTags)
  })
}

function textOnly(html: string): string {
  return html.replace(/<[^>]+>/g, '').replace(/\s+/g, ' ').trim()
}

function collapseExcessBlocks(blocks: PageBlock[], maxCount = 55): PageBlock[] {
  if (blocks.length <= maxCount) return blocks

  const merged: PageBlock[] = []
  let textBuffer: string[] = []

  const flushText = () => {
    if (!textBuffer.length) return
    const combined = textBuffer.join('\n')
    merged.push(makeRichTextBlock(combined))
    textBuffer = []
  }

  for (const b of blocks) {
    if (b.type === 'paragraph' || b.type === 'richtext') {
      const h = String(b.data?.html || '').trim()
      if (h) textBuffer.push(h)
      continue
    }
    if (b.type === 'heading' && (b.data?.level === 'h4' || b.data?.level === 'h5')) {
      const t = String(b.data?.title || '').trim()
      if (t) textBuffer.push(`<h4>${escapeHtml(t)}</h4>`)
      continue
    }
    flushText()
    merged.push(b)
  }
  flushText()

  if (merged.length <= 75) return merged

  // 极端超长页面再次合并，确保严格低于后端 maxPageBlocks=80 限制
  const compacted: PageBlock[] = []
  let bucket: string[] = []
  const flushBucket = () => {
    if (!bucket.length) return
    compacted.push(makeRichTextBlock(bucket.join('\n')))
    bucket = []
  }
  for (const b of merged) {
    if (b.type === 'paragraph' || b.type === 'richtext') {
      bucket.push(String(b.data?.html || ''))
      if (compacted.length + 1 >= 70 && bucket.length > 0) continue
    } else if (compacted.length < 70) {
      flushBucket()
      compacted.push(b)
    } else if (b.type === 'heading') {
      bucket.push(`<h3>${escapeHtml(String(b.data?.title || ''))}</h3>`)
    }
  }
  flushBucket()
  return compacted.slice(0, 75)
}

export function convertArticleHtmlToLayoutDoc(input: LegacyArticleHtmlInput): PageLayoutDoc {
  const blocks: PageBlock[] = []
  const seenImages = new Set<string>()
  const title = (input.title || '').trim()
  const excerpt = (input.excerpt || '').trim()
  const coverUrl = safeMediaSrc(input.coverUrl)
  const registeredTags = input.registeredTags
  const rawInput = input.bodyHtml || ''
  const rawHtml = (input.preprocessHtml ? input.preprocessHtml(rawInput) : rawInput).trim()

  if (rawHtml && typeof DOMParser !== 'undefined') {
    const parser = new DOMParser()
    const parsed = parser.parseFromString(`<div>${rawHtml}</div>`, 'text/html')
    const root = parsed.body.firstElementChild as HTMLElement | null

    if (root) {
      root.querySelectorAll(NOISE_SELECTOR).forEach((el) => el.remove())

      const pushImg = (imgEl: Element, caption = '', href = '') => {
        const info = extractImageData(imgEl)
        if (!info) return
        seenImages.add(info.src)
        blocks.push(makeImageBlock(info.src, info.alt, caption || info.caption, href))
      }

      const pushMediaOrCustom = (el: Element, caption = '', href = ''): boolean => {
        const tag = el.tagName.toLowerCase()
        // 优先级 1：已在编辑器注册表中登记的在线插件标签，完整保留为 plugin_node 积木
        if (registeredTags?.has(tag)) {
          const pn = makePluginNodeBlock(el, caption)
          const src = getMediaSrcAttr(el)
          if (src) seenImages.add(src)
          blocks.push(pn)
          return true
        }
        // 优先级 2：插件注册了自定义转换钩子
        const converter = blockConverters.get(tag)
        if (converter) {
          try {
            const res = converter(el)
            if (res) {
              const arr = Array.isArray(res) ? res : [res]
              for (const b of arr) {
                if (!b) continue
                if (b.type === 'image' && b.data?.src) seenImages.add(String(b.data.src))
                blocks.push(b)
              }
              return true
            }
          } catch {
            // 单个插件 converter 异常不影响整篇文章转换
          }
        }
        const mediaSrc = getMediaSrcAttr(el)
        if (mediaSrc && (tag.includes('video') || /\.(mp4|webm|ogg)(\?|#|$)/i.test(mediaSrc))) {
          const vb = createBlock('video')
          vb.data = {
            ...vb.data,
            src: mediaSrc,
            poster: safeMediaSrc(el.getAttribute('poster')),
            caption: caption || extractCustomMediaCaption(el),
          }
          blocks.push(vb)
          return true
        }
        if (mediaSrc) {
          pushImg(el, caption, href)
          return true
        }
        return false
      }

      const walkContainerChildren = (container: Element) => {
        let inlineRun = ''

        const flushInlineRun = () => {
          const clean = inlineRun.replace(/^(<br>\s*)+|(\s*<br>)+$/g, '').trim()
          inlineRun = ''
          if (!clean) return
          if (!textOnly(clean)) return
          blocks.push(makeParagraphBlock(`<p>${clean}</p>`))
        }

        for (const child of Array.from(container.childNodes)) {
          if (child.nodeType === Node.TEXT_NODE) {
            const t = (child.textContent || '').replace(/\s+/g, ' ')
            if (t.trim()) inlineRun += escapeHtml(t)
            continue
          }
          if (child.nodeType !== Node.ELEMENT_NODE) continue
          const el = child as Element
          const tag = el.tagName.toLowerCase()

          if (isExtractableMediaNode(el, registeredTags)) {
            flushInlineRun()
            pushMediaOrCustom(el)
            continue
          }

          if (tag === 'figure') {
            flushInlineRun()
            const mediaNodes = findExtractableMediaNodes(el, registeredTags)
            const cap = (el.querySelector('figcaption')?.textContent || '').trim()
            if (mediaNodes.length > 0) {
              const link = el.querySelector('a')?.getAttribute('href') || ''
              mediaNodes.forEach((m, idx) => pushMediaOrCustom(m, idx === 0 ? cap : '', link))
            } else {
              const h = sanitizeInlineHtml(el, registeredTags)
              if (h && textOnly(h)) blocks.push(makeParagraphBlock(`<p>${h}</p>`))
            }
            continue
          }

          if (isPureButtonLink(el)) {
            const label = (el.textContent || '').replace(/\s+/g, ' ').trim()
            const href = safeHref(el.getAttribute('href'))
            if (label) {
              flushInlineRun()
              const btn = createBlock('button')
              btn.data = {
                items: [{
                  text: label,
                  href: href || '#',
                  variant: 'primary',
                  size: 'md',
                  newTab: el.getAttribute('target') === '_blank',
                  bgColor: '',
                  textColor: '',
                }],
                gap: 12,
              }
              blocks.push(btn)
              continue
            }
          }

          if (tag === 'a' && el.children.length === 1 && isExtractableMediaNode(el.children[0], registeredTags)) {
            const clone = el.cloneNode(true) as Element
            findExtractableMediaNodes(clone, registeredTags).forEach((n) => n.remove())
            if (!(clone.textContent || '').trim()) {
              flushInlineRun()
              pushMediaOrCustom(el.children[0], '', el.getAttribute('href') || '')
              continue
            }
          }

          if (tag === 'video') {
            flushInlineRun()
            const vSrc = safeMediaSrc(el.getAttribute('src') || el.querySelector('source')?.getAttribute('src'))
            if (vSrc) {
              const vb = createBlock('video')
              vb.data = {
                ...vb.data,
                src: vSrc,
                poster: safeMediaSrc(el.getAttribute('poster')),
              }
              blocks.push(vb)
            }
            continue
          }

          if (tag === 'hr') {
            flushInlineRun()
            blocks.push(createBlock('spacer'))
            continue
          }

          if (tag === 'h1' || tag === 'h2' || tag === 'h3' || tag === 'h4' || tag === 'h5') {
            flushInlineRun()
            const txt = (el.textContent || '').replace(/\s+/g, ' ').trim()
            if (txt) blocks.push(makeHeadingBlock(txt, tag))
            continue
          }

          if (tag === 'h6') {
            flushInlineRun()
            const txt = sanitizeInlineHtml(el)
            if (txt && textOnly(txt)) {
              blocks.push(makeParagraphBlock(`<p><strong>${txt}</strong></p>`))
            }
            continue
          }

          if (tag === 'p') {
            flushInlineRun()
            const imgs = findExtractableMediaNodes(el, registeredTags)
            const html = sanitizeInlineHtml(el, registeredTags)
            const plain = textOnly(html)
            if (imgs.length && !plain) {
              imgs.forEach((im) => {
                const parentLink = im.closest('a')?.getAttribute('href') || ''
                pushMediaOrCustom(im, '', parentLink)
              })
            } else {
              if (html && plain) {
                blocks.push(makeParagraphBlock(`<p>${html}</p>`))
              }
              if (imgs.length) {
                imgs.forEach((im) => {
                  const parentLink = im.closest('a')?.getAttribute('href') || ''
                  pushMediaOrCustom(im, '', parentLink)
                })
              }
            }
            continue
          }

          if (tag === 'ul' || tag === 'ol' || tag === 'blockquote' || tag === 'table' || tag === 'pre') {
            flushInlineRun()
            const nestedImgs = tag === 'pre' ? [] : findExtractableMediaNodes(el, registeredTags)
            const html = sanitizeRichBlockHtml(el, registeredTags)
            if (html && textOnly(html)) blocks.push(makeRichTextBlock(html))
            nestedImgs.forEach((im) => pushMediaOrCustom(im))
            continue
          }

          if (tag === 'button') {
            flushInlineRun()
            const label = (el.textContent || '').replace(/\s+/g, ' ').trim()
            if (label) blocks.push(makeParagraphBlock(`<p><strong>${escapeHtml(label)}</strong></p>`))
            continue
          }

          // 第 3 层：未命中第 1/2 层的通用 Custom Element 兜底（绝不静默丢弃）
          if (isCustomElementTag(tag)) {
            flushInlineRun()
            if (pushMediaOrCustom(el)) continue
            if (el.children.length > 0) {
              walkContainerChildren(el)
            } else {
              const txt = sanitizeInlineHtml(el)
              if (txt && textOnly(txt)) blocks.push(makeParagraphBlock(`<p>${txt}</p>`))
            }
            continue
          }

          if (BLOCK_LEVEL_TAGS.has(tag) || hasBlockChild(el, registeredTags)) {
            flushInlineRun()
            walkContainerChildren(el)
            continue
          }

          // 普通内联元素直接并入 inlineRun
          const piece = cleanNodeHtml(el, false, registeredTags)
          if (piece) inlineRun += piece
        }

        flushInlineRun()
      }

      walkContainerChildren(root)
    }
  }

  // 自动补齐文章标题与封面图（避免纯摘要或首图缺失）
  const firstHeadingText = blocks[0]?.type === 'heading' ? String(blocks[0].data?.title || '').trim() : ''
  if (title && firstHeadingText !== title) {
    blocks.unshift(makeHeadingBlock(title, 'h1', excerpt))
  } else if (excerpt && blocks[0]?.type === 'heading' && !blocks[0].data?.subtitle) {
    blocks[0].data.subtitle = excerpt
  }

  if (coverUrl && !seenImages.has(coverUrl)) {
    const insertAt = blocks[0]?.type === 'heading' ? 1 : 0
    blocks.splice(insertAt, 0, makeImageBlock(coverUrl, title))
  }

  if (!blocks.length && excerpt) {
    blocks.push(makeParagraphBlock(`<p>${escapeHtml(excerpt)}</p>`))
  }

  return {
    version: 1,
    theme: { maxWidth: '1120px', bgColor: '#ffffff' },
    blocks: collapseExcessBlocks(blocks, 55),
  }
}
