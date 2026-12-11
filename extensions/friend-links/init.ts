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
    await f.callHook('store.ensure_table')
    const curLinks = await f.callHook('store.get', { key: 'links' })
    if (!curLinks?.found) {
      await f.callHook('store.save', { key: 'links', value: [] })
    }
    const curSettings = await f.callHook('store.get', { key: 'settings' })
    if (!curSettings?.found) {
      await f.callHook('store.save', {
        key: 'settings',
        value: { default_title: '友情链接', show_status: true, default_columns: 3 }
      })
    }
    f.initDone()
  } catch (e: any) {
    f.emit('toast', { message: '初始化失败: ' + (e?.message || e), ok: false })
  }
})()
