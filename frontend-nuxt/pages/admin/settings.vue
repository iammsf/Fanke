<script setup lang="ts">
// 站点设置各分区独立保存，插件配置通过贡献入口进入详情页。
// 主题管理:文章页 / 管理页分别选择,主题包 info.json 声明 targets。
definePageMeta({ layout: 'admin', middleware: ['auth', 'admin'] })
import type { MediaItem, NavItem, SiteSettings, ThemeInfo, ThemeUpdateInfo } from '~/types'
import { ElMessageBox } from 'element-plus'
import { parseDomainList } from '~/utils/linkGuard'

const { api, apiBase, getToken } = useAuth()
const { load: reloadPublicSettings } = useSettings()
const { contributions, contributionsLoaded, refreshContributions } = useExtensions()
const pluginSettings = computed(() => contributions.value?.settings || [])
if (import.meta.client && !contributionsLoaded.value) void refreshContributions()
const { push } = useToast()
const { run } = useBusy() // 与 DB/存储交互期间的全屏加载遮罩(兼防连点)

const PUBLIC_SETTING_KEYS = new Set(['site', 'theme', 'theme_site', 'theme_admin', 'plugins', 'nav', 'comment_policy', 'link_guard'])

const loading = ref(true)
const error = ref<any>(null)

// ---- site ----
const site = reactive({
  title: '',
  subtitle: '',
  author: '',
  footer: '',
  copyright: '',
  icp_enabled: false,
  icp_number: '',
  psb_number: '',
  psb_code: '',
})
// ---- comment_policy ----
const commentMode = ref('moderate')
// ---- home_sort ----
const homeSort = reactive({ field: 'date', order: 'desc' })
// ---- default_covers ----
const defaultCovers = reactive({ standard: '', moment: '' })

const coverPickerFor = ref<'' | 'standard' | 'moment'>('')
const coverPickerOpen = computed({
  get: () => !!coverPickerFor.value,
  set: (v) => {
    if (!v) coverPickerFor.value = ''
  },
})
// ---- nav ----
const nav = ref<NavItem[]>([])
// ---- link_guard ----
const linkGuard = reactive({
  enabled: false,
  lenient: false,
  whitelistText: '',
  blacklistText: '',
})
const linkGuardWhitelist = computed(() => parseDomainList(linkGuard.whitelistText))
const linkGuardBlacklist = computed(() => parseDomainList(linkGuard.blacklistText))
const linkGuardOverlap = computed(() => {
  if (!linkGuardWhitelist.value.length || !linkGuardBlacklist.value.length) return []
  const black = new Set(linkGuardBlacklist.value)
  return linkGuardWhitelist.value.filter((d) => black.has(d))
})
// ---- network ----
const allowFakeIP = ref(false)
const busy = ref<Record<string, boolean>>({})

// ---- theme ----
const themes = ref<ThemeInfo[]>([])
const themeSite = ref('material')
const themeAdmin = ref('element-plus')
const themeBusy = ref(false)
const themeInput = ref<HTMLInputElement>()
const themeUpdates = ref<Record<string, ThemeUpdateInfo>>({})

const siteThemes = computed(() => themes.value.filter((t) => t.targets?.includes('site')))
const adminThemes = computed(() => themes.value.filter((t) => t.targets?.includes('admin')))

const loadThemes = async () => {
  try {
    const res = await api<{ items: ThemeInfo[] }>('/themes')
    themes.value = Array.isArray(res?.items) ? res.items : []
  } catch {
    themes.value = []
  }
}

const saveThemes = async () => {
  themeBusy.value = true
  try {
    await api('/admin/settings?key=theme_site', { method: 'PUT', body: JSON.stringify(themeSite.value) })
    await api('/admin/settings?key=theme_admin', { method: 'PUT', body: JSON.stringify(themeAdmin.value) })
    push('主题已保存,正在刷新…', true)
    setTimeout(() => location.reload(), 400)
  } catch (e: any) {
    push(e.message || '保存主题失败', false)
    themeBusy.value = false
  }
}

const pickThemeFile = () => themeInput.value?.click()

const uploadTheme = async (ev: Event) => {
  const input = ev.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  themeBusy.value = true
  try {
    const fd = new FormData()
    fd.append('file', file)
    await api('/admin/themes', { method: 'POST', body: fd })
    push('主题已上传', true)
    await loadThemes()
  } catch (e: any) {
    push(e.message || '上传失败', false)
  } finally {
    themeBusy.value = false
  }
}

const removeTheme = async (t: ThemeInfo) => {
  try {
    await ElMessageBox.confirm(`删除主题「${t.name}」?`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  themeBusy.value = true
  try {
    await api(`/admin/themes/${encodeURIComponent(t.slug)}`, { method: 'DELETE' })
    push('已删除', true)
    if (themeSite.value === t.slug) themeSite.value = 'material'
    if (themeAdmin.value === t.slug) themeAdmin.value = 'element-plus'
    await loadThemes()
  } catch (e: any) {
    push(e.message || '删除失败', false)
  } finally {
    themeBusy.value = false
  }
}

const checkTheme = async (t: ThemeInfo) => {
  themeBusy.value = true
  try {
    const r = await api<ThemeUpdateInfo>(`/admin/themes/${encodeURIComponent(t.slug)}/check-update`, { method: 'POST' })
    themeUpdates.value[t.slug] = r
    push(r.has_update ? `有新版本 ${r.version}` : '已是最新', !r.has_update)
  } catch (e: any) {
    push(e.message || '检查更新失败', false)
  } finally {
    themeBusy.value = false
  }
}

const applyThemeUpdate = async (t: ThemeInfo) => {
  const r = themeUpdates.value[t.slug]
  if (!r?.has_update) return
  try {
    await ElMessageBox.confirm(`把主题「${t.name}」更新到 ${r.version}?`, '更新主题', {
      type: 'warning',
      confirmButtonText: '更新',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  themeBusy.value = true
  try {
    await api(`/admin/themes/${encodeURIComponent(t.slug)}/update`, { method: 'POST' })
    push('主题已更新,刷新页面生效', true)
    await loadThemes()
    delete themeUpdates.value[t.slug]
  } catch (e: any) {
    push(e.message || '更新失败', false)
  } finally {
    themeBusy.value = false
  }
}

const put = async (key: string, value: unknown, label: string): Promise<boolean> => {
  busy.value[key] = true
  try {
    await run(`保存「${label}」中…`, () => api(`/admin/settings?key=${encodeURIComponent(key)}`, { method: 'PUT', body: JSON.stringify(value) }))
    if (PUBLIC_SETTING_KEYS.has(key)) {
      void reloadPublicSettings(true)
    }
    push(`已保存「${label}」`, true)
    return true
  } catch (e: any) {
    push(e.message || '保存失败', false)
    return false
  } finally {
    busy.value[key] = false
  }
}

const load = async () => {
  loading.value = true
  error.value = null
  let s: SiteSettings
  try {
    s = await api<SiteSettings>('/admin/settings')
  } catch (e: any) {
    error.value = e
    loading.value = false
    return
  }
  site.title = s.site?.title || ''
  site.subtitle = s.site?.subtitle || ''
  site.author = s.site?.author || ''
  site.footer = s.site?.footer || ''
  site.copyright = s.site?.copyright || ''
  site.icp_enabled = Boolean(s.site?.icp_enabled)
  site.icp_number = s.site?.icp_number || ''
  site.psb_number = s.site?.psb_number || ''
  site.psb_code = s.site?.psb_code || ''
  const mode = s.comment_policy?.mode || 'moderate'
  commentMode.value = ['moderate', 'open', 'close'].includes(mode) ? mode : 'moderate'
  const hs = (s as any).home_sort
  if (hs && typeof hs === 'object') {
    if (['date', 'views', 'words', 'type'].includes(hs.field)) homeSort.field = hs.field
    if (hs.order === 'asc') homeSort.order = 'asc'
  }
  const dc = (s as any).default_covers
  if (dc && typeof dc === 'object') {
    defaultCovers.standard = dc.standard || ''
    defaultCovers.moment = dc.moment || ''
  }
  nav.value = Array.isArray(s.nav) && s.nav.length
    ? [...s.nav]
    : [
        { label: '首页', href: '/' },
        { label: '归档', href: '/archives' },
        { label: '分类', href: '/categories' },
        { label: '标签', href: '/tags' },
        { label: '搜索', href: '/search' },
      ]
  const lg = s.link_guard
  if (lg && typeof lg === 'object') {
    linkGuard.enabled = Boolean(lg.enabled)
    linkGuard.lenient = Boolean(lg.lenient)
    linkGuard.whitelistText = Array.isArray(lg.whitelist) ? lg.whitelist.join('\n') : ''
    linkGuard.blacklistText = Array.isArray(lg.blacklist) ? lg.blacklist.join('\n') : ''
  } else {
    linkGuard.enabled = false
    linkGuard.lenient = false
    linkGuard.whitelistText = ''
    linkGuard.blacklistText = ''
  }
  allowFakeIP.value = Boolean((s as any).allow_fake_ip)

  const ts = (s as any).theme_site
  themeSite.value = typeof ts === 'string' && ts.trim() ? ts.trim() : 'material'
  const ta = (s as any).theme_admin
  themeAdmin.value = typeof ta === 'string' && ta.trim() ? ta.trim() : 'element-plus'
  await loadThemes()

  loading.value = false
}
onMounted(load)

const saveSite = () =>
  put(
    'site',
    {
      title: site.title.trim(),
      subtitle: site.subtitle.trim(),
      author: site.author.trim(),
      footer: site.footer.trim(),
      copyright: site.copyright.trim(),
      icp_enabled: Boolean(site.icp_enabled),
      icp_number: site.icp_number.trim(),
      psb_number: site.psb_number.trim(),
      psb_code: site.psb_code.trim(),
    },
    '站点信息',
  )
const saveCommentPolicy = () => put('comment_policy', { mode: commentMode.value }, '评论策略')
const saveHomeSort = () => put('home_sort', { field: homeSort.field, order: homeSort.order }, '首页文章排序')
const saveLinkGuard = async () => {
  const whitelist = parseDomainList(linkGuard.whitelistText)
  const blacklist = parseDomainList(linkGuard.blacklistText)
  const ok = await put(
    'link_guard',
    {
      enabled: Boolean(linkGuard.enabled),
      lenient: Boolean(linkGuard.lenient),
      whitelist,
      blacklist,
    },
    '外链跳转风险提示',
  )
  if (ok) {
    linkGuard.whitelistText = whitelist.join('\n')
    linkGuard.blacklistText = blacklist.join('\n')
  }
}
const saveNetwork = () => put('allow_fake_ip', allowFakeIP.value, '网络与出站策略')
const pickDefaultCover = (m: MediaItem) => {
  if (!m.mime.startsWith('image/')) {
    push('请选择图片文件', false)
    return
  }
  if (coverPickerFor.value) defaultCovers[coverPickerFor.value] = m.url
  coverPickerFor.value = ''
  push('已选择,点击保存生效', true)
}
const saveDefaultCovers = () =>
  put('default_covers', { standard: defaultCovers.standard.trim(), moment: defaultCovers.moment.trim() }, '默认封面图')
const saveNav = () => put('nav', nav.value.map((r) => ({ label: r.label.trim(), href: r.href.trim() })).filter((r) => r.label && r.href), '导航')
const addNavRow = () => nav.value.push({ label: '', href: '' })
const delNavRow = (i: number) => nav.value.splice(i, 1)

// 导航项拖拽排序（仅从左侧手柄触发，避免影响输入框选中文字）
const navDragFrom = ref<number | null>(null)
const navDragHandle = ref<number | null>(null)
const navDropIndex = ref<number | null>(null)
const navDropPosition = ref<'before' | 'after' | null>(null)

const resetNavDrag = () => {
  navDragFrom.value = null
  navDragHandle.value = null
  navDropIndex.value = null
  navDropPosition.value = null
}

const onNavDragStart = (i: number, e: DragEvent) => {
  if (navDragHandle.value !== i) {
    e.preventDefault()
    return
  }
  navDragFrom.value = i
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', String(i))
  }
}

const onNavDragOver = (i: number, e: DragEvent) => {
  if (navDragFrom.value === null) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
  if (i === navDragFrom.value) {
    navDropIndex.value = null
    navDropPosition.value = null
    return
  }
  const el = e.currentTarget as HTMLElement | null
  const rect = el?.getBoundingClientRect()
  const pos = rect && e.clientY > rect.top + rect.height / 2 ? 'after' : 'before'
  navDropIndex.value = i
  navDropPosition.value = pos
}

const onNavDrop = (i: number, e: DragEvent) => {
  e.preventDefault()
  const from = navDragFrom.value
  if (from === null || from === i) {
    resetNavDrag()
    return
  }
  const pos = navDropPosition.value || 'before'
  const next = [...nav.value]
  const [moved] = next.splice(from, 1)
  let insertAt = pos === 'after' ? i + 1 : i
  if (from < insertAt) insertAt -= 1
  if (insertAt < 0) insertAt = 0
  if (insertAt > next.length) insertAt = next.length
  next.splice(insertAt, 0, moved)
  nav.value = next
  resetNavDrag()
}

// 默认封面缩略图 → Element Plus 图片查看器
const coverViewerOpen = ref(false)
const coverViewerUrl = ref('')
const openCoverViewer = (url: string) => {
  if (!url) return
  coverViewerUrl.value = url
  coverViewerOpen.value = true
}

// ---- 全站数据导出备份 ----
const exportingBackup = ref(false)
const exportBackup = async () => {
  if (exportingBackup.value) return
  exportingBackup.value = true
  try {
    const token = getToken()
    const res = await fetch(`${apiBase}/admin/backup/export`, {
      method: 'GET',
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      credentials: 'include',
    })
    if (!res.ok) {
      const errData = await res.json().catch(() => ({}))
      throw new Error(errData.error || errData.message || `导出失败(${res.status})`)
    }
    const blob = await res.blob()
    const disp = res.headers.get('Content-Disposition') || ''
    const m = disp.match(/filename="?([^"]+)"?/)
    const filename = m?.[1] || `fanke-backup-${new Date().toISOString().slice(0, 10)}.zip`
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
    push('全站备份压缩包已生成并开始下载', true)
  } catch (e: any) {
    push(e.message || '导出失败', false)
  } finally {
    exportingBackup.value = false
  }
}

type SettingsTab = 'basic' | 'nav' | 'interaction' | 'appearance' | 'system'
const activeTab = ref<SettingsTab>('basic')

useHead({ title: '设置 · fanke 后台' })
</script>

<template>
  <div class="settings-page">
    <el-skeleton v-if="loading" :rows="8" animated />
    <ErrorBox v-else-if="error" :error="error" retry @retry="load" />
    <template v-else>
      <div class="settings-tabs-bar" role="tablist" aria-label="站点设置分类">
        <div class="settings-tabs">
          <button
            type="button"
            role="tab"
            class="settings-tab"
            :class="{ 'is-active': activeTab === 'basic' }"
            :aria-selected="activeTab === 'basic'"
            @click="activeTab = 'basic'"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <circle cx="12" cy="12" r="9" />
              <path d="M3 12h18" />
              <path d="M12 3a14 14 0 0 1 0 18" />
              <path d="M12 3a14 14 0 0 0 0 18" />
            </svg>
            <span>基础信息</span>
          </button>

          <button
            type="button"
            role="tab"
            class="settings-tab"
            :class="{ 'is-active': activeTab === 'nav' }"
            :aria-selected="activeTab === 'nav'"
            @click="activeTab = 'nav'"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <line x1="4" y1="6" x2="20" y2="6" />
              <line x1="4" y1="12" x2="20" y2="12" />
              <line x1="4" y1="18" x2="14" y2="18" />
            </svg>
            <span>导航菜单</span>
          </button>

          <button
            type="button"
            role="tab"
            class="settings-tab"
            :class="{ 'is-active': activeTab === 'interaction' }"
            :aria-selected="activeTab === 'interaction'"
            @click="activeTab = 'interaction'"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M12 3l7 3v5c0 5-3.5 9-7 10-3.5-1-7-5-7-10V6l7-3z" />
              <path d="M9.5 12l2 2 3.5-3.5" />
            </svg>
            <span>评论与外链</span>
          </button>

          <button
            type="button"
            role="tab"
            class="settings-tab"
            :class="{ 'is-active': activeTab === 'appearance' }"
            :aria-selected="activeTab === 'appearance'"
            @click="activeTab = 'appearance'"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M12 3a9 9 0 1 0 9 9c0-1.66-1.34-3-3-3h-2a2 2 0 0 1-2-2V5a2 2 0 0 0-2-2z" />
              <circle cx="8" cy="10" r="1" fill="currentColor" stroke="none" />
              <circle cx="11" cy="7.5" r="1" fill="currentColor" stroke="none" />
              <circle cx="7.5" cy="14" r="1" fill="currentColor" stroke="none" />
            </svg>
            <span>主题外观</span>
          </button>

          <button
            type="button"
            role="tab"
            class="settings-tab"
            :class="{ 'is-active': activeTab === 'system' }"
            :aria-selected="activeTab === 'system'"
            @click="activeTab = 'system'"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <rect x="3" y="4" width="18" height="6" rx="2" />
              <rect x="3" y="14" width="18" height="6" rx="2" />
              <circle cx="7" cy="7" r="1" fill="currentColor" stroke="none" />
              <circle cx="7" cy="17" r="1" fill="currentColor" stroke="none" />
            </svg>
            <span>系统与插件</span>
          </button>
        </div>
      </div>

      <!-- Tab: 基础信息 -->
      <div v-show="activeTab === 'basic'" class="tab-stack">
        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>站点信息</h2>
              <p class="card-sub">设置博客名称、作者信息、页脚自定义代码与备案展示。</p>
            </div>
            <code class="key-badge">site</code>
          </div>
          <el-form label-position="top">
            <div class="form-grid-2">
              <el-form-item label="标题"><el-input v-model="site.title" /></el-form-item>
              <el-form-item label="副标题"><el-input v-model="site.subtitle" /></el-form-item>
              <el-form-item label="作者"><el-input v-model="site.author" /></el-form-item>
              <el-form-item label="版权信息">
                <el-input v-model="site.copyright" :placeholder="`© ${new Date().getFullYear()} ${site.title || '网站标题'}`" />
                <div class="field-hint">支持变量：$y = 当前年份，$admin = 管理员昵称；留空则显示默认</div>
              </el-form-item>
            </div>
            <el-form-item label="页脚内容">
              <el-input v-model="site.footer" type="textarea" :rows="4" placeholder="纯文本或 HTML/JS 代码" />
              <div class="field-hint">支持 HTML 与 &lt;script&gt;（如备案链接、统计代码）；内容原样输出，请确保代码可信</div>
            </el-form-item>

            <div class="sub-block">
              <div class="opt-row">
                <div>
                  <div class="opt-title">页脚备案信息（可选开关）</div>
                  <p class="opt-desc">开启后在全站页脚及首屏 SEO HTML 中挂载工信部 ICP / 公安联网备案链接；关闭则不渲染</p>
                </div>
                <el-switch v-model="site.icp_enabled" />
              </div>
              <div v-if="site.icp_enabled" class="form-grid-2" style="margin-top: 14px">
                <el-form-item label="ICP 备案号">
                  <el-input v-model="site.icp_number" placeholder="例如：京ICP备2026000000号-1" />
                  <div class="field-hint">自动跳转至 https://beian.miit.gov.cn/</div>
                </el-form-item>
                <el-form-item label="公安联网备案号（可选）">
                  <el-input v-model="site.psb_number" placeholder="例如：京公网安备11010502000000号" />
                  <div class="field-hint">自动提取数字跳转至公安备案查询页，留空不显示</div>
                </el-form-item>
                <el-form-item label="公安备案查询编号（可选覆盖）" class="grid-span-2">
                  <el-input v-model="site.psb_code" placeholder="留空自动从上方公安备案号提取数字" />
                </el-form-item>
              </div>
            </div>
          </el-form>
          <div class="card-footer">
            <el-button type="primary" :disabled="busy.site" @click="saveSite">保存站点信息</el-button>
          </div>
        </section>
      </div>

      <!-- Tab: 导航菜单 -->
      <div v-show="activeTab === 'nav'" class="tab-stack">
        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>导航菜单</h2>
              <p class="card-sub">自定义前台顶部导航链接；未保存时默认展示与前台一致的 5 个常用入口。</p>
            </div>
            <div class="head-right">
              <span class="nav-drag-hint">按住左侧 ⋮⋮ 手柄拖拽调整顺序</span>
              <code class="key-badge">nav</code>
            </div>
          </div>

          <div class="nav-list">
            <div
              v-for="(r, i) in nav"
              :key="i"
              class="nav-row"
              :class="{
                'is-dragging': navDragFrom === i,
                'is-drop-before': navDropIndex === i && navDropPosition === 'before',
                'is-drop-after': navDropIndex === i && navDropPosition === 'after',
              }"
              :draggable="navDragHandle === i"
              @dragstart="onNavDragStart(i, $event)"
              @dragover="onNavDragOver(i, $event)"
              @drop="onNavDrop(i, $event)"
              @dragend="resetNavDrag"
            >
              <button
                type="button"
                class="nav-handle"
                title="按住拖动排序"
                aria-label="按住拖动排序"
                @mousedown="navDragHandle = i"
                @mouseup="navDragHandle = null"
                @mouseleave="navDragFrom === null && (navDragHandle = null)"
              >
                <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
                  <circle cx="5.5" cy="3.5" r="1.25" />
                  <circle cx="10.5" cy="3.5" r="1.25" />
                  <circle cx="5.5" cy="8" r="1.25" />
                  <circle cx="10.5" cy="8" r="1.25" />
                  <circle cx="5.5" cy="12.5" r="1.25" />
                  <circle cx="10.5" cy="12.5" r="1.25" />
                </svg>
              </button>
              <el-input v-model="r.label" placeholder="名称" />
              <el-input v-model="r.href" placeholder="链接,如 /categories 或 https://masi.fan/" />
              <el-button type="danger" plain @click="delNavRow(i)">移除</el-button>
            </div>
          </div>

          <div class="card-footer between">
            <el-button @click="addNavRow">+ 添加一项</el-button>
            <el-button type="primary" :disabled="busy.nav" @click="saveNav">保存导航</el-button>
          </div>
        </section>
      </div>

      <!-- Tab: 评论与外链 -->
      <div v-show="activeTab === 'interaction'" class="tab-stack">
        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>评论策略</h2>
              <p class="card-sub">控制全站评论提交流程与全局开关。</p>
            </div>
            <code class="key-badge">comment_policy</code>
          </div>
          <el-form label-position="top">
            <div class="form-grid-2">
              <el-form-item label="模式">
                <el-select v-model="commentMode" style="width: 100%">
                  <el-option value="moderate" label="先审后发(moderate)" />
                  <el-option value="open" label="直接发布(open)" />
                  <el-option value="close" label="全站关闭(close)" />
                </el-select>
                <div class="field-hint">moderate：新评论进待审队列；open：直接公开；close：全站关闭。</div>
              </el-form-item>
            </div>
          </el-form>
          <div class="card-footer">
            <el-button type="primary" :disabled="busy.comment_policy" @click="saveCommentPolicy">保存评论策略</el-button>
          </div>
        </section>

        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>外链跳转风险提示</h2>
              <p class="card-sub">仅在前台公开页面生效（后台不拦截），覆盖正文、评论、导航、信息卡与友链中的外部链接；当前站点自身域名、页内 <code>#</code> 锚点及 <code>mailto:</code>/<code>tel:</code> 等非 <code>http(s)</code> 链接自动放行。</p>
            </div>
            <div class="head-right">
              <el-tag :type="linkGuard.enabled ? 'success' : 'info'" size="small" effect="plain">
                {{ linkGuard.enabled ? '已启用' : '未启用' }}
              </el-tag>
              <code class="key-badge">link_guard</code>
            </div>
          </div>

          <div class="opt-row">
            <div>
              <div class="opt-title">启用外链跳转风险提示</div>
              <p class="opt-desc">开启后，访客点击非白名单或黑名单域名链接时会先弹窗展示目标域名与完整地址。</p>
            </div>
            <el-switch v-model="linkGuard.enabled" />
          </div>
          <div class="opt-row">
            <div>
              <div class="opt-title">宽松模式（允许访客「不再提醒」）</div>
              <p class="opt-desc">开启后，普通非白名单外链弹窗提供「本浏览器不再提醒」勾选框（持久化到 <code>localStorage</code>），勾选后不再弹窗；关闭后隐藏该选项并忽略访客已保存的状态，恢复每次提醒。<b>黑名单域名不受影响，始终提醒。</b></p>
            </div>
            <el-switch v-model="linkGuard.lenient" />
          </div>

          <el-form label-position="top" style="margin-top: 14px">
            <div class="form-grid-2">
              <el-form-item :label="`白名单域名（直接放行，${linkGuardWhitelist.length} 条）`">
                <el-input
                  v-model="linkGuard.whitelistText"
                  type="textarea"
                  :rows="6"
                  placeholder="github.com&#10;*.github.io&#10;beian.miit.gov.cn&#10;beian.mps.gov.cn"
                />
              </el-form-item>
              <el-form-item :label="`黑名单域名（高风险警示，${linkGuardBlacklist.length} 条）`">
                <el-input
                  v-model="linkGuard.blacklistText"
                  type="textarea"
                  :rows="6"
                  placeholder="example-phishing.com&#10;*.untrusted.example"
                />
              </el-form-item>
            </div>
          </el-form>
          <div class="field-hint">
            每行一个域名（也支持逗号、分号或空格分隔），保存时自动去重、转小写并提取粘贴链接中的主机名（单列表上限 500 条）。精确匹配写 <code>example.com</code>，匹配所有子域名写 <code>*.example.com</code>（不含根域名）；<b>黑名单优先级高于白名单</b>。
          </div>
          <div v-if="linkGuardOverlap.length" class="lg-overlap-warn">
            以下域名同时出现在白名单与黑名单中，将按黑名单高风险提示处理：{{ linkGuardOverlap.join('、') }}
          </div>
          <div class="card-footer">
            <el-button type="primary" :disabled="busy.link_guard" @click="saveLinkGuard">保存外链提示设置</el-button>
          </div>
        </section>
      </div>

      <!-- Tab: 主题外观 -->
      <div v-show="activeTab === 'appearance'" class="tab-stack">
        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>主题管理</h2>
              <p class="card-sub">文章页与管理页可分别使用不同主题；主题包内 info.json 用 <code>targets</code> 声明适用区域（site / admin / both）。</p>
            </div>
            <code class="key-badge">theme</code>
          </div>
          <el-form label-position="top">
            <div class="form-grid-2">
              <el-form-item label="文章页主题">
                <el-select v-model="themeSite" style="width: 100%">
                  <el-option value="material" label="内置 · 材料设计" />
                  <el-option
                    v-for="t in siteThemes"
                    :key="t.slug"
                    :value="t.slug"
                    :label="`${t.name}${t.version ? ' v' + t.version : ''}`"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="管理页主题">
                <el-select v-model="themeAdmin" style="width: 100%">
                  <el-option value="element-plus" label="内置 · Element Plus" />
                  <el-option
                    v-for="t in adminThemes"
                    :key="t.slug"
                    :value="t.slug"
                    :label="`${t.name}${t.version ? ' v' + t.version : ''}`"
                  />
                </el-select>
              </el-form-item>
            </div>
          </el-form>

          <div v-if="themes.length" class="theme-list">
            <div v-for="t in themes" :key="t.slug" class="theme-row">
              <div style="min-width: 0">
                <div>
                  <b>{{ t.name }}</b>
                  <span class="muted"> v{{ t.version || '-' }}</span>
                  <span class="muted">
                    · {{ t.targets?.includes('site') ? '文章页' : '' }}{{
                      t.targets?.includes('site') && t.targets?.includes('admin') ? ' / ' : ''
                    }}{{ t.targets?.includes('admin') ? '管理页' : '' }}
                  </span>
                </div>
                <div v-if="themeUpdates[t.slug]" class="muted" style="font-size: 12px; margin-top: 2px">
                  <template v-if="themeUpdates[t.slug].has_update">
                    可更新到 {{ themeUpdates[t.slug].version }}
                    <el-button link type="primary" size="small" :disabled="themeBusy" @click="applyThemeUpdate(t)">
                      更新
                    </el-button>
                  </template>
                  <template v-else>已是最新</template>
                </div>
              </div>
              <div style="display: flex; gap: 6px; flex-shrink: 0">
                <el-button size="small" :disabled="themeBusy" @click="checkTheme(t)">检查更新</el-button>
                <el-button size="small" type="danger" plain :disabled="themeBusy" @click="removeTheme(t)">删除</el-button>
              </div>
            </div>
          </div>
          <p v-else class="muted" style="margin: 12px 0 0; font-size: 13px">还没有上传过主题。</p>

          <div class="card-footer between">
            <div>
              <el-button :disabled="themeBusy" @click="pickThemeFile">上传主题包 (.zip / .css)</el-button>
              <input ref="themeInput" type="file" accept=".zip,.css" style="display: none" @change="uploadTheme" />
            </div>
            <el-button type="primary" :loading="themeBusy" @click="saveThemes">保存主题</el-button>
          </div>
        </section>

        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>首页文章排序</h2>
              <p class="card-sub">置顶文章始终排在最前；以下设置决定其余文章的排列顺序。</p>
            </div>
            <code class="key-badge">home_sort</code>
          </div>
          <el-form label-position="top">
            <div class="form-grid-2">
              <el-form-item label="排序字段">
                <el-select v-model="homeSort.field" style="width: 100%">
                  <el-option value="date" label="按日期" />
                  <el-option value="views" label="按浏览量(待接入统计,暂按日期处理)" disabled />
                  <el-option value="words" label="按字数" />
                  <el-option value="type" label="按类型" />
                </el-select>
              </el-form-item>
              <el-form-item label="方向">
                <el-select v-model="homeSort.order" style="width: 100%">
                  <el-option value="desc" label="降序(新→旧 / 多→少)" />
                  <el-option value="asc" label="升序(旧→新 / 少→多)" />
                </el-select>
              </el-form-item>
            </div>
          </el-form>
          <div class="card-footer">
            <el-button type="primary" :disabled="busy.home_sort" @click="saveHomeSort">保存排序</el-button>
          </div>
        </section>

        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>默认封面图</h2>
              <p class="card-sub">未手动设置封面的文章按类型使用对应默认封面；随记未配置时回退到标准，已设封面的文章不受影响。</p>
            </div>
            <code class="key-badge">default_covers</code>
          </div>
          <el-form label-position="top">
            <div class="form-grid-2">
              <el-form-item label="标准(standard)">
                <div class="cover-picker-row">
                  <el-button @click="coverPickerFor = 'standard'">从媒体库选择</el-button>
                  <el-button :disabled="!defaultCovers.standard" @click="defaultCovers.standard = ''">清除</el-button>
                  <img
                    v-if="defaultCovers.standard"
                    :src="defaultCovers.standard"
                    class="cover-thumb"
                    alt="标准默认封面预览"
                    title="点击预览"
                    style="cursor: zoom-in"
                    @click="openCoverViewer(defaultCovers.standard)"
                  />
                  <span v-else class="muted">未设置</span>
                </div>
              </el-form-item>
              <el-form-item label="随记(moment)">
                <div class="cover-picker-row">
                  <el-button @click="coverPickerFor = 'moment'">从媒体库选择</el-button>
                  <el-button :disabled="!defaultCovers.moment" @click="defaultCovers.moment = ''">清除</el-button>
                  <img
                    v-if="defaultCovers.moment"
                    :src="defaultCovers.moment"
                    class="cover-thumb"
                    alt="随记默认封面预览"
                    title="点击预览"
                    style="cursor: zoom-in"
                    @click="openCoverViewer(defaultCovers.moment)"
                  />
                  <span v-else class="muted">未设置</span>
                </div>
              </el-form-item>
            </div>
          </el-form>
          <div class="card-footer">
            <el-button type="primary" :disabled="busy.default_covers" @click="saveDefaultCovers">保存默认封面</el-button>
          </div>
        </section>
      </div>

      <!-- Tab: 系统与插件 -->
      <div v-show="activeTab === 'system'" class="tab-stack">
        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>网络与出站策略</h2>
              <p class="card-sub">控制服务端出站请求对透明代理地址段的处理。</p>
            </div>
            <code class="key-badge">allow_fake_ip</code>
          </div>
          <div class="opt-row">
            <div>
              <div class="opt-title">放行透明代理 Fake-DNS（198.18.0.0/15）</div>
              <p class="opt-desc">仅在服务器所处网络开启 Clash / Mihomo 等 Fake-DNS 透明代理时打开；真实内网（10/8、172.16/12、192.168/16）、回环与云元数据地址仍严格拦截。</p>
            </div>
            <el-switch v-model="allowFakeIP" />
          </div>
          <div class="card-footer">
            <el-button type="primary" :disabled="busy.allow_fake_ip" @click="saveNetwork">保存网络设置</el-button>
          </div>
        </section>

        <section v-if="pluginSettings.length" class="settings-card card">
          <div class="card-head">
            <div>
              <h2>插件配置入口</h2>
              <p class="card-sub">由已启用插件维护的配置项，点击跳转到对应插件详情页调整。</p>
            </div>
            <code class="key-badge">plugins</code>
          </div>
          <div class="plugin-link-list">
            <div v-for="item in pluginSettings" :key="`${item.plugin_slug}:${item.id}`" class="plugin-link-row">
              <div>
                <div class="opt-title">{{ item.title }}</div>
                <p class="opt-desc">配置由插件维护，请在插件详情页调整并保存。</p>
              </div>
              <NuxtLink class="plugin-jump-link" :to="`/admin/plugins/${encodeURIComponent(item.plugin_slug)}`">
                <span>打开插件配置</span>
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <line x1="5" y1="12" x2="19" y2="12" />
                  <polyline points="12 5 19 12 12 19" />
                </svg>
              </NuxtLink>
            </div>
          </div>
        </section>

        <section class="settings-card card">
          <div class="card-head">
            <div>
              <h2>站点备份与导出</h2>
              <p class="card-sub">一键导出全站文章与独立页面（含 YAML Frontmatter 的 Markdown、可视化积木 JSON）、分类标签、媒体索引及非敏感站点设置，打包为 <code>.zip</code> 下载；不包含对象存储密钥、AI 凭据与管理员口令哈希。</p>
            </div>
            <code class="key-badge">backup</code>
          </div>
          <div class="card-footer">
            <el-button type="primary" :loading="exportingBackup" @click="exportBackup">导出全站备份 (.zip)</el-button>
          </div>
        </section>
      </div>

      <el-dialog v-model="coverPickerOpen" title="选择默认封面" width="min(70vw, calc(100vw - 32px))" top="10vh" class="post-media-dialog">
        <MediaLibrary mode="pick" :page-size="21" @pick="pickDefaultCover" />
      </el-dialog>
    </template>
  </div>

  <!-- Element Plus 图片查看器(默认封面缩略图) -->
  <el-image-viewer
    v-if="coverViewerOpen"
    :url-list="[coverViewerUrl]"
    teleported
    hide-on-click-modal
    @close="coverViewerOpen = false"
  />
</template>

<style scoped>
.settings-page {
  width: 100%;
  max-width: none;
  margin: 0;
}

.settings-tabs-bar {
  position: sticky;
  top: 0;
  z-index: 12;
  margin-bottom: 18px;
  padding: 6px 0 10px;
  background: color-mix(in srgb, var(--bg, #f8fafc) 88%, transparent);
  backdrop-filter: blur(8px);
}

.settings-tabs {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: 6px;
  width: 100%;
  padding: 5px;
  border-radius: 12px;
  border: 1px solid var(--border);
  background: var(--surface, var(--el-bg-color, #fff));
  overflow-x: auto;
  scrollbar-width: none;
}
.settings-tabs::-webkit-scrollbar {
  display: none;
}

.settings-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  padding: 8px 14px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--muted);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1;
  cursor: pointer;
  white-space: nowrap;
  transition: background-color 0.15s ease, color 0.15s ease, box-shadow 0.15s ease;
}
.settings-tab svg {
  display: block;
  flex-shrink: 0;
}
.settings-tab:hover {
  color: var(--text, inherit);
  background: var(--bg-soft, rgba(127, 127, 127, 0.08));
}
.settings-tab.is-active {
  color: var(--el-color-primary, #2563eb);
  background: color-mix(in srgb, var(--el-color-primary, #2563eb) 10%, transparent);
  font-weight: 600;
}

.tab-stack {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.settings-card {
  padding: 22px 26px;
  border-radius: 12px;
  border: 1px solid var(--border);
}

.card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 18px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--border);
}
.card-head h2 {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  line-height: 1.35;
}
.card-sub {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.55;
  color: var(--muted);
}
.head-right {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}
.key-badge {
  display: inline-flex;
  align-items: center;
  padding: 3px 8px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--bg-soft, rgba(127, 127, 127, 0.08));
  color: var(--muted);
  font-size: 12px;
  line-height: 1.2;
}

.form-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 20px;
}
.grid-span-2 {
  grid-column: 1 / -1;
}
.field-hint {
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--muted);
}

.sub-block {
  margin-top: 6px;
  padding-top: 6px;
}

.opt-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 0;
  border-top: 1px solid var(--border);
}
.opt-row:first-of-type {
  border-top: 0;
  padding-top: 2px;
}
.opt-title {
  font-size: 14px;
  font-weight: 500;
  line-height: 1.4;
}
.opt-desc {
  margin: 4px 0 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--muted);
}

.card-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border);
}
.card-footer.between {
  justify-content: space-between;
}

.cover-picker-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.cover-thumb {
  width: 64px;
  height: 40px;
  object-fit: cover;
  border-radius: 6px;
  border: 1px solid var(--border);
}

.theme-list {
  margin-top: 14px;
  border-top: 1px solid var(--border);
}
.theme-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}
.theme-row:last-child {
  border-bottom: 0;
}

.plugin-link-list {
  display: flex;
  flex-direction: column;
}
.plugin-link-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 0;
  border-bottom: 1px solid var(--border);
}
.plugin-link-row:first-child {
  padding-top: 2px;
}
.plugin-link-row:last-child {
  border-bottom: 0;
  padding-bottom: 2px;
}
.plugin-jump-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  color: var(--el-color-primary, #2563eb);
  text-decoration: none;
}
.plugin-jump-link svg {
  display: block;
  flex-shrink: 0;
}
.plugin-jump-link:hover {
  text-decoration: underline;
}

.lg-overlap-warn {
  margin-top: 10px;
  padding: 8px 12px;
  border-radius: 8px;
  font-size: 12px;
  line-height: 1.5;
  color: #b45309;
  background: rgba(245, 158, 11, 0.12);
  border: 1px solid rgba(217, 119, 6, 0.3);
}
:global([data-theme='dark']) .lg-overlap-warn {
  color: #fde68a;
  background: rgba(245, 158, 11, 0.14);
  border-color: rgba(251, 191, 36, 0.32);
}

.nav-drag-hint {
  font-size: 12px;
  color: var(--muted);
}
.nav-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.nav-row {
  display: grid;
  grid-template-columns: 28px minmax(140px, 1fr) minmax(240px, 2.2fr) auto;
  align-items: center;
  gap: 10px;
  border-radius: 8px;
  transition: opacity 0.15s ease, box-shadow 0.12s ease;
}
.nav-row.is-dragging {
  opacity: 0.45;
}
.nav-row.is-drop-before {
  box-shadow: 0 -2px 0 0 var(--accent, var(--el-color-primary, #2563eb));
}
.nav-row.is-drop-after {
  box-shadow: 0 2px 0 0 var(--accent, var(--el-color-primary, #2563eb));
}
.nav-handle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 32px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--muted);
  cursor: grab;
  user-select: none;
  touch-action: none;
  transition: background-color 0.15s ease, color 0.15s ease;
}
.nav-handle svg {
  display: block;
  flex-shrink: 0;
}
.nav-handle:hover {
  background: var(--bg-soft, rgba(127, 127, 127, 0.12));
  color: var(--text, inherit);
}
.nav-handle:active {
  cursor: grabbing;
}

@media (max-width: 768px) {
  .settings-card {
    padding: 18px 16px;
  }
  .form-grid-2 {
    grid-template-columns: 1fr;
  }
  .card-head {
    gap: 10px;
  }
  .head-right {
    width: 100%;
    justify-content: space-between;
  }
  .plugin-link-row {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }
}

@media (max-width: 640px) {
  .settings-tabs {
    width: 100%;
  }
  .nav-row {
    grid-template-columns: 28px 1fr;
    padding: 8px 0;
    border-bottom: 1px solid var(--border);
    border-radius: 0;
  }
  .nav-row:last-child {
    border-bottom: 0;
  }
  .nav-row :deep(.el-input),
  .nav-row :deep(.el-button) {
    grid-column: 2;
  }
  .nav-row :deep(.el-button) {
    justify-self: end;
  }
  .nav-handle {
    grid-column: 1;
    grid-row: 1 / span 3;
    align-self: center;
  }
}
</style>
