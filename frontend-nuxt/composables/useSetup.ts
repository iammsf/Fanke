// 安装状态(10s 缓存):仅当后端明确返回未配置/断库/空库时引导到 /setup；网络抖动或超时(null)不劫持正常页面
import type { SetupStatus } from '~/types'

export function useSetup() {
  const needs = useState<boolean>('setup_needs', () => false)
  const checkedAt = useState<number>('setup_checked_at', () => 0)

  const check = async (force = false): Promise<boolean> => {
    if (!force && checkedAt.value && Date.now() - checkedAt.value < 10_000) return needs.value
    const api = usePublicApi()
    const s: SetupStatus | null = await api.setupStatus()
    // 后端明确返回未安装/断库时才进向导；临时不可达(null)不把公开页面重定向到 /setup
    if (s) {
      needs.value = s.state !== 'ok' || !!s.needs_setup
      checkedAt.value = Date.now()
    } else {
      needs.value = false
    }
    return needs.value
  }

  return { needs, check }
}
