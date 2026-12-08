<script setup lang="ts">
// 插件详情页:上半区展示 info.json 字段(favicon 左、信息右),下半区 iframe 展示插件自带 index.html。
// iframe 与父页通过 postMessage 桥通信:插件内 Fanke.callHook → 父页代发鉴权请求 → 结果回传。
definePageMeta({ layout: 'admin', middleware: ['auth', 'admin'] })
import type { Extension, ExtensionUpdateInfo } from '~/types'
import { ElMessageBox } from 'element-plus'

const route = useRoute()
const slug = computed(() => String(route.params.slug))
const { api, apiBase } = useAuth()
const { push } = useToast()
const { run } = useBusy()
const { refreshPublic, refreshContributions } = useExtensions()

const ext = ref<Extension | null>(null)
const loading = ref(true)
const error = ref<any>(null)
const busy = ref(false)
const update = ref<ExtensionUpdateInfo | null>(null)
const iframeEl = ref<HTMLIFrameElement>()
const iframeKey = ref(0) // 变更强制重载
// 插件 notify.send:全局通知/区域内提示/弹出框
const { inline: notices, show: showNotice, dismiss: dismissNotice } = usePluginNotify()
// 会写库的 hook:仅这些在桥上套全屏遮罩(读类 hook 在插件页加载时即触发,不能套)
const WRITE_HOOKS = new Set(['store.ensure_table', 'store.save', 'store.import', 'store.dedup', 'store.delete'])

const safeExtUrl = computed(() => safeHref(ext.value?.url))
const safeUpdatePageUrl = computed(() => safeHref(update.value?.page_url))

const load = async () => {
  loading.value = true
  error.value = null
  try {
    ext.value = await api<Extension>(`/admin/extensions/${slug.value}`)
  } catch (e: any) {
    error.value = e
  } finally {
    loading.value = false
  }
}
onMounted(load)

const iframeSrc = computed(() => {
  if (!ext.value) return ''
  const init = ext.value.initialized ? '' : '?init=1'
  return `${apiBase}/ext/${ext.value.slug}/page${init}`
})

let resizeObserver: ResizeObserver | undefined
let mutationObserver: MutationObserver | undefined
let resizeFrame = 0
let removeFrameListeners: (() => void) | undefined
const disconnectFrame = () => {
  resizeObserver?.disconnect()
  mutationObserver?.disconnect()
  removeFrameListeners?.()
  removeFrameListeners = undefined
  cancelAnimationFrame(resizeFrame)
}
const onFrameLoad = () => {
  disconnectFrame()
  const frame = iframeEl.value
  let doc: Document | null = null
  try {
    doc = frame?.contentDocument ?? null
  } catch {
    // 无 allow-same-origin 时 iframe 为 opaque origin,无法直读 contentDocument,改由桥接脚本 fanke:resize 上报高度
    doc = null
  }
  if (!frame || !doc?.body) return
  const sizingStyle = doc.createElement('style')
  // 内嵌页面只负责内容布局，滚动交给宿主页；避免 100vh/min-height 反过来撑高 iframe。
  sizingStyle.textContent = `html, body { height: auto !important; min-height: 0 !important; max-height: none !important; overflow: hidden !important; } body { display: flow-root !important; }`
  doc.head.append(sizingStyle)
  const updateHeight = () => {
    if (frame.contentDocument !== doc || !frame.isConnected) return
    const body = doc.body
    const view = doc.defaultView!
    const box = body.getBoundingClientRect()
    const style = view.getComputedStyle(body)
    const range = doc.createRange()
    range.selectNodeContents(body)
    const contentBottom = range.getBoundingClientRect().bottom + view.scrollY
    // 盒子高度包含 padding、border 和被 flow-root 收纳的末尾 margin；Range 补足溢出内容。
    const bottom = Math.max(box.bottom + view.scrollY, box.top + view.scrollY + body.scrollHeight, contentBottom)
    const height = Math.max(1, Math.ceil(bottom + (parseFloat(style.marginBottom) || 0)) + 2)
    if (frame.style.height !== `${height}px`) frame.style.height = `${height}px`
  }
  const measure = () => {
    cancelAnimationFrame(resizeFrame)
    if (document.hidden) updateHeight()
    else resizeFrame = requestAnimationFrame(updateHeight)
  }
  resizeObserver = new ResizeObserver(measure)
  resizeObserver.observe(doc.body)
  mutationObserver = new MutationObserver(measure)
  mutationObserver.observe(doc.body, { childList: true, subtree: true, attributes: true, characterData: true })
  doc.addEventListener('load', measure, true)
  window.addEventListener('resize', measure)
  removeFrameListeners = () => {
    doc!.removeEventListener('load', measure, true)
    window.removeEventListener('resize', measure)
    sizingStyle.remove()
  }
  void doc.fonts.ready.then(measure)
  measure()
}
watch(iframeKey, disconnectFrame)
onBeforeUnmount(disconnectFrame)

const configRoutes: Record<string, Record<string, { path: string; method: string }>> = {
  's3-storage': {
    get: { path: '/admin/media/s3', method: 'GET' },
    put: { path: '/admin/media/s3', method: 'PUT' },
    buckets: { path: '/admin/media/s3/buckets', method: 'POST' },
    test: { path: '/admin/media/s3/test', method: 'POST' },
  },
  'image-processing': {
    get: { path: '/admin/media/image-processing', method: 'GET' },
    put: { path: '/admin/media/image-processing', method: 'PUT' },
  },
}

// ---------- postMessage 桥 ----------
// 宿主同源图像采样:替沙箱插件读取像素(仅限 http/https/同源路径,降采样至 ≤256px),避免放开跨站 CORS
const sampleImagePixels = (rawUrl: string, maxSide = 160): Promise<{ w: number; h: number; rgba: Uint8ClampedArray }> => {
  const s = String(rawUrl || '').trim()
  if (!s) return Promise.reject(new Error('empty url'))
  let parsed: URL
  try {
    parsed = new URL(s, location.origin)
  } catch {
    return Promise.reject(new Error('invalid url'))
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return Promise.reject(new Error('unsupported protocol'))
  }
  const side = Math.min(256, Math.max(32, Number(maxSide) || 160))

  const drawFromSrc = (src: string, useCors: boolean) =>
    new Promise<{ w: number; h: number; rgba: Uint8ClampedArray }>((resolve, reject) => {
      const img = new Image()
      let done = false
      const timer = setTimeout(() => {
        if (!done) { done = true; reject(new Error('timeout')) }
      }, 8000)
      if (useCors) img.crossOrigin = 'anonymous'
      img.onload = () => {
        if (done) return
        done = true
        clearTimeout(timer)
        try {
          const iw = img.naturalWidth || img.width
          const ih = img.naturalHeight || img.height
          if (!iw || !ih) return reject(new Error('empty image'))
          const scale = Math.min(1, side / Math.max(iw, ih))
          const cw = Math.max(8, Math.round(iw * scale))
          const ch = Math.max(8, Math.round(ih * scale))
          const canvas = document.createElement('canvas')
          canvas.width = cw
          canvas.height = ch
          const ctx = canvas.getContext('2d')
          if (!ctx) return reject(new Error('no canvas ctx'))
          ctx.drawImage(img, 0, 0, cw, ch)
          const rgba = ctx.getImageData(0, 0, cw, ch).data
          resolve({ w: cw, h: ch, rgba })
        } catch (err) {
          reject(err)
        }
      }
      img.onerror = () => {
        if (!done) { done = true; clearTimeout(timer); reject(new Error('load error')) }
      }
      img.src = src
    })

  if (parsed.origin === location.origin) {
    return drawFromSrc(parsed.href, false)
  }
  const thumbUrl = `${location.origin}/img?src=${encodeURIComponent(parsed.href)}&w=480`
  return drawFromSrc(thumbUrl, false).catch(() => drawFromSrc(parsed.href, true))
}

const onMessage = async (ev: MessageEvent) => {
  // 严格绑定消息来源为本页插件 iframe;沙箱去掉 allow-same-origin 后 ev.origin 为 'null'(opaque origin)
  if (!iframeEl.value || ev.source !== iframeEl.value.contentWindow) return
  if (ev.origin !== 'null' && ev.origin !== location.origin) return
  const replyOrigin = ev.origin && ev.origin !== 'null' ? ev.origin : '*'
  const d: any = ev.data
  if (!d || typeof d !== 'object') return

  if (d.type === 'fanke:resize') {
    const h = Number(d.height)
    if (Number.isFinite(h) && h > 0) {
      const clamped = Math.min(Math.max(200, Math.ceil(h) + 2), 20000)
      if (iframeEl.value.style.height !== `${clamped}px`) {
        iframeEl.value.style.height = `${clamped}px`
      }
    }
    return
  }

  if (d.type === 'fanke:confirm') {
    if (typeof d.id !== 'string') return
    const source = ev.source as Window
    const currentSlug = slug.value
    let confirmed = false
    try {
      await ElMessageBox.confirm(
        String(d.message || '确认执行此操作？').slice(0, 500),
        String(d.title || '确认操作').slice(0, 60),
        { type: 'warning', confirmButtonText: '确定', cancelButtonText: '取消' },
      )
      confirmed = true
    } catch {
      confirmed = false
    }
    if (iframeEl.value?.contentWindow === source && slug.value === currentSlug) {
      source.postMessage({ type: 'fanke:confirm:result', id: d.id, confirmed }, replyOrigin)
    }
    return
  }

  if (d.type === 'fanke:plugin-config') {
    if (typeof d.id !== 'string' || typeof d.action !== 'string') return
    const source = ev.source as Window
    const currentSlug = slug.value
    const routes = Object.hasOwn(configRoutes, currentSlug) ? configRoutes[currentSlug] : undefined
    const endpoint = routes && Object.hasOwn(routes, d.action) ? routes[d.action] : undefined
    let result: unknown = null
    let error = ''
    try {
      if (!endpoint) throw new Error('不允许的插件配置操作')
      result = await api(endpoint.path, {
        method: endpoint.method,
        ...(endpoint.method === 'GET' ? {} : { body: JSON.stringify(d.payload ?? {}) }),
      })
      if (d.action === 'put') await refreshContributions()
    } catch (e: any) {
      error = e.message || '配置操作失败'
    }
    if (iframeEl.value?.contentWindow === source && slug.value === currentSlug) {
      source.postMessage({ type: 'fanke:plugin-config:result', id: d.id, result, error }, replyOrigin)
    }
    return
  }

  if (d.type === 'fanke:hook') {
    const { id, hook, payload } = d
    const source = ev.source as Window
    const currentSlug = slug.value
    // 建表属于有副作用的写操作,必须经用户同意才执行,避免插件未经授权创建数据表。
    if (hook === 'store.ensure_table') {
      try {
        await ElMessageBox.confirm(
          `插件「${ext.value?.name || currentSlug}」申请创建专属数据表(ext_data_${currentSlug.replace(/-/g, '_')})。该表仅本插件可读写,用于存储其运行数据。是否允许?`,
          '插件数据权限申请',
          { type: 'warning', confirmButtonText: '允许并建表', cancelButtonText: '拒绝' },
        )
      } catch {
        if (iframeEl.value?.contentWindow === source && slug.value === currentSlug) {
          source.postMessage(
            { type: 'fanke:hook:result', id, ok: false, data: null, error: '用户拒绝建表' },
            replyOrigin,
          )
        }
        return
      }
    }
    let ok = true
    let data: any = null
    let errorMsg = ''
    try {
      const call = () => api<{ ok: boolean; data: any }>(
        `/admin/extensions/${currentSlug}/hook/${encodeURIComponent(hook)}`,
        { method: 'POST', body: JSON.stringify(payload ?? {}) },
      )
      const res = WRITE_HOOKS.has(hook) ? await run('保存中…', call) : await call()
      data = res.data
      // 通知类 hook:由宿主渲染(后端只做参数校验与透传)
      if (hook === 'notify.send') showNotice(data || payload)
    } catch (e: any) {
      ok = false
      errorMsg = e.message || 'hook 调用失败'
    }
    if (iframeEl.value?.contentWindow === source && slug.value === currentSlug) {
      source.postMessage(
        { type: 'fanke:hook:result', id, ok, data, error: errorMsg },
        replyOrigin,
      )
    }
    return
  }

  if (d.type === 'fanke:init-done') {
    try {
      await run('初始化中…', () => api(`/admin/extensions/${slug.value}/initialized`, { method: 'POST' }))
      push('初始化完成', true)
      await load()
      iframeKey.value++ // 用非 init 模式重载插件页
    } catch (e: any) {
      push(e.message || '标记初始化失败', false)
    }
    return
  }

  if (d.type === 'fanke:emit') {
    // 插件主动推送的事件(如 "focus-saved"),此处仅 toast 提示
    if (d.ev === 'toast' && d.detail?.message) push(String(d.detail.message), d.detail.ok !== false)
    return
  }

  if (d.type === 'fanke:image:sample') {
    const source = ev.source as Window
    const currentSlug = slug.value
    try {
      const res = await sampleImagePixels(d.url, d.maxSide)
      if (iframeEl.value?.contentWindow === source && slug.value === currentSlug) {
        const copy = new Uint8ClampedArray(res.rgba)
        source.postMessage(
          { type: 'fanke:image:sample:result', id: d.id, ok: true, w: res.w, h: res.h, rgba: copy },
          replyOrigin,
          [copy.buffer],
        )
      }
    } catch (e: any) {
      if (iframeEl.value?.contentWindow === source && slug.value === currentSlug) {
        source.postMessage(
          { type: 'fanke:image:sample:result', id: d.id, ok: false, error: e?.message || 'sample failed' },
          replyOrigin,
        )
      }
    }
    return
  }
}
onMounted(() => window.addEventListener('message', onMessage))
onBeforeUnmount(() => window.removeEventListener('message', onMessage))

// ---------- 操作 ----------
const toggle = async () => {
  if (!ext.value) return
  if (!ext.value.enabled && (ext.value.slug === 's3-storage' || ext.value.slug === 'image-processing')) {
    try {
      await ElMessageBox.confirm('启用可信服务端程序？它会以博客服务账号运行，请仅启用你信任的插件。', '启用可信程序', {
        type: 'warning',
        confirmButtonText: '启用',
        cancelButtonText: '取消',
      })
    } catch {
      return
    }
  }
  busy.value = true
  try {
    await run(ext.value.enabled ? '停用中…' : '启用中…', () => api(`/admin/extensions/${slug.value}/enabled`, {
      method: 'POST',
      body: JSON.stringify({ enabled: !ext.value!.enabled }),
    }))
    ext.value.enabled = !ext.value.enabled
    push(ext.value.enabled ? '已启用' : '已禁用', true)
    await refreshPublic()
    await refreshContributions()
  } catch (e: any) {
    push(e.message || '操作失败', false)
  } finally {
    busy.value = false
  }
}

const remove = async () => {
  if (!ext.value) return
  try {
    await ElMessageBox.confirm(`卸载「${ext.value.name}」？`, '卸载插件', {
      type: 'warning',
      confirmButtonText: '卸载',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  busy.value = true
  try {
    await run('卸载中…', () => api(`/admin/extensions/${slug.value}`, { method: 'DELETE' }))
    push('已卸载', true)
    refreshPublic()
    navigateTo('/admin/plugins')
  } catch (e: any) {
    push(e.message || '卸载失败', false)
    busy.value = false
  }
}

const checkUpdate = async () => {
  if (!ext.value) return
  busy.value = true
  try {
    update.value = await run('检查更新中…', () => api<ExtensionUpdateInfo>(`/admin/extensions/${slug.value}/check-update`, { method: 'POST' }))
    push(update.value.has_update ? `有新版本 ${update.value.version}` : '已是最新', !update.value.has_update)
  } catch (e: any) {
    push(e.message || '检查更新失败', false)
  } finally {
    busy.value = false
  }
}

const updateExt = async () => {
  if (!ext.value || !update.value?.has_update) return
  try {
    await ElMessageBox.confirm(
      `把「${ext.value.name}」更新到 ${update.value.version}？插件数据表会保留，已启用状态不变。`,
      '更新插件',
      { type: 'warning', confirmButtonText: '更新', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  busy.value = true
  try {
    await run('更新插件中…', () => api(`/admin/extensions/${slug.value}/update`, { method: 'POST' }))
    push('插件已更新', true)
    update.value = null
    await load()
    refreshPublic()
    refreshContributions()
    reloadIframe()
  } catch (e: any) {
    push(e.message || '更新失败', false)
  } finally {
    busy.value = false
  }
}

const reloadIframe = () => iframeKey.value++

// AppBadge → el-tag 类型映射
const badgeType = (k: string) => (({ pub: 'success', draft: 'primary', spam: 'danger', wait: 'warning', st: 'info' }) as Record<string, string>)[k] || 'info'

useHead(() => ({ title: `${ext.value?.name || '插件'} · fanke 后台` }))
</script>

<template>
  <div>
    <el-skeleton v-if="loading" :rows="8" animated />
    <ErrorBox v-else-if="error" :error="error" retry @retry="load" />
    <template v-else-if="ext">
      <!-- 上 layout: favicon 左 + info 右 -->
      <section class="panel card head">
        <div class="fav">
          <img
            v-if="ext.favico"
            :src="`${apiBase}/ext/${ext.slug}/assets/${ext.favico}`"
            :alt="ext.name"
          />
          <div v-else class="fav-fallback">❖</div>
        </div>
        <div class="meta">
          <div class="title-row">
            <h2 style="margin: 0">{{ ext.name }}</h2>
            <span class="muted">v{{ ext.version }}</span>
            <el-tag v-if="!ext.initialized" :type="badgeType('wait')" size="small" effect="light">未初始化</el-tag>
            <el-tag v-else-if="ext.enabled" :type="badgeType('pub')" size="small" effect="light">已启用</el-tag>
            <el-tag v-else :type="badgeType('draft')" size="small" effect="light">已禁用</el-tag>
          </div>
          <p v-if="ext.description" class="muted" style="margin: 4px 0 0">{{ ext.description }}</p>
          <div class="grid">
            <div><span class="k">作者</span>{{ ext.author }}</div>
            <div><span class="k">发布日期</span>{{ ext.date }}</div>
            <div>
              <span class="k">作者主页</span>
              <a v-if="safeExtUrl" :href="safeExtUrl" target="_blank" rel="noopener noreferrer">{{ safeExtUrl }}</a>
              <span v-else class="muted">—</span>
            </div>
            <div><span class="k">安装时间</span>{{ fmtDateTime(ext.installed_at) }}</div>
            <div><span class="k">最近变更</span>{{ fmtDateTime(ext.updated_at) }}</div>
          </div>
          <div class="hooks">
            <span class="k">声明的 hook</span>
            <code v-for="h in ext.hooks" :key="h" class="hook">{{ h }}</code>
            <span v-if="!ext.hooks.length" class="muted">无</span>
          </div>
          <div v-if="update" class="muted" style="font-size: 13px">
            <template v-if="update.has_update">
              远端版本 {{ update.version }}<span v-if="update.date">({{ update.date }})</span>
              <template v-if="safeUpdatePageUrl">
                · <a :href="safeUpdatePageUrl" target="_blank" rel="noopener noreferrer">打开发布页</a>
              </template>
            </template>
            <template v-else>已是最新版本</template>
            <div
              v-if="update.has_update && update.notes"
              style="white-space: pre-wrap; margin-top: 4px; line-height: 1.6"
            >{{ update.notes }}</div>
          </div>
          <div style="display: flex; gap: 8px; flex-wrap: wrap; margin-top: 4px">
            <el-button v-if="ext.update_url" size="small" :disabled="busy" @click="checkUpdate">检查更新</el-button>
            <el-button v-if="update?.has_update" size="small" type="primary" :disabled="busy" @click="updateExt">
              更新到 {{ update.version }}
            </el-button>
            <el-button size="small" :disabled="busy || (!ext.initialized && !ext.enabled)" @click="toggle">
              {{ ext.enabled ? '禁用' : '启用' }}
            </el-button>
            <el-button size="small" type="danger" :disabled="busy" @click="remove">卸载</el-button>
            <el-button size="small" @click="reloadIframe">重载页面</el-button>
          </div>
        </div>
      </section>

      <p v-if="!ext.initialized" class="muted" style="margin: 0 4px">
        首次安装:下方插件页正在执行 init.js 完成初始化(建表等);完成后此提示消失,然后才能启用插件。
      </p>

      <!-- 下 layout: iframe 展示插件 index.html -->
      <section class="panel card frame-wrap">
        <div v-if="notices.length" class="plugin-notices">
          <el-alert
            v-for="n in notices"
            :key="n.id"
            :title="n.title || undefined"
            :description="n.message"
            :type="n.level"
            show-icon
            closable
            @close="dismissNotice(n.id)"
          />
        </div>
        <iframe
          v-if="iframeSrc"
          :key="iframeKey"
          ref="iframeEl"
          :src="iframeSrc"
          class="frame"
          sandbox="allow-scripts allow-forms allow-downloads"
          title="插件页面"
          @load="onFrameLoad"
        />
      </section>
    </template>
  </div>
</template>

<style scoped>
.plugin-notices {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 10px;
}
.head {
  display: flex;
  gap: 18px;
  align-items: flex-start;
}
.fav img {
  width: 72px;
  height: 72px;
  border-radius: 14px;
  object-fit: cover;
  display: block;
}
.fav-fallback {
  width: 72px;
  height: 72px;
  border-radius: 14px;
  background: var(--primary-soft);
  color: var(--primary);
  font-size: 34px;
  display: flex;
  align-items: center;
  justify-content: center;
}
.meta {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 4px 18px;
  font-size: 13.5px;
}
.k {
  color: var(--muted);
  margin-right: 8px;
  font-size: 12.5px;
}
.mono {
  font-family: ui-monospace, monospace;
  font-size: 12.5px;
  word-break: break-all;
}
.hooks {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.hook {
  padding: 1px 7px;
  border-radius: 6px;
  background: var(--primary-soft);
  color: var(--primary);
  font-size: 12px;
}
.frame-wrap {
  padding: 0;
  overflow: hidden;
}
.frame {
  display: block;
  width: 100%;
  min-height: 520px;
  height: 680px;
  border: 0;
  background: #fff;
  border-radius: inherit;
}
@media (max-width: 700px) {
  .head {
    flex-direction: column;
  }
}
</style>
