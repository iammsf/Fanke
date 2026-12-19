<script setup lang="ts">
// 首页:副标题 + 文章列表(分页走 URL query)
import type { Page, PostSummary } from '~/types'

const api = usePublicApi()
const route = useRoute()
const router = useRouter()
const { site, siteTitle, load } = useSettings()
load()
const { siteTheme } = useThemeCss()

const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const per = computed(() => (siteTheme.value === 'qimo' ? 9 : 10))

// 列表缓存:从文章页返回首页时先展示上次列表、后台静默刷新,
// 不再整屏骨架闪一下。首次访问无缓存时仍走骨架。
const listCache = useState<Record<string, Page<PostSummary>>>('home_posts_cache', () => ({}))
const cacheKey = computed(() => `${page.value}:${per.value}`)
const data = ref<Page<PostSummary> | null>(listCache.value[cacheKey.value] ?? null)
const loading = ref(!data.value)
const error = ref<any>(null)

let seq = 0

const fetchData = async () => {
  const my = ++seq
  const key = cacheKey.value
  if (!data.value) loading.value = true
  error.value = null
  const res = await api.posts({ page: page.value, per: per.value })
  if (my !== seq) return
  if (res) {
    data.value = res
    listCache.value[key] = res
  } else if (!data.value) {
    error.value = new Error('加载失败')
  }
  loading.value = false
}

const go = (p: number) => router.push({ query: { page: p } })
watch(() => route.query.page, () => {
  data.value = listCache.value[cacheKey.value] ?? null
  fetchData()
  window.scrollTo({ top: 0 })
})
watch(per, (next, prev) => {
  if (next !== prev) {
    data.value = listCache.value[cacheKey.value] ?? data.value
    fetchData()
  }
})
onMounted(fetchData)

// 设置未返回前保留后端注入的真实标题,不回退成默认 fanke 闪一下
const initialTitle = import.meta.client ? document.title : ''
useHead({
  title: computed(() => site.value.title || initialTitle || siteTitle.value),
  meta: [
    { name: 'description', content: computed(() => site.value.subtitle || '') },
    { property: 'og:type', content: 'website' },
    { property: 'og:title', content: computed(() => siteTitle.value) },
    { property: 'og:description', content: computed(() => site.value.subtitle || '') },
    { name: 'twitter:card', content: 'summary' },
  ],
})
</script>

<template>
  <div>
    <PostList :data="data" :loading="loading" :error="error" :page="page" @go="go" @retry="fetchData" />
  </div>
</template>

<style scoped>
</style>
