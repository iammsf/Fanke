// 公开 API(浏览器同域 /api/v1,生产由反代直达后端)
import type {
  CommentItem,
  Page,
  Post,
  PostNavItem,
  PostSummary,
  SetupStatus,
  SiteSettings,
  TermWithCount,
  ThemeInfo,
  UserPlugin,
} from '~/types'

export function usePublicApi() {
  const base = (useRuntimeConfig().public.apiBase || '/api/v1').replace(/\/+$/, '')
  const { ensurePublic, loaded, isEnabled } = useExtensions()
  const { prefetch } = useImageFocus()
  const unlockTokens = useState<Record<string, string>>('fanke:post-unlock-tokens', () => ({}))

  async function get<T>(path: string): Promise<T | null> {
    const r = await getWithStatus<T>(path)
    return r.ok ? r.data! : null
  }

  // 需要区分「不存在(404)」与「加载失败」时用这个。对临时网络抖动/网关错误自动重试一次。
  async function getWithStatus<T>(path: string): Promise<{ ok: boolean; status: number; data?: T }> {
    const headers: Record<string, string> = { Accept: 'application/json' }
    // 已登录后台时带上凭证,未公开文章(草稿)的预览靠它鉴权;匿名访客拿不到草稿。
    // 若本地 token 已过期则先主动续期,避免后端 optionalBearer 静默忽略导致草稿 404。
    if (import.meta.client) {
      const auth = useAuth()
      let token = auth.getToken() || sessionStorage.getItem('fanke_access')
      if (token && auth.isTokenExpired(token)) {
        const ok = await auth.ensureAuth()
        token = ok ? auth.getToken() : null
      }
      if (token) headers.Authorization = `Bearer ${token}`
      const m = path.match(/^\/posts\/([^/?]+)/)
      if (m?.[1]) {
        const decodedSlug = decodeURIComponent(m[1])
        const uTok = unlockTokens.value[decodedSlug]
        if (uTok) headers['X-Post-Unlock'] = uTok
      }
    }
    const cacheMode: RequestCache =
      headers.Authorization || headers['X-Post-Unlock'] || path.includes('preview=') ? 'no-store' : 'default'

    for (let attempt = 0; attempt < 2; attempt++) {
      try {
        const res = await fetch(base + path, {
          headers,
          credentials: 'include',
          signal: AbortSignal.timeout(8000),
          // 带鉴权头或临时预览参数禁缓存,避免私密草稿滞留浏览器缓存;匿名公开读沿用后端 Cache-Control
          cache: cacheMode,
        })
        if (res.ok) return { ok: true, status: res.status, data: (await res.json()) as T }
        if (attempt === 0 && (res.status === 502 || res.status === 503 || res.status === 504)) {
          await new Promise((r) => setTimeout(r, 300))
          continue
        }
        return { ok: false, status: res.status }
      } catch {
        if (attempt === 0) {
          await new Promise((r) => setTimeout(r, 300))
          continue
        }
        return { ok: false, status: 0 }
      }
    }
    return { ok: false, status: 0 }
  }

  async function getText(path: string): Promise<string> {
    try {
      const res = await fetch(base + path, { signal: AbortSignal.timeout(8000), cache: 'no-store' })
      return res.ok ? await res.text() : ''
    } catch {
      return ''
    }
  }

  return {
    async posts(params: { page?: number; per?: number; tag?: string; category?: string; q?: string }) {
      const extensionsReady = ensurePublic()
      const u = new URLSearchParams()
      if (params.page) u.set('page', String(params.page))
      if (params.per) u.set('per', String(params.per))
      if (params.tag) u.set('tag', params.tag)
      if (params.category) u.set('category', params.category)
      if (params.q) u.set('q', params.q)
      const result = await get<Page<PostSummary>>(`/posts?${u}`)
      if (result) {
        void extensionsReady.then(() => {
          if (loaded.value && isEnabled('image-focus')) {
            prefetch(result.items.map((item) => item.cover_url).filter((url): url is string => !!url))
          }
        })
      }
      return result
    },
    post: (slug: string, scope?: { category?: string; tag?: string; preview?: string }) => {
      const u = new URLSearchParams()
      if (scope?.category) u.set('category', scope.category)
      else if (scope?.tag) u.set('tag', scope.tag)
      if (scope?.preview) u.set('preview', scope.preview)
      const qs = u.toString()
      return getWithStatus<{ post: Post; comments: number; preview?: boolean; prev?: PostNavItem | null; next?: PostNavItem | null }>(
        `/posts/${encodeURIComponent(slug)}${qs ? `?${qs}` : ''}`,
      )
    },
    archives: () => getWithStatus<{ total: number; years: Array<{ year: number; count: number; months: any[] }> }>('/archives'),
    unlockPost: async (slug: string, password: string) => {
      const res = await fetch(`${base}/posts/${encodeURIComponent(slug)}/unlock`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ password }),
      })
      const data = await res.json().catch(() => ({}))
      if (!res.ok) throw new Error(data.error || data.message || `解锁失败(${res.status})`)
      if (data?.token) {
        unlockTokens.value[slug] = String(data.token)
      }
      return data as { ok: boolean; token?: string }
    },
    getUnlockToken: (slug: string) => unlockTokens.value[slug] || '',
    getWithStatus,
    publicHook: async <T = any>(slug: string, hook: string, payload?: unknown): Promise<T> => {
      const headers: Record<string, string> = {
        'Content-Type': 'application/json',
        Accept: 'application/json',
      }
      if (import.meta.client) {
        const auth = useAuth()
        let token = auth.getToken() || sessionStorage.getItem('fanke_access')
        if (token && auth.isTokenExpired(token)) {
          const ok = await auth.ensureAuth()
          token = ok ? auth.getToken() : null
        }
        if (token) headers.Authorization = `Bearer ${token}`
      }
      const res = await fetch(`${base}/ext/${encodeURIComponent(slug)}/hook/${encodeURIComponent(hook)}`, {
        method: 'POST',
        headers,
        credentials: 'include',
        signal: AbortSignal.timeout(8000),
        body: JSON.stringify(payload ?? {}),
      })
      const j = await res.json().catch(() => ({}))
      if (!res.ok || j?.ok === false) {
        throw new Error(j?.error || j?.message || `hook 调用失败(${res.status})`)
      }
      return (j?.data ?? j) as T
    },
    terms: (type: 'category' | 'tag') => get<TermWithCount[]>(`/terms?type=${type}`),
    settings: () => get<SiteSettings>('/settings'),
    comments: (slug: string) =>
      get<{ items: CommentItem[]; allow_comments: boolean }>(`/posts/${encodeURIComponent(slug)}/comments`),
    themes: () => get<{ names: string[]; items: ThemeInfo[] }>('/themes'),
    themeFile: (name: string, target: 'site' | 'admin') =>
      getText(`/themes/${encodeURIComponent(name)}/${target}.css`),
    plugins: () => get<UserPlugin[]>('/plugins'),
    setupStatus: () => get<SetupStatus>('/setup/status'),
  }
}
