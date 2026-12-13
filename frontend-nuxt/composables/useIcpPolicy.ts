// 备案域名优化插件前台策略：仅在 icp-compliance 启用时调用公开 hook 获取当前访客生效策略
export interface IcpPolicyState {
  active: boolean
  region?: string
  is_cn?: boolean
  exempt?: boolean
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

export function useIcpPolicy() {
  const policy = useState<IcpPolicyState>('icp_policy_state', () => ({ active: false }))
  const loaded = useState<boolean>('icp_policy_loaded', () => false)
  const { ensurePublic, isEnabled } = useExtensions()
  const config = useRuntimeConfig()

  const load = async (force = false): Promise<IcpPolicyState> => {
    if (!import.meta.client) return policy.value
    if (loaded.value && !force) return policy.value
    if (pendingPromise && !force) return pendingPromise
    pendingPromise = (async () => {
      try {
        await ensurePublic()
        if (!isEnabled('icp-compliance')) {
          policy.value = { active: false }
          loaded.value = true
          return policy.value
        }
        const apiBase = String(config.public.apiBase || '/api/v1').replace(/\/+$/, '')
        const headers: Record<string, string> = { 'Content-Type': 'application/json' }
        try {
          const token = sessionStorage.getItem('fanke_access')
          if (token) headers.Authorization = `Bearer ${token}`
        } catch {
          // 忽略存储限制
        }
        const res = await fetch(`${apiBase}/ext/icp-compliance/hook/icp.policy`, {
          method: 'POST',
          headers,
          credentials: 'include',
          body: '{}',
        })
        if (res.ok) {
          const json = await res.json().catch(() => ({}))
          const data = json?.data ?? json ?? {}
          policy.value = { active: Boolean(data.active), ...data }
        }
      } catch {
        // 网络错误时静默回退，不阻断页面展示
      } finally {
        loaded.value = true
        pendingPromise = null
      }
      return policy.value
    })()
    return pendingPromise
  }

  return { policy, loaded, load }
}
