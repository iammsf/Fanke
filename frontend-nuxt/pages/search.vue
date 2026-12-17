<script setup lang="ts">
// 搜索结果页:关键词走 URL query,展示高亮标题与命中正文段落片段
import type { Page, PostSummary } from '~/types'
import { Picture, Search } from '@element-plus/icons-vue'
import { highlightTerms } from '~/utils/highlight'

const api = usePublicApi()
const route = useRoute()
const router = useRouter()
const { siteTitle, load } = useSettings()
load()

const q = computed(() => String(route.query.q || ''))
const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const input = ref(q.value)

const data = ref<Page<PostSummary> | null>(null)
const loading = ref(false)
const error = ref<any>(null)

let seq = 0

const fetchData = async () => {
  if (!q.value.trim()) {
    seq++
    data.value = null
    error.value = null
    loading.value = false
    return
  }
  const my = ++seq
  loading.value = true
  error.value = null
  const res = await api.posts({ q: q.value.trim(), page: page.value, per: 10 })
  if (my !== seq) return
  if (res) data.value = res
  else error.value = new Error('搜索服务暂不可用')
  loading.value = false
}

const search = () => {
  const v = input.value.trim()
  if (v) router.push({ query: { q: v } })
}
const go = (p: number) => router.push({ query: { q: q.value, page: p } })

const snippetOf = (p: PostSummary) => {
  if (p.locked) return '该文章已设置访问密码，点击后输入密码查看。'
  return p.match_snippet || p.summary || ''
}

const hl = (text: string) => highlightTerms(text, q.value)

watch(
  () => [route.query.q, route.query.page],
  () => {
    input.value = q.value
    fetchData()
    window.scrollTo({ top: 0 })
  },
)
onMounted(fetchData)

useHead({ title: computed(() => `搜索 · ${siteTitle.value}`) })
</script>

<template>
  <div>
    <form class="sform" @submit.prevent="search">
      <el-input v-model="input" size="large" clearable placeholder="搜索文章标题、内容、标签…" class="sinput">
        <template #prefix>
          <el-icon><Search /></el-icon>
        </template>
      </el-input>
      <el-button type="primary" size="large" native-type="submit">搜索</el-button>
    </form>
    <template v-if="q.trim()">
      <p class="muted sstatus">{{ data ? `找到 ${data.total} 篇` : loading ? '搜索中…' : '搜索服务暂不可用' }}</p>
      <el-skeleton v-if="loading && !data" :rows="4" animated />
      <ErrorBox v-else-if="error" :error="error" retry @retry="fetchData" />
      <template v-else-if="data">
        <p v-if="!data.items.length" class="muted">没有找到相关文章。</p>
        <div v-else class="sr-list">
          <article v-for="p in data.items" :key="p.id" class="sr-item card">
            <NuxtLink class="sr-thumb" :to="`/posts/${encodeURIComponent(p.slug)}`">
              <img v-if="p.cover_url" :src="p.cover_url" :alt="p.title" loading="lazy" />
              <el-icon v-else class="sr-thumb-empty"><Picture /></el-icon>
            </NuxtLink>
            <div class="sr-main">
              <h2 class="sr-title">
                <NuxtLink :to="`/posts/${encodeURIComponent(p.slug)}`" v-html="hl(p.title)" />
              </h2>
              <p v-if="snippetOf(p)" class="sr-snippet" v-html="hl(snippetOf(p))" />
              <div class="sr-meta muted">
                <span>{{ fmtDate(p.published_at || p.created_at) }}</span>
                <span v-if="p.views">· {{ p.views }} 阅读</span>
                <span v-if="p.terms?.length" class="sr-terms">
                  <AppTag
                    v-for="t in p.terms"
                    :key="`${t.type}-${t.id}`"
                    :to="`/${t.type === 'category' ? 'categories' : 'tags'}/${encodeURIComponent(t.slug)}`"
                  >
                    {{ t.type === 'tag' ? '#' : '' }}{{ t.name }}
                  </AppTag>
                </span>
              </div>
            </div>
          </article>
        </div>
        <el-pagination
          background
          hide-on-single-page
          layout="total, prev, pager, next, jumper"
          :page-size="data.per || 10"
          :total="data.total"
          :current-page="page"
          style="margin-top:16px;justify-content:center;display:flex"
          @current-change="go"
        />
      </template>
    </template>
    <p v-else class="muted">输入关键词开始搜索，或按 Ctrl / ⌘ + K 打开快速搜索。</p>
  </div>
</template>

<style scoped>
.sform {
  display: flex;
  gap: 10px;
  margin-bottom: 16px;
  max-width: 680px;
}
.sinput {
  flex: 1;
}
.sinput :deep(.el-input__wrapper) {
  border-radius: 999px;
  padding-left: 16px;
}
.sstatus {
  margin: 0 0 14px;
  font-size: 13.5px;
}
.sr-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.sr-item {
  display: flex;
  gap: 16px;
  align-items: flex-start;
  padding: 14px 16px;
}
.sr-thumb {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 140px;
  height: 88px;
  border-radius: 10px;
  overflow: hidden;
  background: var(--surface-2);
  color: var(--muted);
}
.sr-thumb img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.sr-thumb-empty {
  font-size: 22px;
}
.sr-main {
  flex: 1;
  min-width: 0;
}
.sr-title {
  margin: 0 0 6px;
  font-size: 17px;
  line-height: 1.4;
}
.sr-title a {
  color: var(--text);
}
.sr-title a:hover {
  color: var(--primary);
  text-decoration: none;
}
.sr-snippet {
  margin: 0 0 8px;
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}
.sr-item :deep(mark) {
  padding: 0 2px;
  border-radius: 3px;
  background: rgba(255, 203, 63, 0.45);
  color: inherit;
}
.sr-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  font-size: 12.5px;
}
.sr-terms {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 4px;
}
@media (max-width: 640px) {
  .sr-item {
    gap: 12px;
    padding: 12px;
  }
  .sr-thumb {
    width: 96px;
    height: 68px;
  }
  .sr-title {
    font-size: 15.5px;
  }
}
</style>
