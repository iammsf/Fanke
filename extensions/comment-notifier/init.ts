interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone: () => void
  isInit?: boolean
  [key: string]: any
}
interface Window {
  Fanke?: FankeBridge
}

(async function () {
  const f = window.Fanke
  if (!f) return
  try {
    await f.callHook('comment_notifier.manage', { action: 'get_config' })
    f.initDone()
  } catch (e: any) {
    f.emit('toast', { message: '初始化失败: ' + (e?.message || e), ok: false })
  }
})()
