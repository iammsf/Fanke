// 与后端 API 对应的共享类型(公开 + 后台)
export interface Term {
  id: number
  name: string
  slug: string
  type: 'category' | 'tag'
}

export interface TermWithCount extends Term {
  count: number
}

export interface PostSummary {
  id: number
  slug: string
  title: string
  summary: string
  status: string
  author_id: number
  author_name: string
  cover_media_id: number | null
  cover_url?: string
  cover_width?: number
  cover_height?: number
  allow_comments: boolean
  is_public: boolean
  views: number
  type: 'standard' | 'moment' | 'page' | string
  sticky: number
  editor_mode?: 'richtext' | 'builder' | string
  has_password?: boolean
  locked?: boolean
  published_at: string | null
  created_at: string
  updated_at: string
  terms: Term[]
  match_snippet?: string
}

export interface Post extends PostSummary {
  content_html: string
  page_blocks?: any
  cover_url?: string
}

export interface PostNavItem {
  slug: string
  title: string
}

export interface CommentItem {
  id: number
  post_id: number
  parent_id: number | null
  reply_to_id?: number | null
  reply_to_author?: string
  author_name: string
  content: string
  created_at: string
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  per: number
}

export interface NavItem {
  label: string
  href: string
}

export interface LinkGuardSettings {
  enabled: boolean
  lenient: boolean
  whitelist: string[]
  blacklist: string[]
}

export interface SiteSettings {
  site?: { title?: string; subtitle?: string; author?: string; footer?: string; copyright?: string; admin_name?: string; icp_enabled?: boolean; icp_number?: string; psb_number?: string; psb_code?: string }
  theme?: { name?: string }
  theme_site?: string
  theme_admin?: string
  plugins?: Record<string, boolean>
  nav?: NavItem[]
  comment_policy?: { mode?: string }
  link_guard?: LinkGuardSettings
  media_image_upload?: { enabled: boolean }
  [k: string]: unknown
}

// 运行时主题包(info.json)
export interface ThemeInfo {
  slug: string
  name: string
  version: string
  date: string
  author: string
  description: string
  targets: string[]
  update_url?: string
}

export interface ThemeUpdateInfo {
  version: string
  download_url: string
  page_url?: string
  notes?: string
  date: string
  has_update: boolean
}

export interface UserPlugin {
  id: number
  name: string
  css: string
  js: string
  enabled: boolean
  sort: number
}

// ---------- 后台 ----------
export interface AdminUser {
  id: number
  email: string
  username: string
  role: string
  display_name: string
  avatar_url: string
  bio: string
  created_at: string
}

export interface AdminTerm {
  id: number
  name: string
  slug: string
  type: string
  count?: number
}

export interface TermRef {
  name: string
  slug: string
}

export interface AdminPost {
  id: number
  slug: string
  title: string
  summary: string
  content_md?: string
  content_html?: string
  status: 'draft' | 'published' | string
  type: 'standard' | 'moment' | 'page' | string
  sticky: number
  editor_mode?: 'richtext' | 'builder' | string
  page_blocks?: any
  author_id: number
  author_name?: string
  cover_media_id: number | null
  cover_url?: string
  allow_comments: boolean
  is_public: boolean
  has_password?: boolean
  views: number
  published_at: string | null
  created_at: string
  updated_at: string
  terms?: AdminTerm[]
}

export interface MediaItem {
  id: number
  filename: string
  storage: string
  key: string
  url: string
  mime: string
  size: number
  width: number
  height: number
  sha256: string
  created_at: string
}

export interface ExtensionSettingContribution {
  id: string
  plugin_slug: string
  kind: string
  title: string
}

export interface UploadMenuContribution {
  id: string
  plugin_slug: string
  label: string
  storage: string
  is_default?: boolean
}

export interface MediaContributions {
  settings: ExtensionSettingContribution[]
  upload_menu: UploadMenuContribution[]
  image_processing: boolean
  s3_storage: boolean
}

export interface AdminComment {
  id: number
  post_id: number
  parent_id: number | null
  reply_to_id?: number | null
  reply_to_author?: string
  author_name: string
  author_email?: string
  user_id: number | null
  content: string
  status: string
  created_at: string
}

export interface SetupStatus {
  state?: string
  needs_setup?: boolean
}

// ---------- 插件(扩展) ----------
export interface Extension {
  id: number
  slug: string
  name: string
  author: string
  version: string
  date: string
  description: string
  url: string
  update_url: string
  favico: string
  hooks: string[]
  enabled: boolean
  initialized: boolean
  installed_at: string
  updated_at: string
}

export interface ExtensionUpdateInfo {
  version: string
  download_url: string
  page_url?: string
  notes?: string
  date: string
  has_update: boolean
}

// 博客本体更新检查结果
export interface CoreUpdateInfo {
  current: string
  latest: string
  date?: string
  notes?: string
  page_url?: string
  download_url?: string
  has_update: boolean
  manifest_url?: string
}

// 图片焦点数据(与后端 image_focus hooks 对应)
export interface FocusRect {
  x: number
  y: number
  w: number
  h: number
}

export interface FocusData {
  cx: number
  cy: number
  square: FocusRect
  wide: FocusRect
  tall: FocusRect
}
