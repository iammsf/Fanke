interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
}
interface Window {
  Fanke?: FankeBridge
}

;(function () {
  var $ = function (id) { return document.getElementById(id) }
  var hook = function (name, payload) { return window.Fanke.callHook(name, payload || {}) }
  var toast = function (msg, ok) { window.Fanke.emit('toast', { message: msg, ok: ok !== false }) }

  var currentDays = 14
  var selectedPost = null
  var sameOrigin = location.origin && location.origin !== 'null' ? location.origin : ''
  var targetOrigin = sameOrigin || '*'
  var confirmSeq = 0
  var confirmPending = new Map()
  window.addEventListener('message', function (ev) {
    if (ev.source !== window.parent) return
    if (sameOrigin && ev.origin !== sameOrigin) return
    var d = ev.data
    if (d && d.type === 'fanke:confirm:result' && confirmPending.has(d.id)) {
      var done = confirmPending.get(d.id)
      confirmPending.delete(d.id)
      done(!!d.confirmed)
    }
  })

  function askConfirm(message) {
    if (window.parent === window) return Promise.resolve(confirm(message))
    return new Promise(function (resolve) {
      var id = 'va-confirm-' + Date.now() + '-' + (++confirmSeq)
      confirmPending.set(id, resolve)
      window.parent.postMessage({ type: 'fanke:confirm', id: id, message: message }, targetOrigin)
    })
  }

  function parseListInput(raw) {
    return String(raw || '')
      .split(/[\n,]+/)
      .map(function (s) { return s.trim() })
      .filter(Boolean)
  }

  function fmtTime(iso) {
    if (!iso) return '—'
    var d = new Date(iso)
    if (isNaN(d.getTime())) return '—'
    return d.toISOString().slice(0, 16).replace('T', ' ')
  }

  function renderTrendSvg(daily) {
    var box = $('trendChart')
    if (!daily || !daily.length) {
      box.textContent = '暂无趋势数据'
      return
    }
    var W = 720
    var H = 200
    var padL = 36
    var padR = 16
    var padT = 16
    var padB = 28
    var plotW = W - padL - padR
    var plotH = H - padT - padB

    var maxV = 1
    for (var i = 0; i < daily.length; i++) {
      if (daily[i].pv > maxV) maxV = daily[i].pv
      if (daily[i].uv > maxV) maxV = daily[i].uv
    }

    var svgNS = 'http://www.w3.org/2000/svg'
    var svg = document.createElementNS(svgNS, 'svg')
    svg.setAttribute('viewBox', '0 0 ' + W + ' ' + H)

    for (var g = 0; g <= 2; g++) {
      var gy = padT + (plotH * g) / 2
      var line = document.createElementNS(svgNS, 'line')
      line.setAttribute('x1', String(padL))
      line.setAttribute('x2', String(W - padR))
      line.setAttribute('y1', String(gy))
      line.setAttribute('y2', String(gy))
      line.setAttribute('stroke', '#e4e7ee')
      line.setAttribute('stroke-dasharray', g === 2 ? '' : '3 3')
      svg.appendChild(line)

      var lbl = document.createElementNS(svgNS, 'text')
      lbl.setAttribute('x', String(padL - 6))
      lbl.setAttribute('y', String(gy + 4))
      lbl.setAttribute('text-anchor', 'end')
      lbl.setAttribute('fill', '#64748b')
      lbl.setAttribute('font-size', '10')
      lbl.textContent = String(Math.round(maxV * (1 - g / 2)))
      svg.appendChild(lbl)
    }

    var n = daily.length
    var stepX = n > 1 ? plotW / (n - 1) : 0
    var pvPts = []
    var uvPts = []
    for (var idx = 0; idx < n; idx++) {
      var x = n > 1 ? padL + idx * stepX : padL + plotW / 2
      var yPv = padT + plotH * (1 - daily[idx].pv / maxV)
      var yUv = padT + plotH * (1 - daily[idx].uv / maxV)
      pvPts.push(x.toFixed(1) + ',' + yPv.toFixed(1))
      uvPts.push(x.toFixed(1) + ',' + yUv.toFixed(1))

      if (idx === 0 || idx === n - 1 || (n <= 14 && idx % 2 === 0) || (n > 14 && idx % 5 === 0)) {
        var xl = document.createElementNS(svgNS, 'text')
        xl.setAttribute('x', x.toFixed(1))
        xl.setAttribute('y', String(H - 8))
        xl.setAttribute('text-anchor', 'middle')
        xl.setAttribute('fill', '#64748b')
        xl.setAttribute('font-size', '10')
        xl.textContent = String(daily[idx].date || '').slice(5)
        svg.appendChild(xl)
      }
    }

    var pvLine = document.createElementNS(svgNS, 'polyline')
    pvLine.setAttribute('fill', 'none')
    pvLine.setAttribute('stroke', '#4a7dff')
    pvLine.setAttribute('stroke-width', '2.2')
    pvLine.setAttribute('points', pvPts.join(' '))
    svg.appendChild(pvLine)

    var uvLine = document.createElementNS(svgNS, 'polyline')
    uvLine.setAttribute('fill', 'none')
    uvLine.setAttribute('stroke', '#16a34a')
    uvLine.setAttribute('stroke-width', '2')
    uvLine.setAttribute('points', uvPts.join(' '))
    svg.appendChild(uvLine)

    box.innerHTML = ''
    box.appendChild(svg)
  }

  function renderTopPosts(rows) {
    var tbody = $('topPostsBody')
    tbody.innerHTML = ''
    if (!rows || !rows.length) {
      var tr = document.createElement('tr')
      var td = document.createElement('td')
      td.colSpan = 4
      td.className = 'muted'
      td.textContent = '暂无文章访问记录'
      tr.appendChild(td)
      tbody.appendChild(tr)
      return
    }
    for (var i = 0; i < rows.length; i++) {
      ;(function (r) {
        var tr = document.createElement('tr')
        var td1 = document.createElement('td')
        td1.className = 'title-cell'
        td1.textContent = r.title || r.slug || ('#' + r.post_id)
        var td2 = document.createElement('td')
        td2.className = 'num'
        td2.textContent = String(r.pv || 0)
        var td3 = document.createElement('td')
        td3.className = 'num'
        td3.textContent = String(r.uv || 0)

        var td4 = document.createElement('td')
        td4.className = 'num'
        var wrap = document.createElement('div')
        wrap.className = 'act-btns'

        var distBtn = document.createElement('button')
        distBtn.type = 'button'
        distBtn.className = 'sec'
        distBtn.textContent = '分布'
        distBtn.addEventListener('click', function () {
          selectedPost = {
            post_id: r.post_id || 0,
            slug: r.slug || '',
            label: r.title || r.slug || ('#' + r.post_id),
          }
          loadReport(currentDays)
          var card = $('engagementCard')
          if (card && card.scrollIntoView) {
            card.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
          }
        })

        var syncBtn = document.createElement('button')
        syncBtn.type = 'button'
        syncBtn.className = 'sec'
        syncBtn.textContent = '校准阅读量'
        syncBtn.addEventListener('click', function () {
          syncBtn.disabled = true
          hook('analytics.manage', { action: 'sync_post_views', post_id: r.post_id || 0, slug: r.slug || '' })
            .then(function (res) {
              toast('已校准阅读量为 ' + (res && res.views !== undefined ? res.views : 0))
            })
            .catch(function (e) {
              toast('校准失败：' + (e && e.message ? e.message : ''), false)
            })
            .finally(function () { syncBtn.disabled = false })
        })

        var delBtn = document.createElement('button')
        delBtn.type = 'button'
        delBtn.className = 'danger sm'
        delBtn.textContent = '重置记录'
        delBtn.addEventListener('click', function () {
          askConfirm('确认删除「' + (r.title || r.slug || '#' + r.post_id) + '」的访问记录并归零阅读量？').then(function (ok) {
            if (!ok) return
            delBtn.disabled = true
            hook('analytics.manage', {
              action: 'delete_post',
              post_id: r.post_id || 0,
              slug: r.slug || '',
              sync_views: true
            }).then(function (res) {
              toast('已清理 ' + (res && res.deleted ? res.deleted : 0) + ' 条记录')
              loadAll()
            }).catch(function (e) {
              toast('重置失败：' + (e && e.message ? e.message : ''), false)
              delBtn.disabled = false
            })
          })
        })

        wrap.append(distBtn, syncBtn, delBtn)
        td4.appendChild(wrap)
        tr.append(td1, td2, td3, td4)
        tbody.appendChild(tr)
      })(rows[i])
    }
  }

  function renderTableRows(tbodyId, rows, emptyText, colNameFn) {
    var tbody = $(tbodyId)
    tbody.innerHTML = ''
    if (!rows || !rows.length) {
      var tr = document.createElement('tr')
      var td = document.createElement('td')
      td.colSpan = 3
      td.className = 'muted'
      td.textContent = emptyText
      tr.appendChild(td)
      tbody.appendChild(tr)
      return
    }
    for (var i = 0; i < rows.length; i++) {
      var r = rows[i]
      var tr = document.createElement('tr')
      var td1 = document.createElement('td')
      td1.className = 'title-cell'
      td1.textContent = colNameFn(r)
      var td2 = document.createElement('td')
      td2.className = 'num'
      td2.textContent = String(r.pv || 0)
      var td3 = document.createElement('td')
      td3.className = 'num'
      td3.textContent = String(r.uv || 0)
      tr.append(td1, td2, td3)
      tbody.appendChild(tr)
    }
  }

  function renderDevices(devices) {
    var box = $('devicesBox')
    box.innerHTML = ''
    if (!devices || !devices.length) {
      box.textContent = '暂无设备数据'
      return
    }
    var total = 0
    for (var i = 0; i < devices.length; i++) total += Number(devices[i].pv || 0)
    if (total <= 0) total = 1
    var labels = { desktop: '桌面端', mobile: '移动端', tablet: '平板' }
    for (var j = 0; j < devices.length; j++) {
      var d = devices[j]
      var pct = Math.round(((d.pv || 0) / total) * 100)
      var row = document.createElement('div')
      row.className = 'dev-row'
      var name = document.createElement('span')
      name.className = 'dev-name'
      name.textContent = labels[d.device] || d.device
      var track = document.createElement('div')
      track.className = 'dev-track'
      var fill = document.createElement('div')
      fill.className = 'dev-fill'
      fill.style.width = pct + '%'
      track.appendChild(fill)
      var num = document.createElement('span')
      num.className = 'dev-num'
      num.textContent = (d.pv || 0) + ' (' + pct + '%)'
      row.append(name, track, num)
      box.appendChild(row)
    }
  }

  function renderRegions(regions, enabled) {
    var card = $('regionsCard')
    var box = $('regionsBox')
    if (!enabled) {
      card.classList.add('hidden')
      return
    }
    card.classList.remove('hidden')
    box.innerHTML = ''
    if (!regions || !regions.length) {
      box.textContent = '暂无归属地数据（开启后新访问会自动记录）'
      return
    }
    var total = 0
    for (var i = 0; i < regions.length; i++) total += Number(regions[i].pv || 0)
    if (total <= 0) total = 1
    for (var j = 0; j < regions.length; j++) {
      var r = regions[j]
      var pct = Math.round(((r.pv || 0) / total) * 100)
      var row = document.createElement('div')
      row.className = 'dev-row'
      var name = document.createElement('span')
      name.className = 'dev-name'
      name.textContent = String(r.region || '未知')
      var track = document.createElement('div')
      track.className = 'dev-track'
      var fill = document.createElement('div')
      fill.className = 'dev-fill'
      fill.style.width = pct + '%'
      track.appendChild(fill)
      var num = document.createElement('span')
      num.className = 'dev-num'
      num.textContent = (r.pv || 0) + ' (' + pct + '%)'
      row.append(name, track, num)
      box.appendChild(row)
    }
  }

  function renderRecentVisits(rows, showIp, showGeo) {
    var card = $('recentVisitsCard')
    if (!showIp && !showGeo) {
      card.classList.add('hidden')
      return
    }
    card.classList.remove('hidden')
    $('thRecentIp').classList.toggle('hidden', !showIp)
    $('thRecentGeo').classList.toggle('hidden', !showGeo)
    var tbody = $('recentVisitsBody')
    tbody.innerHTML = ''
    var colSpan = 4 + (showIp ? 1 : 0) + (showGeo ? 1 : 0)
    if (!rows || !rows.length) {
      var emptyTr = document.createElement('tr')
      var emptyTd = document.createElement('td')
      emptyTd.colSpan = colSpan
      emptyTd.className = 'muted'
      emptyTd.textContent = '暂无访问明细'
      emptyTr.appendChild(emptyTd)
      tbody.appendChild(emptyTr)
      return
    }
    var devLabels = { desktop: '桌面端', mobile: '移动端', tablet: '平板' }
    for (var i = 0; i < rows.length; i++) {
      var r = rows[i]
      var tr = document.createElement('tr')

      var tdTime = document.createElement('td')
      tdTime.style.whiteSpace = 'nowrap'
      tdTime.className = 'muted'
      tdTime.textContent = fmtTime(r.created_at)
      tr.appendChild(tdTime)

      var tdPage = document.createElement('td')
      tdPage.className = 'title-cell'
      tdPage.textContent = r.title || r.path || r.slug || '—'
      tdPage.title = String(r.path || '')
      tr.appendChild(tdPage)

      if (showIp) {
        var tdIp = document.createElement('td')
        tdIp.style.whiteSpace = 'nowrap'
        tdIp.style.fontFamily = 'ui-monospace, SFMono-Regular, Menlo, monospace'
        tdIp.style.fontSize = '12px'
        tdIp.textContent = r.client_ip || '—'
        tr.appendChild(tdIp)
      }

      if (showGeo) {
        var tdGeo = document.createElement('td')
        tdGeo.style.whiteSpace = 'nowrap'
        tdGeo.textContent = r.ip_region || '—'
        tr.appendChild(tdGeo)
      }

      var tdDev = document.createElement('td')
      tdDev.style.whiteSpace = 'nowrap'
      tdDev.textContent = devLabels[r.device_type] || r.device_type || '—'
      tr.appendChild(tdDev)

      var tdRef = document.createElement('td')
      tdRef.className = 'title-cell muted'
      tdRef.textContent = r.referrer_host || '直接访问'
      tr.appendChild(tdRef)

      tbody.appendChild(tr)
    }
  }

  function fmtDuration(sec) {
    var s = Math.max(0, Math.round(Number(sec || 0)))
    if (s < 60) return s + 's'
    var m = Math.floor(s / 60)
    var rem = s % 60
    return rem > 0 ? m + 'm ' + rem + 's' : m + 'm'
  }

  function renderBuckets(boxId, buckets) {
    var box = $(boxId)
    box.innerHTML = ''
    if (!buckets || !buckets.length) {
      box.textContent = '暂无分布数据'
      return
    }
    for (var i = 0; i < buckets.length; i++) {
      var b = buckets[i]
      var pct = Math.max(0, Math.min(100, Math.round(Number(b.pct || 0))))
      var row = document.createElement('div')
      row.className = 'dev-row'
      var name = document.createElement('span')
      name.className = 'dev-name'
      name.textContent = String(b.label || '')
      var track = document.createElement('div')
      track.className = 'dev-track'
      var fill = document.createElement('div')
      fill.className = 'dev-fill'
      fill.style.width = pct + '%'
      track.appendChild(fill)
      var num = document.createElement('span')
      num.className = 'dev-num'
      num.textContent = (b.count || 0) + ' (' + (b.pct || 0) + '%)'
      row.append(name, track, num)
      box.appendChild(row)
    }
  }

  function renderEngagement(d) {
    var eng = d.engagement || {}
    $('avgDurationVal').textContent = fmtDuration(eng.avg_duration_sec || 0)
    $('avgScrollVal').textContent = (eng.avg_scroll_pct || 0) + '%'
    $('completionRateVal').textContent = (eng.completion_rate || 0) + '%'
    $('sampledCountVal').textContent = String(eng.sampled_count || 0)

    if (selectedPost) {
      $('engScopeTag').textContent = '文章：' + selectedPost.label
      $('resetScopeBtn').style.display = ''
    } else {
      $('engScopeTag').textContent = '全站视图'
      $('resetScopeBtn').style.display = 'none'
    }

    renderBuckets('durationBucketsBox', d.duration_buckets || [])
    renderBuckets('scrollBucketsBox', d.scroll_buckets || [])
  }

  function loadReport(days) {
    currentDays = days
    $('periodDays').textContent = '近 ' + days + ' 天浏览量'
    var payload = { days: days } as { days: number; post_id?: number; slug?: string }
    if (selectedPost) {
      if (selectedPost.post_id > 0) payload.post_id = selectedPost.post_id
      if (selectedPost.slug) payload.slug = selectedPost.slug
    }
    hook('analytics.report', payload).then(function (d) {
      var ov = d.overview || {}
      $('todayVal').textContent = (ov.today_pv || 0) + ' / ' + (ov.today_uv || 0)
      $('yesterdayVal').textContent = '昨日 ' + (ov.yesterday_pv || 0) + ' / ' + (ov.yesterday_uv || 0)
      $('periodPv').textContent = String(ov.period_pv || 0)
      $('periodUv').textContent = String(ov.period_uv || 0)
      $('totalVal').textContent = (ov.total_pv || 0) + ' / ' + (ov.total_uv || 0)

      renderTrendSvg(d.daily || [])
      renderEngagement(d)
      renderTopPosts(d.top_posts || [])
      renderTableRows('referrersBody', d.referrers || [], '暂无来源记录', function (r) {
        return r.host || '直接访问'
      })
      renderDevices(d.devices || [])

      var feat = d.features || {}
      var showIp = !!feat.record_ip
      var showGeo = !!feat.record_ip_geo
      renderRegions(d.regions || [], showGeo)
      renderRecentVisits(d.recent_visits || [], showIp, showGeo)
    }).catch(function (e) {
      toast('加载统计失败：' + (e && e.message ? e.message : '未知错误'), false)
    })
  }

  var detectedIp = ''

  function loadRetentionStats() {
    hook('analytics.manage', { action: 'stats' }).then(function (d) {
      $('retentionStats').textContent =
        '当前留存 ' + (d.total_events || 0) + ' 条记录 · 覆盖 ' + (d.distinct_posts || 0) + ' 篇文章 · 时间范围 ' + fmtTime(d.oldest_at) + ' ~ ' + fmtTime(d.newest_at)
      detectedIp = String(d.current_ip || '').trim()
      if (detectedIp) {
        $('currentIpText').textContent = '当前识别到你的访问 IP：' + detectedIp
        $('addCurrentIpBtn').classList.remove('hidden')
      }
    }).catch(function () {
      $('retentionStats').textContent = '留存统计加载失败'
    })
  }

  function loadConfig() {
    hook('store.get', { key: 'config' }).then(function (r) {
      if (r && r.found && r.value) {
        var v = r.value
        if (v.dedup_minutes) $('dedupInput').value = String(v.dedup_minutes)
        $('filterBotsChk').checked = v.filter_bots !== false
        $('ignoreAdminChk').checked = !!v.ignore_admin
        $('recordIpChk').checked = !!v.record_ip
        $('recordIpGeoChk').checked = !!v.record_ip_geo
        if (v.retention_days !== undefined) $('retentionInput').value = String(v.retention_days)
        $('excludedIpsInput').value = Array.isArray(v.excluded_ips) ? v.excluded_ips.join('\n') : ''
        $('excludedDomainsInput').value = Array.isArray(v.excluded_domains) ? v.excluded_domains.join('\n') : ''
        $('excludedPathsInput').value = Array.isArray(v.excluded_paths) ? v.excluded_paths.join('\n') : ''
      }
    }).catch(function () {})
  }

  function loadAll() {
    loadReport(currentDays)
    loadRetentionStats()
  }

  $('rangeTabs').addEventListener('click', function (ev) {
    var btn = (ev.target as HTMLElement).closest('.tab') as HTMLElement | null
    if (!btn) return
    var days = Number(btn.getAttribute('data-days') || 14)
    var tabs = $('rangeTabs').querySelectorAll('.tab')
    for (var i = 0; i < tabs.length; i++) tabs[i].classList.remove('active')
    btn.classList.add('active')
    loadReport(days)
  })

  $('purgeExpiredBtn').addEventListener('click', function () {
    var btn = this
    var days = Number($('retentionInput').value)
    if (!Number.isFinite(days) || days <= 0) {
      $('manageMsg').textContent = '留存天数为 0（永久保留），无法按天数清理'
      return
    }
    askConfirm('确认清理早于 ' + days + ' 天的历史访问记录？').then(function (ok) {
      if (!ok) return
      btn.disabled = true
      hook('analytics.manage', { action: 'purge_expired', days: days })
        .then(function (res) {
          $('manageMsg').textContent = '已清理 ' + (res && res.deleted ? res.deleted : 0) + ' 条过期记录'
          toast('过期记录清理完成')
          loadAll()
        })
        .catch(function (e) {
          $('manageMsg').textContent = '清理失败：' + (e && e.message ? e.message : '')
        })
        .finally(function () { btn.disabled = false })
    })
  })

  $('resetAllBtn').addEventListener('click', function () {
    var btn = this
    askConfirm('确认清空全部访问统计数据？此操作不可恢复！').then(function (ok) {
      if (!ok) return
      btn.disabled = true
      hook('analytics.manage', { action: 'reset_all' })
        .then(function (res) {
          $('manageMsg').textContent = '已清空 ' + (res && res.deleted ? res.deleted : 0) + ' 条记录'
          toast('已清空全部访问统计')
          loadAll()
        })
        .catch(function (e) {
          $('manageMsg').textContent = '清空失败：' + (e && e.message ? e.message : '')
        })
        .finally(function () { btn.disabled = false })
    })
  })

  $('resetScopeBtn').addEventListener('click', function () {
    selectedPost = null
    loadReport(currentDays)
  })

  $('addCurrentIpBtn').addEventListener('click', function () {
    if (!detectedIp) return
    var list = parseListInput($('excludedIpsInput').value)
    if (list.indexOf(detectedIp) === -1) {
      list.push(detectedIp)
      $('excludedIpsInput').value = list.join('\n')
    }
    $('saveCfgBtn').click()
  })

  $('saveCfgBtn').addEventListener('click', function () {
    var btn = this
    var mins = Math.max(1, Math.min(1440, Number($('dedupInput').value) || 30))
    var filterBots = !!$('filterBotsChk').checked
    var ignoreAdmin = !!$('ignoreAdminChk').checked
    var recordIp = !!$('recordIpChk').checked
    var recordIpGeo = !!$('recordIpGeoChk').checked
    var rawRet = Number($('retentionInput').value)
    var retentionDays = Number.isFinite(rawRet) && rawRet >= 0 ? Math.min(3650, Math.round(rawRet)) : 90
    var cfg = {
      dedup_minutes: mins,
      filter_bots: filterBots,
      ignore_admin: ignoreAdmin,
      record_ip: recordIp,
      record_ip_geo: recordIpGeo,
      retention_days: retentionDays,
      excluded_ips: parseListInput($('excludedIpsInput').value),
      excluded_domains: parseListInput($('excludedDomainsInput').value),
      excluded_paths: parseListInput($('excludedPathsInput').value),
    }
    btn.disabled = true
    hook('store.save', { key: 'config', value: cfg })
      .then(function () {
        $('cfgMsg').textContent = '已保存'
        toast('统计设置已保存')
        loadReport(currentDays)
      })
      .catch(function (e) {
        $('cfgMsg').textContent = '保存失败：' + (e && e.message ? e.message : '')
      })
      .finally(function () { btn.disabled = false })
  })

  if (window.Fanke) {
    loadConfig()
    loadAll()
  }
})()
