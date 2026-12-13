interface FankeInitBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone: () => void
}
declare const Fanke: FankeInitBridge

async function runICPInit() {
  try {
    await Fanke.callHook('store.ensure_table', {})
    await Fanke.callHook('icp.manage', { action: 'get' })
  } catch (e: any) {
    Fanke.emit('toast', { message: '备案域名合规优化插件初始化失败: ' + (e?.message || e), ok: false })
  } finally {
    Fanke.initDone()
  }
}

runICPInit()
