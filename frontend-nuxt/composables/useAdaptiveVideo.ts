export type VideoAspectBucket = 'portrait' | 'square' | 'landscape'

export interface AdaptiveVideoDataset {
  srcLandscape?: string
  srcPortrait?: string
  srcSquare?: string
  posterLandscape?: string
  posterPortrait?: string
  posterSquare?: string
}

export interface AdaptiveVideoSelection {
  bucket: VideoAspectBucket
  src: string
  poster: string
}

export function resolveAspectBucket(ratio: number): VideoAspectBucket {
  if (!Number.isFinite(ratio) || ratio <= 0) return 'landscape'
  if (ratio < 0.85) return 'portrait'
  if (ratio <= 1.25) return 'square'
  return 'landscape'
}

function firstNonEmpty(...values: Array<string | undefined | null>): string {
  for (const v of values) {
    const trimmed = (v || '').trim()
    if (trimmed) return trimmed
  }
  return ''
}

/**
 * 纯函数：按视口/容器宽高比与确定性回退链选择最合适的视频与封面 URL。
 * - Portrait (< 0.85): portrait -> square -> landscape -> fallback
 * - Square (0.85..1.25): square -> landscape -> portrait -> fallback
 * - Landscape (> 1.25): landscape -> square -> portrait -> fallback
 */
export function pickAdaptiveVideoSource(
  dataset: AdaptiveVideoDataset,
  fallbackSrc: string,
  fallbackPoster: string,
  ratio: number,
): AdaptiveVideoSelection {
  const bucket = resolveAspectBucket(ratio)
  let src = ''
  let poster = ''

  if (bucket === 'portrait') {
    src = firstNonEmpty(dataset.srcPortrait, dataset.srcSquare, dataset.srcLandscape, fallbackSrc)
    poster = firstNonEmpty(dataset.posterPortrait, dataset.posterSquare, dataset.posterLandscape, fallbackPoster)
  } else if (bucket === 'square') {
    src = firstNonEmpty(dataset.srcSquare, dataset.srcLandscape, dataset.srcPortrait, fallbackSrc)
    poster = firstNonEmpty(dataset.posterSquare, dataset.posterLandscape, dataset.posterPortrait, fallbackPoster)
  } else {
    src = firstNonEmpty(dataset.srcLandscape, dataset.srcSquare, dataset.srcPortrait, fallbackSrc)
    poster = firstNonEmpty(dataset.posterLandscape, dataset.posterSquare, dataset.posterPortrait, fallbackPoster)
  }

  return { bucket, src, poster }
}

function readAttr(attrs: string, name: string): string {
  const re = new RegExp(`\\b${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s>]+))`, 'i')
  const m = attrs.match(re)
  return m ? (m[1] ?? m[2] ?? m[3] ?? '') : ''
}

function setAttr(attrs: string, name: string, value: string): string {
  const escaped = value
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
  const re = new RegExp(`\\b${name}\\s*=\\s*(?:"[^"]*"|'[^']*'|[^\\s>]+)`, 'i')
  if (re.test(attrs)) return attrs.replace(re, `${name}="${escaped}"`)
  return `${attrs} ${name}="${escaped}"`
}

/**
 * 纯函数：在客户端 v-html 挂载前重写自适应 <video> 的初始 src / poster / preload="metadata"，
 * 防止移动端在 initAdaptiveVideos() 执行前先请求横屏 16:9 资源导致闪跳与转圈。
 * 保留全部 data-src-* / data-poster-* 属性以便横竖屏切换继续生效；
 * 数据库与 RSS/无 JS 场景仍保持原始回退 src 与 preload="none"。
 */
export function rewriteAdaptiveVideoHtml(html: string, ratio: number): string {
  if (!html || !/data-src-(?:landscape|portrait|square)/i.test(html)) return html
  return html.replace(/<video\b([^>]*)>/gi, (full, rawAttrs: string) => {
    const dataset: AdaptiveVideoDataset = {
      srcLandscape: readAttr(rawAttrs, 'data-src-landscape') || undefined,
      srcPortrait: readAttr(rawAttrs, 'data-src-portrait') || undefined,
      srcSquare: readAttr(rawAttrs, 'data-src-square') || undefined,
      posterLandscape: readAttr(rawAttrs, 'data-poster-landscape') || undefined,
      posterPortrait: readAttr(rawAttrs, 'data-poster-portrait') || undefined,
      posterSquare: readAttr(rawAttrs, 'data-poster-square') || undefined,
    }
    if (!dataset.srcLandscape && !dataset.srcPortrait && !dataset.srcSquare) return full

    const fallbackSrc = readAttr(rawAttrs, 'src')
    const fallbackPoster = readAttr(rawAttrs, 'poster')
    const picked = pickAdaptiveVideoSource(dataset, fallbackSrc, fallbackPoster, ratio)

    let next = rawAttrs
    if (picked.src) next = setAttr(next, 'src', picked.src)
    if (picked.poster) next = setAttr(next, 'poster', picked.poster)
    next = setAttr(next, 'preload', 'metadata')
    return `<video${next}>`
  })
}

function readAdaptiveDataset(el: HTMLVideoElement): AdaptiveVideoDataset {
  return {
    srcLandscape: el.getAttribute('data-src-landscape') || undefined,
    srcPortrait: el.getAttribute('data-src-portrait') || undefined,
    srcSquare: el.getAttribute('data-src-square') || undefined,
    posterLandscape: el.getAttribute('data-poster-landscape') || undefined,
    posterPortrait: el.getAttribute('data-poster-portrait') || undefined,
    posterSquare: el.getAttribute('data-poster-square') || undefined,
  }
}

function currentViewportRatio(): number {
  if (typeof window === 'undefined') return 16 / 9
  const w = window.innerWidth || document.documentElement.clientWidth || 1280
  const h = window.innerHeight || document.documentElement.clientHeight || 720
  return h > 0 ? w / h : 16 / 9
}

interface AdaptiveEntry {
  el: HTMLVideoElement
  dataset: AdaptiveVideoDataset
  fallbackSrc: string
  fallbackPoster: string
  bucket: VideoAspectBucket | ''
}

/**
 * 绑定容器内所有带 data-src-{landscape,portrait,square} 的自适应 <video>。
 * 返回清理函数，用于卸载或正文重建时移除监听。
 */
export function initAdaptiveVideos(root: HTMLElement): () => void {
  if (typeof window === 'undefined') return () => {}

  const candidates = Array.from(
    root.querySelectorAll('video[data-src-landscape], video[data-src-portrait], video[data-src-square]'),
  ) as HTMLVideoElement[]

  if (!candidates.length) return () => {}

  const entries: AdaptiveEntry[] = candidates.map((el) => ({
    el,
    dataset: readAdaptiveDataset(el),
    fallbackSrc: el.getAttribute('src') || '',
    fallbackPoster: el.getAttribute('poster') || '',
    bucket: '',
  }))

  const applyEntry = (entry: AdaptiveEntry, ratio: number, initial: boolean) => {
    const picked = pickAdaptiveVideoSource(entry.dataset, entry.fallbackSrc, entry.fallbackPoster, ratio)
    if (!initial && entry.bucket === picked.bucket) return
    entry.bucket = picked.bucket

    const el = entry.el
    // 确保移除任何意外嵌套的 <source>，避免覆盖 video.src
    el.querySelectorAll('source').forEach((s) => s.remove())

    if (initial) {
      if (picked.poster) el.setAttribute('poster', picked.poster)
      if (picked.src && el.getAttribute('src') !== picked.src) {
        el.setAttribute('src', picked.src)
      }
      el.setAttribute('preload', 'metadata')
      return
    }

    if (picked.poster) el.setAttribute('poster', picked.poster)
    if (!picked.src || el.getAttribute('src') === picked.src) return

    const wasPaused = el.paused
    const savedTime = Number.isFinite(el.currentTime) ? el.currentTime : 0

    const onLoaded = () => {
      if (savedTime > 0 && Number.isFinite(el.duration) && el.duration > 0) {
        el.currentTime = Math.min(savedTime, Math.max(0, el.duration - 0.1))
      }
      if (!wasPaused) {
        void el.play().catch(() => {})
      }
    }
    el.addEventListener('loadedmetadata', onLoaded, { once: true })
    el.setAttribute('src', picked.src)
    el.setAttribute('preload', 'metadata')
    el.load()
  }

  const ratio = currentViewportRatio()
  for (const entry of entries) applyEntry(entry, ratio, true)

  let timer: ReturnType<typeof setTimeout> | null = null
  const onResize = () => {
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => {
      timer = null
      const nextRatio = currentViewportRatio()
      for (const entry of entries) applyEntry(entry, nextRatio, false)
    }, 200)
  }

  window.addEventListener('resize', onResize, { passive: true })
  window.addEventListener('orientationchange', onResize, { passive: true })

  return () => {
    if (timer) clearTimeout(timer)
    window.removeEventListener('resize', onResize)
    window.removeEventListener('orientationchange', onResize)
  }
}
