interface FankeInitBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  initDone: () => void
}
interface Window {
  Fanke?: FankeInitBridge
}

;(function () {
  var F = window.Fanke
  if (!F) return
  F.callHook('store.ensure_table')
    .then(function () {
      return F.callHook('store.get', { key: 'config' })
    })
    .then(function (r) {
      if (r && r.found) return
      return F.callHook('store.save', {
        key: 'config',
        value: {
          dedup_minutes: 30,
          ignore_admin: false,
          filter_bots: true,
          record_ip: false,
          record_ip_geo: false,
          excluded_ips: [],
          excluded_domains: [],
          excluded_paths: [],
          retention_days: 90
        }
      })
    })
    .finally(function () {
      F.initDone()
    })
})()
