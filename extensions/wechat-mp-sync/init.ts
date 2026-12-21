interface FankeInitBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone: () => void
  isInit?: boolean
}
declare const Fanke: FankeInitBridge

async function runMultiPlatformInit() {
  try {
    await Fanke.callHook('store.ensure_table', {})
    await Fanke.callHook('wechat_mp.manage', { action: 'get' })
    await Fanke.callHook('bili_article.manage', { action: 'get' })
  } catch (e: any) {
    Fanke.emit('toast', { message: '多平台图文推送插件初始化失败: ' + (e?.message || e), ok: false })
  } finally {
    Fanke.initDone()
  }
}

runMultiPlatformInit()
