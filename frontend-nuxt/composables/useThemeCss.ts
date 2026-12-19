// 运行时主题注入:文章页与后台各自一个 style 节点,切布局时主动卸载避免样式串染。
// site / admin 由设置里的 theme_site / theme_admin 决定;内置主题不注入任何 CSS。
const BUILTIN = new Set(['', 'material', 'element-plus', 'builtin'])

const themeSeq: Record<'site' | 'admin', number> = {
  site: 0,
  admin: 0,
}

// 站点主题 CSS 缓存:nuxt.config 的首屏脚本在 body 解析前用它恢复主题,
// 避免先按内置默认主题渲染、等设置与主题接口返回后再整页换色。
// 内联变量负责压过随后解析的 entry.css 同名 :root 令牌。
export const SITE_THEME_CACHE_KEY = 'fanke-theme-css-site'

interface CachedSiteTheme {
  name: string
  css: string
  light: Record<string, string>
  dark: Record<string, string>
}

function extractCssVars(css: string, selector: RegExp): Record<string, string> {
  const vars: Record<string, string> = {}
  const block = css.match(selector)?.[1] || ''
  for (const m of block.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)) {
    vars[m[1]] = m[2].trim()
  }
  return vars
}

function readCachedSiteTheme(): CachedSiteTheme | null {
  try {
    const raw = localStorage.getItem(SITE_THEME_CACHE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw)
    return parsed && parsed.name && parsed.css ? parsed : null
  } catch {
    return null
  }
}

// 明暗切换时同步内联变量,否则首屏脚本写入的变量会锁死旧模式配色。
export function syncSiteThemeVars(dark: boolean) {
  if (!import.meta.client) return
  const cached = readCachedSiteTheme()
  const root = document.documentElement
  const allKeys = new Set([
    ...Object.keys(cached?.light || {}),
    ...Object.keys(cached?.dark || {}),
  ])
  for (const key of allKeys) root.style.removeProperty(key)
  const vars = (dark ? cached?.dark : cached?.light) || {}
  for (const [key, value] of Object.entries(vars)) root.style.setProperty(key, value)
}

function cacheSiteTheme(name: string, css: string) {
  try {
    const cached: CachedSiteTheme = {
      name,
      css,
      light: extractCssVars(css, /:root\s*\{([^}]*)\}/),
      dark: extractCssVars(css, /\[data-theme=['"]dark['"]\]\s*\{([^}]*)\}/),
    }
    localStorage.setItem(SITE_THEME_CACHE_KEY, JSON.stringify(cached))
  } catch {
    // 存储不可用时静默跳过
  }
}

function dropCachedSiteTheme() {
  // 先读缓存键名清内联变量,再删缓存,顺序不能反
  const cached = import.meta.client ? readCachedSiteTheme() : null
  try {
    localStorage.removeItem(SITE_THEME_CACHE_KEY)
  } catch {
    // 忽略
  }
  if (import.meta.client) {
    const root = document.documentElement
    for (const key of [
      ...Object.keys(cached?.light || {}),
      ...Object.keys(cached?.dark || {}),
    ]) {
      root.style.removeProperty(key)
    }
  }
}

export function useThemeCss() {
  const api = usePublicApi()
  // 用缓存主题名种子:首页每页条数等依赖主题的逻辑首屏即正确,不再二次拉取列表
  const siteTheme = useState<string>('fanke_site_theme', () =>
    import.meta.client ? readCachedSiteTheme()?.name ?? '' : '',
  )

  function clear(target: 'site' | 'admin') {
    themeSeq[target]++
    if (target === 'site') siteTheme.value = ''
    if (!import.meta.client) return
    document.getElementById(`runtime-theme-${target}`)?.remove()
    if (target === 'site') {
      delete document.documentElement.dataset.siteTheme
      // 内联变量只服务于站点主题,离开站点布局时撤下,避免串染后台;
      // 缓存本身保留,下次首屏脚本仍可恢复。
      const cached = readCachedSiteTheme()
      for (const key of [
        ...Object.keys(cached?.light || {}),
        ...Object.keys(cached?.dark || {}),
      ]) {
        document.documentElement.style.removeProperty(key)
      }
    }
  }

  async function apply(target: 'site' | 'admin', name?: string | null) {
    const my = ++themeSeq[target]
    const id = `runtime-theme-${target}`
    const slug = (name || '').trim()
    if (BUILTIN.has(slug)) {
      if (target === 'site') siteTheme.value = ''
      if (import.meta.client) {
        document.getElementById(id)?.remove()
        if (target === 'site') {
          delete document.documentElement.dataset.siteTheme
          dropCachedSiteTheme()
        }
      }
      return
    }
    let css = ''
    try {
      css = await api.themeFile(slug, target)
    } catch {
      css = ''
    }
    // 异步拉取期间若已切走布局或发起了更新的主题请求,放弃挂载
    if (my !== themeSeq[target] || !import.meta.client) return
    let el = document.getElementById(id) as HTMLStyleElement | null
    if (!css) {
      el?.remove()
      if (target === 'site') {
        siteTheme.value = ''
        delete document.documentElement.dataset.siteTheme
        dropCachedSiteTheme()
      }
      return
    }
    if (!el) {
      el = document.createElement('style')
      el.id = id
    }
    el.textContent = css
    // 首屏脚本预插入的节点位于 entry.css 之前,必须挪到 head 末尾,
    // 否则同名 :root 令牌会被 entry.css 覆盖。
    document.head.append(el)
    if (target === 'site') {
      siteTheme.value = slug
      document.documentElement.dataset.siteTheme = slug
      cacheSiteTheme(slug, css)
      syncSiteThemeVars(document.documentElement.dataset.theme === 'dark')
    }
  }

  return { apply, clear, siteTheme }
}
