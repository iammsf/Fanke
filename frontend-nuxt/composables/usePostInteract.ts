// post-interact 插件的前台接口封装：读表态计数、赞赏码与专题系列，触发读者表态
export interface InteractState {
  reactions: Record<string, number>
  my_reactions: string[]
  series: {
    id: string
    name: string
    description?: string
    items: Array<{ slug: string; title: string; current: boolean }>
  } | null
  config: {
    reactions_enabled: boolean
    reaction_types: string[]
    tip_enabled: boolean
    tip_title: string
    tip_description: string
    tip_qrcodes: Array<{
      label: string
      url: string
      qr_url?: string
      platform?: 'alipay' | 'wechat' | 'qq' | 'custom' | string
      launch_url?: string
    }>
    series_enabled: boolean
  }
}

const SLUG = 'post-interact'

export function usePostInteract() {
  const { ensurePublic, isEnabled, syncExtensionStyles } = useExtensions()
  const { publicHook } = usePublicApi()

  const active = computed(() => isEnabled(SLUG))

  async function fetchState(postId: number, slug: string): Promise<InteractState | null> {
    await ensurePublic()
    syncExtensionStyles()
    if (!isEnabled(SLUG)) return null
    try {
      return await publicHook<InteractState>(SLUG, 'interact.state', { post_id: postId, slug })
    } catch {
      return null
    }
  }

  async function toggleReaction(postId: number, type: string): Promise<{ reactions: Record<string, number>; my_reactions: string[]; reacted: boolean } | null> {
    if (!isEnabled(SLUG)) return null
    return await publicHook(SLUG, 'interact.react', { post_id: postId, type })
  }

  return { active, fetchState, toggleReaction }
}
