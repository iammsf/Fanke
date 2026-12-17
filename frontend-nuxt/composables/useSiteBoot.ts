// 布局启动逻辑:加载设置 → 注入站点主题(仅文章页)→ 可选注入用户插件 CSS/JS
// 插件 <style> 同名替换、离开布局卸载;插件 <script> 按内容去重,防止 SPA 往返布局重复执行。
const executedPluginScripts = new Set<string>()
let webmasterMetaLoaded = false

function upsertWebmasterMeta(name: string, content: string, key: string) {
  const value = String(content || '').trim()
  const managed = document.head.querySelector(`meta[data-fanke-webmaster="${key}"]`) as HTMLMetaElement | null
  if (!value) {
    managed?.remove()
    return
  }
  // 若页面中已存在用户自定义的同名 <meta> 标签，绝不覆盖，避免冲突
  const existing = Array.from(document.head.querySelectorAll(`meta[name="${name}"]`))
  if (existing.some((el) => !el.hasAttribute('data-fanke-webmaster'))) {
    managed?.remove()
    return
  }
  const el = managed ?? document.createElement('meta')
  el.setAttribute('name', name)
  el.setAttribute('content', value)
  el.setAttribute('data-fanke-webmaster', key)
  if (!el.isConnected) document.head.append(el)
}

async function syncWebmasterMeta(apiBase: string) {
  if (!import.meta.client || webmasterMetaLoaded) return
  webmasterMetaLoaded = true
  try {
    const res = await fetch(`${apiBase.replace(/\/+$/, '')}/ext/seo-optimizer/hook/webmaster.meta`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
    })
    if (!res.ok) return
    const json = await res.json()
    const data = json?.data ?? json ?? {}
    upsertWebmasterMeta('google-site-verification', data.google_verification || '', 'google')
    upsertWebmasterMeta('msvalidate.01', data.bing_verification || '', 'bing')
  } catch {
    // 忽略网络错误，不影响页面主渲染
  }
}

function upsertPluginStyle(name: string, css: string) {
  const existing = Array.from(document.head.querySelectorAll('style[data-plugin]')).filter(
    (node) => (node as HTMLStyleElement).dataset.plugin === name,
  )
  const el = (existing[0] as HTMLStyleElement | undefined) ?? document.createElement('style')
  for (let i = 1; i < existing.length; i++) existing[i]?.remove()
  el.dataset.plugin = name
  el.textContent = css
  if (!el.isConnected) document.head.append(el)
}

function clearPluginStyles() {
  document.head.querySelectorAll('style[data-plugin]').forEach((el) => el.remove())
}

export function useSiteBoot(injectPlugins = false) {
  const config = useRuntimeConfig()
  const apiBase = String(config.public.apiBase || '/api/v1')
  const { load } = useSettings()
  const api = usePublicApi()
  const { apply, clear } = useThemeCss()
  const { ensurePublic, isEnabled, syncExtensionStyles, clearExtensionStyles } = useExtensions()
  const auth = useAuth()
  const icpPolicy = useIcpPolicy()
  let disposed = false

  // 登录/退出导致 token 在空与非空之间切换时，立即重拉合规策略以同步前台提示与限制状态
  if (import.meta.client && injectPlugins) {
    watch(
      () => auth.token.value,
      (next, prev) => {
        if (disposed || !isEnabled('icp-compliance')) return
        if (Boolean(next) !== Boolean(prev)) {
          void icpPolicy.load(true)
        }
      },
    )
  }

  onMounted(async () => {
    clear('admin')
    const [s] = await Promise.all([load(), ensurePublic()])
    if (disposed) return
    syncExtensionStyles()
    if (isEnabled('seo-optimizer')) {
      void syncWebmasterMeta(apiBase)
    }
    if (isEnabled('icp-compliance')) {
      void icpPolicy.load(true)
    } else if (icpPolicy.policy.value.active) {
      icpPolicy.policy.value = { active: false }
    }
    // 站点主题:只作用于文章页;后台主题在 admin 布局里单独注入
    await apply('site', s?.theme_site || s?.theme?.name || '')
    if (disposed) return
    if (injectPlugins) {
      const ps = (await api.plugins()) ?? []
      if (disposed) return
      const activeStyleNames = new Set<string>()
      for (const p of ps) {
        if (p.css) {
          activeStyleNames.add(p.name)
          upsertPluginStyle(p.name, p.css)
        }
        if (p.js) {
          const scriptKey = `${p.name}\0${p.js}`
          if (!executedPluginScripts.has(scriptKey)) {
            executedPluginScripts.add(scriptKey)
            const el = document.createElement('script')
            el.dataset.plugin = p.name
            el.textContent = p.js
            document.body.append(el)
          }
        }
      }
      // 清理已下线/不再提供 CSS 的旧插件样式节点
      document.head.querySelectorAll('style[data-plugin]').forEach((node) => {
        const name = (node as HTMLStyleElement).dataset.plugin || ''
        if (!activeStyleNames.has(name)) node.remove()
      })
    }
  })

  onBeforeUnmount(() => {
    disposed = true
    clear('site')
    clearExtensionStyles()
    if (injectPlugins) clearPluginStyles()
  })
}
