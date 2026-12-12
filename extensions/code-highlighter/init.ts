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

;(async function () {
  if (!window.Fanke) return
  try {
    await Fanke.callHook('store.ensure_table')
    const existing = await Fanke.callHook('store.get', { key: 'config' })
    if (!existing?.found) {
      await Fanke.callHook('store.save', {
        key: 'config',
        value: {
          theme: 'enlighter',
          replace_pre: true,
          line_numbers: true,
          show_copy: true,
          show_raw: true,
          show_wrap: true,
          show_lang: true,
          word_wrap: false,
          auto_detect: true,
          font_size: 13.5,
          tab_size: 2,
        },
      })
    }
    Fanke.emit('toast', { message: '代码高亮插件数据表与默认配色已就绪', ok: true })
  } catch (e: any) {
    Fanke.emit('toast', { message: '初始化失败: ' + (e?.message || e), ok: false })
    return
  }
  Fanke.initDone()
})()
