<script setup lang="ts">
// 独立页面路由（/about、/links 等 type === 'page' 的内容）与未匹配路径的 404 兜底
import type { Post } from '~/types'
import PageBlockRenderer from '~/components/page-blocks/PageBlockRenderer.vue'
import { normalizeLayoutDoc } from '~/components/page-blocks/types'

const route = useRoute()
const api = usePublicApi()
const { siteTitle, load } = useSettings()
const { push } = useToast()
load()

const pageSlug = computed(() => {
  const raw = route.params.slug
  const parts = Array.isArray(raw) ? raw.filter(Boolean) : raw ? [String(raw)] : []
  return parts.length === 1 ? parts[0] : ''
})
const previewToken = computed(() => String(route.query.preview || '').trim())

const pagePost = ref<Post | null>(null)
const isPreview = ref(false)
const loading = ref(true)
const notFound = ref(false)
const loadError = ref<any>(null)
const unlockPwd = ref('')
const unlocking = ref(false)
const commentKey = ref(0)

const iv = useImageViewer()
const sc = useSocialCard()
const fl = useFriendLinks()
const ch = useCodeHighlighter()
const fb = useTagFallbacks()
const proseRef = ref<HTMLElement>()

onMounted(() => {
  iv.load()
  sc.load()
  fl.load()
  ch.load()
  fb.load()
})

const contentHtml = computed(() => ch.transform(fl.transform(sc.transform(iv.transform(fb.render(pagePost.value?.content_html || ''))))))

watch(contentHtml, async () => {
  if (!import.meta.client) return
  await nextTick()
  if (proseRef.value) ch.bindInteractions(proseRef.value)
})
const isBuilderPage = computed(
  () => pagePost.value?.editor_mode === 'builder' && Array.isArray(pagePost.value?.page_blocks?.blocks) && pagePost.value.page_blocks.blocks.length > 0,
)
const builderDoc = computed(() => normalizeLayoutDoc(pagePost.value?.page_blocks))

const fetchPage = async () => {
  const s = pageSlug.value
  loading.value = true
  notFound.value = false
  loadError.value = null
  pagePost.value = null
  isPreview.value = false

  if (!s) {
    loading.value = false
    notFound.value = true
    return
  }

  const res = await api.post(s, previewToken.value ? { preview: previewToken.value } : undefined)
  if (res.ok && res.data?.post && res.data.post.type === 'page') {
    pagePost.value = res.data.post
    isPreview.value = Boolean(res.data.preview)
  } else if (res.ok || res.status === 404) {
    notFound.value = true
  } else {
    loadError.value = new Error(res.status === 0 ? '网络连接失败' : `加载失败(${res.status})`)
  }
  loading.value = false
}

onMounted(() => { void fetchPage() })
watch([pageSlug, previewToken], () => { void fetchPage() })

const submitUnlock = async () => {
  if (!pagePost.value || !unlockPwd.value.trim() || unlocking.value) return
  unlocking.value = true
  try {
    await api.unlockPost(pagePost.value.slug, unlockPwd.value.trim())
    unlockPwd.value = ''
    commentKey.value++
    push('验证成功，正在加载页面内容', true)
    await fetchPage()
  } catch (e: any) {
    push(e.message || '访问密码错误', false)
  } finally {
    unlocking.value = false
  }
}

useHead({
  title: computed(() => {
    if (pagePost.value) return `${pagePost.value.title} · ${siteTitle.value}`
    if (notFound.value) return `页面不存在 · ${siteTitle.value}`
    return siteTitle.value
  }),
})
</script>

<template>
  <div>
    <div v-if="loading" class="card page-state">
      <el-skeleton :rows="8" animated />
    </div>

    <div v-else-if="notFound" class="nf card">
      <p class="code">404</p>
      <h1>这个页面不存在</h1>
      <p class="muted">链接可能已经失效,或者地址拼错了。</p>
      <NuxtLink class="back" to="/">← 返回首页</NuxtLink>
    </div>

    <ErrorBox v-else-if="loadError" :error="loadError" retry @retry="fetchPage" />

    <div v-else-if="pagePost" class="standalone-page">
      <div v-if="isPreview" class="preview-banner card">
        <span>👁 当前通过临时预览链接访问（仅持有有效链接者可见）</span>
      </div>

      <div v-if="pagePost.locked" class="lock-card card">
        <div class="lock-icon">🔒</div>
        <h1>{{ pagePost.title }}</h1>
        <p class="muted">该页面已开启密码保护，请输入访问密码后查看。</p>
        <form class="lock-form" @submit.prevent="submitUnlock">
          <el-input
            v-model="unlockPwd"
            type="password"
            show-password
            placeholder="请输入访问密码"
            @keyup.enter="submitUnlock"
          />
          <el-button type="primary" :loading="unlocking" native-type="submit">验证进入</el-button>
        </form>
      </div>

      <template v-else>
        <div v-if="isBuilderPage" class="page-builder-shell">
          <PageBlockRenderer :doc="builderDoc" />
        </div>
        <article v-else class="card standalone-article">
          <header class="standalone-head">
            <h1>{{ pagePost.title }}</h1>
            <p v-if="pagePost.summary" class="muted">{{ pagePost.summary }}</p>
          </header>
          <div ref="proseRef" class="prose" v-html="contentHtml" />
        </article>

        <CommentSection
          v-if="pagePost.allow_comments"
          :key="`${pagePost.slug}:${commentKey}`"
          :slug="pagePost.slug"
          :allow="true"
        />
      </template>
    </div>
  </div>
</template>

<style scoped>
.page-state {
  padding: 28px;
}
.nf {
  text-align: center;
  padding: 64px 24px;
}
.code {
  font-size: 64px;
  font-weight: 700;
  margin: 0;
  opacity: 0.25;
  letter-spacing: -0.04em;
}
.nf h1 {
  font-size: 22px;
  margin: 8px 0 12px;
}
.back {
  display: inline-block;
  margin-top: 16px;
  text-decoration: none;
  color: var(--primary, #2563eb);
}
.standalone-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.preview-banner {
  padding: 10px 16px;
  font-size: 13px;
  border-left: 3px solid var(--primary);
}
.lock-card {
  max-width: 480px;
  margin: 28px auto;
  padding: 34px 28px;
  text-align: center;
}
.lock-icon {
  font-size: 32px;
  margin-bottom: 10px;
}
.lock-card h1 {
  margin: 0 0 8px;
  font-size: 22px;
}
.lock-form {
  display: flex;
  gap: 10px;
  margin-top: 18px;
}
.standalone-article {
  padding: 28px 34px;
}
.standalone-head {
  margin-bottom: 20px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--border);
}
.standalone-head h1 {
  margin: 0 0 6px;
  font-size: 28px;
}
.standalone-head p {
  margin: 0;
}
@media (max-width: 640px) {
  .standalone-article {
    padding: 20px 18px;
  }
  .lock-form {
    flex-direction: column;
  }
}
</style>
