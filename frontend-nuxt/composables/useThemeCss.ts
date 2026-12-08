// 运行时主题注入:文章页与后台各自一个 style 节点,切布局时主动卸载避免样式串染。
// site / admin 由设置里的 theme_site / theme_admin 决定;内置主题不注入任何 CSS。
const BUILTIN = new Set(['', 'material', 'element-plus', 'builtin'])

const themeSeq: Record<'site' | 'admin', number> = {
  site: 0,
  admin: 0,
}

export function useThemeCss() {
  const api = usePublicApi()
  const siteTheme = useState<string>('fanke_site_theme', () => '')

  function clear(target: 'site' | 'admin') {
    themeSeq[target]++
    if (target === 'site') siteTheme.value = ''
    if (!import.meta.client) return
    document.getElementById(`runtime-theme-${target}`)?.remove()
    if (target === 'site') delete document.documentElement.dataset.siteTheme
  }

  async function apply(target: 'site' | 'admin', name?: string | null) {
    const my = ++themeSeq[target]
    const id = `runtime-theme-${target}`
    const slug = (name || '').trim()
    if (BUILTIN.has(slug)) {
      if (target === 'site') siteTheme.value = ''
      if (import.meta.client) {
        document.getElementById(id)?.remove()
        if (target === 'site') delete document.documentElement.dataset.siteTheme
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
      }
      return
    }
    if (!el) {
      el = document.createElement('style')
      el.id = id
      document.head.append(el)
    }
    el.textContent = css
    if (target === 'site') {
      siteTheme.value = slug
      document.documentElement.dataset.siteTheme = slug
    }
  }

  return { apply, clear, siteTheme }
}
