<script setup lang="ts">
// 文章详情:非对称Hero刊头 / 两栏正文+Sticky伴侣栏 / 三层代码块窗口 / 邻篇导航 / 评论区
import type { Post, PostNavItem } from '~/types'
import PageBlockRenderer from '~/components/page-blocks/PageBlockRenderer.vue'
import { normalizeLayoutDoc } from '~/components/page-blocks/types'

interface TocItem {
  id: string
  text: string
  level: 2 | 3
}

type FontScale = 'sm' | 'md' | 'lg'

const route = useRoute()
const api = usePublicApi()
const { siteTitle, load } = useSettings()
load()

const slug = computed(() => route.params.slug as string)
const previewToken = computed(() => String(route.query.preview || '').trim())
const isPreview = ref(false)
const unlockPwd = ref('')
const unlocking = ref(false)
const unlockNonce = ref(0)
const { push } = useToast()
const post = ref<Post | null>(null)
const prevPost = ref<PostNavItem | null>(null)
const nextPost = ref<PostNavItem | null>(null)
const loading = ref(true)
const notFound = ref(false)
const error = ref<any>(null)

// 字号三档调节（小 / 中 / 大），持久化在 localStorage
const fontScale = ref<FontScale>('md')
const FONT_SIZE_MAP: Record<FontScale, string> = {
  sm: '15.5px',
  md: '17px',
  lg: '19px',
}
const setFontScale = (scale: FontScale) => {
  fontScale.value = scale
  if (import.meta.client) {
    try {
      localStorage.setItem('fanke-font-size', scale)
    } catch {
      // 忽略隐私模式存储限制
    }
  }
}

// image-viewer 插件:启用时转换正文中的图片说明标签
const iv = useImageViewer()
// social-card 插件:启用时转换社交与项目信息卡标签
const sc = useSocialCard()
// friend-links 插件:启用时转换友链墙标签
const fl = useFriendLinks()
// code-highlighter 插件:启用时替换默认代码块与 <fanke-code>
const ch = useCodeHighlighter()
// 插件停用/卸载/文件损坏时,正文里它声明过的标签按安装时登记的模板回落渲染
const fb = useTagFallbacks()
onMounted(() => {
  iv.load()
  sc.load()
  fl.load()
  ch.load()
  fb.load()
  try {
    const saved = localStorage.getItem('fanke-font-size') as FontScale | null
    if (saved === 'sm' || saved === 'md' || saved === 'lg') {
      fontScale.value = saved
    }
  } catch {
    // 忽略
  }
})
const contentHtml = computed(() => {
  const html = ch.transform(fl.transform(sc.transform(iv.transform(fb.render(post.value?.content_html || '')))))
  if (!import.meta.client) return html
  const w = window.innerWidth || document.documentElement.clientWidth || 1280
  const h = window.innerHeight || document.documentElement.clientHeight || 720
  return rewriteAdaptiveVideoHtml(html, h > 0 ? w / h : 16 / 9)
})
const isBuilderPost = computed(
  () => post.value?.editor_mode === 'builder' && Array.isArray(post.value?.page_blocks?.blocks) && post.value.page_blocks.blocks.length > 0,
)
const builderDoc = computed(() => normalizeLayoutDoc(post.value?.page_blocks))

const articleEl = ref<HTMLElement>()

const cats = computed(() => post.value?.terms?.filter((t) => t.type === 'category') ?? [])
const tags = computed(() => post.value?.terms?.filter((t) => t.type === 'tag') ?? [])

// 阅读进度条 (0~100)，单通道 rAF 节流 + 懒加载高度突变单调性防抖
const progress = ref(0)
const showBackTop = ref(false)
const RING_R = 19
const RING_C = 2 * Math.PI * RING_R
const ringOffset = computed(() => RING_C * (1 - progress.value / 100))
let scrollRaf = 0
let lastScrollY = 0
let lastProgress = 0
let scrollInitialized = false

const updateProgress = (force = false) => {
  scrollRaf = 0
  if (!import.meta.client || !articleEl.value) {
    progress.value = 0
    showBackTop.value = false
    return
  }
  const currentY = window.scrollY
  showBackTop.value = currentY > 240
  if (!force && scrollInitialized && Math.abs(currentY - lastScrollY) < 2) {
    return
  }

  const rect = articleEl.value.getBoundingClientRect()
  const total = articleEl.value.offsetHeight - window.innerHeight
  let nextProgress = 0
  if (currentY <= 2) {
    nextProgress = 0
  } else if (total <= 0) {
    nextProgress = rect.top <= 0 ? 100 : 0
  } else if (rect.bottom - window.innerHeight <= 24) {
    nextProgress = 100
  } else {
    nextProgress = Math.max(0, Math.min(100, (-rect.top / total) * 100))
  }

  if (scrollInitialized && !force) {
    if (currentY > lastScrollY) {
      nextProgress = Math.max(lastProgress, nextProgress)
    } else if (currentY < lastScrollY) {
      nextProgress = Math.min(lastProgress, nextProgress)
    }
  }

  progress.value = nextProgress
  lastProgress = nextProgress
  lastScrollY = currentY
  scrollInitialized = true
}
// 窄屏悬浮按钮组:向下滚动阅读时滑出屏幕右侧,不再压住行尾正文;
// 向上滑或停下 700ms 后滑回,目录/回顶随时可达。
const fabHidden = ref(false)
let fabLastY = 0
let fabTimer: number | undefined
const onScroll = () => {
  const y = window.scrollY
  if (y > fabLastY + 4 && y > 240) fabHidden.value = true
  else if (y < fabLastY - 4) fabHidden.value = false
  fabLastY = y
  window.clearTimeout(fabTimer)
  fabTimer = window.setTimeout(() => { fabHidden.value = false }, 700)
  if (scrollRaf) return
  scrollRaf = window.requestAnimationFrame(() => updateProgress(false))
}

// 桌面端 Sticky 伴侣栏 + 窄屏 Bottom Sheet 目录抽屉
const tocItems = ref<TocItem[]>([])
const activeHeadingId = ref('')
const tocDrawerOpen = ref(false)
const headingEls = new Map<string, HTMLElement>()
let headingObserver: IntersectionObserver | null = null
const copyTimers = new Set<number>()

const clearCopyTimers = () => {
  for (const id of copyTimers) window.clearTimeout(id)
  copyTimers.clear()
}

const clearToc = () => {
  headingObserver?.disconnect()
  headingObserver = null
  headingEls.clear()
  tocItems.value = []
  activeHeadingId.value = ''
  tocDrawerOpen.value = false
}

const copyText = async (text: string): Promise<boolean> => {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // 回落到 execCommand
  }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}

const detectCodeLang = (pre: HTMLElement): string => {
  const attrLang = pre.getAttribute('data-language') || pre.getAttribute('data-lang')
  if (attrLang && attrLang.trim()) return attrLang.trim().toLowerCase()
  const code = pre.querySelector('code')
  const cls = `${pre.className || ''} ${code?.className || ''}`
  const m = cls.match(/(?:language-|lang-)([a-zA-Z0-9_+-]+)/)
  return m?.[1] ? m[1].toLowerCase() : 'code'
}

// 三层精密容器：.code-window (overflow:hidden 圆角) -> .code-bar + .code-scroll > pre
const enhanceCodeBlocks = (prose: Element) => {
  const pres = Array.from(prose.querySelectorAll('pre')) as HTMLElement[]
  for (const pre of pres) {
    if (pre.closest('.ch-block') || pre.parentElement?.classList.contains('code-scroll') || pre.closest('.code-window')) continue
    const win = document.createElement('div')
    win.className = 'code-window'

    const bar = document.createElement('div')
    bar.className = 'code-bar'

    const lang = document.createElement('span')
    lang.className = 'code-lang'
    lang.textContent = detectCodeLang(pre)

    const btn = document.createElement('button')
    btn.type = 'button'
    btn.className = 'code-copy'
    btn.textContent = '复制'
    btn.addEventListener('click', async () => {
      const text = pre.textContent || ''
      const ok = await copyText(text)
      if (!ok) return
      btn.textContent = '已复制 ✓'
      btn.classList.add('is-copied')
      const timer = window.setTimeout(() => {
        copyTimers.delete(timer)
        btn.textContent = '复制'
        btn.classList.remove('is-copied')
      }, 1500)
      copyTimers.add(timer)
    })

    const scroll = document.createElement('div')
    scroll.className = 'code-scroll'

    bar.append(lang, btn)
    pre.parentNode?.insertBefore(win, pre)
    scroll.appendChild(pre)
    win.append(bar, scroll)
  }
}

let disposeAdaptiveVideos: (() => void) | null = null

const rebuildPostDom = async () => {
  if (!import.meta.client) return
  await nextTick()
  disposeAdaptiveVideos?.()
  disposeAdaptiveVideos = null
  clearToc()
  const prose = articleEl.value?.querySelector('.prose')
  if (!prose) return

  ch.bindInteractions(prose)
  enhanceCodeBlocks(prose)
  disposeAdaptiveVideos = initAdaptiveVideos(prose as HTMLElement)

  const nodes = Array.from(prose.querySelectorAll('h2, h3')) as HTMLElement[]
  const usedIds = new Set<string>()
  const items: TocItem[] = []
  const observedEls: HTMLElement[] = []

  nodes.forEach((el, idx) => {
    const text = (el.textContent || '').trim()
    if (!text) return
    let id = (el.getAttribute('id') || '').trim()
    if (!id || usedIds.has(id)) {
      let candidate = `heading-${idx}`
      let suffix = 1
      while (usedIds.has(candidate)) {
        candidate = `heading-${idx}-${suffix++}`
      }
      id = candidate
      el.id = id
    }
    usedIds.add(id)
    headingEls.set(id, el)
    items.push({
      id,
      text,
      level: el.tagName === 'H3' ? 3 : 2,
    })
    observedEls.push(el)
  })

  if (items.length < 2) return
  tocItems.value = items
  activeHeadingId.value = items[0].id

  if ('IntersectionObserver' in window) {
    headingObserver = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting && entry.target.id) {
            activeHeadingId.value = entry.target.id
            break
          }
        }
      },
      { rootMargin: '-88px 0px -68% 0px', threshold: 0 },
    )
    observedEls.forEach((el) => headingObserver?.observe(el))
  }
}

const scrollToHeading = (id: string) => {
  if (!import.meta.client) return
  const target = headingEls.get(id) || document.getElementById(id)
  if (!target) return
  const reduceMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  target.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' })
  activeHeadingId.value = id
  tocDrawerOpen.value = false
}

const scrollToTop = () => {
  if (!import.meta.client) return
  const reduceMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  window.scrollTo({ top: 0, behavior: reduceMotion ? 'auto' : 'smooth' })
  tocDrawerOpen.value = false
}

const scrollToComments = () => {
  if (!import.meta.client) return
  const el = document.getElementById('comments')
  if (!el) return
  const reduceMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  el.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' })
  tocDrawerOpen.value = false
}

// 图片预览:点正文图片,用 Element Plus 图片查看器浏览本文正文图片(可左右切换)
const viewerOpen = ref(false)
const viewerIndex = ref(0)
const viewerUrls = ref<string[]>([])
const openViewer = (e: MouseEvent) => {
  const target = e.target as HTMLElement
  if (target?.tagName !== 'IMG' || target.closest('.sc-card')) return
  const scope = e.currentTarget as HTMLElement
  const imgs = Array.from(scope.querySelectorAll('img')).filter((i) => i.getAttribute('src')) as HTMLImageElement[]
  if (!imgs.length) return
  viewerUrls.value = imgs.map((i) => i.getAttribute('data-orig') || (i.getAttribute('src') as string))
  viewerIndex.value = Math.max(0, imgs.indexOf(target as HTMLImageElement))
  viewerOpen.value = true
}
const minutes = computed(() =>
  post.value ? readingMinutes((post.value.content_html || '').replace(/<[^>]+>/g, '')) : 1,
)

const coverRatio = computed(() => {
  const w = post.value?.cover_width || 0
  const h = post.value?.cover_height || 0
  return w && h ? { aspectRatio: `${w} / ${h}` } : undefined
})

let fetchSeq = 0
const fetchData = async () => {
  const currentSeq = ++fetchSeq
  const currentSlug = slug.value
  loading.value = true
  notFound.value = false
  error.value = null
  post.value = null
  isPreview.value = false
  prevPost.value = null
  nextPost.value = null
  progress.value = 0
  fabHidden.value = false
  fabLastY = 0
  lastScrollY = 0
  lastProgress = 0
  scrollInitialized = false
  clearToc()
  clearCopyTimers()

  const res = await api.post(currentSlug, previewToken.value ? { preview: previewToken.value } : undefined)
  if (currentSeq !== fetchSeq) return

  if (res.ok && res.data) {
    post.value = res.data.post
    isPreview.value = Boolean(res.data.preview)
    prevPost.value = res.data.prev ?? null
    nextPost.value = res.data.next ?? null
  } else if (res.status === 404) {
    notFound.value = true
  } else if (res.status === 451) {
    const notice = useIcpPolicy().policy.value?.hidden_notice_text || '根据个人网站备案合规要求，当前内容暂不对中国大陆地区访客展示。'
    error.value = new Error(notice)
  } else {
    error.value = new Error(res.status === 0 ? '网络连接失败' : `加载失败(${res.status})`)
  }
  loading.value = false
  if (post.value && import.meta.client) {
    await rebuildPostDom()
    updateProgress(true)
  }
}

onMounted(() => {
  window.addEventListener('scroll', onScroll, { passive: true })
  window.addEventListener('resize', onScroll, { passive: true })
  void fetchData()
})

watch([slug, previewToken], ([newSlug, newPreview], [oldSlug, oldPreview]) => {
  if (newSlug === oldSlug && newPreview === oldPreview) return
  if (import.meta.client && newSlug !== oldSlug) {
    const reduceMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    window.scrollTo({ top: 0, behavior: reduceMotion ? 'auto' : 'smooth' })
  }
  void fetchData()
})

const submitUnlock = async () => {
  if (!post.value || !unlockPwd.value.trim() || unlocking.value) return
  unlocking.value = true
  try {
    await api.unlockPost(post.value.slug, unlockPwd.value.trim())
    unlockPwd.value = ''
    unlockNonce.value++
    push('验证成功，正在加载文章内容', true)
    await fetchData()
  } catch (e: any) {
    push(e.message || '访问密码错误', false)
  } finally {
    unlocking.value = false
  }
}

watch(contentHtml, () => {
  if (post.value && import.meta.client) {
    void rebuildPostDom()
  }
})

onBeforeUnmount(() => {
  if (import.meta.client) {
    window.removeEventListener('scroll', onScroll)
    window.removeEventListener('resize', onScroll)
    if (scrollRaf) window.cancelAnimationFrame(scrollRaf)
    window.clearTimeout(fabTimer)
  }
  clearCopyTimers()
  clearToc()
  disposeAdaptiveVideos?.()
  disposeAdaptiveVideos = null
})

const pageUrl = computed(() => {
  if (import.meta.client) return window.location.href
  return ''
})
const coverUrl = computed(() => post.value?.cover_url || '')

useHead(() => ({
  title: post.value ? `${post.value.title} · ${siteTitle.value}` : siteTitle.value,
  meta: [
    { name: 'description', content: post.value?.summary || '' },
    { property: 'og:type', content: 'article' },
    { property: 'og:title', content: post.value?.title || siteTitle.value },
    { property: 'og:description', content: post.value?.summary || '' },
    { property: 'og:url', content: pageUrl.value },
    ...(coverUrl.value ? [{ property: 'og:image', content: coverUrl.value }] : []),
    { name: 'twitter:card', content: coverUrl.value ? 'summary_large_image' : 'summary' },
  ],
}))
</script>

<template>
  <div>
    <div v-if="post" class="reading-progress" :style="{ width: `${progress}%` }" aria-hidden="true" />
    <div v-if="loading" class="post-sk">
      <el-skeleton :rows="10" animated />
    </div>
    <ErrorBox v-else-if="notFound" :error="{ message: '文章不存在或未公开' }" />
    <ErrorBox v-else-if="error" :error="error" retry @retry="fetchData" />
    <template v-else-if="post">
      <div v-if="isPreview" class="preview-banner card">
        <span>👁 当前通过临时预览链接访问（仅持有有效链接者可见，请勿随意转发）</span>
      </div>
      <div v-if="post.locked" class="lock-card card">
        <div class="lock-icon">🔒</div>
        <h1>{{ post.title }}</h1>
        <p class="muted">该文章已开启密码保护，请输入访问密码后阅读全文。</p>
        <form class="lock-form" @submit.prevent="submitUnlock">
          <el-input
            v-model="unlockPwd"
            type="password"
            show-password
            placeholder="请输入访问密码"
            @keyup.enter="submitUnlock"
          />
          <el-button type="primary" :loading="unlocking" native-type="submit">解锁文章</el-button>
        </form>
      </div>
      <div v-else-if="isBuilderPost" ref="articleEl" class="post-builder-shell">
        <PageBlockRenderer :doc="builderDoc" />
        <div class="post-builder-foot">
          <p v-if="tags.length" class="p-terms tags">
            <AppTag v-for="t in tags" :key="t.id" :to="`/tags/${encodeURIComponent(t.slug)}`">#{{ t.name }}</AppTag>
          </p>
          <PostInteractWidget v-if="post.type !== 'page'" :post-id="post.id" :slug="post.slug" />
          <nav v-if="prevPost || nextPost" class="post-nav" aria-label="文章导航">
            <NuxtLink v-if="prevPost" :to="`/posts/${prevPost.slug}`" class="post-nav-item card post-nav-prev">
              <span class="post-nav-label">← 上一篇</span>
              <span class="post-nav-title">{{ prevPost.title }}</span>
            </NuxtLink>
            <NuxtLink v-if="nextPost" :to="`/posts/${nextPost.slug}`" class="post-nav-item card post-nav-next">
              <span class="post-nav-label">下一篇 →</span>
              <span class="post-nav-title">{{ nextPost.title }}</span>
            </NuxtLink>
          </nav>
          <CommentSection :key="`${slug}:${unlockNonce}`" :slug="slug" :allow="post.allow_comments !== false" />
        </div>
      </div>
      <article v-else ref="articleEl" class="post-article" :style="{ '--prose-size': FONT_SIZE_MAP[fontScale] }">
        <header class="post-hero" :class="{ 'has-cover': !!post.cover_url }">
          <div class="post-hero-text">
            <p v-if="cats.length" class="p-terms">
              <AppTag v-for="t in cats" :key="t.id" :to="`/categories/${encodeURIComponent(t.slug)}`">{{ t.name }}</AppTag>
            </p>
            <h1 class="p-title">{{ post.title }}</h1>
            <p class="p-meta muted">
              {{ fmtDate(post.published_at || post.created_at) }} · {{ post.author_name }} · 约 {{ minutes }} 分钟 · 阅读
              {{ post.views }}
            </p>
          </div>
          <div v-if="post.cover_url" class="post-hero-media">
            <img
              class="cover"
              :data-orig="post.cover_url"
              :src="thumbUrl(post.cover_url, 1080)"
              :srcset="thumbSrcset(post.cover_url, [480, 740, 1080, 1440], post.cover_width || 0)"
              sizes="(max-width: 720px) 92vw, 1040px"
              :width="post.cover_width || undefined"
              :height="post.cover_height || undefined"
              :style="coverRatio"
              :alt="post.title"
              fetchpriority="high"
              decoding="async"
            />
          </div>
        </header>

        <div class="post-body-grid" :class="{ 'no-toc': tocItems.length < 2 }">
          <div class="post-main">
            <div class="post-full card">
              <div class="prose" v-html="contentHtml" @click="openViewer" />
              <p v-if="tags.length" class="p-terms tags">
                <AppTag v-for="t in tags" :key="t.id" :to="`/tags/${encodeURIComponent(t.slug)}`">#{{ t.name }}</AppTag>
              </p>
            </div>

            <PostInteractWidget v-if="post.type !== 'page'" :post-id="post.id" :slug="post.slug" />

            <nav v-if="prevPost || nextPost" class="post-nav" aria-label="文章导航">
              <NuxtLink v-if="prevPost" :to="`/posts/${prevPost.slug}`" class="post-nav-item card post-nav-prev">
                <span class="post-nav-label">← 上一篇</span>
                <span class="post-nav-title">{{ prevPost.title }}</span>
              </NuxtLink>
              <NuxtLink v-if="nextPost" :to="`/posts/${nextPost.slug}`" class="post-nav-item card post-nav-next">
                <span class="post-nav-label">下一篇 →</span>
                <span class="post-nav-title">{{ nextPost.title }}</span>
              </NuxtLink>
            </nav>

            <CommentSection :key="`${slug}:${unlockNonce}`" :slug="slug" :allow="post.allow_comments !== false" />
          </div>

          <aside v-if="tocItems.length >= 2" class="post-toc" aria-label="阅读伴侣栏">
            <div class="post-toc-title">
              <span>目录</span>
              <span class="post-toc-pct">{{ Math.round(progress) }}%</span>
            </div>
            <ul class="post-toc-list">
              <li v-for="item in tocItems" :key="item.id">
                <a
                  :href="`#${item.id}`"
                  class="post-toc-link"
                  :class="{ 'is-sub': item.level === 3, 'is-active': activeHeadingId === item.id }"
                  @click.prevent="scrollToHeading(item.id)"
                >
                  {{ item.text }}
                </a>
              </li>
            </ul>
            <div class="post-toc-controls">
              <div class="font-switch" role="group" aria-label="字号调节">
                <span class="font-switch-label">字号</span>
                <div class="font-switch-btns">
                  <button
                    type="button"
                    class="font-btn"
                    :class="{ 'is-active': fontScale === 'sm' }"
                    @click="setFontScale('sm')"
                  >
                    小
                  </button>
                  <button
                    type="button"
                    class="font-btn"
                    :class="{ 'is-active': fontScale === 'md' }"
                    @click="setFontScale('md')"
                  >
                    中
                  </button>
                  <button
                    type="button"
                    class="font-btn"
                    :class="{ 'is-active': fontScale === 'lg' }"
                    @click="setFontScale('lg')"
                  >
                    大
                  </button>
                </div>
              </div>
              <div class="post-toc-actions">
                <button type="button" class="toc-action-btn" @click="scrollToTop">↑ 顶部</button>
                <button type="button" class="toc-action-btn" @click="scrollToComments">💬 评论</button>
              </div>
            </div>
          </aside>
        </div>
      </article>

      <!-- 窄屏右下角双圆形悬浮控制组（目录 + 环形阅读进度回顶） -->
      <div v-if="tocItems.length >= 2 || showBackTop" class="mobile-fab-group" :class="{ 'is-hidden': fabHidden && !tocDrawerOpen }" role="toolbar" aria-label="文章阅读工具">
        <button
          v-if="tocItems.length >= 2"
          type="button"
          class="fab-btn"
          aria-label="打开文章目录"
          @click="tocDrawerOpen = true"
        >
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <line x1="4" y1="6" x2="20" y2="6" />
            <line x1="4" y1="12" x2="15" y2="12" />
            <line x1="4" y1="18" x2="18" y2="18" />
          </svg>
        </button>
        <button
          v-if="showBackTop"
          type="button"
          class="fab-btn fab-top"
          aria-label="回到顶部"
          @click="scrollToTop"
        >
          <svg class="fab-ring" width="40" height="40" viewBox="0 0 44 44" aria-hidden="true">
            <circle cx="22" cy="22" :r="RING_R" fill="none" stroke="var(--border)" stroke-width="2.5" />
            <circle
              class="fab-ring-progress"
              cx="22"
              cy="22"
              :r="RING_R"
              fill="none"
              stroke="var(--primary)"
              stroke-width="2.5"
              stroke-linecap="round"
              :stroke-dasharray="RING_C"
              :stroke-dashoffset="ringOffset"
              transform="rotate(-90 22 22)"
            />
          </svg>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <polyline points="18 15 12 9 6 15" />
          </svg>
        </button>
      </div>
      <div v-if="tocDrawerOpen" class="toc-backdrop" @click="tocDrawerOpen = false" />
      <aside v-if="tocDrawerOpen" class="toc-sheet" aria-label="文章目录">
        <div class="toc-sheet-handle" aria-hidden="true" />
        <div class="toc-drawer-head">
          <span class="post-toc-title">
            <span>目录</span>
            <span class="post-toc-pct">{{ Math.round(progress) }}%</span>
          </span>
          <button type="button" class="toc-drawer-close" aria-label="关闭目录" @click="tocDrawerOpen = false">✕</button>
        </div>
        <ul class="post-toc-list">
          <li v-for="item in tocItems" :key="item.id">
            <a
              :href="`#${item.id}`"
              class="post-toc-link"
              :class="{ 'is-sub': item.level === 3, 'is-active': activeHeadingId === item.id }"
              @click.prevent="scrollToHeading(item.id)"
            >
              {{ item.text }}
            </a>
          </li>
        </ul>
        <div class="post-toc-controls">
          <div class="font-switch" role="group" aria-label="字号调节">
            <span class="font-switch-label">字号</span>
            <div class="font-switch-btns">
              <button
                type="button"
                class="font-btn"
                :class="{ 'is-active': fontScale === 'sm' }"
                @click="setFontScale('sm')"
              >
                小
              </button>
              <button
                type="button"
                class="font-btn"
                :class="{ 'is-active': fontScale === 'md' }"
                @click="setFontScale('md')"
              >
                中
              </button>
              <button
                type="button"
                class="font-btn"
                :class="{ 'is-active': fontScale === 'lg' }"
                @click="setFontScale('lg')"
              >
                大
              </button>
            </div>
          </div>
          <div class="post-toc-actions">
            <button type="button" class="toc-action-btn" @click="scrollToTop">↑ 顶部</button>
            <button type="button" class="toc-action-btn" @click="scrollToComments">💬 评论</button>
          </div>
        </div>
      </aside>
    </template>

    <el-image-viewer
      v-if="viewerOpen"
      :url-list="viewerUrls"
      :initial-index="viewerIndex"
      teleported
      hide-on-click-modal
      @close="viewerOpen = false"
    />
  </div>
</template>

<style scoped>
.reading-progress {
  position: fixed;
  top: 0;
  left: 0;
  height: 2px;
  background: var(--primary);
  z-index: 90;
  pointer-events: none;
  transition: width 0.08s linear;
}
.post-sk {
  min-height: 100vh;
}
.post-hero {
  margin-bottom: 24px;
}
.p-title {
  margin: 0 0 10px;
  font-size: 28px;
  line-height: 1.35;
}
.p-meta {
  margin: 0 0 14px;
  font-size: 13.5px;
}
.p-terms {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 0 0 14px;
}
.p-terms.tags {
  margin: 22px 0 0;
}
.cover {
  width: 100%;
  height: auto;
  border-radius: 12px;
  margin: 4px 0 0;
}
.post-body-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 220px;
  gap: 36px;
  align-items: start;
}
.post-body-grid.no-toc {
  grid-template-columns: minmax(0, 1fr);
}
.post-main {
  min-width: 0;
}
.post-full {
  padding: 32px 40px 36px;
}
.prose {
  font-size: var(--prose-size, 16.5px);
}
.prose :deep(img) {
  height: auto;
  cursor: zoom-in;
}
.prose :deep(video) {
  max-width: 100%;
  max-height: 75vh;
  width: auto;
  height: auto;
  display: block;
  margin: 1.2em auto;
  border-radius: 10px;
  background: #000;
}
.prose :deep(table) {
  display: block;
  width: 100%;
  max-width: 100%;
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
  border-collapse: collapse;
}
@media (max-width: 720px) {
  .prose :deep(th),
  .prose :deep(td) {
    min-width: 110px;
    padding: 8px 10px;
  }
  .prose :deep(th) {
    white-space: nowrap;
  }
  .prose :deep(th:first-child),
  .prose :deep(td:first-child) {
    min-width: 56px;
    white-space: nowrap;
  }
}
.prose :deep(iframe) {
  width: 100%;
  max-width: 100%;
  aspect-ratio: 16 / 9;
  border: 0;
  border-radius: 10px;
  display: block;
  margin: 1.2em auto;
}

/* 三层代码块容器：外层圆角裁切，内层独立横向滚动 */
.prose :deep(.code-window) {
  margin: 1.5em 0;
  border-radius: 10px;
  overflow: hidden;
  border: 1px solid var(--border);
  background: var(--surface);
}
.prose :deep(.code-bar) {
  height: 34px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 0 14px;
  background: var(--surface-2);
  border-bottom: 1px solid var(--border);
  font-size: 12px;
  color: var(--muted);
}
.prose :deep(.code-lang) {
  font-family: var(--mono);
  font-weight: 600;
  letter-spacing: 0.04em;
}
.prose :deep(.code-copy) {
  appearance: none;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--muted);
  border-radius: 999px;
  padding: 2px 10px;
  font-size: 11.5px;
  cursor: pointer;
  transition: color 0.18s ease, border-color 0.18s ease;
}
.prose :deep(.code-copy:hover),
.prose :deep(.code-copy.is-copied) {
  color: var(--primary);
  border-color: var(--primary);
}
.prose :deep(.code-scroll) {
  overflow-x: auto;
  width: 100%;
}
.prose :deep(.code-scroll > pre) {
  margin: 0 !important;
  border: none !important;
  border-radius: 0 !important;
  padding: 14px 16px;
  min-width: 100%;
  width: max-content;
  box-sizing: border-box;
  overflow: visible;
}

.post-toc {
  position: sticky;
  top: 88px;
  max-height: calc(100vh - 116px);
  overflow-y: auto;
  padding: 4px 0 4px 14px;
  border-left: 1px solid var(--border);
}
.post-toc-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--muted);
  margin-bottom: 8px;
}
.post-toc-pct {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--primary);
  background: var(--primary-soft);
  padding: 1px 7px;
  border-radius: 999px;
  font-variant-numeric: tabular-nums;
}
.post-toc-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.post-toc-link {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  padding: 4px 8px;
  margin-left: -15px;
  padding-left: 14px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--muted);
  border-left: 2px solid transparent;
  border-radius: 0 6px 6px 0;
}
.post-toc-link.is-sub {
  padding-left: 24px;
  font-size: 12.5px;
}
.post-toc-link.is-active {
  color: var(--primary);
  border-left-color: var(--primary);
  background: var(--primary-soft);
  font-weight: 500;
}

.post-toc-controls {
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.font-switch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.font-switch-label {
  font-size: 12px;
  color: var(--muted);
}
.font-switch-btns {
  display: inline-flex;
  border: 1px solid var(--border);
  border-radius: 999px;
  overflow: hidden;
  background: var(--surface);
}
.font-btn {
  appearance: none;
  border: none;
  background: transparent;
  color: var(--muted);
  font-size: 11.5px;
  padding: 3px 9px;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;
}
.font-btn.is-active {
  background: var(--primary);
  color: #fff;
  font-weight: 600;
}
.post-toc-actions {
  display: flex;
  gap: 8px;
}
.toc-action-btn {
  flex: 1;
  appearance: none;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--muted);
  border-radius: 999px;
  padding: 4px 8px;
  font-size: 12px;
  cursor: pointer;
  transition: color 0.18s ease, border-color 0.18s ease;
}
.toc-action-btn:hover {
  color: var(--primary);
  border-color: var(--primary);
}

.mobile-fab-group {
  display: none;
}
.toc-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(15, 18, 22, 0.4);
  z-index: 95;
}
.toc-sheet {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  max-height: 68vh;
  overflow-y: auto;
  padding: 10px 20px calc(20px + env(safe-area-inset-bottom, 0px));
  border-radius: 20px 20px 0 0;
  border-top: 1px solid var(--border);
  background: color-mix(in srgb, var(--surface) 95%, transparent);
  backdrop-filter: blur(18px);
  -webkit-backdrop-filter: blur(18px);
  box-shadow: 0 -8px 32px rgba(0, 0, 0, 0.16);
  z-index: 96;
}
.toc-sheet-handle {
  width: 36px;
  height: 4px;
  border-radius: 999px;
  background: var(--border);
  margin: 0 auto 10px;
}
.toc-drawer-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}
.toc-drawer-head .post-toc-title {
  margin-bottom: 0;
  flex: 1;
}
.toc-drawer-close {
  appearance: none;
  border: none;
  background: transparent;
  color: var(--muted);
  font-size: 16px;
  cursor: pointer;
  padding: 4px 8px;
}
.toc-sheet .post-toc-link {
  margin-left: 0;
  padding-left: 10px;
}
.toc-sheet .post-toc-link.is-sub {
  padding-left: 22px;
}

.post-nav {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
  margin-top: 22px;
}
.post-nav-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 16px 20px;
  text-decoration: none;
  color: var(--text);
  transition: border-color 0.2s, transform 0.2s;
}
.post-nav-item:hover {
  border-color: var(--primary);
  text-decoration: none;
}
.post-nav-next {
  grid-column: 2;
  text-align: right;
}
.post-nav-label {
  font-size: 12.5px;
  color: var(--muted);
}
.post-nav-title {
  font-size: 15px;
  font-weight: 600;
  line-height: 1.4;
  overflow: hidden;
  text-overflow: ellipsis;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
}

@media (max-width: 1179px) {
  .reading-progress {
    display: none;
  }
  .post-body-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .post-toc {
    display: none;
  }
  .mobile-fab-group {
    display: flex;
    flex-direction: column;
    gap: 8px;
    position: fixed;
    right: 12px;
    bottom: calc(16px + env(safe-area-inset-bottom, 0px));
    z-index: 60;
    transition: transform 0.25s ease, opacity 0.25s ease;
  }
  /* 向下滚动时整组滑出右缘并失去点击,停下/上滑再滑回,不压正文行尾 */
  .mobile-fab-group.is-hidden {
    transform: translateX(calc(100% + 20px));
    opacity: 0;
    pointer-events: none;
  }
  .fab-btn {
    position: relative;
    width: 40px;
    height: 40px;
    padding: 0;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: color-mix(in srgb, var(--surface) 88%, transparent);
    backdrop-filter: blur(16px);
    -webkit-backdrop-filter: blur(16px);
    color: var(--primary);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    box-shadow: var(--shadow);
    cursor: pointer;
    transition: transform 0.18s ease, border-color 0.18s ease;
  }
  .fab-btn:hover {
    border-color: var(--primary);
  }
  .fab-btn.fab-top {
    border-color: transparent;
  }
  .fab-ring {
    position: absolute;
    inset: -1px;
    pointer-events: none;
  }
  .fab-ring-progress {
    transition: stroke-dashoffset 0.16s ease-out;
  }
  @media (prefers-reduced-motion: reduce) {
    .fab-ring-progress {
      transition: none;
    }
  }
}

.post-builder-foot {
  max-width: 1120px;
  margin: 24px auto 0;
  padding: 0 16px 32px;
}
.preview-banner {
  padding: 10px 16px;
  margin-bottom: 16px;
  font-size: 13px;
  border-left: 3px solid var(--primary);
}
.lock-card {
  max-width: 480px;
  margin: 36px auto;
  padding: 36px 28px;
  text-align: center;
}
.lock-icon {
  font-size: 32px;
  margin-bottom: 10px;
}
.lock-card h1 {
  margin: 0 0 8px;
  font-size: 22px;
}
.lock-form {
  display: flex;
  gap: 10px;
  margin-top: 18px;
}
@media (max-width: 640px) {
  .lock-form {
    flex-direction: column;
  }
  .post-full {
    padding: 20px;
  }
  .post-nav {
    grid-template-columns: 1fr;
  }
  .post-nav-next {
    grid-column: 1;
    text-align: left;
  }
}
</style>
