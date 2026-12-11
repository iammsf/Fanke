<script setup lang="ts">
// 文章互动与专题系列组件：仅在 post-interact 插件启用时加载并渲染，样式随插件 site.css 注入
import type { InteractState } from '~/composables/usePostInteract'

const props = defineProps<{
  postId: number
  slug: string
}>()

const { active, fetchState, toggleReaction } = usePostInteract()
const { push } = useToast()

const state = ref<InteractState | null>(null)
const busyType = ref('')
const tipOpen = ref(false)
const activeQrIndex = ref(0)

const REACTION_META: Record<string, { icon: string; label: string }> = {
  like: { icon: '👍', label: '喜欢' },
  insightful: { icon: '💡', label: '干货' },
  cheer: { icon: '🎉', label: '喝彩' },
}

const loadState = async () => {
  if (!import.meta.client || !props.postId) return
  state.value = await fetchState(props.postId, props.slug)
  tipOpen.value = false
  activeQrIndex.value = 0
}

onMounted(() => { void loadState() })
watch(() => [props.postId, props.slug], () => { void loadState() })

const reactionItems = computed(() => {
  const types = state.value?.config?.reaction_types?.length
    ? state.value.config.reaction_types
    : ['like', 'insightful', 'cheer']
  return types
    .filter((t) => REACTION_META[t])
    .map((t) => ({
      type: t,
      icon: REACTION_META[t].icon,
      label: REACTION_META[t].label,
      count: Number(state.value?.reactions?.[t] || 0),
      active: Boolean(state.value?.my_reactions?.includes(t)),
    }))
})

const validQRCodes = computed(() =>
  (state.value?.config?.tip_qrcodes || []).filter((q) => !!safeHref(q.url, true)),
)

const onReact = async (type: string) => {
  if (busyType.value) return
  busyType.value = type
  try {
    const res = await toggleReaction(props.postId, type)
    if (res && state.value) {
      state.value.reactions = res.reactions || {}
      state.value.my_reactions = res.my_reactions || []
    }
  } catch (e: any) {
    push(e.message || '操作失败，请稍后重试', false)
  } finally {
    busyType.value = ''
  }
}
</script>

<template>
  <section v-if="active && state" class="pi-wrap">
    <!-- 专题系列导航 -->
    <div v-if="state.config?.series_enabled && state.series && state.series.items?.length" class="pi-series-card">
      <div class="pi-series-head">
        <div>
          <span class="pi-series-badge">专题合集</span>
          <h3 class="pi-series-title">{{ state.series.name }}</h3>
          <p v-if="state.series.description" class="pi-series-desc">{{ state.series.description }}</p>
        </div>
        <span class="pi-series-count">{{ state.series.items.length }} 篇</span>
      </div>
      <ol class="pi-series-list">
        <li v-for="(item, idx) in state.series.items" :key="item.slug" :class="{ 'is-current': item.current }">
          <span class="pi-series-idx">{{ String(idx + 1).padStart(2, '0') }}</span>
          <span v-if="item.current" class="pi-series-cur">{{ item.title }}（当前阅读）</span>
          <NuxtLink v-else :to="`/posts/${encodeURIComponent(item.slug)}`">{{ item.title }}</NuxtLink>
        </li>
      </ol>
    </div>

    <!-- 读者表态与赞赏触发 -->
    <div v-if="state.config?.reactions_enabled || (state.config?.tip_enabled && validQRCodes.length)" class="pi-actions-bar">
      <div v-if="state.config?.reactions_enabled" class="pi-react-bar">
        <button
          v-for="item in reactionItems"
          :key="item.type"
          type="button"
          class="pi-react-btn"
          :class="{ 'is-active': item.active }"
          :disabled="busyType === item.type"
          @click="onReact(item.type)"
        >
          <span class="pi-react-icon">{{ item.icon }}</span>
          <span class="pi-react-label">{{ item.label }}</span>
          <span class="pi-react-count">{{ item.count }}</span>
        </button>
      </div>

      <button
        v-if="state.config?.tip_enabled && validQRCodes.length"
        type="button"
        class="pi-tip-trigger"
        :class="{ 'is-open': tipOpen }"
        @click="tipOpen = !tipOpen"
      >
        ☕ {{ tipOpen ? '收起赞赏' : '赞赏作者' }}
      </button>
    </div>

    <!-- 赞赏二维码展开区 -->
    <div v-if="tipOpen && state.config?.tip_enabled && validQRCodes.length" class="pi-tip-card">
      <div class="pi-tip-title">{{ state.config.tip_title || '喜欢这篇文章？请作者喝杯咖啡' }}</div>
      <p v-if="state.config.tip_description" class="pi-tip-desc">{{ state.config.tip_description }}</p>
      <div v-if="validQRCodes.length > 1" class="pi-tip-tabs">
        <button
          v-for="(qr, idx) in validQRCodes"
          :key="idx"
          type="button"
          class="pi-tip-tab"
          :class="{ 'is-active': activeQrIndex === idx }"
          @click="activeQrIndex = idx"
        >{{ qr.label || `方式 ${idx + 1}` }}</button>
      </div>
      <div v-if="validQRCodes[activeQrIndex]" class="pi-tip-qr-box">
        <img :src="safeHref(validQRCodes[activeQrIndex].url, true)" :alt="validQRCodes[activeQrIndex].label || '赞赏码'" />
        <div class="pi-tip-qr-label">{{ validQRCodes[activeQrIndex].label || '扫码赞赏' }}</div>
      </div>
    </div>
  </section>
</template>
