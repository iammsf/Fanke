<template>
  <figure class="cp-pb-image" :class="[`width-${widthMode}`, `align-${align}`]">
    <a
      v-if="hasLink && block.data?.src"
      :href="editable ? undefined : safeHref(block.data?.href)"
      :target="!editable && block.data?.newTab ? '_blank' : undefined"
      :rel="!editable && block.data?.newTab ? 'noopener noreferrer' : undefined"
      class="cp-pb-image__link"
      @click="editable && $event.preventDefault()"
    >
      <img
        :src="block.data.src"
        :alt="block.data?.alt || ''"
        :style="imgStyle"
        :class="{ 'has-shadow': block.data?.shadow !== false }"
        loading="lazy"
      />
    </a>
    <img
      v-else-if="block.data?.src"
      :src="block.data.src"
      :alt="block.data?.alt || ''"
      :style="imgStyle"
      :class="{ 'has-shadow': block.data?.shadow !== false }"
      loading="lazy"
    />
    <div v-else class="cp-pb-image__placeholder">暂未选择图片，可在右侧属性栏上传或从媒体库选择</div>
    <div
      v-if="editingCap"
      class="cp-pb-image__cap-editor"
      draggable="false"
      @click.stop
      @mousedown.stop
      @dragstart.prevent.stop
    >
      <input
        ref="capInputRef"
        v-model="draftCap"
        type="text"
        draggable="false"
        class="cp-pb-image__cap-input"
        placeholder="输入图片描述，回车完成"
        @input="emitCap(draftCap)"
        @mousedown.stop
        @dragstart.prevent.stop
        @keydown.enter.prevent="finishCap"
        @keydown.esc.prevent="cancelCap"
      />
    </div>
    <figcaption
      v-else-if="block.data?.caption"
      class="cp-pb-image__caption"
      :class="{ 'is-editable': editable }"
      :title="editable ? '双击编辑图片描述' : undefined"
    >
      {{ block.data.caption }}
    </figcaption>
    <figcaption
      v-else-if="editable && block.data?.src"
      class="cp-pb-image__caption cp-pb-image__caption--hint"
    >
      双击添加图片描述
    </figcaption>
  </figure>
</template>

<script setup lang="ts">
import type { PageBlock } from './types'

const props = defineProps<{ block: PageBlock; editable?: boolean; inlineActive?: boolean }>()
const emit = defineEmits<{
  'inline-change': [nextData: Record<string, any>]
  'inline-done': []
}>()
const widthMode = computed(() => props.block.data?.widthMode || 'full')
const align = computed(() => props.block.style?.align || 'center')
const hasLink = computed(() => Boolean(String(props.block.data?.href || '').trim()))

const editingCap = computed(() => Boolean(props.editable && props.inlineActive))
const draftCap = ref('')
const originalCap = ref('')
const capInputRef = ref<HTMLInputElement>()

watch(
  editingCap,
  async (active) => {
    if (!active) return
    originalCap.value = String(props.block.data?.caption || '')
    draftCap.value = originalCap.value
    await nextTick()
    capInputRef.value?.focus()
  },
  { immediate: true },
)

function emitCap(val: string) {
  emit('inline-change', {
    ...(props.block.data || {}),
    caption: val,
  })
}

function finishCap() {
  emitCap(draftCap.value.trim())
  emit('inline-done')
}

function cancelCap() {
  emitCap(originalCap.value)
  emit('inline-done')
}

const imgStyle = computed(() => {
  const css: Record<string, string> = {}
  const ratio = props.block.data?.aspectRatio
  if (ratio && ratio !== 'auto') {
    css.aspectRatio = ratio
    css.objectFit = props.block.data?.objectFit || 'cover'
  }
  if (typeof props.block.style?.borderRadius === 'number') {
    css.borderRadius = `${props.block.style.borderRadius}px`
  }
  return css
})

function safeHref(v: any): string {
  const s = String(v || '').trim()
  return /^(https?:\/\/|\/(?!\/)|mailto:|tel:)/i.test(s) ? s : '#'
}
</script>

<style scoped>
.cp-pb-image { margin: 0; }
.cp-pb-image.align-center { text-align: center; }
.cp-pb-image.align-left { text-align: left; }
.cp-pb-image.align-right { text-align: right; }
.cp-pb-image img {
  display: inline-block;
  max-width: 100%;
  height: auto;
  border-radius: 12px;
}
.cp-pb-image.width-full img { width: 100%; }
.cp-pb-image.width-wide img { width: min(100%, 840px); }
.cp-pb-image.width-compact img { width: min(100%, 560px); }
.cp-pb-image.width-small img { width: min(100%, 320px); }
.cp-pb-image img.has-shadow {
  box-shadow: 0 12px 28px rgba(24, 20, 16, 0.08);
}
.cp-pb-image__placeholder {
  border: 1.5px dashed #d6d0c4;
  border-radius: 12px;
  padding: 40px 16px;
  color: #8a8275;
  background: #fbf9f5;
  font-size: 13px;
}
.cp-pb-image__caption {
  margin-top: 10px;
  font-size: 13px;
  opacity: 0.72;
}
.cp-pb-image__caption.is-editable {
  cursor: text;
}
.cp-pb-image__caption--hint {
  opacity: 0.45;
  border: 1px dashed #d6d0c4;
  border-radius: 6px;
  display: inline-block;
  padding: 2px 10px;
  cursor: pointer;
}
.cp-pb-image__cap-editor {
  margin-top: 8px;
}
.cp-pb-image__cap-input {
  width: min(100%, 420px);
  padding: 5px 10px;
  border: 1px solid #409eff;
  border-radius: 6px;
  font-size: 13px;
  outline: none;
}
</style>
