// 浮动选区气泡工具栏 + 插件节点上下文工具栏 + 移动端 visualViewport 快捷栏。
// 严禁在此文件内硬编码任何具体插件标签名；全部插件动作由 useEditorRegistry 动态驱动。
import type { ComputedRef } from 'vue'
import type { NodeRegistration } from '~/composables/useEditorRegistry'

export interface FloatingToolbarCallbacks {
  getNodes: () => Record<string, NodeRegistration>
  isEditorReady: (ed: any) => boolean
  onEditNode: (el: HTMLElement) => void
  onMarkEdited: () => void
  onSync: (ed: any) => void
}

export interface MobileQuickAction {
  id: string
  label: string
  title: string
  command: string
  stateKey?: string
}

export const MOBILE_QUICK_ACTIONS: MobileQuickAction[] = [
  { id: 'bold', label: 'B', title: '加粗', command: 'Bold', stateKey: 'Bold' },
  { id: 'italic', label: 'I', title: '斜体', command: 'Italic', stateKey: 'Italic' },
  { id: 'underline', label: 'U', title: '下划线', command: 'Underline', stateKey: 'Underline' },
  { id: 'strike', label: 'S', title: '删除线', command: 'Strikethrough', stateKey: 'Strikethrough' },
  { id: 'quote', label: '“”', title: '引用', command: 'mceBlockQuote', stateKey: 'blockquote' },
  { id: 'ul', label: '•≡', title: '无序列表', command: 'InsertUnorderedList', stateKey: 'InsertUnorderedList' },
  { id: 'ol', label: '1≡', title: '有序列表', command: 'InsertOrderedList', stateKey: 'InsertOrderedList' },
  { id: 'link', label: '链', title: '插入/编辑链接', command: 'mceLink' },
  { id: 'clear', label: '清', title: '清除格式', command: 'RemoveFormat' },
]

/** TinyMCE 8 quickbars 配置：WP 风格选区气泡工具栏，窄屏/触屏关闭以避免与移动端快捷栏重叠 */
export function getQuickbarsConfig(compact = false) {
  return {
    quickbars_selection_toolbar: compact
      ? (false as const)
      : 'blocks bold italic underline strikethrough | forecolor backcolor | quicklink | alignleft aligncenter alignright | removeformat',
    quickbars_insert_toolbar: false as const,
    quickbars_image_toolbar: false as const,
  }
}

/** 收集所有插件在 contextActions 中声明的动态操作（安全去重，零硬编码标签名） */
function collectContextActionButtons(nodes: Record<string, NodeRegistration>) {
  const seen = new Set<string>()
  const list: Array<{ buttonId: string; tag: string; actionId: string }> = []
  for (const reg of Object.values(nodes)) {
    for (const act of reg.contextActions || []) {
      const safeTag = reg.tag.replace(/[^a-zA-Z0-9_]/g, '_')
      const safeAct = act.id.replace(/[^a-zA-Z0-9_]/g, '_')
      const buttonId = `fankeCtx_${safeTag}_${safeAct}`
      if (seen.has(buttonId)) continue
      seen.add(buttonId)
      list.push({ buttonId, tag: reg.tag, actionId: act.id })
    }
  }
  return list
}

/** 在 TinyMCE setup() 内注册动态插件节点与 fallback 信封的浮动上下文工具栏 */
export function registerContextToolbars(ed: any, cb: FloatingToolbarCallbacks) {
  let activeNodeEl: HTMLElement | null = null
  let activeFallbackEl: HTMLElement | null = null

  const removeElementSafely = (el: HTMLElement | null) => {
    if (!el || !cb.isEditorReady(ed)) return
    ed.undoManager.transact(() => {
      el.remove()
    })
    ed.nodeChanged()
    cb.onMarkEdited()
    cb.onSync(ed)
  }

  ed.ui.registry.addButton('fankeNodeEdit', {
    icon: 'edit-block',
    text: '编辑',
    tooltip: '编辑节点属性',
    onAction: () => {
      if (activeNodeEl) cb.onEditNode(activeNodeEl)
    },
  })

  ed.ui.registry.addButton('fankeNodeDelete', {
    icon: 'remove',
    text: '删除',
    tooltip: '删除节点',
    onAction: () => {
      const target = activeNodeEl
      activeNodeEl = null
      removeElementSafely(target)
    },
  })

  ed.ui.registry.addButton('fankeFallbackInfo', {
    icon: 'warning',
    text: '插件停用(已保留原标签)',
    tooltip: '该节点所属插件未启用，保存时将原样保留',
    onAction: () => {
      // 只读提示按钮，不改动 data-fanke-orig 信封
    },
  })

  ed.ui.registry.addButton('fankeFallbackDelete', {
    icon: 'remove',
    text: '删除',
    tooltip: '移除该回落节点',
    onAction: () => {
      const target = activeFallbackEl
      activeFallbackEl = null
      removeElementSafely(target)
    },
  })

  // 动态注册插件通过 Plugin Contract v2 声明的 contextActions
  const dynamicButtons = collectContextActionButtons(cb.getNodes())
  for (const item of dynamicButtons) {
    const reg = cb.getNodes()[item.tag]
    const act = reg?.contextActions?.find((a) => a.id === item.actionId)
    if (!act) continue
    ed.ui.registry.addButton(item.buttonId, {
      ...(act.icon ? { icon: act.icon } : {}),
      text: act.label,
      ...(act.tooltip ? { tooltip: act.tooltip } : {}),
      onAction: () => {
        if (!activeNodeEl) return
        act.onAction(activeNodeEl, {
          editor: ed,
          tag: item.tag,
          markEdited: cb.onMarkEdited,
          sync: () => cb.onSync(ed),
        })
      },
    })
  }

  const baseItems = ['fankeNodeEdit', ...dynamicButtons.map((b) => b.buttonId), 'fankeNodeDelete'].join(' ')

  ed.ui.registry.addContextToolbar('fankePluginNodeBar', {
    predicate: (node: HTMLElement) => {
      const hit = node?.closest?.('[data-fanke-node]') as HTMLElement | null
      if (!hit) return false
      activeNodeEl = hit
      return true
    },
    items: baseItems,
    position: 'node',
    scope: 'node',
  })

  ed.ui.registry.addContextToolbar('fankeFallbackNodeBar', {
    predicate: (node: HTMLElement) => {
      const hit = node?.closest?.('.fanke-fallback-box, [data-fanke-fallback]') as HTMLElement | null
      if (!hit) return false
      activeFallbackEl = hit
      return true
    },
    items: 'fankeFallbackInfo | fankeFallbackDelete',
    position: 'node',
    scope: 'node',
  })
}

export function useEditorFloatingToolbar(editorRef: { value: any }, isEditorReady: (ed: any) => boolean) {
  const editorFocused = ref(false)
  const isCompactViewport = ref(false)
  const keyboardOffset = ref(0)
  const activeStates = reactive<Record<string, boolean>>({})

  let vv: VisualViewport | null = null

  const updateViewportMetrics = () => {
    if (!import.meta.client) return
    const width = window.innerWidth || 1024
    const coarse = window.matchMedia?.('(pointer: coarse)')?.matches ?? false
    isCompactViewport.value = width <= 900 || coarse
    const currentVV = window.visualViewport
    if (currentVV) {
      const occluded = Math.max(0, window.innerHeight - (currentVV.height + currentVV.offsetTop))
      keyboardOffset.value = Math.round(occluded)
    } else {
      keyboardOffset.value = 0
    }
  }

  const refreshActiveStates = (ed: any) => {
    if (!isEditorReady(ed)) return
    for (const act of MOBILE_QUICK_ACTIONS) {
      if (!act.stateKey) continue
      try {
        activeStates[act.id] = !!ed.queryCommandState(act.stateKey)
      } catch {
        activeStates[act.id] = false
      }
    }
  }

  const bindEditorFocus = (ed: any) => {
    ed.on('focus', () => {
      editorFocused.value = true
      updateViewportMetrics()
      refreshActiveStates(ed)
    })
    ed.on('blur', () => {
      editorFocused.value = false
    })
    ed.on('SelectionChange NodeChange', () => {
      if (editorFocused.value) refreshActiveStates(ed)
    })
  }

  /** 执行移动端快捷格式命令：保留选区 bookmark，避免软键盘收起或选区丢失 */
  const runMobileCommand = (command: string) => {
    const ed = editorRef.value
    if (!isEditorReady(ed)) return
    let bookmark: any = null
    try {
      bookmark = ed.selection?.getBookmark?.(2, true) || null
    } catch {
      bookmark = null
    }
    ed.undoManager?.transact?.(() => {
      ed.execCommand(command)
    })
    if (bookmark && command !== 'mceLink') {
      try {
        ed.selection?.moveToBookmark?.(bookmark)
      } catch {
        /* ignore */
      }
    }
    ed.focus?.()
    refreshActiveStates(ed)
  }

  const mobileBarVisible: ComputedRef<boolean> = computed(
    () => isCompactViewport.value && editorFocused.value,
  )

  const mobileBarStyle = computed(() => ({
    bottom: `${keyboardOffset.value + 8}px`,
  }))

  onMounted(() => {
    if (!import.meta.client) return
    updateViewportMetrics()
    vv = window.visualViewport || null
    window.addEventListener('resize', updateViewportMetrics, { passive: true })
    if (vv) {
      vv.addEventListener('resize', updateViewportMetrics)
      vv.addEventListener('scroll', updateViewportMetrics)
    }
  })

  onBeforeUnmount(() => {
    if (!import.meta.client) return
    window.removeEventListener('resize', updateViewportMetrics)
    if (vv) {
      vv.removeEventListener('resize', updateViewportMetrics)
      vv.removeEventListener('scroll', updateViewportMetrics)
    }
    vv = null
  })

  return {
    mobileActions: MOBILE_QUICK_ACTIONS,
    activeStates,
    isCompactViewport,
    mobileBarVisible,
    mobileBarStyle,
    getQuickbarsConfig,
    registerContextToolbars,
    bindEditorFocus,
    runMobileCommand,
    refreshActiveStates,
  }
}
