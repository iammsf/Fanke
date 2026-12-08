<template>
  <div class="cp-mp">
    <div v-if="modelValue" class="cp-mp__preview">
      <img :src="modelValue" alt="已选图片" />
      <button type="button" class="cp-mp__clear" title="移除图片" @click="$emit('update:modelValue', '')">移除</button>
    </div>
    <div class="cp-mp__actions">
      <el-button size="small" :loading="uploading" @click="triggerUpload">上传本地图片</el-button>
      <el-button size="small" @click="libraryOpen = true">从媒体库选择</el-button>
    </div>
    <input
      ref="fileInputRef"
      type="file"
      accept="image/jpeg,image/png,image/webp,image/gif"
      style="display: none"
      @change="onFileChange"
    />

    <el-dialog
      v-model="libraryOpen"
      title="从媒体库选择图片"
      width="min(74vw, calc(100vw - 32px))"
      top="8vh"
      append-to-body
    >
      <div style="height: min(64vh, 560px); min-height: 360px">
        <MediaLibrary mode="pick" :page-size="21" @pick="pick" />
      </div>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ElMessage } from 'element-plus'
import MediaLibrary from '~/components/admin/MediaLibrary.vue'
import type { MediaItem } from '~/types'

defineProps<{ modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const { uploadWithRetry, ensureContributions } = useMediaUpload()
const fileInputRef = ref<HTMLInputElement | null>(null)
const uploading = ref(false)
const libraryOpen = ref(false)

onMounted(() => {
  void ensureContributions()
})

function triggerUpload() {
  fileInputRef.value?.click()
}

async function onFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  uploading.value = true
  try {
    const res = await uploadWithRetry(file)
    emit('update:modelValue', res.url)
    libraryOpen.value = false
    ElMessage.success('图片已上传并选中')
  } catch (err: any) {
    ElMessage.error(err?.message || '上传失败')
  } finally {
    uploading.value = false
  }
}

function pick(item: MediaItem) {
  emit('update:modelValue', item.url)
  libraryOpen.value = false
}
</script>

<style scoped>
.cp-mp { display: flex; flex-direction: column; gap: 8px; }
.cp-mp__preview {
  position: relative;
  border: 1px solid #dcdfe6;
  border-radius: 8px;
  overflow: hidden;
  background: #fafafa;
}
.cp-mp__preview img {
  display: block;
  width: 100%;
  max-height: 140px;
  object-fit: cover;
}
.cp-mp__clear {
  position: absolute;
  top: 6px;
  right: 6px;
  padding: 2px 8px;
  border: 0;
  border-radius: 4px;
  background: rgba(0, 0, 0, 0.65);
  color: #fff;
  font-size: 11px;
  cursor: pointer;
}
.cp-mp__actions { display: flex; gap: 6px; flex-wrap: wrap; }
</style>
