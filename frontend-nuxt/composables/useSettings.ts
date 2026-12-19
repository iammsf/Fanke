// 站点设置:全局共享,成功后缓存;布局与页面共用
import type { SiteSettings } from '~/types'

const pendingLoads = new WeakMap<object, Promise<SiteSettings | null>>()
const SETTINGS_CACHE_KEY = 'fanke-site-settings'

// 用上次的公开设置种子首屏:站名/副标题/主题名在 API 返回前就位,
// 不再先闪默认标题 fanke 与空报头。缓存只作种子,load() 仍会拉取最新值覆盖。
function readCachedSettings(): SiteSettings | null {
  try {
    const raw = localStorage.getItem(SETTINGS_CACHE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' && parsed.site ? parsed : null
  } catch {
    return null
  }
}

export function useSettings() {
  const nuxtApp = useNuxtApp()
  const settings = useState<SiteSettings | null>('site_settings', () => null)
  const loaded = useState<boolean>('site_settings_loaded', () => false)
  if (import.meta.client && settings.value === null) {
    settings.value = readCachedSettings()
  }

  const load = async (force = false): Promise<SiteSettings | null> => {
    const pending = pendingLoads.get(nuxtApp)
    if (pending) return pending
    if (loaded.value && !force) return settings.value
    const api = usePublicApi()
    const request = api.settings().then((result) => {
      if (result !== null) {
        settings.value = result
        loaded.value = true
        try {
          localStorage.setItem(SETTINGS_CACHE_KEY, JSON.stringify(result))
        } catch {
          // 存储不可用时静默跳过,不影响正常加载
        }
      }
      return result
    }).finally(() => {
      pendingLoads.delete(nuxtApp)
    })
    pendingLoads.set(nuxtApp, request)
    return request
  }

  const site = computed(() => settings.value?.site ?? {})
  const siteTitle = computed(() => site.value.title || 'fanke')

  return { settings, site, siteTitle, load }
}
