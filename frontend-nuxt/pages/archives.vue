<script setup lang="ts">
// 时间轴归档页：按年/月聚合全站公开文章（不含独立页面），提供年份快捷跳转与快速检索
interface ArchiveItem {
  id: number
  slug: string
  title: string
  summary?: string
  type: string
  has_password?: boolean
  published_at: string | null
  created_at: string
}
interface ArchiveMonth {
  month: number
  count: number
  items: ArchiveItem[]
}
interface ArchiveYear {
  year: number
  count: number
  months: ArchiveMonth[]
}

const api = usePublicApi()
const { siteTitle, load } = useSettings()
load()

useHead({ title: computed(() => `归档 · ${siteTitle.value}`) })

const years = ref<ArchiveYear[]>([])
const total = ref(0)
const loading = ref(true)
const error = ref<any>(null)
const typeFilter = ref<'all' | 'standard' | 'moment'>('all')

const fetchArchives = async () => {
  loading.value = true
  error.value = null
  try {
    const res = await api.archives()
    if (res.ok && res.data) {
      years.value = res.data.years || []
      total.value = res.data.total || 0
    } else {
      error.value = new Error(res.status === 0 ? '网络连接失败' : `加载失败(${res.status})`)
    }
  } catch (e: any) {
    error.value = e
  } finally {
    loading.value = false
  }
}

onMounted(() => { void fetchArchives() })

const filteredYears = computed(() => {
  if (typeFilter.value === 'all') return years.value
  const out: ArchiveYear[] = []
  for (const y of years.value) {
    const months: ArchiveMonth[] = []
    let yCount = 0
    for (const m of y.months) {
      const items = m.items.filter((it) => it.type === typeFilter.value)
      if (items.length) {
        months.push({ month: m.month, count: items.length, items })
        yCount += items.length
      }
    }
    if (months.length) out.push({ year: y.year, count: yCount, months })
  }
  return out
})

const formatDay = (raw: string | null, fallback: string) => {
  const d = new Date(raw || fallback)
  if (Number.isNaN(d.getTime())) return ''
  return `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
</script>

<template>
  <div class="archives-page">
    <section class="archive-hero card">
      <div>
        <span class="archive-eyebrow">TIMELINE ARCHIVE</span>
        <h1>文章归档</h1>
        <p class="muted">按年月记录沉淀，当前共收录 {{ total }} 篇公开内容。</p>
      </div>
      <div class="archive-filters">
        <button type="button" :class="{ active: typeFilter === 'all' }" @click="typeFilter = 'all'">全部</button>
        <button type="button" :class="{ active: typeFilter === 'standard' }" @click="typeFilter = 'standard'">文章</button>
        <button type="button" :class="{ active: typeFilter === 'moment' }" @click="typeFilter = 'moment'">随记</button>
      </div>
    </section>

    <div v-if="filteredYears.length > 1" class="archive-year-pills">
      <a v-for="y in filteredYears" :key="y.year" :href="`#y-${y.year}`" class="year-pill">
        {{ y.year }} <small>{{ y.count }}</small>
      </a>
    </div>

    <div v-if="loading" class="card archive-state muted">正在梳理时间轴…</div>
    <ErrorBox v-else-if="error" :error="error" retry @retry="fetchArchives" />
    <div v-else-if="!filteredYears.length" class="card archive-state muted">暂无符合条件的归档内容</div>

    <div v-else class="archive-timeline">
      <section v-for="y in filteredYears" :id="`y-${y.year}`" :key="y.year" class="year-block card">
        <header class="year-head">
          <h2>{{ y.year }}</h2>
          <span class="year-badge">{{ y.count }} 篇</span>
        </header>

        <div v-for="m in y.months" :key="m.month" class="month-block">
          <div class="month-label">
            <span>{{ String(m.month).padStart(2, '0') }} 月</span>
            <small class="muted">{{ m.count }} 篇</small>
          </div>
          <ul class="archive-items">
            <li v-for="item in m.items" :key="item.id" class="archive-item">
              <span class="item-date">{{ formatDay(item.published_at, item.created_at) }}</span>
              <span class="item-kind" :class="item.type">{{ item.type === 'moment' ? '随记' : '文章' }}</span>
              <NuxtLink :to="`/posts/${encodeURIComponent(item.slug)}`" class="item-title">
                <span v-if="item.has_password" class="lock-tag" title="密码保护">🔒</span>
                {{ item.title }}
              </NuxtLink>
            </li>
          </ul>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.archives-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.archive-hero {
  padding: 24px 28px;
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.archive-eyebrow {
  display: inline-block;
  font-size: 11.5px;
  letter-spacing: 0.14em;
  color: var(--primary);
  font-weight: 600;
  margin-bottom: 6px;
}
.archive-hero h1 {
  margin: 0 0 6px;
  font-size: 26px;
}
.archive-hero p {
  margin: 0;
  font-size: 14px;
}
.archive-filters {
  display: inline-flex;
  gap: 6px;
  background: var(--bg);
  padding: 4px;
  border-radius: 10px;
  border: 1px solid var(--border);
}
.archive-filters button {
  border: 0;
  background: transparent;
  color: var(--muted);
  padding: 6px 14px;
  border-radius: 7px;
  font-size: 13px;
  cursor: pointer;
  transition: all 0.15s ease;
}
.archive-filters button.active {
  background: var(--card);
  color: var(--text);
  font-weight: 600;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}
.archive-year-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.year-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 12px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: var(--card);
  color: var(--text);
  font-size: 13px;
  text-decoration: none;
}
.year-pill:hover {
  border-color: var(--primary);
  color: var(--primary);
}
.year-pill small {
  color: var(--muted);
}
.archive-state {
  padding: 40px 24px;
  text-align: center;
}
.archive-timeline {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.year-block {
  padding: 22px 26px;
}
.year-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-bottom: 12px;
  margin-bottom: 14px;
  border-bottom: 1px solid var(--border);
}
.year-head h2 {
  margin: 0;
  font-size: 22px;
  letter-spacing: -0.02em;
}
.year-badge {
  font-size: 12.5px;
  color: var(--muted);
  padding: 2px 10px;
  border-radius: 999px;
  border: 1px solid var(--border);
}
.month-block + .month-block {
  margin-top: 18px;
}
.month-label {
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-weight: 600;
  font-size: 14.5px;
  margin-bottom: 8px;
  color: var(--text);
}
.archive-items {
  list-style: none;
  margin: 0;
  padding: 0 0 0 12px;
  border-left: 2px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.archive-item {
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 4px 0 4px 10px;
  position: relative;
}
.archive-item::before {
  content: '';
  position: absolute;
  left: -6px;
  top: 12px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--card);
  border: 2px solid var(--primary);
}
.item-date {
  font-variant-numeric: tabular-nums;
  font-size: 13px;
  color: var(--muted);
  flex-shrink: 0;
}
.item-kind {
  font-size: 11px;
  padding: 1px 7px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  color: var(--primary);
  flex-shrink: 0;
}
.item-kind.moment {
  background: color-mix(in srgb, var(--muted) 15%, transparent);
  color: var(--muted);
}
.item-title {
  color: var(--text);
  font-weight: 500;
  text-decoration: none;
  line-height: 1.5;
}
.item-title:hover {
  color: var(--primary);
}
.lock-tag {
  margin-right: 4px;
}
@media (max-width: 640px) {
  .archive-hero,
  .year-block {
    padding: 16px 18px;
  }
}
</style>
