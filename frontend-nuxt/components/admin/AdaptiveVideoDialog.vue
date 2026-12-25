<script setup lang="ts">
// 多比例自适应视频插入弹窗：支持横屏 (16:9)、竖屏 (9:16)、方形/平板 (1:1 / 4:3) 三档可选视频与封面，
// 至少填写 1 个视频源，输出无 <source> 子节点的标准 <video preload="none" src="..." data-src-...> 标签。
import type { MediaItem } from '~/types'

export interface AdaptiveVideoPayload {
  src: string
  poster: string
  srcLandscape: string
  srcPortrait: string
  srcSquare: string
  posterLandscape: string
  posterPortrait: string
  posterSquare: string
}

const props = withDefaults(defineProps<{
  modelValue: boolean
  mode?: 'insert' | 'edit'
  initial?: Partial<AdaptiveVideoPayload> | null
}>(), {
  mode: 'insert',
  initial: null,
})
const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  insert: [payload: AdaptiveVideoPayload]
}>()

const { push } = useToast()

const open = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const dialogTitle = computed(() => (props.mode === 'edit' ? '编辑 / 替换视频' : '插入多比例自适应视频'))
const submitLabel = computed(() => (props.mode === 'edit' ? '保存修改' : '插入视频'))

const form = reactive({
  srcLandscape: '',
  srcPortrait: '',
  srcSquare: '',
  posterLandscape: '',
  posterPortrait: '',
  posterSquare: '',
})

watch(
  [() => props.modelValue, () => props.initial],
  ([isOpen]) => {
    if (!isOpen) return
    if (props.mode === 'edit' && props.initial) {
      const init = props.initial
      const hasAnyAdaptive = !!(init.srcLandscape || init.srcPortrait || init.srcSquare)
      form.srcLandscape = hasAnyAdaptive ? (init.srcLandscape || '') : (init.src || '')
      form.srcPortrait = init.srcPortrait || ''
      form.srcSquare = init.srcSquare || ''
      const hasAnyAdaptivePoster = !!(init.posterLandscape || init.posterPortrait || init.posterSquare)
      form.posterLandscape = hasAnyAdaptivePoster ? (init.posterLandscape || '') : (init.poster || '')
      form.posterPortrait = init.posterPortrait || ''
      form.posterSquare = init.posterSquare || ''
    } else {
      reset()
    }
  },
)

type SlotKey = keyof typeof form
const pickerSlot = ref<SlotKey | ''>('')
const pickerOpen = computed({
  get: () => !!pickerSlot.value,
  set: (v: boolean) => {
    if (!v) pickerSlot.value = ''
  },
})
const pickerAccept = computed<'image' | 'video'>(() =>
  pickerSlot.value.startsWith('poster') ? 'image' : 'video',
)
const pickerTitle = computed(() => {
  switch (pickerSlot.value) {
    case 'srcLandscape': return '选择横屏视频 (16:9)'
    case 'srcPortrait': return '选择竖屏视频 (9:16)'
    case 'srcSquare': return '选择方形/平板视频 (1:1 / 4:3)'
    case 'posterLandscape': return '选择横屏封面图'
    case 'posterPortrait': return '选择竖屏封面图'
    case 'posterSquare': return '选择方形/平板封面图'
    default: return '媒体库'
  }
})

const openSlotPicker = (slot: SlotKey) => {
  pickerSlot.value = slot
}
const onPick = (m: MediaItem) => {
  if (!pickerSlot.value) return
  if (pickerAccept.value === 'image' && !m.mime.startsWith('image/')) {
    push('请选择图片文件', false)
    return
  }
  if (pickerAccept.value === 'video' && !m.mime.startsWith('video/')) {
    push('请选择视频文件', false)
    return
  }
  form[pickerSlot.value] = m.url
  pickerSlot.value = ''
}

const reset = () => {
  form.srcLandscape = ''
  form.srcPortrait = ''
  form.srcSquare = ''
  form.posterLandscape = ''
  form.posterPortrait = ''
  form.posterSquare = ''
}

const hasAnyVideo = computed(() =>
  !!(form.srcLandscape.trim() || form.srcPortrait.trim() || form.srcSquare.trim()),
)

const submit = () => {
  const l = form.srcLandscape.trim()
  const p = form.srcPortrait.trim()
  const s = form.srcSquare.trim()
  if (!l && !p && !s) {
    push('请至少填写或选择一个视频源', false)
    return
  }
  const fallbackSrc = l || s || p
  const pl = form.posterLandscape.trim()
  const pp = form.posterPortrait.trim()
  const ps = form.posterSquare.trim()
  const fallbackPoster = pl || ps || pp
  emit('insert', {
    src: fallbackSrc,
    poster: fallbackPoster,
    srcLandscape: l,
    srcPortrait: p,
    srcSquare: s,
    posterLandscape: pl,
    posterPortrait: pp,
    posterSquare: ps,
  })
  reset()
  open.value = false
}

const slots: Array<{
  title: string
  hint: string
  srcKey: 'srcLandscape' | 'srcPortrait' | 'srcSquare'
  posterKey: 'posterLandscape' | 'posterPortrait' | 'posterSquare'
}> = [
  { title: '横屏 (16:9)', hint: '桌面端宽屏默认优先', srcKey: 'srcLandscape', posterKey: 'posterLandscape' },
  { title: '竖屏 (9:16)', hint: '手机竖屏自动优先', srcKey: 'srcPortrait', posterKey: 'posterPortrait' },
  { title: '方形 / 平板 (1:1 / 4:3)', hint: '平板或近方形窗口自动优先', srcKey: 'srcSquare', posterKey: 'posterSquare' },
]
</script>

<template>
  <el-dialog v-model="open" :title="dialogTitle" width="min(760px, calc(100vw - 32px))" top="8vh" append-to-body>
    <p class="muted" style="font-size: 12.5px; margin: 0 0 14px; line-height: 1.6">
      至少提供一个视频源。播放器会按屏幕比例自动选择最佳版本并回退（默认回退顺序：横屏 → 方形 → 竖屏）。
      未填写比例的封面图也会自动回退。
    </p>

    <div class="av-list">
      <div v-for="slot in slots" :key="slot.srcKey" class="av-card">
        <div class="av-head">
          <strong>{{ slot.title }}</strong>
          <span class="muted" style="font-size: 12px">{{ slot.hint }}</span>
        </div>
        <div class="av-row">
          <el-input v-model="form[slot.srcKey]" placeholder="视频 URL（可选，支持媒体库选择）" clearable size="small" />
          <el-button size="small" @click="openSlotPicker(slot.srcKey)">选视频</el-button>
        </div>
        <div class="av-row">
          <el-input v-model="form[slot.posterKey]" placeholder="封面图 URL（可选）" clearable size="small" />
          <el-button size="small" @click="openSlotPicker(slot.posterKey)">选封面</el-button>
        </div>
      </div>
    </div>

    <template #footer>
      <el-button @click="open = false">取消</el-button>
      <el-button type="primary" :disabled="!hasAnyVideo" @click="submit">{{ submitLabel }}</el-button>
    </template>

    <el-dialog
      v-model="pickerOpen"
      :title="pickerTitle"
      width="min(70vw, calc(100vw - 32px))"
      top="10vh"
      class="post-media-dialog"
      append-to-body
    >
      <div class="media-slot">
        <MediaLibrary mode="pick" :accept="pickerAccept" :page-size="21" @pick="onPick" />
      </div>
    </el-dialog>
  </el-dialog>
</template>

<style scoped>
.av-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.av-card {
  padding: 12px 14px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 10px;
  background: var(--el-fill-color-blank);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.av-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}
.av-row {
  display: flex;
  gap: 8px;
  align-items: center;
}
.media-slot {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
</style>
