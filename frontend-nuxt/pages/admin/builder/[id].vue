<template>
  <div v-loading="loading" class="cp-studio">
    <header class="cp-studio__bar">
      <div class="cp-studio__left">
        <el-button size="small" :icon="Back" @click="goList">文章列表</el-button>
        <el-button size="small" @click="settingsOpen = true">页面设置</el-button>
        <el-button size="small" text @click="goClassicForm">详细表单</el-button>
      </div>

      <div class="cp-studio__center">
        <strong class="cp-studio__title">{{ form.title || '未命名可视化页面' }}</strong>
        <span v-if="form.slug" class="cp-studio__path">{{ publicPath }}</span>
        <el-tag size="small" :type="form.status === 'published' ? 'success' : 'warning'" effect="plain">
          {{ form.status === 'published' ? '已发布' : '草稿' }}
        </el-tag>
        <el-tag v-if="autoImportedFromHtml" size="small" type="info" effect="plain">
          已自动转换原文 · 保存后生效
        </el-tag>
      </div>

      <div class="cp-studio__right">
        <PluginPanelHost
          size="small"
          :post-id="id"
          :title="form.title"
          :summary="form.summary"
          content=""
          editor-mode="builder"
          :page-blocks="form.page_blocks"
          @apply="applyPluginSuggestions"
          @apply-page-blocks="applyPluginPageBlocks"
          @apply-replacements="applyPluginReplacements"
          @undo-content="undoPluginChange"
          @highlight="onPluginHighlight"
          @locate="onPluginLocate"
          @clear-highlight="onPluginClearHighlight"
          @wrap-overseas="onPluginWrapOverseas"
        />
        <el-button v-if="form.slug" size="small" @click="openPublicPreview">查看页面</el-button>
        <el-button v-if="form.status !== 'published'" size="small" :loading="saving" @click="publishAndSave">
          发布上线
        </el-button>
        <el-button size="small" type="primary" :loading="saving" @click="save(false)">保存</el-button>
      </div>
    </header>

    <div class="cp-studio__workspace">
      <VisualPageBuilder ref="builderRef" v-model="form.page_blocks" fullscreen />
    </div>

    <el-drawer v-model="settingsOpen" title="文章与页面设置" size="420px">
      <el-form :model="form" label-position="top">
        <el-form-item label="标题" required>
          <el-input v-model="form.title" placeholder="文章/页面标题" />
        </el-form-item>
        <el-form-item label="URL Slug" required>
          <el-input v-model="form.slug" placeholder="字母 / 数字 / 汉字 / -" />
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.type" style="width: 100%">
            <el-option label="标准文章 / 页面" value="standard" />
            <el-option label="随记" value="moment" />
          </el-select>
        </el-form-item>
        <el-form-item label="发布状态">
          <el-select v-model="form.status" style="width: 100%">
            <el-option label="草稿" value="draft" />
            <el-option label="已发布" value="published" />
          </el-select>
        </el-form-item>
        <el-form-item label="公开性与评论">
          <div style="display: flex; gap: 16px">
            <el-checkbox v-model="form.is_public">公开展示</el-checkbox>
            <el-checkbox v-model="form.allow_comments">允许评论</el-checkbox>
          </div>
        </el-form-item>
        <el-form-item label="摘要">
          <el-input v-model="form.summary" type="textarea" :rows="3" placeholder="列表页与分享摘要" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="settingsOpen = false">关闭</el-button>
        <el-button type="primary" :loading="saving" @click="save(false)">保存设置</el-button>
      </template>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ElMessage } from 'element-plus'
import { Back } from '@element-plus/icons-vue'
import VisualPageBuilder from '~/components/admin/page-builder/VisualPageBuilder.vue'
import PluginPanelHost from '~/components/admin/PluginPanelHost.vue'
import { createEmptyLayout, normalizeLayoutDoc } from '~/components/page-blocks/types'
import { convertArticleHtmlToLayoutDoc, hasBlockConverter } from '~/components/page-blocks/htmlToPageBlocks'
import { applyFallbacks } from '~/utils/tagFallback'
import type { AdminPost, AdminTerm, TermRef } from '~/types'

definePageMeta({ layout: false, middleware: 'auth' })

const route = useRoute()
const { api } = useAuth()
const { push } = useToast()
const { ensurePublic, fallbacks } = useExtensions()
const { nodes: editorNodes, ensureLoaded: ensureEditorRegistry } = useEditorRegistry()

const id = Number(route.params.id)
const loading = ref(false)
const saving = ref(false)
const settingsOpen = ref(false)
const autoImportedFromHtml = ref(false)
const loadedTerms = ref<AdminTerm[]>([])

const form = reactive<{
  title: string
  slug: string
  summary: string
  status: string
  type: string
  is_public: boolean
  allow_comments: boolean
  cover_media_id: number | null
  published_at: string | null
  editor_mode: string
  page_blocks: any
}>({
  title: '',
  slug: '',
  summary: '',
  status: 'draft',
  type: 'standard',
  is_public: true,
  allow_comments: true,
  cover_media_id: null,
  published_at: null,
  editor_mode: 'builder',
  page_blocks: createEmptyLayout(),
})

const publicPath = computed(() => (form.slug ? `/posts/${encodeURIComponent(form.slug)}` : ''))

async function load() {
  if (!id || Number.isNaN(id)) {
    push('无效的文章 ID', false)
    return
  }
  loading.value = true
  try {
    const data = await api<AdminPost>(`/admin/posts/${id}`)
    form.title = data.title || ''
    form.slug = data.slug || ''
    form.summary = data.summary || ''
    form.status = data.status === 'published' ? 'published' : 'draft'
    form.type = data.type === 'moment' ? 'moment' : 'standard'
    form.is_public = data.is_public !== false
    form.allow_comments = data.allow_comments !== false
    form.cover_media_id = data.cover_media_id ?? null
    form.published_at = data.published_at || null
    form.editor_mode = 'builder'
    loadedTerms.value = Array.isArray(data.terms) ? data.terms : []

    const normalized = normalizeLayoutDoc(data.page_blocks)
    const hasExistingBlocks = normalized.blocks.length > 0
    const hasLegacyContent = Boolean(
      (data.content_html || '').trim()
      || (data.editor_mode !== 'builder' && ((data.title || '').trim() || (data.summary || '').trim() || (data.cover_url || '').trim())),
    )
    if (!hasExistingBlocks && hasLegacyContent) {
      await Promise.all([ensurePublic(), ensureEditorRegistry()])
      const registeredTags = new Set(Object.keys(editorNodes.value || {}))
      form.page_blocks = convertArticleHtmlToLayoutDoc({
        title: data.title,
        excerpt: data.summary,
        coverUrl: data.cover_url,
        bodyHtml: data.content_html,
        registeredTags,
        preprocessHtml: (html) => applyFallbacks(html, fallbacks.value, (rec) => hasBlockConverter(rec.tag) || registeredTags.has(rec.tag)),
      })
      autoImportedFromHtml.value = true
      ElMessage.info('已自动将原文内容转为可视化 Vue 组件，可直接编辑并点击保存')
    } else {
      form.page_blocks = normalized
      autoImportedFromHtml.value = false
    }
  } catch (e: any) {
    push(e?.message || '加载文章失败', false)
  } finally {
    loading.value = false
  }
}

function splitLoadedTerms(kind: 'category' | 'tag'): TermRef[] {
  return loadedTerms.value
    .filter((t) => t.type === kind)
    .map((t) => ({ name: t.name, slug: t.slug }))
}

async function save(markPublished = false) {
  if (!form.title.trim() || !form.slug.trim()) {
    settingsOpen.value = true
    return ElMessage.warning('请先填写标题与 Slug')
  }
  saving.value = true
  try {
    const nextStatus = markPublished ? 'published' : form.status
    const payload = {
      slug: form.slug.trim(),
      title: form.title.trim(),
      summary: form.summary.trim(),
      status: nextStatus,
      type: form.type,
      editor_mode: 'builder',
      page_blocks: form.page_blocks,
      cover_media_id: form.cover_media_id,
      allow_comments: form.allow_comments,
      is_public: form.is_public,
      published_at: form.published_at,
      categories: splitLoadedTerms('category'),
      tags: splitLoadedTerms('tag'),
    }
    await api(`/admin/posts/${id}`, { method: 'PUT', body: JSON.stringify(payload) })
    form.editor_mode = 'builder'
    if (markPublished) form.status = 'published'
    autoImportedFromHtml.value = false
    push(markPublished ? '已发布并保存可视化页面' : '已保存可视化页面', true)
  } catch (e: any) {
    push(e?.message || '保存失败', false)
  } finally {
    saving.value = false
  }
}

async function publishAndSave() {
  await save(true)
}

function goList() {
  navigateTo('/admin/posts')
}

function goClassicForm() {
  navigateTo(`/admin/posts/${id}`)
}

const builderRef = ref<any>(null)
let lastBlocksSnapshot: any = null

function cloneBlocks(v: any) {
  return JSON.parse(JSON.stringify(v))
}

function walkReplaceStrings(node: any, replacer: (s: string) => string): any {
  if (typeof node === 'string') return replacer(node)
  if (Array.isArray(node)) return node.map((item) => walkReplaceStrings(item, replacer))
  if (node && typeof node === 'object') {
    const out: Record<string, any> = {}
    for (const [k, v] of Object.entries(node)) {
      if (k === 'id' || k === 'type' || k === 'url' || k === 'src' || k === 'href' || k === 'avatar') {
        out[k] = v
      } else {
        out[k] = walkReplaceStrings(v, replacer)
      }
    }
    return out
  }
  return node
}

function applyPluginSuggestions(suggestions: { title?: string; summary?: string }) {
  if (typeof suggestions.title === 'string') form.title = suggestions.title
  if (typeof suggestions.summary === 'string') form.summary = suggestions.summary
}

function applyPluginPageBlocks(blocks: any) {
  lastBlocksSnapshot = cloneBlocks(form.page_blocks)
  form.page_blocks = normalizeLayoutDoc(blocks)
}

function applyPluginReplacements(pairs: Array<{ from: string; to: string }>) {
  if (!pairs?.length) return
  lastBlocksSnapshot = cloneBlocks(form.page_blocks)
  let changed = 0
  form.page_blocks = walkReplaceStrings(form.page_blocks, (s) => {
    let next = s
    for (const p of pairs) {
      if (!p.from || p.from === p.to) continue
      if (next.includes(p.from)) {
        next = next.split(p.from).join(p.to)
        changed++
      }
    }
    return next
  })
  if (changed > 0) push(`已在页面模块中应用 ${changed} 处修改，可点击撤销恢复`, true)
  else push('未在页面模块中找到待替换片段', false)
}

function undoPluginChange() {
  if (lastBlocksSnapshot) {
    form.page_blocks = normalizeLayoutDoc(lastBlocksSnapshot)
    lastBlocksSnapshot = null
  }
}

function onPluginHighlight(payload: { terms: string[]; block_ids?: string[] }) {
  builderRef.value?.highlightBlocks?.(payload.block_ids || [], payload.terms || [])
}

function onPluginLocate(payload: { term: string; block_id?: string }) {
  builderRef.value?.selectAndFocusBlock?.(payload.block_id, payload.term)
}

function onPluginClearHighlight() {
  builderRef.value?.clearBlockHighlights?.()
}

function onPluginWrapOverseas(payload: { term?: string; block_id?: string }) {
  const kw = String(payload?.term || '').trim()
  if (!kw) {
    push('请在模块富文本工具栏点击「🌐 仅境外」包裹选中文字', false)
    return
  }
  lastBlocksSnapshot = cloneBlocks(form.page_blocks)
  let wrapped = 0
  form.page_blocks = walkReplaceStrings(form.page_blocks, (s) => {
    if (s.includes('<icp-overseas>') && s.includes(kw)) return s
    const idx = s.toLowerCase().indexOf(kw.toLowerCase())
    if (idx < 0) return s
    wrapped++
    return `<icp-overseas>${s}</icp-overseas>`
  })
  if (wrapped > 0) push(`已将 ${wrapped} 处含风险文本的字段包裹为「仅境外可见」`, true)
  else push('未找到待包裹的字段或已被包裹', false)
}

function openPublicPreview() {
  if (!publicPath.value) return
  window.open(publicPath.value, '_blank')
}

onMounted(() => {
  void load()
})
</script>

<style scoped>
.cp-studio {
  width: 100vw;
  height: 100vh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: #eaeef5;
}
.cp-studio__bar {
  height: 52px;
  padding: 0 16px;
  background: #151a23;
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex: 0 0 auto;
}
.cp-studio__left,
.cp-studio__right {
  display: flex;
  align-items: center;
  gap: 8px;
}
.cp-studio__center {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.cp-studio__title {
  font-size: 14px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 280px;
}
.cp-studio__path {
  font-size: 12px;
  color: #9aa5b8;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
.cp-studio__workspace {
  flex: 1 1 0;
  min-height: 0;
  overflow: hidden;
}
</style>
