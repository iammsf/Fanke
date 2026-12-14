<script setup lang="ts">
// 文章编辑器(新建/编辑共用同一个组件):
//   /admin/posts/new       → <PostEditor />
//   /admin/posts/[id]      → <PostEditor :post-id="id" />
import { ElMessage } from 'element-plus'
import { validateMediaUpload } from '~/utils/upload'
import type { AdminPost, MediaItem, TermRef } from '~/types'
import { createEmptyLayout, normalizeLayoutDoc } from '~/components/page-blocks/types'
import { convertArticleHtmlToLayoutDoc } from '~/components/page-blocks/htmlToPageBlocks'
import {
  CODE_LANGUAGES,
  CODE_THEMES,
  detectCodeLanguage,
  formatCodeByLanguage,
  renderCodeBlockHtml,
} from '~/utils/codeHighlighter'

const props = defineProps<{ postId?: number }>()

const { api } = useAuth()
const { options, ensureContributions, setTarget, uploadWithRetry } = useMediaUpload()
const { nodes: editorNodes, tagSlugs } = useEditorRegistry()
const { push } = useToast()
const { run } = useBusy() // 与 DB/存储交互期间的全屏加载遮罩(兼防连点)
const router = useRouter()

// 插件节点属性面板：schema 由插件 editor.ts 提供，这里只负责通用渲染
import type { PanelSection } from '~/composables/useEditorRegistry'

const nodeDlgOpen = ref(false)
const nodeInsertMode = ref(false)
const nodeTag = ref('')
const nodeLabel = ref('')
const nodeSections = ref<PanelSection[]>([])
const nodeValues = reactive<Record<string, any>>({})
const nodeUploading = ref(false)
const nodeFetching = ref(false)
const nodeFile = ref<File | null>(null)
const nodeFileEl = ref<HTMLInputElement>()

const resetNodeValues = () => {
  for (const k of Object.keys(nodeValues)) delete nodeValues[k]
}

const activeNodeFetchHook = computed(() => {
  const reg = editorNodes.value[nodeTag.value]
  if (!reg?.fetchHook) return null
  if (typeof reg.fetchHook === 'string') {
    const slug = tagSlugs.value[nodeTag.value] || ''
    return slug ? { hook: reg.fetchHook, label: '自动抓取链接信息', slug } : null
  }
  const slug = reg.fetchHook.slug || tagSlugs.value[nodeTag.value] || ''
  return slug ? { hook: reg.fetchHook.hook, label: reg.fetchHook.label || '自动抓取链接信息', slug } : null
})

const fetchNodeMeta = async () => {
  const fh = activeNodeFetchHook.value
  const url = String(nodeValues.url || '').trim()
  if (!fh || !url) {
    push('请先填写目标链接 URL', false)
    return
  }
  nodeFetching.value = true
  try {
    const res = await api<any>(`/admin/extensions/${encodeURIComponent(fh.slug)}/hook/${encodeURIComponent(fh.hook)}`, {
      method: 'POST',
      body: JSON.stringify({ url }),
    })
    const data = res?.data || res || {}
    for (const k of ['platform', 'title', 'subtitle', 'description', 'avatar', 'badge', 'stat1', 'stat2']) {
      if (data[k]) nodeValues[k] = data[k]
    }
    push('已自动填充卡片信息', true)
  } catch (e: any) {
    push(e?.message || '抓取链接信息失败', false)
  } finally {
    nodeFetching.value = false
  }
}

// ---------- 专用代码块编辑器弹窗（自动检测语言 + 规则格式化 + 实时预览） ----------
const codeDlgOpen = ref(false)
const codeDlgMode = ref<'insert' | 'edit'>('insert')
const codeForm = reactive({
  lang: 'typescript',
  title: '',
  theme: '',
  highlight: '',
  startline: '1',
  linenumbers: true,
  wrap: false,
  code: '',
})
const codePreviewHtml = computed(() =>
  renderCodeBlockHtml(codeForm.code || '// 在上方粘贴或输入代码…', {
    lang: codeForm.lang || 'plaintext',
    title: codeForm.title,
    theme: codeForm.theme || 'enlighter',
    highlight: codeForm.highlight,
    lineNumbers: codeForm.linenumbers,
    startLine: parseInt(codeForm.startline, 10) || 1,
    wrap: codeForm.wrap,
    showToolbar: false,
    showLang: true,
  }),
)

const openCodeDialog = (mode: 'insert' | 'edit', initial?: Record<string, any>) => {
  codeDlgMode.value = mode
  codeForm.lang = String(initial?.lang || 'typescript')
  codeForm.title = String(initial?.title || '')
  codeForm.theme = String(initial?.theme || '')
  codeForm.highlight = String(initial?.highlight || '')
  codeForm.startline = String(initial?.startline || '1')
  codeForm.linenumbers = initial?.linenumbers !== false && initial?.linenumbers !== 'false'
  codeForm.wrap = initial?.wrap === true || initial?.wrap === 'true'
  codeForm.code = String(initial?.code ?? '')
  codeDlgOpen.value = true
}

const autoDetectCodeLang = () => {
  if (!codeForm.code.trim()) {
    push('请先输入或粘贴代码', false)
    return
  }
  const detected = detectCodeLanguage(codeForm.code)
  codeForm.lang = detected
  push(`已识别为 ${CODE_LANGUAGES.find((l) => l.id === detected)?.label || detected}`, true)
}

const formatCodeContent = () => {
  if (!codeForm.code.trim()) {
    push('请先输入或粘贴代码', false)
    return
  }
  if (!codeForm.lang || codeForm.lang === 'plaintext') {
    codeForm.lang = detectCodeLanguage(codeForm.code)
  }
  codeForm.code = formatCodeByLanguage(codeForm.code, codeForm.lang, 2)
  push(`已按 ${CODE_LANGUAGES.find((l) => l.id === codeForm.lang)?.label || codeForm.lang} 规则格式化`, true)
}

const onCodeTextareaKeydown = (e: KeyboardEvent) => {
  if (e.key !== 'Tab') return
  e.preventDefault()
  const el = e.target as HTMLTextAreaElement
  const start = el.selectionStart
  const end = el.selectionEnd
  codeForm.code = codeForm.code.slice(0, start) + '  ' + codeForm.code.slice(end)
  nextTick(() => {
    el.selectionStart = el.selectionEnd = start + 2
  })
}

const saveCodeDialog = () => {
  const attrs: Record<string, string> = {
    lang: codeForm.lang || 'plaintext',
    linenumbers: codeForm.linenumbers ? 'true' : 'false',
  }
  if (codeForm.title.trim()) attrs.title = codeForm.title.trim()
  if (codeForm.theme.trim()) attrs.theme = codeForm.theme.trim()
  if (codeForm.highlight.trim()) attrs.highlight = codeForm.highlight.trim()
  if (codeForm.startline && codeForm.startline !== '1') attrs.startline = String(codeForm.startline)
  if (codeForm.wrap) attrs.wrap = 'true'

  if (codeDlgMode.value === 'insert') {
    richEditor.value?.insertNodeDirect?.('fanke-code', attrs, codeForm.code)
    push('已插入代码块', true)
  } else {
    richEditor.value?.applyNodeSettings?.({
      ...attrs,
      linenumbers: codeForm.linenumbers,
      wrap: codeForm.wrap,
      code: codeForm.code,
    })
    push('已更新代码块', true)
  }
  codeDlgOpen.value = false
}

// 全页只保留一个媒体选择对话框 + 一个 MediaLibrary 实例,按 target 复用。
type MediaTarget = '' | 'cover' | 'insert-plain' | 'node'
const mediaTarget = ref<MediaTarget>('')
const pendingNodeTag = ref('')
const mediaDlgOpen = computed({
  get: () => !!mediaTarget.value,
  set: (v: boolean) => {
    if (!v) mediaTarget.value = ''
  },
})
const mediaDlgTitle = computed(() => {
  switch (mediaTarget.value) {
    case 'cover': return '选择封面'
    case 'insert-plain': return '插入普通图片'
    case 'node': return `插入${nodeLabelOf(pendingNodeTag.value)}`
    default: return '媒体库'
  }
})
const nodeLabelOf = (tag: string) => editorNodes.value[tag]?.label || nodeLabel.value || tag
const openMedia = (t: Exclude<MediaTarget, ''>) => {
  mediaTarget.value = t
}
const onEditorMedia = (_mode: 'plain') => openMedia('insert-plain')
const onPickerNode = (tag: string) => {
  const reg = editorNodes.value[tag]
  if (tag === 'fanke-code' || reg?.customEditor === 'code-block') {
    openCodeDialog('insert', reg?.defaultAttrs?.() || {})
    return
  }
  // 只有声明了 attrsFromMedia 的媒体类插件（如 fanke-img）才弹媒体库；
  // 社交信息卡等非媒体插件直接弹属性编辑弹窗
  if (tag === 'fanke-img' || typeof reg?.attrsFromMedia === 'function') {
    pendingNodeTag.value = tag
    openMedia('node')
    return
  }
  if (reg) {
    nodeInsertMode.value = true
    nodeTag.value = tag
    nodeLabel.value = reg.label
    nodeSections.value = reg.panel?.sections || []
    resetNodeValues()
    Object.assign(nodeValues, reg.defaultAttrs?.() || {})
    nodeFile.value = null
    nodeDlgOpen.value = true
  }
}
const onMediaPick = (m: MediaItem) => {
  if (mediaTarget.value === 'cover') pickCover(m)
  else if (mediaTarget.value === 'insert-plain') insertPlainMedia(m)
  else if (mediaTarget.value === 'node') {
    richEditor.value?.insertNode?.(pendingNodeTag.value, m)
    mediaTarget.value = ''
  }
}

// ---------- 表单状态 ----------
const form = reactive({
  title: '',
  slug: '',
  cats: '',
  tags: '',
  summary: '',
  status: 'draft' as 'draft' | 'published',
  type: 'standard' as 'standard' | 'moment' | 'page',
  pubdate: '',
  allow_comments: true,
  is_public: true,
  access_password: '',
  clear_password: false,
  has_password: false,
  content_html: '',
  editor_mode: 'richtext' as 'richtext' | 'builder',
  page_blocks: createEmptyLayout(),
})
const richEditor = ref<any>(null)
const insertPlainMedia = (m: MediaItem) => {
  richEditor.value?.insertPlainImage?.(m)
  mediaTarget.value = ''
}
const coverId = ref<number | null>(null)
const coverName = ref('未选择')
const coverThumb = ref('')

const loading = ref(!!props.postId)
const loadError = ref<any>(null)
const saving = ref(false)
const slugTouched = ref(false)

// slug 未手动改过时跟随标题
watch(
  () => form.title,
  (t) => {
    if (!slugTouched.value) form.slug = suggestSlug(t)
  },
)
watch(
  () => form.slug,
  () => {
    slugTouched.value = true
  },
)

// 插件面板回填标题/摘要(面板逻辑在插件包内);允许回填空串用于撤销
const applyPluginSuggestions = (suggestions: { title?: string; summary?: string }) => {
  if (typeof suggestions.title === 'string') form.title = suggestions.title
  if (typeof suggestions.summary === 'string') form.summary = suggestions.summary
}

// 编辑器选中文本:传给插件面板,供「AI 润色」对选中段落操作
const editorSelection = ref('')
let selectionTimer: ReturnType<typeof setTimeout> | null = null
const onEditorSelection = (text: string) => {
  if (selectionTimer) clearTimeout(selectionTimer)
  selectionTimer = setTimeout(() => { editorSelection.value = text }, 150)
}
onBeforeUnmount(() => {
  if (selectionTimer) {
    clearTimeout(selectionTimer)
    selectionTimer = null
  }
})
// 润色结果替换选中内容;整篇替换走 setContent;撤销走编辑器自带历史栈或快照
let lastFullHtmlSnapshot: string | null = null
const applyPolishText = (text: string) => richEditor.value?.insertSelectionText?.(text)
const applyPluginContentHtml = (html: string) => {
  lastFullHtmlSnapshot = form.editor_mode === 'richtext'
    ? (richEditor.value?.getContent?.() ?? form.content_html)
    : form.content_html
  form.content_html = html
  if (form.editor_mode === 'richtext') richEditor.value?.setContent?.(html)
}
const applyPluginReplacements = (pairs: Array<{ from: string; to: string }>) => {
  if (!pairs?.length) return
  const current = form.editor_mode === 'richtext'
    ? (richEditor.value?.getContent?.() ?? form.content_html)
    : form.content_html
  lastFullHtmlSnapshot = current
  let next = current
  let changed = 0
  for (const p of pairs) {
    if (!p.from || p.from === p.to) continue
    if (next.includes(p.from)) {
      next = next.split(p.from).join(p.to)
      changed++
    }
  }
  if (changed === 0) {
    push('未在正文中找到待替换片段，可能已修改', false)
    return
  }
  form.content_html = next
  if (form.editor_mode === 'richtext') richEditor.value?.setContent?.(next)
  push(`已应用 ${changed} 处修改，可点击撤销恢复`, true)
}
const undoEditorChange = () => {
  if (lastFullHtmlSnapshot !== null) {
    const prev = lastFullHtmlSnapshot
    lastFullHtmlSnapshot = null
    form.content_html = prev
    if (form.editor_mode === 'richtext') richEditor.value?.setContent?.(prev)
    return
  }
  richEditor.value?.undo?.()
}
const onPluginHighlight = (payload: { terms: string[] }) => {
  if (form.editor_mode === 'richtext') richEditor.value?.highlightTerms?.(payload.terms || [])
}
const onPluginLocate = (payload: { term: string }) => {
  if (form.editor_mode === 'richtext') richEditor.value?.locateTerm?.(payload.term || '')
}
const onPluginClearHighlight = () => {
  if (form.editor_mode === 'richtext') richEditor.value?.clearHighlights?.()
}
const onPluginWrapOverseas = (payload: { term?: string }) => {
  if (form.editor_mode !== 'richtext') return
  lastFullHtmlSnapshot = richEditor.value?.getContent?.() ?? form.content_html
  const ok = richEditor.value?.wrapOverseas?.(payload?.term)
  if (ok) push('已包裹为「仅境外可见」区块，境内 IP 将自动隐藏', true)
  else push('请先在编辑器中选中需要隐藏的文本，或点击条目定位后再包裹', false)
}

const viewPost = () => {
  const s = form.slug.trim()
  if (!props.postId || !s) {
    push('请先保存文章后再查看', false)
    return
  }
  if (form.status !== 'published') {
    push('文章当前为草稿状态，请先保存并发布后再访问公开链接', false)
    return
  }
  const target = form.type === 'page' ? `/${encodeURIComponent(s)}` : `/posts/${encodeURIComponent(s)}`
  window.open(target, '_blank', 'noopener')
}

// 临时预览链接生成与复制
const previewDlgOpen = ref(false)
const previewBusy = ref(false)
const previewTTL = ref(24)
const previewUrl = ref('')
const previewExpiresAt = ref('')
const createPreviewLink = async () => {
  if (!props.postId || previewBusy.value) return
  previewBusy.value = true
  try {
    const res = await api<{ path: string; expires_at: string }>(`/admin/posts/${props.postId}/preview-link`, {
      method: 'POST',
      body: JSON.stringify({ ttl_hours: previewTTL.value }),
    })
    const origin = import.meta.client ? window.location.origin : ''
    previewUrl.value = `${origin}${res.path}`
    previewExpiresAt.value = res.expires_at ? new Date(res.expires_at).toLocaleString() : ''
    previewDlgOpen.value = true
  } catch (e: any) {
    push(e.message || '生成预览链接失败', false)
  } finally {
    previewBusy.value = false
  }
}
const copyPreviewLink = async () => {
  if (!previewUrl.value) return
  try {
    await navigator.clipboard.writeText(previewUrl.value)
    push('预览链接已复制到剪贴板', true)
  } catch {
    push('复制失败，请手动复制输入框内容', false)
  }
}
const openPreviewUrl = () => {
  if (previewUrl.value) window.open(previewUrl.value, '_blank', 'noopener')
}

// 编辑器双击插件节点 → 用插件给的 schema 打开通用面板（代码块走专用弹窗）
const openNodeDialog = (p: { tag: string; label: string; sections: PanelSection[]; values: Record<string, any> }) => {
  const reg = editorNodes.value[p.tag]
  if (p.tag === 'fanke-code' || reg?.customEditor === 'code-block') {
    openCodeDialog('edit', p.values)
    return
  }
  nodeInsertMode.value = false
  nodeTag.value = p.tag
  nodeLabel.value = p.label
  nodeSections.value = p.sections || []
  resetNodeValues()
  Object.assign(nodeValues, p.values || {})
  nodeFile.value = null
  nodeDlgOpen.value = true
}

// 封面缩略图预览
const coverViewerOpen = ref(false)
const openCoverViewer = () => {
  if (coverThumb.value) coverViewerOpen.value = true
}

const applyNode = () => {
  if (nodeInsertMode.value) {
    const attrs: Record<string, string> = {}
    for (const [k, v] of Object.entries(nodeValues)) {
      if (v !== undefined && v !== null && String(v).trim() !== '') attrs[k] = String(v)
    }
    const caption = String(nodeValues.description || nodeValues.caption || '')
    richEditor.value?.insertNodeDirect?.(nodeTag.value, attrs, caption)
    nodeDlgOpen.value = false
    nodeInsertMode.value = false
    push('已插入', true)
    return
  }
  richEditor.value?.applyNodeSettings?.({ ...nodeValues })
  nodeDlgOpen.value = false
  push('已更新', true)
}

// 面板里的上传：把地址写回 src 字段
const nodeUpload = async () => {
  if (!nodeFile.value) return
  try { validateMediaUpload(nodeFile.value, nodeFile.value.name) } catch (e: any) { push(e.message, false); return }
  nodeUploading.value = true
  try {
    const j = await run('上传中…', () => uploadWithRetry(nodeFile.value!))
    nodeValues.src = j.url
    push('已上传，记得点保存', true)
  } catch (e: any) {
    push(e.message || '上传失败', false)
  } finally {
    nodeUploading.value = false
  }
}

// ---------- 封面 ----------
const pickCover = (m: MediaItem) => {
  coverId.value = m.id
  coverName.value = m.filename
  coverThumb.value = m.mime.startsWith('image/') ? m.url : ''
  mediaTarget.value = ''
  push(`已选择封面 #${m.id}`, true)
}
const coverFileEl = ref<HTMLInputElement>()
const coverUploading = ref(false)
const uploadCover = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || coverUploading.value) return
  coverUploading.value = true
  try {
    if (!file.type.startsWith('image/')) throw new Error('请选择图片文件')
    validateMediaUpload(file, file.name)
    const media = await uploadWithRetry(file)
    pickCover(media)
    if (media.warning) ElMessage.warning(media.warning)
  } catch (e: any) {
    ElMessage.error(e.message || '封面上传失败')
  } finally {
    coverUploading.value = false
    input.value = ''
  }
}
const clearCover = () => {
  coverId.value = null
  coverName.value = '未选择'
  coverThumb.value = ''
}

// ---------- 保存 ----------
const splitTerms = (v: string): TermRef[] => {
  const seen = new Set<string>()
  return v
    .split(/[,，]/)
    .map((s) => s.trim())
    .filter((s) => s && !seen.has(s) && seen.add(s))
    .map((name) => ({ name, slug: name }))
}

const pad2 = (n: number) => String(n).padStart(2, '0')
const toLocalInput = (iso: string | null): string => {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}

const save = async (status: 'draft' | 'published') => {
  const slug = form.slug.trim() || suggestSlug(form.title)
  form.slug = slug
  if (!form.title.trim()) {
    push('标题不能为空', false)
    return
  }
  if (!validSlug(slug)) {
    push('slug 无效:需非空、≤200、仅允许中文(含标点)/字母数字/% _ - . ~(且不含 ..)', false)
    return
  }
  saving.value = true
  if (form.editor_mode === 'richtext') {
    try {
      richEditor.value?.flush?.()
      await richEditor.value?.uploadImages()
      form.content_html = richEditor.value?.getContent() ?? form.content_html
    } catch (e: any) {
      push(e.message || '图片上传失败，保存已取消', false)
      saving.value = false
      return
    }
  }
  const body = {
    slug,
    title: form.title.trim(),
    summary: form.summary.trim(),
    content_html: form.content_html,
    editor_mode: form.editor_mode,
    page_blocks: form.editor_mode === 'builder' ? form.page_blocks : undefined,
    status,
    type: form.type,
    cover_media_id: coverId.value,
    allow_comments: form.allow_comments,
    is_public: form.is_public,
    access_password: form.access_password.trim() || undefined,
    clear_password: form.clear_password,
    published_at: form.pubdate ? new Date(form.pubdate).toISOString() : null,
    categories: splitTerms(form.cats),
    tags: splitTerms(form.tags),
  }
  try {
    if (props.postId) {
      await run(status === 'published' ? '发布中…' : '保存中…', () =>
        api(`/admin/posts/${props.postId}`, { method: 'PUT', body: JSON.stringify(body) }),
      )
      push(status === 'published' ? '已保存并发布' : '已保存', true)
      if (status === 'published') form.status = 'published'
      if (form.clear_password) form.has_password = false
      else if (form.access_password.trim()) form.has_password = true
      form.access_password = ''
      form.clear_password = false
    } else {
      const p = await run('创建中…', () => api<AdminPost>('/admin/posts', { method: 'POST', body: JSON.stringify(body) }))
      push('已创建', true)
      router.replace(`/admin/posts/${p.id}`)
    }
  } catch (e: any) {
    if (e.status === 409) push('slug 已存在,请修改后再保存', false)
    else push(e.message || '保存失败', false)
  } finally {
    saving.value = false
  }
}

// ---------- 编辑模式:载入既有文章 ----------
const loadPost = async () => {
  if (!props.postId) return
  loading.value = true
  loadError.value = null
  try {
    const p = await api<AdminPost>(`/admin/posts/${props.postId}`)
    form.title = p.title || ''
    form.slug = p.slug || ''
    slugTouched.value = true
    form.summary = p.summary || ''
    // 历史文章优先直接载入已保存 HTML，避免 Markdown 往返吞掉图片说明属性。
    form.content_html = p.content_html || ''
    form.editor_mode = p.editor_mode === 'builder' ? 'builder' : 'richtext'
    form.page_blocks = normalizeLayoutDoc(p.page_blocks)
    form.status = p.status === 'published' ? 'published' : 'draft'
    form.type = p.type === 'moment' ? 'moment' : p.type === 'page' ? 'page' : 'standard'
    form.allow_comments = !!p.allow_comments
    form.is_public = p.is_public !== false
    form.has_password = !!p.has_password
    form.access_password = ''
    form.clear_password = false
    form.pubdate = toLocalInput(p.published_at)
    form.cats = (p.terms ?? []).filter((t) => t.type === 'category').map((t) => t.name).join(', ')
    form.tags = (p.terms ?? []).filter((t) => t.type === 'tag').map((t) => t.name).join(', ')
    coverId.value = p.cover_media_id ?? null
    if (p.cover_url) {
      coverThumb.value = p.cover_url
      coverName.value = `封面 #${p.cover_media_id}`
    }
  } catch (e: any) {
    loadError.value = e
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  void ensureContributions()
  loadPost()
})

watch(
  () => form.editor_mode,
  (mode) => {
    if (mode !== 'builder' || loading.value) return
    if (form.page_blocks?.blocks?.length) return
    if (form.content_html.trim() || form.title.trim() || form.summary.trim() || coverThumb.value) {
      form.page_blocks = convertArticleHtmlToLayoutDoc({
        title: form.title,
        excerpt: form.summary,
        coverUrl: coverThumb.value,
        bodyHtml: form.content_html,
      })
    }
  },
)

const openFullscreenBuilder = async () => {
  form.editor_mode = 'builder'
  if (props.postId) {
    navigateTo(`/admin/builder/${props.postId}`)
    return
  }
  const slug = form.slug.trim()
  if (!form.title.trim()) {
    push('请先填写标题后再进入可视化搭建器', false)
    return
  }
  try {
    const p = await run('创建文章并跳转搭建器…', () =>
      api<AdminPost>('/admin/posts', {
        method: 'POST',
        body: JSON.stringify({
          slug: slug || `visual-${Date.now()}`,
          title: form.title.trim(),
          summary: form.summary.trim(),
          content_html: form.content_html,
          editor_mode: 'builder',
          page_blocks: form.page_blocks,
          status: 'draft',
          type: form.type,
          cover_media_id: coverId.value,
          allow_comments: form.allow_comments,
          is_public: form.is_public,
        }),
      }),
    )
    navigateTo(`/admin/builder/${p.id}`)
  } catch (e: any) {
    push(e?.message || '进入搭建器失败', false)
  }
}
</script>

<template>
  <el-skeleton v-if="loading" :rows="8" animated />
  <ErrorBox v-else-if="loadError" :error="loadError" retry @retry="loadPost" />

  <el-form v-else class="panel card post-editor-form" label-position="top" autocomplete="off" @submit.prevent>
    <div class="toolbar">
      <h1 style="margin: 0; font-size: 20px">{{ postId ? `编辑文章 #${postId}` : '新文章' }}</h1>
      <div class="toolbar-actions">
        <PluginPanelHost
          :post-id="postId"
          :title="form.title"
          :summary="form.summary"
          :content="form.content_html"
          :selection="editorSelection"
          :editor-mode="form.editor_mode"
          :page-blocks="form.editor_mode === 'builder' ? form.page_blocks : null"
          @apply="applyPluginSuggestions"
          @apply-content="applyPolishText"
          @apply-content-html="applyPluginContentHtml"
          @apply-replacements="applyPluginReplacements"
          @undo-content="undoEditorChange"
          @highlight="onPluginHighlight"
          @locate="onPluginLocate"
          @clear-highlight="onPluginClearHighlight"
          @wrap-overseas="onPluginWrapOverseas"
        />
        <el-button @click="navigateTo('/admin/posts')">返回列表</el-button>
        <el-button :disabled="saving" @click="save('draft')">保存草稿</el-button>
        <el-button
          v-if="postId"
          :disabled="!form.slug.trim()"
          :title="form.status === 'published' ? '在新标签页打开前台页面' : '文章为草稿状态，发布后可查看'"
          @click="viewPost"
        >{{ form.type === 'page' ? '查看页面' : '查看文章' }}</el-button>
        <el-button
          v-if="postId"
          :loading="previewBusy"
          title="生成带有效期的免登录临时预览链接（支持草稿与未公开内容）"
          @click="createPreviewLink"
        >临时预览链接</el-button>
        <el-button type="primary" :disabled="saving" @click="save('published')">保存并发布</el-button>
      </div>
    </div>

    <div class="ed-wrap">
      <div class="ed-cols2">
        <el-form-item label="标题 *">
          <el-input v-model="form.title" maxlength="200" required placeholder="文章标题" />
        </el-form-item>
        <el-form-item label="Slug *">
          <el-input v-model="form.slug" maxlength="200" placeholder="留空将根据标题自动生成" />
          <div class="hint" style="font-size:12px;color:var(--muted);margin-top:4px">允许中文(含标点)、字母数字与 % _ - . ~,≤200;重复将提示 409</div>
        </el-form-item>
      </div>

      <div class="ed-cols3">
        <el-form-item label="分类(逗号分隔)">
          <el-input v-model="form.cats" placeholder="技术, 生活" />
        </el-form-item>
        <el-form-item label="标签(逗号分隔)">
          <el-input v-model="form.tags" placeholder="Go, Vue" />
        </el-form-item>
        <el-form-item label="文章类型">
          <el-select v-model="form.type">
            <el-option
              v-for="o in [
                { value: 'standard', label: '标准文章' },
                { value: 'moment', label: '随记' },
                { value: 'page', label: '独立页面' },
              ]"
              :key="o.value"
              :label="o.label"
              :value="o.value"
              :disabled="o.disabled"
            />
          </el-select>
          <div class="hint" style="font-size:12px;color:var(--muted);margin-top:4px">随记:简单几句话；独立页面:直接通过 /&lt;slug&gt; 访问，不进首页与归档</div>
        </el-form-item>
      </div>

      <el-form-item label="摘要">
        <el-input v-model="form.summary" type="textarea" :rows="2" placeholder="列表页展示的一两句话" />
      </el-form-item>

      <div class="post-meta-row">
        <el-form-item label="状态">
          <el-select v-model="form.status">
            <el-option
              v-for="o in [{ value: 'draft', label: '草稿' }, { value: 'published', label: '已发布' }]"
              :key="o.value"
              :label="o.label"
              :value="o.value"
              :disabled="o.disabled"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="发布时间(选填)">
          <el-input v-model="form.pubdate" type="datetime-local" />
        </el-form-item>
        <el-form-item label="封面图">
          <div class="post-cover-controls">
            <input ref="coverFileEl" type="file" accept="image/*" hidden :disabled="coverUploading" @change="uploadCover" />
            <el-button :disabled="coverUploading" @click="openMedia('cover')">选择</el-button>
            <el-select :model-value="undefined" placeholder="上传目标" style="width: 130px" @change="setTarget">
              <el-option v-for="item in options" :key="item.value" :value="item.value" :label="item.label" />
            </el-select>
            <el-button :loading="coverUploading" @click="coverFileEl?.click()">上传</el-button>
            <el-button :disabled="coverUploading" @click="clearCover">清除</el-button>
            <img
              v-if="coverThumb"
              :src="coverThumb"
              class="cover-thumb"
              alt="封面预览"
              title="点击预览"
              @click="openCoverViewer"
            />
            <span class="muted post-cover-name" :title="coverName">{{ coverName }}</span>
          </div>
        </el-form-item>
        <el-form-item label="公开性与评论">
          <div class="post-options">
            <el-checkbox v-model="form.is_public" title="取消公开则前端不展示">公开</el-checkbox>
            <el-checkbox v-model="form.allow_comments">允许评论</el-checkbox>
          </div>
        </el-form-item>
        <el-form-item :label="form.has_password ? '访问密码（已加密）' : '访问密码（选填）'">
          <div style="display: flex; align-items: center; gap: 8px; width: 100%">
            <el-input
              v-model="form.access_password"
              type="password"
              show-password
              :placeholder="form.has_password ? '留空保持原密码，输入则重置' : '留空表示公开免密'"
              :disabled="form.clear_password"
            />
            <el-checkbox v-if="form.has_password" v-model="form.clear_password">清除密码</el-checkbox>
          </div>
        </el-form-item>
      </div>

      <div class="builder-mode-bar">
        <div>
          <div style="font-weight: 600; font-size: 13.5px">编辑方式</div>
          <div class="hint" style="font-size: 12px; color: var(--muted)">可视化拖拽搭建会输出由纯 Vue 组件构建的现代页面；传统文章可继续使用富文本</div>
        </div>
        <el-radio-group v-model="form.editor_mode" size="default">
          <el-radio-button value="richtext">富文本文章编辑</el-radio-button>
          <el-radio-button value="builder">可视化拖拽搭建（Vue 页面）</el-radio-button>
        </el-radio-group>
      </div>

      <div v-if="form.editor_mode === 'builder'" class="builder-launcher-box">
        <div>
          <div style="font-weight: 600; font-size: 15px; margin-bottom: 4px">全屏可视化页面搭建器（纯 Vue 组件）</div>
          <div class="hint" style="font-size: 12.5px; color: var(--muted)">
            当前已配置 <strong>{{ form.page_blocks?.blocks?.length || 0 }}</strong> 个页面模块，支持画布双击改字、视口自动缩放、自由多栏嵌套与自定义模板。
          </div>
        </div>
        <el-button type="primary" @click="openFullscreenBuilder">进入全屏可视化搭建器</el-button>
      </div>

      <el-form-item v-else label="正文（所见即所得）">
        <RichTextEditor
          ref="richEditor"
          v-model="form.content_html"
          @media="onEditorMedia"
          @insert-node="onPickerNode"
          @edit-node="openNodeDialog"
          @selection-change="onEditorSelection"
        />
        <div class="hint" style="font-size:12px;color:var(--muted);margin-top:6px">
          直接在正文区排版，显示效果即发布效果。安装了图片类插件时，工具栏「插入」菜单会自动多出对应条目，双击正文里的插件节点可改属性。
        </div>
      </el-form-item>
    </div>

    <!-- 媒体库(封面 / 插入正文) -->
    <el-dialog
      v-model="mediaDlgOpen"
      :title="mediaDlgTitle"
      width="min(70vw, calc(100vw - 32px))"
      top="10vh"
      class="post-media-dialog"
    >
      <div class="media-slot">
        <MediaLibrary mode="pick" :page-size="21" @pick="onMediaPick" />
      </div>
    </el-dialog>

    <!-- 插件节点属性面板：字段由插件 editor.ts 的 schema 决定，这里通用渲染 -->
    <el-dialog v-model="nodeDlgOpen" :title="`${nodeInsertMode ? '插入' : ''}${nodeLabel}${nodeInsertMode ? '' : '设置'}`" width="min(760px, calc(100vw - 32px))" top="8vh">
      <p v-if="!nodeSections.length" class="muted">该插件没有提供可编辑属性。</p>

      <div v-if="nodeSections.some((s) => s.fields.some((f) => f.key === 'src'))" class="img-src-row">
        <input ref="nodeFileEl" type="file" accept="image/*" hidden @change="(e: Event) => { nodeFile = (e.target as HTMLInputElement).files?.[0] || null }" />
        <el-button @click="nodeFileEl?.click()">选择文件</el-button>
        <span v-if="nodeFile" class="muted img-file-name" :title="nodeFile.name">{{ nodeFile.name }}</span>
        <el-button type="primary" :loading="nodeUploading" :disabled="!nodeFile" @click="nodeUpload">上传</el-button>
      </div>

      <template v-for="(sec, si) in nodeSections" :key="si">
        <h4 v-if="sec.title" class="node-sec-title">{{ sec.title }}</h4>
        <el-form-item v-for="f in sec.fields" :key="f.key" :label="f.label">
          <el-checkbox v-if="f.type === 'checkbox'" v-model="nodeValues[f.key]">{{ f.label }}</el-checkbox>
          <el-select v-else-if="f.type === 'select'" v-model="nodeValues[f.key]" :style="{ width: f.width || '200px' }">
            <el-option v-for="o in f.options || []" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
          <div v-else-if="f.type === 'color'" class="img-pos-row">
            <el-color-picker v-model="nodeValues[f.key]" size="small" />
            <el-input v-model="nodeValues[f.key]" :placeholder="f.placeholder || '选择或输入颜色'" style="width: 130px" />
          </div>
          <el-input
            v-else-if="f.type === 'textarea'"
            v-model="nodeValues[f.key]"
            type="textarea"
            :rows="5"
            :placeholder="f.placeholder"
            style="width: 100%"
          />
          <div v-else-if="f.key === 'url' && activeNodeFetchHook" class="img-pos-row" style="width: 100%">
            <el-input v-model="nodeValues[f.key]" :placeholder="f.placeholder" style="flex: 1; min-width: 240px" />
            <el-button :loading="nodeFetching" @click="fetchNodeMeta">{{ activeNodeFetchHook.label }}</el-button>
          </div>
          <el-input
            v-else
            v-model="nodeValues[f.key]"
            :type="f.type === 'number' ? 'number' : 'text'"
            :placeholder="f.placeholder"
            :style="{ width: f.width || '100%', maxWidth: '460px' }"
          />
        </el-form-item>
      </template>

      <template #footer>
        <el-button @click="nodeDlgOpen = false">取消</el-button>
        <el-button type="primary" @click="applyNode">{{ nodeInsertMode ? '插入' : '保存' }}</el-button>
      </template>
    </el-dialog>

    <!-- 专用代码块编辑器弹窗（支持自动检测语言 + 按语言规则格式化 + 实时预览） -->
    <el-dialog
      v-model="codeDlgOpen"
      :title="codeDlgMode === 'insert' ? '插入高亮代码块' : '编辑高亮代码块'"
      width="min(880px, calc(100vw - 32px))"
      top="5vh"
    >
      <div class="code-dlg-grid">
        <div class="code-dlg-row">
          <div class="code-dlg-field">
            <label>编程语言</label>
            <el-select v-model="codeForm.lang" filterable style="width: 170px">
              <el-option v-for="l in CODE_LANGUAGES" :key="l.id" :label="l.label" :value="l.id" />
            </el-select>
          </div>
          <div class="code-dlg-field">
            <label>配色方案（留空跟随插件默认）</label>
            <el-select v-model="codeForm.theme" clearable placeholder="跟随默认" style="width: 190px">
              <el-option value="" label="跟随插件默认配色" />
              <el-option v-for="t in CODE_THEMES" :key="t.id" :label="`${t.label} (${t.mode === 'auto' ? '自适应' : t.mode === 'dark' ? '深' : '浅'})`" :value="t.id" />
            </el-select>
          </div>
          <div class="code-dlg-field" style="flex: 1; min-width: 160px">
            <label>标题 / 文件名（选填）</label>
            <el-input v-model="codeForm.title" placeholder="例如 nginx.conf / main.go" />
          </div>
        </div>

        <div class="code-dlg-row">
          <div class="code-dlg-field" style="width: 170px">
            <label>重点高亮行（选填）</label>
            <el-input v-model="codeForm.highlight" placeholder="如 2,5-7" />
          </div>
          <div class="code-dlg-field" style="width: 100px">
            <label>起始行号</label>
            <el-input v-model="codeForm.startline" type="number" min="1" />
          </div>
          <div class="code-dlg-checks">
            <el-checkbox v-model="codeForm.linenumbers">显示行号</el-checkbox>
            <el-checkbox v-model="codeForm.wrap">自动换行</el-checkbox>
          </div>
          <div class="code-dlg-tools">
            <el-button size="small" @click="autoDetectCodeLang">🔍 自动检测语言</el-button>
            <el-button size="small" type="primary" plain @click="formatCodeContent">✨ 格式化代码</el-button>
          </div>
        </div>

        <textarea
          v-model="codeForm.code"
          class="code-dlg-textarea"
          spellcheck="false"
          placeholder="在此粘贴或输入代码（支持 Tab 缩进；点击右上角可自动检测语言并按规则格式化）…"
          @keydown="onCodeTextareaKeydown"
        />

        <div class="code-dlg-preview">
          <div class="code-dlg-preview-label">实时高亮预览</div>
          <div v-html="codePreviewHtml" />
        </div>
      </div>

      <template #footer>
        <el-button @click="codeDlgOpen = false">取消</el-button>
        <el-button type="primary" @click="saveCodeDialog">{{ codeDlgMode === 'insert' ? '插入代码块' : '保存修改' }}</el-button>
      </template>
    </el-dialog>

    <!-- 临时预览链接弹窗 -->
    <el-dialog v-model="previewDlgOpen" title="临时预览链接" width="min(560px, calc(100vw - 32px))">
      <div style="display: flex; flex-direction: column; gap: 12px">
        <div style="display: flex; align-items: center; gap: 10px">
          <span class="muted">有效期：</span>
          <el-select v-model="previewTTL" style="width: 140px" @change="createPreviewLink">
            <el-option :value="1" label="1 小时" />
            <el-option :value="24" label="24 小时" />
            <el-option :value="72" label="3 天" />
            <el-option :value="168" label="7 天" />
          </el-select>
          <span v-if="previewExpiresAt" class="muted" style="font-size: 12px">到期：{{ previewExpiresAt }}</span>
        </div>
        <el-input :model-value="previewUrl" readonly />
      </div>
      <template #footer>
        <el-button @click="previewDlgOpen = false">关闭</el-button>
        <el-button @click="openPreviewUrl">打开预览</el-button>
        <el-button type="primary" @click="copyPreviewLink">复制链接</el-button>
      </template>
    </el-dialog>

    <!-- Element Plus 图片查看器:封面缩略图 -->
    <el-image-viewer
      v-if="coverViewerOpen"
      :url-list="[coverThumb]"
      teleported
      hide-on-click-modal
      @close="coverViewerOpen = false"
    />
  </el-form>
</template>

<style scoped>
.post-editor-form .ed-wrap,
.post-editor-form .ed-cols2,
.post-editor-form .ed-cols3 {
  gap: 12px;
}
.post-editor-form :deep(.el-form-item) {
  margin-bottom: 0;
}
.post-editor-form :deep(.el-form-item__label) {
  display: block;
  float: none;
  width: auto;
  height: 20px;
  padding: 0;
  margin: 0 0 6px;
  font-size: 13px;
  line-height: 20px;
  font-weight: 400;
}
.post-editor-form :deep(.el-form-item__content) {
  margin-left: 0;
  min-width: 0;
}
/* 媒体选择对话框(.post-media-dialog)样式已移至 global.css,全局复用 */
.toolbar-actions {
  margin-left: auto;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
}
.toolbar-actions :deep(.el-button) {
  margin-left: 0;
  height: 32px;
  padding: 8px 15px;
  font-size: 14px;
  line-height: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
}
.post-editor-form .hint {
  line-height: 20px;
}
.post-editor-form .post-meta-row {
  display: grid;
  grid-template-columns: 120px 220px minmax(280px, 1fr) 210px;
  gap: 12px;
  align-items: start;
}
.post-meta-row > :deep(.el-form-item),
.post-meta-row :deep(.el-form-item__content) {
  min-width: 0;
}
.post-meta-row :deep(.el-form-item__label) {
  height: 20px;
}
.post-meta-row :deep(.el-form-item__content) {
  line-height: 32px;
}
.post-meta-row :deep(.el-input),
.post-meta-row :deep(.el-input__wrapper),
.post-meta-row :deep(.el-select__wrapper),
.post-meta-row :deep(.el-button),
.post-meta-row :deep(.el-checkbox) {
  height: 32px;
  min-height: 32px;
}
.post-editor-form .post-options {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  column-gap: 12px;
  height: 32px;
}
.post-editor-form .post-options :deep(.el-checkbox) {
  margin-right: 0;
}
.post-cover-controls {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-width: 0;
  height: 32px;
}
.post-cover-controls :deep(.el-button) {
  flex-shrink: 0;
  margin-left: 0;
  padding: 8px 10px;
}
.post-cover-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.post-cover-controls .cover-thumb {
  width: 72px;
  height: 32px;
  object-fit: contain;
  flex-shrink: 0;
  cursor: zoom-in;
}
.img-src-row {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}
.img-file-name {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
}
.img-preview {
  margin-top: 12px;
  min-height: 140px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px dashed var(--border, #e4e7ed);
  border-radius: 8px;
  padding: 10px;
}
.img-preview img {
  max-width: 100%;
  max-height: 320px;
  border-radius: 6px;
}
.img-pos-row {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}
.media-slot {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.builder-mode-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding: 12px 14px;
  margin-bottom: 14px;
  border: 1px solid var(--border, #e4e7ed);
  border-radius: 8px;
}
.builder-launcher-box {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 16px;
  padding: 20px;
  border: 1px dashed #b9c9e4;
  border-radius: 10px;
  background: rgba(64, 158, 255, 0.05);
}
.code-dlg-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.code-dlg-row {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: flex-end;
}
.code-dlg-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.code-dlg-field label {
  font-size: 12px;
  color: var(--muted, #64748b);
}
.code-dlg-checks {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 32px;
}
.code-dlg-tools {
  margin-left: auto;
  display: flex;
  gap: 8px;
  align-items: center;
}
.code-dlg-textarea {
  width: 100%;
  min-height: 220px;
  padding: 12px 14px;
  box-sizing: border-box;
  border: 1px solid #d0d7de;
  border-radius: 8px;
  background: #1e222a;
  color: #e2e8f0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 13px;
  line-height: 1.65;
  resize: vertical;
  outline: none;
}
.code-dlg-textarea:focus {
  border-color: #4a7dff;
}
.code-dlg-preview {
  max-height: 260px;
  overflow: auto;
}
.code-dlg-preview-label {
  font-size: 12px;
  color: var(--muted, #64748b);
  margin-bottom: 6px;
}
@media (max-width: 1200px) {
  .post-editor-form .post-meta-row {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}
@media (max-width: 720px) {
  .post-editor-form .post-meta-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
