<template>
  <div class="cp-vpb" :class="{ 'cp-vpb--fullscreen': fullscreen }" @click="onRootClick">
    <!-- 顶部控制栏 -->
    <div class="cp-vpb__topbar">
      <div class="cp-vpb__top-left">
        <button
          type="button"
          class="cp-vpb__panel-toggle"
          :class="{ active: showPalette }"
          title="显示/隐藏左侧模块库"
          @click="showPalette = !showPalette"
        >
          {{ showPalette ? '« 模块库' : '» 展开模块库' }}
        </button>

        <el-dropdown trigger="click" @command="onTemplateCommand">
          <el-button size="small" type="primary" plain>套用页面模板 ▾</el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <template v-if="customPageTemplates.length">
                <el-dropdown-item disabled class="cp-tpl-group-hd">我的自定义模板</el-dropdown-item>
                <el-dropdown-item
                  v-for="tpl in customPageTemplates"
                  :key="tpl.id"
                  :command="`custom:${tpl.id}`"
                >
                  <div class="cp-tpl-row">
                    <div>
                      <div style="font-weight: 600">{{ tpl.name }}</div>
                      <div v-if="tpl.description" style="font-size: 11px; color: #888">{{ tpl.description }}</div>
                    </div>
                  </div>
                </el-dropdown-item>
                <el-dropdown-item command="__manage__" divided>管理自定义模板…</el-dropdown-item>
              </template>
              <el-dropdown-item disabled class="cp-tpl-group-hd" :divided="customPageTemplates.length > 0">内置预设模板</el-dropdown-item>
              <el-dropdown-item v-for="tpl in PAGE_TEMPLATES" :key="tpl.key" :command="`builtin:${tpl.key}`">
                <div>
                  <div style="font-weight: 600">{{ tpl.name }}</div>
                  <div style="font-size: 11px; color: #888">{{ tpl.desc }}</div>
                </div>
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button size="small" :disabled="!doc.blocks.length" data-action="save-page-template" @click="openSavePageTemplate">
          保存为模板
        </el-button>
        <span class="cp-vpb__count">共 {{ totalNodes }} 个节点</span>
      </div>

      <div class="cp-vpb__center-tools">
        <div class="cp-vpb__viewports" role="group" aria-label="画布视口切换">
          <button type="button" data-viewport="desktop" :class="{ active: viewport === 'desktop' }" @click="viewport = 'desktop'">
            桌面 1200px
          </button>
          <button type="button" data-viewport="tablet" :class="{ active: viewport === 'tablet' }" @click="viewport = 'tablet'">
            平板 768px
          </button>
          <button type="button" data-viewport="mobile" :class="{ active: viewport === 'mobile' }" @click="viewport = 'mobile'">
            手机 390px
          </button>
        </div>

        <el-select v-model="zoomMode" size="small" class="cp-vpb__zoom-select" aria-label="画布缩放比例">
          <el-option :label="`适应窗口 (${Math.round(fitScale * 100)}%)`" value="fit" />
          <el-option label="100% 原始" :value="1" />
          <el-option label="85%" :value="0.85" />
          <el-option label="75%" :value="0.75" />
          <el-option label="60%" :value="0.6" />
        </el-select>
      </div>

      <div class="cp-vpb__top-right">
        <el-button size="small" :disabled="historyIdx <= 0" @click="undo">撤销</el-button>
        <el-button size="small" :disabled="historyIdx >= history.length - 1" @click="redo">重做</el-button>
        <el-button size="small" type="danger" plain :disabled="!doc.blocks.length" @click="clearAll">清空画布</el-button>
        <button
          type="button"
          class="cp-vpb__panel-toggle"
          :class="{ active: showInspector }"
          title="显示/隐藏右侧属性栏"
          @click="showInspector = !showInspector"
        >
          {{ showInspector ? '属性栏 »' : '« 展开属性栏' }}
        </button>
      </div>
    </div>

    <!-- 主体三栏 -->
    <div class="cp-vpb__body" :style="bodyGridStyle">
      <!-- 左栏：基础元素 + 自由布局 + 可拆解组合 + 我的自定义模块 -->
      <aside v-show="showPalette" class="cp-vpb__palette">
        <div v-for="group in groupedCatalog" :key="group.name" class="cp-palette-group">
          <div class="cp-palette-group__title">{{ group.name }}</div>
          <div class="cp-palette-grid">
            <button
              v-for="item in group.items"
              :key="item.type"
              type="button"
              class="cp-palette-card"
              draggable="true"
              :data-block-type="item.type"
              @dragstart="onDragPalette($event, item.type)"
              @dragend="onDragEnd"
              @click="onPaletteClick(item.type)"
            >
              <span class="cp-palette-card__icon">{{ item.icon }}</span>
              <span class="cp-palette-card__name">{{ item.label }}</span>
              <span class="cp-palette-card__desc">{{ item.desc }}</span>
            </button>
          </div>
        </div>

        <div v-if="pluginCatalogItems.length" class="cp-palette-group">
          <div class="cp-palette-group__title">插件积木</div>
          <div class="cp-palette-grid">
            <button
              v-for="reg in pluginCatalogItems"
              :key="reg.tag"
              type="button"
              class="cp-palette-card"
              @click="onPluginPaletteClick(reg)"
            >
              <span class="cp-palette-card__icon">🧩</span>
              <span class="cp-palette-card__name">{{ reg.insertLabel || reg.label }}</span>
              <span class="cp-palette-card__desc">&lt;{{ reg.tag }}&gt;</span>
            </button>
          </div>
        </div>

        <div class="cp-palette-group">
          <div class="cp-palette-group__title">可拆解组合预设</div>
          <div class="cp-palette-presets">
            <button
              v-for="preset in COMPOSITE_PRESETS"
              :key="preset.key"
              type="button"
              class="cp-preset-card"
              draggable="true"
              :data-preset-key="preset.key"
              @dragstart="onDragPreset($event, preset.key)"
              @dragend="onDragEnd"
              @click="onPresetClick(preset.key)"
            >
              <span class="cp-preset-card__icon">{{ preset.icon }}</span>
              <div class="cp-preset-card__info">
                <div class="cp-preset-card__name">{{ preset.label }}</div>
                <div class="cp-preset-card__desc">{{ preset.desc }}</div>
              </div>
            </button>
          </div>
        </div>

        <div class="cp-palette-group">
          <div class="cp-palette-group__head">
            <span class="cp-palette-group__title" style="margin: 0">我的自定义模块 ({{ customBlockTemplates.length }})</span>
          </div>
          <div v-if="customBlockTemplates.length" class="cp-palette-presets">
            <div
              v-for="bt in customBlockTemplates"
              :key="bt.id"
              class="cp-preset-card cp-custom-blk-card"
              draggable="true"
              :data-custom-block-id="bt.id"
              @dragstart="onDragCustomBlock($event, bt.id)"
              @dragend="onDragEnd"
              @click="onCustomBlockClick(bt.id)"
            >
              <span class="cp-preset-card__icon">★</span>
              <div class="cp-preset-card__info">
                <div class="cp-preset-card__name">{{ bt.name }}</div>
                <div v-if="bt.description" class="cp-preset-card__desc">{{ bt.description }}</div>
              </div>
              <button
                type="button"
                class="cp-custom-blk-del"
                title="删除此自定义模块"
                @click.stop="deleteTemplate(bt.id)"
              >
                ×
              </button>
            </div>
          </div>
          <div v-else class="cp-palette-empty">
            右击画布任意模块选择「存为我的模板」，即可在此拖拽复用
          </div>
        </div>
      </aside>

      <!-- 中栏：自适应缩放画布 -->
      <main
        ref="canvasWrapRef"
        class="cp-vpb__canvas-wrap"
        @click.self="onCanvasBlankClick"
        @contextmenu.prevent="openSlotContext({ parentId: null, slotIndex: 0, index: doc.blocks.length }, $event.clientX, $event.clientY)"
        @dragover.prevent="onRootWrapDragOver"
        @drop.prevent="onRootWrapDrop"
      >
        <div class="cp-vpb__scale-outer" :style="scaleOuterStyle" @click.self="onCanvasBlankClick">
          <div
            ref="stageRef"
            class="cp-vpb__canvas-stage"
            :class="`cp-vpb__canvas-stage--${viewport}`"
            :style="stageTransformStyle"
            @click.self="onCanvasBlankClick"
          >
            <div
              class="cp-pb-page cp-vpb__canvas-page"
              :class="viewportClass"
              :style="{
                backgroundColor: doc.theme.bgColor || '#ffffff',
                '--cp-pb-max': doc.theme.maxWidth || '1120px',
              }"
            >
              <CanvasBlockList
                :blocks="doc.blocks"
                :parent-id="null"
                :slot-index="0"
                :selected-id="selectedId"
                :inline-edit-id="inlineEditId"
                :active-drop-target="activeDropTarget"
                @select="onSelectBlock"
                @start-inline="onStartInline"
                @stop-inline="inlineEditId = null"
                @inline-update="onInlineUpdate"
                @drop-at="onDropAtTarget"
                @drag-over-target="activeDropTarget = $event"
                @start-drag-existing="onDragExisting"
                @end-drag="onDragEnd"
                @move-sibling="onMoveSibling"
                @duplicate="onDuplicateBlock"
                @remove="onRemoveBlock"
                @context-block="openBlockContext"
                @context-slot="openSlotContext"
              />
            </div>
          </div>
        </div>
      </main>

      <!-- 右栏：属性样式面板 -->
      <div v-show="showInspector" class="cp-vpb__inspector-col">
        <BlockInspector
          v-model:tab="inspectorTab"
          :block="selectedBlock"
          :theme="doc.theme"
          @update:block="onUpdateBlock"
          @update:theme="onUpdateTheme"
          @deselect="selectedId = null"
        />
      </div>
    </div>

    <!-- 全局鼠标右键上下文菜单 -->
    <Teleport to="body">
      <div
        v-if="ctxMenu.open"
        class="cp-ctx-menu"
        :style="{ left: `${ctxMenu.x}px`, top: `${ctxMenu.y}px` }"
        @click.stop
        @contextmenu.prevent.stop
      >
        <template v-if="ctxMenu.kind === 'block' && ctxTargetBlock">
          <div class="cp-ctx-menu__header">{{ blockLabelOf(ctxTargetBlock.type) }}</div>
          <button
            v-if="canInlineEditType(ctxTargetBlock.type)"
            type="button"
            class="cp-ctx-item"
            data-ctx="inline-edit"
            @click="runCtx('inline-edit')"
          >
            画布内直接改字
          </button>
          <button type="button" class="cp-ctx-item" data-ctx="edit-content" @click="runCtx('edit-content')">在右侧编辑内容</button>
          <button type="button" class="cp-ctx-item" data-ctx="edit-style" @click="runCtx('edit-style')">编辑外观样式</button>
          <div class="cp-ctx-sep" />
          <button type="button" class="cp-ctx-item" data-ctx="copy" @click="runCtx('copy')">复制模块</button>
          <button v-if="copiedBlock" type="button" class="cp-ctx-item" data-ctx="paste-after" @click="runCtx('paste-after')">粘贴到下方</button>
          <button v-if="copiedStyle" type="button" class="cp-ctx-item" data-ctx="paste-style" @click="runCtx('paste-style')">粘贴样式</button>
          <button type="button" class="cp-ctx-item" data-ctx="duplicate" @click="runCtx('duplicate')">克隆一份</button>
          <button type="button" class="cp-ctx-item" data-ctx="save-template" @click="runCtx('save-template')">存为我的模板</button>
          <div class="cp-ctx-sep" />
          <button type="button" class="cp-ctx-item" data-ctx="move-up" @click="runCtx('move-up')">上移一位</button>
          <button type="button" class="cp-ctx-item" data-ctx="move-down" @click="runCtx('move-down')">下移一位</button>
          <button type="button" class="cp-ctx-item" data-ctx="wrap-cols" @click="runCtx('wrap-cols')">放入两栏分栏</button>
          <button type="button" class="cp-ctx-item" data-ctx="reset-style" @click="runCtx('reset-style')">重置本模块样式</button>
          <div class="cp-ctx-sep" />
          <button type="button" class="cp-ctx-item danger" data-ctx="delete" @click="runCtx('delete')">删除模块</button>
        </template>

        <template v-else-if="ctxMenu.kind === 'slot' && ctxMenu.slotTarget">
          <div class="cp-ctx-menu__header">快捷插入到此处</div>
          <button v-if="copiedBlock" type="button" class="cp-ctx-item" data-ctx="paste-slot" @click="runCtx('paste-slot')">粘贴已复制模块</button>
          <button type="button" class="cp-ctx-item" data-ctx="ins-heading" @click="runCtx('ins-heading')">+ 插入标题</button>
          <button type="button" class="cp-ctx-item" data-ctx="ins-paragraph" @click="runCtx('ins-paragraph')">+ 插入段落文字</button>
          <button type="button" class="cp-ctx-item" data-ctx="ins-image" @click="runCtx('ins-image')">+ 插入图片</button>
          <button type="button" class="cp-ctx-item" data-ctx="ins-button" @click="runCtx('ins-button')">+ 插入按钮</button>
          <button type="button" class="cp-ctx-item" data-ctx="ins-link" @click="runCtx('ins-link')">+ 插入文字链接</button>
          <button type="button" class="cp-ctx-item" data-ctx="ins-columns" @click="runCtx('ins-columns')">+ 插入多列分栏</button>
          <button type="button" class="cp-ctx-item" data-ctx="ins-container" @click="runCtx('ins-container')">+ 插入自由容器</button>
          <div class="cp-ctx-sep" />
          <button type="button" class="cp-ctx-item" data-ctx="page-settings" @click="runCtx('page-settings')">页面整体设置</button>
        </template>
      </div>
    </Teleport>

    <!-- 保存自定义模板弹窗 -->
    <el-dialog
      v-model="saveTplDialog.open"
      :title="saveTplDialog.scope === 'page' ? '保存当前整页为自定义模板' : '保存当前模块为我的模板'"
      width="440px"
      append-to-body
    >
      <el-form label-position="top">
        <el-form-item label="模板名称" required>
          <el-input v-model="saveTplDialog.name" placeholder="例如：专题活动标准版 / 讲师介绍卡片" maxlength="60" />
        </el-form-item>
        <el-form-item label="备注说明（可选）">
          <el-input v-model="saveTplDialog.description" placeholder="简述用途，方便日后查找" maxlength="160" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="saveTplDialog.open = false">取消</el-button>
        <el-button type="primary" :loading="saveTplDialog.saving" @click="submitSaveTemplate">保存模板</el-button>
      </template>
    </el-dialog>

    <!-- 管理自定义模板弹窗 -->
    <el-dialog v-model="manageTplOpen" title="管理我的自定义模板" width="580px" append-to-body>
      <el-table v-if="customTemplates.length" :data="customTemplates" size="small" stripe>
        <el-table-column label="名称" prop="name" min-width="160" />
        <el-table-column label="类型" width="100">
          <template #default="{ row }">
            <el-tag size="small" :type="row.scope === 'page' ? 'primary' : 'success'">
              {{ row.scope === 'page' ? '整页模板' : '自定义模块' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="140" align="right">
          <template #default="{ row }">
            <el-button v-if="row.scope === 'page'" link type="primary" size="small" @click="applyCustomPageTemplate(row.id)">
              套用
            </el-button>
            <el-button link type="danger" size="small" @click="deleteTemplate(row.id)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-else description="暂无自定义模板" />
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ElMessage } from 'element-plus'
import {
  BLOCK_CATALOG,
  COMPOSITE_PRESETS,
  PAGE_TEMPLATES,
  createBlock,
  createCompositePresetNode,
  createEmptyLayout,
  normalizeLayoutDoc,
  type PageBlock,
  type PageBlockStyle,
  type PageBlockType,
  type PageLayoutDoc,
  type PageLayoutTheme,
  type PresetKey,
} from '~/components/page-blocks/types'
import {
  cloneNodeWithNewIds,
  countNodes,
  duplicateNodeById,
  findNodeById,
  insertNodeAtTarget,
  locateNode,
  moveNodeSibling,
  moveNodeToTarget,
  removeNodeById,
  updateNodeById,
  wrapNodeInColumns,
  type DropTarget,
} from '~/components/page-blocks/tree'
import CanvasBlockList from './CanvasBlockList.vue'
import BlockInspector from './BlockInspector.vue'

interface CustomTemplate {
  id: string
  name: string
  description?: string
  scope: 'page' | 'block'
  doc?: PageLayoutDoc
  block?: PageBlock
  created_at?: string
}

const props = withDefaults(
  defineProps<{
    modelValue: PageLayoutDoc | null | undefined
    fullscreen?: boolean
  }>(),
  { fullscreen: false },
)
const emit = defineEmits<{ 'update:modelValue': [value: PageLayoutDoc] }>()

const { api } = useAuth()

const doc = ref<PageLayoutDoc>(normalizeLayoutDoc(props.modelValue))
const selectedId = ref<string | null>(doc.value.blocks[0]?.id || null)

function highlightBlocks(blockIds: string[], terms: string[] = []) {
  const root = stageRef.value
  if (!root) return
  root.querySelectorAll('.cp-icp-flagged').forEach((el) => el.classList.remove('cp-icp-flagged'))
  const idSet = new Set((blockIds || []).filter(Boolean))
  const lowerTerms = (terms || []).map((t) => t.toLowerCase()).filter(Boolean)
  let firstEl: HTMLElement | null = null
  root.querySelectorAll<HTMLElement>('[data-block-id]').forEach((el) => {
    const bid = el.getAttribute('data-block-id') || ''
    const txt = (el.textContent || '').toLowerCase()
    const hit = (bid && idSet.has(bid)) || lowerTerms.some((t) => txt.includes(t))
    if (hit) {
      el.classList.add('cp-icp-flagged')
      if (!firstEl) firstEl = el
    }
  })
  if (firstEl) (firstEl as HTMLElement).scrollIntoView({ behavior: 'smooth', block: 'center' })
}

function clearBlockHighlights() {
  stageRef.value?.querySelectorAll('.cp-icp-flagged').forEach((el) => el.classList.remove('cp-icp-flagged'))
}

function selectAndFocusBlock(blockId?: string, term?: string) {
  let targetId = blockId || ''
  const root = stageRef.value
  if (!targetId && term && root) {
    const kw = term.toLowerCase()
    const found = Array.from(root.querySelectorAll<HTMLElement>('[data-block-id]')).find((el) =>
      (el.textContent || '').toLowerCase().includes(kw),
    )
    if (found) targetId = found.getAttribute('data-block-id') || ''
  }
  if (targetId) {
    selectedId.value = targetId
    showInspector.value = true
    inspectorTab.value = 'content'
    nextTick(() => {
      const el = root?.querySelector<HTMLElement>(`[data-block-id="${CSS.escape(targetId)}"]`)
      el?.scrollIntoView({ behavior: 'smooth', block: 'center' })
    })
  }
}

defineExpose({
  highlightBlocks,
  clearBlockHighlights,
  selectAndFocusBlock,
})
const inlineEditId = ref<string | null>(null)
const inspectorTab = ref<'content' | 'style'>('content')
const viewport = ref<'desktop' | 'tablet' | 'mobile'>('desktop')
const zoomMode = ref<'fit' | number>('fit')
const showPalette = ref(true)
const showInspector = ref(true)

// 容器与缩放尺寸测量
const canvasWrapRef = ref<HTMLElement | null>(null)
const stageRef = ref<HTMLElement | null>(null)
const wrapWidth = ref(1260)
const stageHeight = ref(640)
let wrapRO: ResizeObserver | null = null
let stageRO: ResizeObserver | null = null

const logicalWidth = computed(() => {
  if (viewport.value === 'mobile') return 390
  if (viewport.value === 'tablet') return 768
  return 1200
})

const fitScale = computed(() => {
  const avail = Math.max(320, wrapWidth.value - 40)
  return Math.min(1, Math.max(0.35, Math.floor((avail / logicalWidth.value) * 100) / 100))
})

const effectiveScale = computed(() => (zoomMode.value === 'fit' ? fitScale.value : Number(zoomMode.value || 1)))

const scaleOuterStyle = computed(() => ({
  width: `${Math.round(logicalWidth.value * effectiveScale.value)}px`,
  height: stageHeight.value > 0 ? `${Math.round(stageHeight.value * effectiveScale.value)}px` : 'auto',
}))

const stageTransformStyle = computed(() => ({
  width: `${logicalWidth.value}px`,
  transform: effectiveScale.value < 0.999 ? `scale(${effectiveScale.value})` : undefined,
  transformOrigin: 'top left',
}))

// 自定义模板列表（从后端 ops.settings 持久加载）
const customTemplates = ref<CustomTemplate[]>([])
const customPageTemplates = computed(() => customTemplates.value.filter((t) => t.scope === 'page'))
const customBlockTemplates = computed(() => customTemplates.value.filter((t) => t.scope === 'block'))
const manageTplOpen = ref(false)
const saveTplDialog = reactive<{
  open: boolean
  scope: 'page' | 'block'
  name: string
  description: string
  blockTarget: PageBlock | null
  saving: boolean
}>({
  open: false,
  scope: 'page',
  name: '',
  description: '',
  blockTarget: null,
  saving: false,
})

const activeDropTarget = ref<DropTarget | null>(null)
const dragState = ref<
  | { kind: 'palette'; type: PageBlockType }
  | { kind: 'preset'; key: PresetKey }
  | { kind: 'custom-block'; id: string }
  | { kind: 'existing'; id: string }
  | null
>(null)
let lastDragEndAt = 0

const copiedBlock = ref<PageBlock | null>(null)
const copiedStyle = ref<PageBlockStyle | null>(null)

const ctxMenu = reactive<{
  open: boolean
  kind: 'block' | 'slot'
  x: number
  y: number
  blockId: string | null
  slotTarget: DropTarget | null
}>({
  open: false,
  kind: 'block',
  x: 0,
  y: 0,
  blockId: null,
  slotTarget: null,
})

const history = ref<string[]>([JSON.stringify(doc.value)])
const historyIdx = ref(0)
let syncingFromProp = false

watch(
  () => props.modelValue,
  (val) => {
    const serialized = JSON.stringify(normalizeLayoutDoc(val))
    if (serialized === JSON.stringify(doc.value)) return
    syncingFromProp = true
    doc.value = JSON.parse(serialized)
    history.value = [serialized]
    historyIdx.value = 0
    if (selectedId.value && !findNodeById(doc.value.blocks, selectedId.value)) {
      selectedId.value = doc.value.blocks[0]?.id || null
    }
    if (inlineEditId.value && !findNodeById(doc.value.blocks, inlineEditId.value)) {
      inlineEditId.value = null
    }
    syncingFromProp = false
  },
  { deep: true },
)

async function loadCustomTemplates() {
  try {
    const res = await api<{ items: CustomTemplate[] }>('/admin/page-templates')
    customTemplates.value = Array.isArray(res.items) ? res.items : []
  } catch {
    /* ignore transient load error */
  }
}

onMounted(() => {
  window.addEventListener('keydown', onGlobalKeyDown)
  window.addEventListener('click', closeContextMenu)
  void loadCustomTemplates()

  if (typeof ResizeObserver !== 'undefined') {
    if (canvasWrapRef.value) {
      wrapWidth.value = canvasWrapRef.value.clientWidth || 1260
      wrapRO = new ResizeObserver((entries) => {
        for (const entry of entries) {
          wrapWidth.value = entry.contentRect.width || canvasWrapRef.value?.clientWidth || 1260
        }
      })
      wrapRO.observe(canvasWrapRef.value)
    }
    if (stageRef.value) {
      stageHeight.value = stageRef.value.offsetHeight || 640
      stageRO = new ResizeObserver((entries) => {
        for (const entry of entries) {
          stageHeight.value = stageRef.value?.offsetHeight || entry.contentRect.height || 640
        }
      })
      stageRO.observe(stageRef.value)
    }
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeyDown)
  window.removeEventListener('click', closeContextMenu)
  wrapRO?.disconnect()
  stageRO?.disconnect()
})

function onGlobalKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    if (ctxMenu.open) closeContextMenu()
    if (inlineEditId.value) inlineEditId.value = null
  }
}

function commitDoc(next: PageLayoutDoc) {
  doc.value = next
  if (!syncingFromProp) {
    const snap = JSON.stringify(next)
    if (snap !== history.value[historyIdx.value]) {
      const sliced = history.value.slice(0, historyIdx.value + 1)
      sliced.push(snap)
      if (sliced.length > 35) sliced.shift()
      history.value = sliced
      historyIdx.value = sliced.length - 1
    }
  }
  emit('update:modelValue', JSON.parse(JSON.stringify(next)))
}

function undo() {
  if (historyIdx.value <= 0) return
  inlineEditId.value = null
  historyIdx.value -= 1
  const restored = JSON.parse(history.value[historyIdx.value]) as PageLayoutDoc
  doc.value = restored
  emit('update:modelValue', JSON.parse(JSON.stringify(restored)))
}

function redo() {
  if (historyIdx.value >= history.value.length - 1) return
  inlineEditId.value = null
  historyIdx.value += 1
  const restored = JSON.parse(history.value[historyIdx.value]) as PageLayoutDoc
  doc.value = restored
  emit('update:modelValue', JSON.parse(JSON.stringify(restored)))
}

const { nodes: editorNodes, ensureLoaded: ensureEditorRegistry } = useEditorRegistry()
onMounted(() => {
  void ensureEditorRegistry()
})
const pluginCatalogItems = computed(() => Object.values(editorNodes.value || {}))

const groupedCatalog = computed(() => {
  const order: Array<'基础元素' | '自由布局'> = ['基础元素', '自由布局']
  return order.map((name) => ({
    name,
    items: BLOCK_CATALOG.filter((item) => item.category === name),
  }))
})

const totalNodes = computed(() => countNodes(doc.value.blocks))
const selectedBlock = computed(() => findNodeById(doc.value.blocks, selectedId.value))
const ctxTargetBlock = computed(() => findNodeById(doc.value.blocks, ctxMenu.blockId))

const viewportClass = computed(() => {
  if (viewport.value === 'mobile') return 'cp-pb-page--mobile'
  if (viewport.value === 'tablet') return 'cp-pb-page--tablet'
  return ''
})

const bodyGridStyle = computed(() => {
  const cols: string[] = []
  if (showPalette.value) cols.push('240px')
  cols.push('minmax(0, 1fr)')
  if (showInspector.value) cols.push('316px')
  return { gridTemplateColumns: cols.join(' ') }
})

const INLINE_TYPES = new Set<PageBlockType>(['heading', 'paragraph', 'richtext', 'button', 'link', 'hero', 'cta', 'split'])
function canInlineEditType(t: PageBlockType): boolean {
  return INLINE_TYPES.has(t)
}

function blockLabelOf(type: PageBlockType): string {
  return BLOCK_CATALOG.find((c) => c.type === type)?.label || type
}

function onRootClick() {
  closeContextMenu()
}

function onCanvasBlankClick() {
  inlineEditId.value = null
  selectedId.value = null
}

function onSelectBlock(id: string) {
  selectedId.value = id
  showInspector.value = true
  closeContextMenu()
}

function onStartInline(id: string) {
  selectedId.value = id
  inlineEditId.value = id
  closeContextMenu()
}

function onInlineUpdate(updated: PageBlock) {
  const blocks = updateNodeById(doc.value.blocks, updated)
  commitDoc({ ...doc.value, blocks })
}

function buildTargetForSelection(): DropTarget {
  const sel = selectedBlock.value
  if (sel?.type === 'container') {
    return { parentId: sel.id, slotIndex: 0, index: (sel.children || []).length }
  }
  if (sel?.type === 'columns') {
    return { parentId: sel.id, slotIndex: 0, index: (sel.slots?.[0] || []).length }
  }
  return { parentId: null, slotIndex: 0, index: doc.value.blocks.length }
}

function onPaletteClick(type: PageBlockType) {
  if (Date.now() - lastDragEndAt < 250) return
  inlineEditId.value = null
  const node = createBlock(type)
  const target = buildTargetForSelection()
  const blocks = insertNodeAtTarget(doc.value.blocks, target, node)
  selectedId.value = node.id
  commitDoc({ ...doc.value, blocks })
}

function onPluginPaletteClick(reg: { tag: string; defaultAttrs?: () => Record<string, string> }) {
  if (Date.now() - lastDragEndAt < 250) return
  inlineEditId.value = null
  const node = createBlock('plugin_node')
  const attrs = reg.defaultAttrs ? { ...reg.defaultAttrs() } : {}
  node.data = { tag: reg.tag, attrs, caption: attrs.des || '' }
  const target = buildTargetForSelection()
  const blocks = insertNodeAtTarget(doc.value.blocks, target, node)
  selectedId.value = node.id
  commitDoc({ ...doc.value, blocks })
}

function onPresetClick(key: PresetKey) {
  if (Date.now() - lastDragEndAt < 250) return
  inlineEditId.value = null
  const node = createCompositePresetNode(key)
  const blocks = insertNodeAtTarget(doc.value.blocks, { parentId: null, slotIndex: 0, index: doc.value.blocks.length }, node)
  selectedId.value = node.id
  commitDoc({ ...doc.value, blocks })
}

function cloneCustomBlockById(id: string): PageBlock | null {
  const found = customBlockTemplates.value.find((t) => t.id === id)
  if (!found?.block) return null
  const normalized = normalizeLayoutDoc({ version: 1, blocks: [found.block] }).blocks[0]
  return normalized ? cloneNodeWithNewIds(normalized) : null
}

function onCustomBlockClick(id: string) {
  if (Date.now() - lastDragEndAt < 250) return
  inlineEditId.value = null
  const node = cloneCustomBlockById(id)
  if (!node) return
  const target = buildTargetForSelection()
  const blocks = insertNodeAtTarget(doc.value.blocks, target, node)
  selectedId.value = node.id
  commitDoc({ ...doc.value, blocks })
}

function onUpdateBlock(updated: PageBlock) {
  const blocks = updateNodeById(doc.value.blocks, updated)
  commitDoc({ ...doc.value, blocks })
}

function onUpdateTheme(theme: PageLayoutTheme) {
  commitDoc({ ...doc.value, theme })
}

function onMoveSibling(id: string, delta: -1 | 1) {
  const blocks = moveNodeSibling(doc.value.blocks, id, delta)
  commitDoc({ ...doc.value, blocks })
}

function onDuplicateBlock(id: string) {
  const res = duplicateNodeById(doc.value.blocks, id)
  if (res.clonedId) {
    selectedId.value = res.clonedId
    commitDoc({ ...doc.value, blocks: res.blocks })
  }
}

function onRemoveBlock(id: string) {
  if (inlineEditId.value === id) inlineEditId.value = null
  const res = removeNodeById(doc.value.blocks, id)
  if (!res.removed) return
  if (selectedId.value === id || !findNodeById(res.blocks, selectedId.value)) {
    selectedId.value = res.blocks[0]?.id || null
  }
  commitDoc({ ...doc.value, blocks: res.blocks })
}

function clearAll() {
  inlineEditId.value = null
  selectedId.value = null
  commitDoc({ ...createEmptyLayout(), theme: { ...doc.value.theme } })
}

function onTemplateCommand(cmd: string) {
  if (cmd === '__manage__') {
    manageTplOpen.value = true
    return
  }
  if (cmd.startsWith('builtin:')) {
    applyTemplate(cmd.slice(8))
    return
  }
  if (cmd.startsWith('custom:')) {
    applyCustomPageTemplate(cmd.slice(7))
  }
}

function applyTemplate(key: string) {
  const tpl = PAGE_TEMPLATES.find((t) => t.key === key)
  if (!tpl) return
  inlineEditId.value = null
  const built = tpl.build()
  selectedId.value = built.blocks[0]?.id || null
  commitDoc(built)
}

function applyCustomPageTemplate(id: string) {
  const tpl = customPageTemplates.value.find((t) => t.id === id)
  if (!tpl?.doc) return
  inlineEditId.value = null
  const norm = normalizeLayoutDoc(tpl.doc)
  norm.blocks = norm.blocks.map((b) => cloneNodeWithNewIds(b))
  selectedId.value = norm.blocks[0]?.id || null
  manageTplOpen.value = false
  commitDoc(norm)
  ElMessage.success(`已套用模板「${tpl.name}」`)
}

function openSavePageTemplate() {
  saveTplDialog.scope = 'page'
  saveTplDialog.name = ''
  saveTplDialog.description = ''
  saveTplDialog.blockTarget = null
  saveTplDialog.open = true
}

function openSaveBlockTemplate(block: PageBlock) {
  saveTplDialog.scope = 'block'
  saveTplDialog.name = blockLabelOf(block.type) + '模板'
  saveTplDialog.description = ''
  saveTplDialog.blockTarget = cloneNodeWithNewIds(block)
  saveTplDialog.open = true
}

async function submitSaveTemplate() {
  const name = saveTplDialog.name.trim()
  if (!name) return ElMessage.warning('请填写模板名称')
  saveTplDialog.saving = true
  try {
    const payload =
      saveTplDialog.scope === 'page'
        ? { name, description: saveTplDialog.description.trim(), scope: 'page', doc: doc.value }
        : { name, description: saveTplDialog.description.trim(), scope: 'block', block: saveTplDialog.blockTarget }
    const created = await api<CustomTemplate>('/admin/page-templates', {
      method: 'POST',
      body: JSON.stringify(payload),
    })
    customTemplates.value = [created, ...customTemplates.value]
    saveTplDialog.open = false
    ElMessage.success(saveTplDialog.scope === 'page' ? '整页模板已保存，可在顶部「套用页面模板」复用' : '模块模板已保存，可在左下角「我的自定义模块」拖拽复用')
  } catch (e: any) {
    ElMessage.error(e?.message || '保存模板失败')
  } finally {
    saveTplDialog.saving = false
  }
}

async function deleteTemplate(id: string) {
  try {
    await api(`/admin/page-templates/${encodeURIComponent(id)}`, { method: 'DELETE' })
    customTemplates.value = customTemplates.value.filter((t) => t.id !== id)
    ElMessage.success('模板已删除')
  } catch (e: any) {
    ElMessage.error(e?.message || '删除模板失败')
  }
}

// Drag & Drop handlers
function onDragPalette(e: DragEvent, type: PageBlockType) {
  dragState.value = { kind: 'palette', type }
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'copy'
    e.dataTransfer.setData('text/plain', `palette:${type}`)
  }
}

function onDragPreset(e: DragEvent, key: PresetKey) {
  dragState.value = { kind: 'preset', key }
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'copy'
    e.dataTransfer.setData('text/plain', `preset:${key}`)
  }
}

function onDragCustomBlock(e: DragEvent, id: string) {
  dragState.value = { kind: 'custom-block', id }
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'copy'
    e.dataTransfer.setData('text/plain', `custom-block:${id}`)
  }
}

function onDragExisting(id: string, e: DragEvent) {
  dragState.value = { kind: 'existing', id }
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', `existing:${id}`)
  }
}

function onRootWrapDragOver() {
  activeDropTarget.value = { parentId: null, slotIndex: 0, index: doc.value.blocks.length }
}

function onRootWrapDrop(e: DragEvent) {
  onDropAtTarget({ parentId: null, slotIndex: 0, index: doc.value.blocks.length }, e)
}

function onDropAtTarget(target: DropTarget, e?: DragEvent) {
  if (e && (e as any).__cpDropHandled) return
  if (e) (e as any).__cpDropHandled = true

  let state = dragState.value
  dragState.value = null
  activeDropTarget.value = null

  if (!state && e?.dataTransfer) {
    const raw = e.dataTransfer.getData('text/plain')
    if (raw.startsWith('palette:')) state = { kind: 'palette', type: raw.slice(8) as PageBlockType }
    else if (raw.startsWith('preset:')) state = { kind: 'preset', key: raw.slice(7) as PresetKey }
    else if (raw.startsWith('custom-block:')) state = { kind: 'custom-block', id: raw.slice(13) }
    else if (raw.startsWith('existing:')) state = { kind: 'existing', id: raw.slice(9) }
  }
  if (!state) return

  if (state.kind === 'palette') {
    const node = createBlock(state.type)
    const blocks = insertNodeAtTarget(doc.value.blocks, target, node)
    selectedId.value = node.id
    commitDoc({ ...doc.value, blocks })
  } else if (state.kind === 'preset') {
    const node = createCompositePresetNode(state.key)
    const blocks = insertNodeAtTarget(doc.value.blocks, target, node)
    selectedId.value = node.id
    commitDoc({ ...doc.value, blocks })
  } else if (state.kind === 'custom-block') {
    const node = cloneCustomBlockById(state.id)
    if (!node) return
    const blocks = insertNodeAtTarget(doc.value.blocks, target, node)
    selectedId.value = node.id
    commitDoc({ ...doc.value, blocks })
  } else if (state.kind === 'existing') {
    const blocks = moveNodeToTarget(doc.value.blocks, state.id, target)
    selectedId.value = state.id
    commitDoc({ ...doc.value, blocks })
  }
  lastDragEndAt = Date.now()
}

function onDragEnd() {
  lastDragEndAt = Date.now()
  dragState.value = null
  activeDropTarget.value = null
}

// Right-click Context Menu
function clampMenuXY(x: number, y: number): { x: number; y: number } {
  if (typeof window === 'undefined') return { x, y }
  return {
    x: Math.max(8, Math.min(window.innerWidth - 205, x)),
    y: Math.max(8, Math.min(window.innerHeight - 400, y)),
  }
}

function openBlockContext(block: PageBlock, clientX: number, clientY: number) {
  selectedId.value = block.id
  const pt = clampMenuXY(clientX, clientY)
  ctxMenu.kind = 'block'
  ctxMenu.blockId = block.id
  ctxMenu.slotTarget = null
  ctxMenu.x = pt.x
  ctxMenu.y = pt.y
  ctxMenu.open = true
}

function openSlotContext(target: DropTarget, clientX: number, clientY: number) {
  const pt = clampMenuXY(clientX, clientY)
  ctxMenu.kind = 'slot'
  ctxMenu.blockId = null
  ctxMenu.slotTarget = target
  ctxMenu.x = pt.x
  ctxMenu.y = pt.y
  ctxMenu.open = true
}

function closeContextMenu() {
  ctxMenu.open = false
}

function runCtx(action: string) {
  const bId = ctxMenu.blockId
  const slot = ctxMenu.slotTarget
  closeContextMenu()

  if (ctxMenu.kind === 'block' && bId) {
    const targetBlock = findNodeById(doc.value.blocks, bId)
    if (!targetBlock) return
    selectedId.value = bId
    showInspector.value = true

    switch (action) {
      case 'inline-edit':
        if (canInlineEditType(targetBlock.type)) inlineEditId.value = bId
        return
      case 'edit-content':
        inspectorTab.value = 'content'
        return
      case 'edit-style':
        inspectorTab.value = 'style'
        return
      case 'copy':
        copiedBlock.value = cloneNodeWithNewIds(targetBlock)
        copiedStyle.value = targetBlock.style ? JSON.parse(JSON.stringify(targetBlock.style)) : {}
        ElMessage.success('已复制模块与样式')
        return
      case 'paste-after':
        if (!copiedBlock.value) return
        {
          const loc = locateNode(doc.value.blocks, bId)
          if (!loc) return
          const pasted = cloneNodeWithNewIds(copiedBlock.value)
          const blocks = insertNodeAtTarget(doc.value.blocks, { ...loc, index: loc.index + 1 }, pasted)
          selectedId.value = pasted.id
          commitDoc({ ...doc.value, blocks })
        }
        return
      case 'paste-style':
        if (!copiedStyle.value) return
        onUpdateBlock({ ...targetBlock, style: JSON.parse(JSON.stringify(copiedStyle.value)) })
        ElMessage.success('已应用复制的样式')
        return
      case 'duplicate':
        onDuplicateBlock(bId)
        return
      case 'save-template':
        openSaveBlockTemplate(targetBlock)
        return
      case 'move-up':
        onMoveSibling(bId, -1)
        return
      case 'move-down':
        onMoveSibling(bId, 1)
        return
      case 'wrap-cols':
        {
          const res = wrapNodeInColumns(doc.value.blocks, bId)
          if (res.colsId) {
            selectedId.value = res.colsId
            commitDoc({ ...doc.value, blocks: res.blocks })
          } else {
            ElMessage.warning('当前嵌套层数已达上限，无法继续包裹')
          }
        }
        return
      case 'reset-style':
        onUpdateBlock({ ...targetBlock, style: {} })
        return
      case 'delete':
        onRemoveBlock(bId)
        return
    }
  }

  if (ctxMenu.kind === 'slot' && slot) {
    const insertType = (t: PageBlockType) => {
      const node = createBlock(t)
      const blocks = insertNodeAtTarget(doc.value.blocks, slot, node)
      selectedId.value = node.id
      showInspector.value = true
      commitDoc({ ...doc.value, blocks })
    }
    switch (action) {
      case 'paste-slot':
        if (!copiedBlock.value) return
        {
          const pasted = cloneNodeWithNewIds(copiedBlock.value)
          const blocks = insertNodeAtTarget(doc.value.blocks, slot, pasted)
          selectedId.value = pasted.id
          commitDoc({ ...doc.value, blocks })
        }
        return
      case 'ins-heading': return insertType('heading')
      case 'ins-paragraph': return insertType('paragraph')
      case 'ins-image': return insertType('image')
      case 'ins-button': return insertType('button')
      case 'ins-link': return insertType('link')
      case 'ins-columns': return insertType('columns')
      case 'ins-container': return insertType('container')
      case 'page-settings':
        selectedId.value = null
        showInspector.value = true
        return
    }
  }
}
</script>

<style scoped>
.cp-vpb {
  width: 100%;
  border: 1px solid #dcdfe6;
  border-radius: 10px;
  overflow: hidden;
  background: #f3f5f9;
  display: flex;
  flex-direction: column;
}
.cp-vpb--fullscreen { border: 0; border-radius: 0; height: 100%; }
.cp-vpb__panel-toggle {
  border: 1px solid #dcdfe6; background: #fff; color: #4b5565; border-radius: 6px;
  padding: 4px 9px; font-size: 12px; cursor: pointer;
}
.cp-vpb__panel-toggle.active { border-color: #c6e2ff; background: #f4f9ff; color: #1f6ec9; }
.cp-vpb__topbar {
  display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap;
  gap: 10px; padding: 8px 14px; background: #fff; border-bottom: 1px solid #e5e8ef; flex: 0 0 auto;
}
.cp-vpb__top-left,
.cp-vpb__center-tools,
.cp-vpb__top-right { display: flex; align-items: center; gap: 8px; }
.cp-vpb__count { font-size: 12px; color: #7c8598; }
.cp-vpb__viewports { display: inline-flex; background: #eff2f7; padding: 2px; border-radius: 6px; }
.cp-vpb__viewports button {
  border: 0; background: transparent; padding: 4px 9px; font-size: 12px; color: #5b6375; border-radius: 5px; cursor: pointer;
}
.cp-vpb__viewports button.active {
  background: #fff; color: #1f2533; font-weight: 600; box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06);
}
.cp-vpb__zoom-select { width: 132px; }
.cp-vpb__body { display: grid; grid-template-columns: 240px minmax(0, 1fr) 316px; height: 700px; min-height: 540px; }
.cp-vpb--fullscreen .cp-vpb__body { height: auto; flex: 1 1 0; min-height: 0; }
.cp-vpb__palette { background: #fff; border-right: 1px solid #e5e8ef; padding: 12px; overflow-y: auto; }
.cp-palette-group + .cp-palette-group { margin-top: 14px; }
.cp-palette-group__head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; }
.cp-palette-group__title { font-size: 11.5px; font-weight: 700; color: #7c8598; margin-bottom: 8px; letter-spacing: 0.04em; }
.cp-palette-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 7px; }
.cp-palette-card {
  border: 1px solid #e5e8ef; border-radius: 8px; background: #fafbfd; padding: 8px 6px;
  display: flex; flex-direction: column; align-items: center; text-align: center; gap: 3px; cursor: grab;
  transition: border-color 0.15s ease, background 0.15s ease;
}
.cp-palette-card:hover { border-color: #409eff; background: #f4f9ff; }
.cp-palette-card__icon { font-size: 15px; font-weight: 700; line-height: 1.25; color: #364152; }
.cp-palette-card__name { font-size: 12px; font-weight: 600; color: #262d3d; }
.cp-palette-card__desc { font-size: 10px; color: #8a94a6; line-height: 1.25; }

.cp-palette-presets { display: flex; flex-direction: column; gap: 7px; }
.cp-preset-card {
  border: 1px solid #e5e8ef; border-radius: 8px; background: #faf8f4; padding: 8px 10px;
  display: flex; align-items: center; gap: 8px; text-align: left; cursor: grab;
}
.cp-preset-card:hover { border-color: #c89d54; background: #fdf9f1; }
.cp-preset-card__icon { font-size: 17px; flex: 0 0 auto; color: #b58435; }
.cp-preset-card__info { flex: 1; min-width: 0; }
.cp-preset-card__name { font-size: 12px; font-weight: 600; color: #2c2520; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.cp-preset-card__desc { font-size: 10.5px; color: #7c7365; line-height: 1.3; margin-top: 2px; }
.cp-custom-blk-card { background: #f5f7ff; border-color: #dbe3f9; }
.cp-custom-blk-card:hover { border-color: #7c5cff; background: #eef2ff; }
.cp-custom-blk-del {
  border: 0; background: transparent; color: #94a3b8; font-size: 16px; line-height: 1; cursor: pointer; padding: 2px 4px;
}
.cp-custom-blk-del:hover { color: #ef4444; }
.cp-palette-empty {
  border: 1px dashed #dcdfe6; border-radius: 8px; padding: 10px; font-size: 11px; color: #8a94a6; line-height: 1.5; background: #fafbfd;
}

.cp-vpb__canvas-wrap {
  padding: 18px;
  overflow: auto;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  background: #eaeef5;
}
.cp-vpb__scale-outer {
  position: relative;
  margin: 0 auto;
  flex: 0 0 auto;
  transition: width 0.16s ease;
}
.cp-vpb__canvas-stage {
  position: relative;
  transition: transform 0.16s ease, width 0.16s ease;
}
.cp-vpb__canvas-stage--tablet .cp-vpb__canvas-page {
  border-radius: 14px; box-shadow: 0 8px 30px rgba(20, 26, 38, 0.14);
}
.cp-vpb__canvas-stage--mobile .cp-vpb__canvas-page {
  border-radius: 22px; border: 6px solid #2b3140; box-shadow: 0 12px 34px rgba(20, 26, 38, 0.2);
}
.cp-vpb__canvas-page {
  min-height: 580px; border-radius: 10px; padding: 22px;
  box-shadow: 0 4px 20px rgba(20, 26, 38, 0.08); border: 1px solid #e6e9f0;
}
.cp-vpb__inspector-col { height: 100%; overflow: hidden; }
.cp-tpl-group-hd { font-size: 11px !important; font-weight: 700 !important; color: #7c8598 !important; }
:deep(.cp-icp-flagged) {
  outline: 2.5px dashed #ef4444 !important;
  outline-offset: 2px;
  background-color: rgba(254, 240, 138, 0.25) !important;
}
</style>

<style>
.cp-ctx-menu {
  position: fixed; z-index: 9999; min-width: 188px; background: #1f2430; color: #f1f5f9;
  border: 1px solid #333c4d; border-radius: 10px; padding: 6px;
  box-shadow: 0 12px 36px rgba(10, 14, 22, 0.42); display: flex; flex-direction: column; gap: 2px;
}
.cp-ctx-menu__header {
  padding: 5px 10px 6px; font-size: 11px; font-weight: 700; color: #94a3b8;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08); margin-bottom: 2px;
}
.cp-ctx-item {
  border: 0; background: transparent; color: #e2e8f0; text-align: left;
  padding: 6px 10px; border-radius: 6px; font-size: 12.5px; cursor: pointer;
}
.cp-ctx-item:hover { background: #334155; color: #ffffff; }
.cp-ctx-item.danger { color: #fca5a5; }
.cp-ctx-item.danger:hover { background: #7f1d1d; color: #fff; }
.cp-ctx-sep { height: 1px; background: rgba(255, 255, 255, 0.09); margin: 3px 4px; }
</style>
