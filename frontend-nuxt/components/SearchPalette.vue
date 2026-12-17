<script setup lang="ts">
// 全局搜索浮层:悬浮输入框 + 命中段落高亮 + 就地展开更多
import type { PostSummary } from '~/types'
import { Loading, Picture, Search } from '@element-plus/icons-vue'
import { highlightTerms } from '~/utils/highlight'

const INITIAL_PER = 6
const MORE_PER = 10

const open = defineModel<boolean>({ default: false })

const api = usePublicApi()
const router = useRouter()

const keyword = ref('')
const inputRef = ref<any>(null)
const loading = ref(false)
const loadingMore = ref(false)
const error = ref<any>(null)
const results = ref<PostSummary[]>([])
const total = ref(0)
const nextPage = ref(1)
let timer: ReturnType<typeof setTimeout> | null = null
let seq = 0

const kw = computed(() => keyword.value.trim())
const remaining = computed(() => Math.max(0, total.value - results.value.length))
const hasMore = computed(() => remaining.value > 0)

// 键盘高亮项:↑↓ 切换,Enter 打开当前项
const active = ref(0)
const listRef = ref<HTMLElement | null>(null)

const close = () => {
  open.value = false
}

const scrollActive = () => {
  nextTick(() => {
    listRef.value?.querySelector<HTMLElement>('.sp-item.is-active')?.scrollIntoView({ block: 'nearest' })
  })
}

const setActive = (i: number) => {
  active.value = i
  scrollActive()
}

const move = (delta: number) => {
  const n = results.value.length
  if (!n) return
  setActive((active.value + delta + n) % n)
}

watch(open, (v) => {
  document.body.style.overflow = v ? 'hidden' : ''
  if (!v) return
  nextTick(() => {
    inputRef.value?.focus?.()
    inputRef.value?.select?.()
  })
})

// 输入防抖 220ms,只采用最后一次请求的结果
watch(keyword, () => {
  if (timer) clearTimeout(timer)
  if (!kw.value) {
    seq++
    results.value = []
    total.value = 0
    nextPage.value = 1
    active.value = 0
    error.value = null
    loading.value = false
    loadingMore.value = false
    return
  }
  loading.value = true
  loadingMore.value = false
  const my = ++seq
  timer = setTimeout(async () => {
    const res = await api.posts({ q: kw.value, per: INITIAL_PER, page: 1 })
    if (my !== seq) return
    if (res) {
      results.value = res.items
      total.value = res.total
      nextPage.value = 2
      active.value = 0
      error.value = null
    } else {
      results.value = []
      total.value = 0
      error.value = new Error('搜索服务暂不可用')
    }
    loading.value = false
  }, 220)
})

const loadMore = async () => {
  if (!kw.value || loadingMore.value || !hasMore.value) return
  const my = seq
  loadingMore.value = true
  const loadedCount = results.value.length
  // 首批 per=6，后续按 per=10 计算不重叠页码
  const fetchPage = Math.floor(loadedCount / MORE_PER) + 1
  const res = await api.posts({ q: kw.value, per: MORE_PER, page: fetchPage })
  if (my !== seq) return
  if (res) {
    const seen = new Set(results.value.map((item) => item.id))
    const merged = [...results.value]
    for (const item of res.items) {
      if (!seen.has(item.id)) {
        seen.add(item.id)
        merged.push(item)
      }
    }
    results.value = merged
    total.value = res.total
    nextPage.value = fetchPage + 1
  }
  loadingMore.value = false
}

const goPost = (p: PostSummary) => {
  close()
  router.push(`/posts/${encodeURIComponent(p.slug)}`)
}

const onEnter = () => {
  const item = results.value[active.value]
  if (item) goPost(item)
}

const dateText = (v?: string | null) => {
  if (!v) return ''
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString('zh-CN')
}

const snippetOf = (p: PostSummary) => {
  if (p.locked) return '该文章已设置访问密码，点击后输入密码查看。'
  return p.match_snippet || p.summary || ''
}

const hl = (text: string) => highlightTerms(text, kw.value)

const onKey = (e: KeyboardEvent) => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    open.value = true
  } else if (e.key === 'Escape' && open.value) {
    close()
  }
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => {
  if (timer) {
    clearTimeout(timer)
    timer = null
  }
  seq++
  window.removeEventListener('keydown', onKey)
  document.body.style.overflow = ''
})
</script>

<template>
  <Teleport to="body">
    <Transition name="sp">
      <div v-if="open" class="sp-mask" @click.self="close">
        <div class="sp-panel" role="dialog" aria-modal="true" aria-label="搜索文章">
          <el-input
            ref="inputRef"
            v-model="keyword"
            class="sp-input"
            size="large"
            clearable
            placeholder="搜索文章标题、内容、标签…"
            @keydown.down.prevent="move(1)"
            @keydown.up.prevent="move(-1)"
            @keydown.enter.prevent="onEnter"
          >
            <template #prefix>
              <el-icon><Search /></el-icon>
            </template>
            <template #suffix>
              <el-icon v-if="loading" class="sp-spin"><Loading /></el-icon>
            </template>
          </el-input>

          <div class="sp-body">
            <p v-if="!kw" class="sp-tip muted">输入关键词，下方展示命中标题或正文段落并高亮。</p>
            <p v-else-if="error && !results.length" class="sp-tip muted">{{ error.message }}</p>
            <template v-else-if="results.length">
              <div ref="listRef" class="sp-list" role="listbox">
                <button
                  v-for="(p, i) in results"
                  :key="p.id"
                  class="sp-item"
                  :class="{ 'is-active': i === active }"
                  type="button"
                  role="option"
                  :aria-selected="i === active"
                  @mouseenter="setActive(i)"
                  @click="goPost(p)"
                >
                  <span class="sp-thumb">
                    <img v-if="p.cover_url" :src="p.cover_url" alt="" loading="lazy" />
                    <el-icon v-else class="sp-thumb-empty"><Picture /></el-icon>
                  </span>
                  <span class="sp-main">
                    <span class="sp-title" :title="p.title" v-html="hl(p.title)" />
                    <span v-if="snippetOf(p)" class="sp-sub" v-html="hl(snippetOf(p))" />
                    <span class="sp-meta">{{ dateText(p.published_at || p.created_at) }}<template v-if="p.views"> · {{ p.views }} 次阅读</template></span>
                  </span>
                </button>
              </div>
              <div v-if="hasMore" class="sp-more">
                <el-button link type="primary" :loading="loadingMore" @click="loadMore">
                  展开更多（剩余 {{ remaining }} 条）
                </el-button>
              </div>
            </template>
            <p v-else-if="loading" class="sp-tip muted">搜索中…</p>
            <p v-else class="sp-tip muted">没有找到相关文章</p>
          </div>

          <div class="sp-foot">
            <span><kbd>↑</kbd><kbd>↓</kbd> 选择</span>
            <span><kbd>↵</kbd> 打开</span>
            <span><kbd>Esc</kbd> 关闭</span>
            <span v-if="results.length" class="sp-count">已显示 {{ results.length }} / {{ total }} 条</span>
            <span v-else class="sp-count">Ctrl / ⌘ + K 唤起</span>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.sp-mask {
  position: fixed;
  inset: 0;
  z-index: 2000;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding: 12vh 16px 24px;
  background: rgba(15, 23, 42, 0.42);
  backdrop-filter: blur(4px);
}
.sp-panel {
  width: 100%;
  max-width: 680px;
  padding: 14px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 16px;
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.22);
}
.sp-input :deep(.el-input__wrapper) {
  border-radius: 999px;
  padding-left: 16px;
  padding-right: 14px;
}
.sp-input :deep(.el-input__inner) {
  font-size: 15px;
}
.sp-spin {
  animation: sp-spin 0.9s linear infinite;
}
@keyframes sp-spin {
  to {
    transform: rotate(360deg);
  }
}
.sp-body {
  margin-top: 10px;
  max-height: 60vh;
  overflow-y: auto;
}
.sp-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sp-tip {
  margin: 0;
  padding: 18px 6px;
  text-align: center;
  font-size: 14px;
}
.sp-item {
  display: flex;
  gap: 12px;
  align-items: flex-start;
  width: 100%;
  padding: 10px 12px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  text-align: left;
  cursor: pointer;
  font-family: var(--font);
  transition: background 0.12s ease;
}
.sp-thumb {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 88px;
  height: 56px;
  margin-top: 2px;
  border-radius: 8px;
  overflow: hidden;
  background: var(--surface-2);
  color: var(--muted);
}
.sp-thumb img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.sp-thumb-empty {
  font-size: 18px;
}
.sp-main {
  display: block;
  flex: 1;
  min-width: 0;
}
.sp-item:hover,
.sp-item:focus-visible,
.sp-item.is-active {
  background: var(--primary-soft);
  outline: none;
}
.sp-title {
  display: block;
  font-size: 15px;
  font-weight: 600;
  color: var(--text);
  line-height: 1.45;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.sp-sub {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  margin-top: 4px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--muted);
  overflow: hidden;
  word-break: break-word;
}
.sp-meta {
  display: block;
  margin-top: 5px;
  font-size: 12px;
  color: var(--muted);
}
.sp-item :deep(mark) {
  padding: 0 2px;
  border-radius: 3px;
  background: rgba(255, 203, 63, 0.45);
  color: inherit;
}
.sp-more {
  padding: 8px 6px 4px;
  text-align: center;
}
.sp-foot {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 8px;
  padding: 9px 8px 1px;
  border-top: 1px solid var(--border);
  color: var(--muted);
  font-size: 12px;
}
.sp-foot kbd {
  display: inline-block;
  min-width: 18px;
  margin-right: 2px;
  padding: 1px 5px;
  border: 1px solid var(--border);
  border-bottom-width: 2px;
  border-radius: 4px;
  background: var(--surface-2);
  font-family: var(--mono);
  font-size: 11px;
  text-align: center;
}
.sp-count {
  margin-left: auto;
}
.sp-enter-active,
.sp-leave-active {
  transition: opacity 0.16s ease;
}
.sp-enter-active .sp-panel,
.sp-leave-active .sp-panel {
  transition: transform 0.18s ease;
}
.sp-enter-from,
.sp-leave-to {
  opacity: 0;
}
.sp-enter-from .sp-panel,
.sp-leave-to .sp-panel {
  transform: translateY(-8px) scale(0.99);
}
@media (max-width: 640px) {
  .sp-mask {
    padding: 8vh 12px 16px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .sp-enter-active,
  .sp-leave-active,
  .sp-enter-active .sp-panel,
  .sp-leave-active .sp-panel {
    transition: none;
  }
}
</style>
