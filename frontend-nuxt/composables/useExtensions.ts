// 追踪当前在线的插件(公开 + 后台都用)。
// 后台调用 refresh() 时会带上管理端数据;公开侧一次 /ext 拿齐启用列表、编辑器能力与回落账本。
import type { Extension, MediaContributions } from '~/types'
import type { TagFallbackRec } from '~/utils/tagFallback'

let publicInFlight: Promise<void> | null = null

export function useExtensions() {
  const base = (useRuntimeConfig().public.apiBase || '/api/v1').replace(/\/+$/, '')
  // enabled 只含「已启用 + 已初始化 + 插件文件完好」的 slug;文件损坏的插件不在里面,
  // 于是它声明过的标签会自动走 fallbacks 账本渲染。
  const enabled = useState<string[]>('fanke_ext_enabled', () => [])
  const editors = useState<string[]>('fanke_ext_editors', () => [])
  const styles = useState<string[]>('fanke_ext_styles', () => [])
  const fallbacks = useState<TagFallbackRec[]>('fanke_ext_fallbacks', () => [])
  const loaded = useState<boolean>('fanke_ext_loaded', () => false)
  const contributions = useState<MediaContributions | null>('fanke_media_contributions', () => null)
  const contributionsLoaded = useState<boolean>('fanke_media_contributions_loaded', () => false)

  // 公开侧:仅拿启用 slug 列表(无需登录)。
  function refreshPublic(): Promise<void> {
    if (publicInFlight) return publicInFlight
    publicInFlight = (async () => {
      try {
        const res = await fetch(`${base}/ext`)
        if (!res.ok) return
        const j = await res.json()
        if (!Array.isArray(j?.enabled)) return
        enabled.value = j.enabled
        editors.value = Array.isArray(j?.editors) ? j.editors : []
        styles.value = Array.isArray(j?.styles) ? j.styles : []
        fallbacks.value = Array.isArray(j?.fallbacks) ? j.fallbacks : []
        loaded.value = true
      } catch {
        // 请求失败时保留原状态,不能将未知状态当作插件关闭。
      } finally {
        publicInFlight = null
      }
    })()
    return publicInFlight
  }

  function ensurePublic(): Promise<void> {
    return publicInFlight || (loaded.value ? Promise.resolve() : refreshPublic())
  }

  function isEnabled(slug: string) {
    return enabled.value.includes(slug)
  }

  /** 按需同步声明了 site.style 的已启用插件样式表到 document.head（幂等）。 */
  function syncExtensionStyles() {
    if (!import.meta.client) return
    const active = new Set(styles.value)
    document.head.querySelectorAll('link[data-ext-style]').forEach((node) => {
      const slug = (node as HTMLLinkElement).dataset.extStyle || ''
      if (!active.has(slug)) node.remove()
    })
    for (const slug of styles.value) {
      const href = `${base}/ext/${encodeURIComponent(slug)}/site.css`
      const existing = Array.from(document.head.querySelectorAll('link[data-ext-style]')).find(
        (node) => (node as HTMLLinkElement).dataset.extStyle === slug,
      ) as HTMLLinkElement | undefined
      if (existing) {
        if (existing.getAttribute('href') !== href) existing.href = href
        continue
      }
      const link = document.createElement('link')
      link.rel = 'stylesheet'
      link.dataset.extStyle = slug
      link.href = href
      document.head.appendChild(link)
    }
  }

  function clearExtensionStyles() {
    if (!import.meta.client) return
    document.head.querySelectorAll('link[data-ext-style]').forEach((node) => node.remove())
  }

  async function refreshContributions() {
    try {
      const { api } = useAuth()
      const res = await api<MediaContributions>('/admin/extensions/contributions')
      contributions.value = {
        settings: Array.isArray(res?.settings) ? res.settings : [],
        upload_menu: Array.isArray(res?.upload_menu) ? res.upload_menu : [],
        image_processing: res?.image_processing === true,
        s3_storage: res?.s3_storage === true,
      }
    } catch {
      contributions.value = { settings: [], upload_menu: [], image_processing: false, s3_storage: false }
    } finally {
      contributionsLoaded.value = true
    }
  }

  // 后台:完整插件列表。
  async function listAdmin(): Promise<Extension[]> {
    const { api } = useAuth()
    const res = await api<{ items: Extension[] }>(`/admin/extensions`)
    return res.items || []
  }

  return {
    enabled,
    editors,
    styles,
    fallbacks,
    loaded,
    refreshPublic,
    ensurePublic,
    isEnabled,
    syncExtensionStyles,
    clearExtensionStyles,
    listAdmin,
    contributions,
    contributionsLoaded,
    refreshContributions,
  }
}
