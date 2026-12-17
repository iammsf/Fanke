// 备案域名优化插件前台策略：仅在 icp-compliance 启用时调用公开 hook 获取当前访客生效策略
export interface IcpPolicyState {
  active: boolean
  region?: string
  is_cn?: boolean
  exempt?: boolean
  exempt_reason?: 'admin' | 'whitelist' | 'lan' | string
  strict_mode?: boolean
  disable_comments?: boolean
  hide_existing_comments?: boolean
  hide_donate?: boolean
  disable_search?: boolean
  hidden_post_action?: string
  hidden_notice_text?: string
  comment_disabled_text?: string
}

let pendingPromise: Promise<IcpPolicyState> | null = null
let requestSeq = 0

function readStoredToken(): string | null {
  try {
    return sessionStorage.getItem('fanke_access')
  } catch {
    return null
  }
}

export function useIcpPolicy() {
  const policy = useState<IcpPolicyState>('icp_policy_state', () => ({ active: false }))
  const loaded = useState<boolean>('icp_policy_loaded', () => false)
  const { ensurePublic, isEnabled } = useExtensions()
  const auth = useAuth()
  const config = useRuntimeConfig()

  const load = async (force = false): Promise<IcpPolicyState> => {
    if (!import.meta.client) return policy.value
    if (loaded.value && !force) return policy.value
    if (pendingPromise && !force) return pendingPromise
    const seq = ++requestSeq
    const currentPromise = (async () => {
      try {
        await ensurePublic()
        if (seq !== requestSeq) return policy.value
        if (!isEnabled('icp-compliance')) {
          policy.value = { active: false }
          loaded.value = true
          return policy.value
        }
        const apiBase = String(config.public.apiBase || '/api/v1').replace(/\/+$/, '')
        const headers: Record<string, string> = { 'Content-Type': 'application/json' }
        // 与 usePublicApi 对齐：本地 token 已过期时先共享续期，避免并发刷新轮换导致正文已豁免而策略状态未同步
        let token = auth.getToken() || readStoredToken()
        if (token && auth.isTokenExpired(token)) {
          const ok = await auth.ensureAuth()
          if (seq !== requestSeq) return policy.value
          token = ok ? auth.getToken() : null
        }
        if (token) headers.Authorization = `Bearer ${token}`
        const res = await fetch(`${apiBase}/ext/icp-compliance/hook/icp.policy`, {
          method: 'POST',
          headers,
          credentials: 'include',
          cache: 'no-store',
          body: '{}',
        })
        if (seq !== requestSeq) return policy.value
        if (res.ok) {
          const json = await res.json().catch(() => ({}))
          if (seq !== requestSeq) return policy.value
          const data = json?.data ?? json ?? {}
          policy.value = { active: Boolean(data.active), ...data }
        } else if (res.status === 403 || res.status === 404) {
          policy.value = { active: false }
        }
      } catch {
        // 网络错误时静默回退，不阻断页面展示
      } finally {
        if (seq === requestSeq) {
          loaded.value = true
          pendingPromise = null
        }
      }
      return policy.value
    })()
    pendingPromise = currentPromise
    return currentPromise
  }

  return { policy, loaded, load }
}
