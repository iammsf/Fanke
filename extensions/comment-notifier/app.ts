interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone?: () => void
  isInit?: boolean
}
interface Window {
  Fanke?: FankeBridge
}

;(function () {
  var F = window.Fanke
  var $ = function (id: string) {
    return document.getElementById(id)
  }

  function toast(msg: string, ok?: boolean) {
    if (F && typeof F.emit === 'function') {
      F.emit('toast', { message: msg, ok: ok !== false })
    }
  }

  function parseKeywords(raw: string): string[] {
    return String(raw || '')
      .split(/[\n,]+/)
      .map(function (s) {
        return s.trim()
      })
      .filter(Boolean)
  }

  function setControlsDisabled(disabled: boolean) {
    var saveBtn = $('saveBtn') as HTMLButtonElement | null
    if (saveBtn) saveBtn.disabled = disabled
    var testBtns = document.querySelectorAll('.test-btn')
    for (var i = 0; i < testBtns.length; i++) {
      ;(testBtns[i] as HTMLButtonElement).disabled = disabled
    }
  }

  function readFormConfig() {
    var spamActionEl = $('spamAction') as HTMLSelectElement
    var maxLinks = Number(($('maxLinks') as HTMLInputElement).value)
    var cooldown = Number(($('cooldownSeconds') as HTMLInputElement).value)
    var smtpPort = Number(($('smtpPort') as HTMLInputElement).value)

    return {
      spam_enabled: !!($('spamEnabled') as HTMLInputElement).checked,
      spam_action: spamActionEl.value === 'reject' ? 'reject' : 'pending',
      max_links: Number.isFinite(maxLinks) && maxLinks >= 0 ? Math.round(maxLinks) : 2,
      cooldown_seconds: Number.isFinite(cooldown) && cooldown >= 0 ? Math.round(cooldown) : 30,
      blocked_keywords: parseKeywords(($('blockedKeywords') as HTMLTextAreaElement).value),
      notify_enabled: !!($('notifyEnabled') as HTMLInputElement).checked,
      notify_on_pending: !!($('notifyOnPending') as HTMLInputElement).checked,
      reply_notify: !!($('replyNotify') as HTMLInputElement).checked,
      webhook_url: ($('webhookUrl') as HTMLInputElement).value.trim(),
      feishu_webhook: ($('feishuWebhook') as HTMLInputElement).value.trim(),
      telegram_bot_token: ($('telegramBotToken') as HTMLInputElement).value.trim(),
      telegram_chat_id: ($('telegramChatId') as HTMLInputElement).value.trim(),
      bark_url: ($('barkUrl') as HTMLInputElement).value.trim(),
      smtp_host: ($('smtpHost') as HTMLInputElement).value.trim(),
      smtp_port: Number.isFinite(smtpPort) && smtpPort > 0 ? Math.round(smtpPort) : 465,
      smtp_user: ($('smtpUser') as HTMLInputElement).value.trim(),
      smtp_pass: ($('smtpPass') as HTMLInputElement).value,
      smtp_from: ($('smtpFrom') as HTMLInputElement).value.trim(),
      smtp_to: ($('smtpTo') as HTMLInputElement).value.trim(),
    }
  }

  function applyConfig(cfg: any) {
    if (!cfg || typeof cfg !== 'object') return
    ;($('spamEnabled') as HTMLInputElement).checked = !!cfg.spam_enabled
    ;($('spamAction') as HTMLSelectElement).value = cfg.spam_action === 'reject' ? 'reject' : 'pending'
    ;($('maxLinks') as HTMLInputElement).value = String(cfg.max_links ?? 2)
    ;($('cooldownSeconds') as HTMLInputElement).value = String(cfg.cooldown_seconds ?? 30)
    ;($('blockedKeywords') as HTMLTextAreaElement).value = Array.isArray(cfg.blocked_keywords)
      ? cfg.blocked_keywords.join('\n')
      : ''

    ;($('notifyEnabled') as HTMLInputElement).checked = !!cfg.notify_enabled
    ;($('notifyOnPending') as HTMLInputElement).checked = !!cfg.notify_on_pending
    ;($('replyNotify') as HTMLInputElement).checked = !!cfg.reply_notify

    ;($('webhookUrl') as HTMLInputElement).value = cfg.webhook_url || ''
    ;($('feishuWebhook') as HTMLInputElement).value = cfg.feishu_webhook || ''
    ;($('telegramBotToken') as HTMLInputElement).value = cfg.telegram_bot_token || ''
    ;($('telegramChatId') as HTMLInputElement).value = cfg.telegram_chat_id || ''
    ;($('barkUrl') as HTMLInputElement).value = cfg.bark_url || ''
    ;($('smtpHost') as HTMLInputElement).value = cfg.smtp_host || ''
    ;($('smtpPort') as HTMLInputElement).value = String(cfg.smtp_port || 465)
    ;($('smtpUser') as HTMLInputElement).value = cfg.smtp_user || ''
    ;($('smtpPass') as HTMLInputElement).value = cfg.smtp_pass || ''
    ;($('smtpFrom') as HTMLInputElement).value = cfg.smtp_from || ''
    ;($('smtpTo') as HTMLInputElement).value = cfg.smtp_to || ''
  }

  function renderTestResults(results: Record<string, string>) {
    var box = $('testResults')
    if (!box) return
    box.innerHTML = ''
    var keys = Object.keys(results || {})
    if (!keys.length) {
      var empty = document.createElement('div')
      empty.className = 'test-row'
      empty.textContent = '未检测到已配置的通知渠道'
      box.appendChild(empty)
      return
    }
    for (var i = 0; i < keys.length; i++) {
      var k = keys[i]
      var val = String(results[k] || '')
      var isOk = val === 'ok' || val.toLowerCase().indexOf('ok') === 0 || val.indexOf('成功') >= 0
      var row = document.createElement('div')
      row.className = 'test-row ' + (isOk ? 'ok' : 'err')
      var nameSpan = document.createElement('strong')
      nameSpan.textContent = k
      var msgSpan = document.createElement('span')
      msgSpan.textContent = val
      row.append(nameSpan, msgSpan)
      box.appendChild(row)
    }
  }

  function loadConfig() {
    if (!F) return
    var msgEl = $('statusMsg')
    if (msgEl) msgEl.textContent = '配置加载中…'
    F.callHook('comment_notifier.manage', { action: 'get_config' })
      .then(function (res) {
        applyConfig(res && res.config ? res.config : res)
        if (msgEl) msgEl.textContent = ''
      })
      .catch(function (e) {
        if (msgEl) msgEl.textContent = '加载失败：' + (e && e.message ? e.message : '未知错误')
      })
  }

  function bindEvents() {
    var saveBtn = $('saveBtn') as HTMLButtonElement | null
    if (saveBtn) {
      saveBtn.addEventListener('click', function () {
        if (!F || F.isInit) return
        saveBtn.disabled = true
        var msgEl = $('statusMsg')
        if (msgEl) msgEl.textContent = '正在保存…'
        F.callHook('comment_notifier.manage', {
          action: 'save_config',
          config: readFormConfig(),
        })
          .then(function () {
            if (msgEl) msgEl.textContent = '已保存'
            toast('评论通知与反垃圾配置已保存')
          })
          .catch(function (e) {
            var err = e && e.message ? e.message : '未知错误'
            if (msgEl) msgEl.textContent = '保存失败：' + err
            toast('保存失败：' + err, false)
          })
          .finally(function () {
            saveBtn.disabled = false
          })
      })
    }

    var testBtns = document.querySelectorAll('.test-btn')
    for (var i = 0; i < testBtns.length; i++) {
      ;(function (btn: HTMLButtonElement) {
        btn.addEventListener('click', function () {
          if (!F || F.isInit) return
          var channel = btn.getAttribute('data-channel') || ''
          setControlsDisabled(true)
          var msgEl = $('statusMsg')
          if (msgEl) msgEl.textContent = '正在发送测试…'
          F.callHook('comment_notifier.test', { channel: channel })
            .then(function (res) {
              var results = res && res.results ? res.results : {}
              renderTestResults(results)
              if (msgEl) msgEl.textContent = '测试完成'
              toast('测试请求已发送')
            })
            .catch(function (e) {
              var err = e && e.message ? e.message : '未知错误'
              if (msgEl) msgEl.textContent = '测试失败：' + err
              toast('测试失败：' + err, false)
            })
            .finally(function () {
              setControlsDisabled(false)
            })
        })
      })(testBtns[i] as HTMLButtonElement)
    }
  }

  bindEvents()

  if (F) {
    if (F.isInit) {
      var banner = $('initBanner')
      if (banner) banner.classList.add('show')
      setControlsDisabled(true)
      if (typeof F.initDone === 'function') {
        F.initDone()
      }
    } else {
      loadConfig()
    }
  }
})()
