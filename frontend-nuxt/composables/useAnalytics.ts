let lastTrackedPath = ''
let activeVisitId = ''
let activePath = ''
let visibleAccumulatedMs = 0
let visibleStartedAt: number | null = null
let maxScrollPct = 0
let lastSentDurationSec = -1
let lastSentScrollPct = -1
let listenersBound = false
let watcherBound = false
let routeTimer: ReturnType<typeof setTimeout> | null = null
let tokenResolver: (() => string) | null = null

function generateVisitId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID().replace(/-/g, '').slice(0, 32)
  }
  return (Math.random().toString(36).slice(2) + Date.now().toString(36)).slice(0, 32)
}

function readAuthToken(): string {
  if (!import.meta.client) return ''
  try {
    const t = tokenResolver ? tokenResolver() : ''
    if (t) return t
    return typeof sessionStorage !== 'undefined' ? sessionStorage.getItem('fanke_access') || '' : ''
  } catch {
    return ''
  }
}

function computeScrollPct(): number {
  if (!import.meta.client) return 0
  const doc = document.documentElement
  const body = document.body
  const scrollTop = window.scrollY || doc.scrollTop || body?.scrollTop || 0
  const scrollHeight = Math.max(doc.scrollHeight || 0, body?.scrollHeight || 0)
  const clientHeight = doc.clientHeight || window.innerHeight || 0
  if (scrollHeight <= 0 || scrollHeight <= clientHeight) return 100
  const pct = Math.round(((scrollTop + clientHeight) / scrollHeight) * 100)
  return Math.max(0, Math.min(100, pct))
}

function sendAnalyticsPayload(apiBase: string, payload: Record<string, unknown>) {
  if (!import.meta.client) return
  const endpoint = `${apiBase.replace(/\/+$/, '')}/ext/visit-analytics/hook/analytics.track`
  const body = JSON.stringify(payload)
  const token = readAuthToken()

  if (token) {
    fetch(endpoint, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body,
      keepalive: true,
    }).catch(() => {})
    return
  }

  try {
    if (typeof navigator !== 'undefined' && typeof navigator.sendBeacon === 'function') {
      const blob = new Blob([body], { type: 'application/json' })
      if (navigator.sendBeacon(endpoint, blob)) return
    }
  } catch {
    // 降级到 fetch keepalive
  }

  fetch(endpoint, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body,
    keepalive: true,
  }).catch(() => {})
}

function flushEngagement(apiBase: string) {
  if (!import.meta.client || !activeVisitId || !activePath) return
  const now = Date.now()
  const totalMs = visibleAccumulatedMs + (visibleStartedAt !== null ? now - visibleStartedAt : 0)
  const durationSec = Math.max(0, Math.min(86400, Math.round(totalMs / 1000)))
  const currentScroll = computeScrollPct()
  if (currentScroll > maxScrollPct) {
    maxScrollPct = currentScroll
  }
  if (durationSec === lastSentDurationSec && maxScrollPct === lastSentScrollPct) {
    return
  }
  lastSentDurationSec = durationSec
  lastSentScrollPct = maxScrollPct

  sendAnalyticsPayload(apiBase, {
    phase: 'engage',
    visit_id: activeVisitId,
    path: activePath,
    duration_sec: durationSec,
    scroll_pct: maxScrollPct,
  })
}

function bindEngagementListeners(apiBase: string) {
  if (!import.meta.client || listenersBound) return
  listenersBound = true

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') {
      if (visibleStartedAt !== null) {
        visibleAccumulatedMs += Date.now() - visibleStartedAt
        visibleStartedAt = null
      }
      flushEngagement(apiBase)
    } else if (document.visibilityState === 'visible') {
      if (activeVisitId && visibleStartedAt === null) {
        visibleStartedAt = Date.now()
      }
    }
  })

  window.addEventListener('pagehide', () => {
    if (visibleStartedAt !== null) {
      visibleAccumulatedMs += Date.now() - visibleStartedAt
      visibleStartedAt = null
    }
    flushEngagement(apiBase)
  })

  window.addEventListener(
    'scroll',
    () => {
      if (!activeVisitId) return
      const s = computeScrollPct()
      if (s > maxScrollPct) {
        maxScrollPct = s
      }
    },
    { passive: true },
  )
}

export function useAnalytics() {
  const config = useRuntimeConfig()
  const apiBase = String(config.public.apiBase || '/api/v1')
  const { ensurePublic, isEnabled } = useExtensions()
  const { getToken } = useAuth()
  const route = useRoute()

  tokenResolver = () => getToken() || ''

  function isAnalyticsEnabled(): boolean {
    return isEnabled('visit-analytics')
  }

  function trackPageView(path: string, title?: string) {
    if (!import.meta.client) return
    if (!path || path.startsWith('/admin')) return
    if (!isAnalyticsEnabled()) return
    if (path === lastTrackedPath && activeVisitId) return

    if (activeVisitId && activePath && activePath !== path) {
      if (visibleStartedAt !== null) {
        visibleAccumulatedMs += Date.now() - visibleStartedAt
        visibleStartedAt = null
      }
      flushEngagement(apiBase)
    }

    lastTrackedPath = path
    activePath = path
    activeVisitId = generateVisitId()
    visibleAccumulatedMs = 0
    visibleStartedAt = document.visibilityState === 'visible' ? Date.now() : null
    maxScrollPct = computeScrollPct()
    lastSentDurationSec = -1
    lastSentScrollPct = -1

    bindEngagementListeners(apiBase)

    let slug = ''
    const postMatch = path.match(/^\/posts\/([^/?#]+)/)
    if (postMatch && postMatch[1]) {
      try {
        slug = decodeURIComponent(postMatch[1])
      } catch {
        slug = postMatch[1]
      }
    }

    sendAnalyticsPayload(apiBase, {
      phase: 'view',
      visit_id: activeVisitId,
      path,
      title: title || (typeof document !== 'undefined' ? document.title : ''),
      slug,
      referrer: typeof document !== 'undefined' ? document.referrer || '' : '',
      screen_width: typeof window !== 'undefined' ? window.innerWidth || 0 : 0,
    })
  }

  if (import.meta.client && !watcherBound) {
    watcherBound = true
    watch(
      () => route.fullPath,
      (newPath) => {
        if (activeVisitId && activePath && activePath !== newPath) {
          if (visibleStartedAt !== null) {
            visibleAccumulatedMs += Date.now() - visibleStartedAt
            visibleStartedAt = null
          }
          flushEngagement(apiBase)
        }
        if (routeTimer) {
          clearTimeout(routeTimer)
          routeTimer = null
        }
        if (!newPath || newPath.startsWith('/admin')) return
        routeTimer = setTimeout(async () => {
          routeTimer = null
          await ensurePublic()
          if (!isAnalyticsEnabled()) return
          if (route.fullPath !== newPath) return
          trackPageView(newPath)
        }, 120)
      },
      { immediate: true },
    )
  }

  return {
    trackPageView,
    isAnalyticsEnabled,
  }
}
