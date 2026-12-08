// 宿主注入的桥接 API（仅类型声明，编译后不产生运行时代码）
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

// image-focus 插件脚本（TypeScript 源文件，安装时自动编译为 app.js）
// 逻辑与旧版 init/index.html 内联脚本保持一致，仅做类型化整理。

(function () {
  var $ = function (id) { return document.getElementById(id) }
  var hook = function (name, payload) { return Fanke.callHook(name, payload || {}) }
  var toast = function (msg, ok) { Fanke.emit('toast', { message: msg, ok: ok !== false }) }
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
      var id = 'focus-confirm-' + Date.now() + '-' + (++confirmSeq)
      confirmPending.set(id, resolve)
      window.parent.postMessage({ type: 'fanke:confirm', id: id, message: message }, targetOrigin)
    })
  }

  // ---------- 统计 ----------
  function refreshStats() {
    hook('store.stats').then(function (d) {
      $('statTotal').textContent = d.total
    }).catch(function () { $('statTotal').textContent = '表未就绪' })
    hook('media.list', { mime_prefix: 'image/' }).then(function (d) {
      $('statMedia').textContent = d.total
    }).catch(function () { $('statMedia').textContent = '—' })
  }

  var baseOrigin = ''
  try {
    if (document.referrer) baseOrigin = new URL(document.referrer).origin
  } catch (_) {}

  function toAbsUrl(u) {
    var s = String(u || '').trim()
    if (!s) return ''
    if (s.startsWith('/') && !s.startsWith('//') && baseOrigin) return baseOrigin + s
    return s
  }

  // 与前端一致的默认焦点:正中心,各框居中
  function defaultFocus(isAuto) {
    var out = {
      cx: 0.5, cy: 0.5,
      square: { x: 0.25, y: 0.25, w: 0.5, h: 0.5 },
      wide: { x: 0.1, y: 0.21875, w: 0.8, h: 0.45 },
      tall: { x: 0.275, y: 0.1, w: 0.45, h: 0.8 }
    }
    if (isAuto) out.auto = true
    return out
  }

  function isDefaultPlaceholder(v) {
    if (!v || typeof v !== 'object') return true
    var near = function (a, b, tol) { return Math.abs(Number(a) - b) < (tol || 0.015) }
    return near(v.cx, 0.5) && near(v.cy, 0.5) && v.square && near(v.square.x, 0.25, 0.02) && near(v.square.y, 0.25, 0.02)
  }

  function round4(n) {
    return Math.round(n * 10000) / 10000
  }

  // ---------- 4 维显著性特征检测 + 二维积分图 ----------
  function computeSaliencyFocus(rgba, w, h) {
    if (!rgba || w < 4 || h < 4) return defaultFocus(true)
    var n = w * h
    var lum = new Float64Array(n)
    var sat = new Float64Array(n)
    var skin = new Float64Array(n)

    for (var i = 0; i < n; i++) {
      var off = i * 4
      var r = rgba[off]
      var g = rgba[off + 1]
      var b = rgba[off + 2]
      var l = (0.299 * r + 0.587 * g + 0.114 * b) / 255
      lum[i] = l
      var mx = r > g ? (r > b ? r : b) : (g > b ? g : b)
      var mn = r < g ? (r < b ? r : b) : (g < b ? g : b)
      if (l > 0.1 && l < 0.92 && mx > 0) {
        sat[i] = (mx - mn) / (mx + 1)
      }
      if (r > 95 && g > 40 && b > 20 && (mx - mn) > 15 && Math.abs(r - g) > 15 && r > g && r > b) {
        var sum = r + g + b + 1
        var nr = r / sum
        var ng = g / sum
        var dr = nr - 0.45
        var dg = ng - 0.31
        var d = Math.sqrt(dr * dr + dg * dg)
        skin[i] = Math.max(0, 1 - d * 4.5)
      }
    }

    var sal = new Float64Array(n)
    var totalSal = 0
    for (var y = 0; y < h; y++) {
      var ny = (y + 0.5) / h
      var yPrev = y > 0 ? y - 1 : 0
      var yNext = y < h - 1 ? y + 1 : h - 1
      for (var x = 0; x < w; x++) {
        var nx = (x + 0.5) / w
        var xPrev = x > 0 ? x - 1 : 0
        var xNext = x < w - 1 ? x + 1 : w - 1
        var gx = Math.abs(lum[y * w + xNext] - lum[y * w + xPrev])
        var gy = Math.abs(lum[yNext * w + x] - lum[yPrev * w + x])
        var edge = Math.min(1, (gx + gy) * 1.4)

        var dxC = nx - 0.5
        var dyC = ny - 0.5
        var centerPrior = Math.exp(-(dxC * dxC + dyC * dyC) / 0.2)

        var idx = y * w + x
        var score = edge * 0.48 + skin[idx] * 0.26 + sat[idx] * 0.18 + centerPrior * 0.08
        sal[idx] = score
        totalSal += score
      }
    }

    if (totalSal <= 1e-6) return defaultFocus(true)

    // 二维积分图 (w+1) x (h+1)
    var stride = w + 1
    var integral = new Float64Array(stride * (h + 1))
    for (var iy = 1; iy <= h; iy++) {
      var rowSum = 0
      for (var ix = 1; ix <= w; ix++) {
        rowSum += sal[(iy - 1) * w + (ix - 1)]
        integral[iy * stride + ix] = integral[(iy - 1) * stride + ix] + rowSum
      }
    }

    function rectSum(x0, y0, x1, y1) {
      return integral[y1 * stride + x1] - integral[y0 * stride + x1] - integral[y1 * stride + x0] + integral[y0 * stride + x0]
    }

    function pickBestBox(targetAspect) {
      var maxW = w
      var maxH = h
      if (w / h > targetAspect) {
        maxW = Math.max(2, Math.floor(h * targetAspect))
      } else {
        maxH = Math.max(2, Math.floor(w / targetAspect))
      }
      var bestScore = -1
      var best = { x: 0.25, y: 0.25, w: 0.5, h: 0.5 }
      var scales = [0.35, 0.5, 0.68, 0.85]
      var stepX = Math.max(1, Math.floor(w / 24))
      var stepY = Math.max(1, Math.floor(h / 24))

      for (var si = 0; si < scales.length; si++) {
        var bw = Math.max(2, Math.min(w, Math.round(maxW * scales[si])))
        var bh = Math.max(2, Math.min(h, Math.round(maxH * scales[si])))
        var area = bw * bh
        for (var sy = 0; sy <= h - bh; sy += stepY) {
          for (var sx = 0; sx <= w - bw; sx += stepX) {
            var e = rectSum(sx, sy, sx + bw, sy + bh)
            var density = e / area
            var ratio = e / totalSal
            var sc = density * 0.65 + ratio * 0.35
            if (sc > bestScore) {
              bestScore = sc
              best = {
                x: round4(sx / w),
                y: round4(sy / h),
                w: round4(bw / w),
                h: round4(bh / h)
              }
            }
          }
        }
      }
      return best
    }

    var sq = pickBestBox(1)
    var wd = pickBestBox(16 / 9)
    var tl = pickBestBox(9 / 16)

    // 计算高显著性像素的平方加权质心，精准锁定主体中心点
    var avgSal = totalSal / n
    var sumW = 0
    var sumX = 0
    var sumY = 0
    for (var cyi = 0; cyi < h; cyi++) {
      for (var cxi = 0; cxi < w; cxi++) {
        var sv = sal[cyi * w + cxi]
        if (sv <= avgSal) continue
        var wt = sv * sv
        sumW += wt
        sumX += ((cxi + 0.5) / w) * wt
        sumY += ((cyi + 0.5) / h) * wt
      }
    }
    var cx = sumW > 0 ? sumX / sumW : sq.x + sq.w / 2
    var cy = sumW > 0 ? sumY / sumW : sq.y + sq.h / 2

    return {
      cx: round4(Math.max(0.05, Math.min(0.95, cx))),
      cy: round4(Math.max(0.05, Math.min(0.95, cy))),
      square: sq,
      wide: wd,
      tall: tl,
      auto: true
    }
  }

  function loadCanvasPixels(srcUrl) {
    return new Promise(function (resolve, reject) {
      var img = new Image()
      var done = false
      var timer = setTimeout(function () {
        if (!done) { done = true; reject(new Error('timeout')) }
      }, 8000)
      img.crossOrigin = 'anonymous'
      img.onload = function () {
        if (done) return
        done = true
        clearTimeout(timer)
        try {
          var iw = img.naturalWidth || img.width
          var ih = img.naturalHeight || img.height
          if (!iw || !ih) return reject(new Error('empty image'))
          var scale = Math.min(1, 160 / Math.max(iw, ih))
          var cw = Math.max(8, Math.round(iw * scale))
          var ch = Math.max(8, Math.round(ih * scale))
          var canvas = document.createElement('canvas')
          canvas.width = cw
          canvas.height = ch
          var ctx = canvas.getContext('2d')
          if (!ctx) return reject(new Error('no canvas ctx'))
          ctx.drawImage(img, 0, 0, cw, ch)
          var data = ctx.getImageData(0, 0, cw, ch).data
          resolve({ rgba: data, w: cw, h: ch })
        } catch (err) {
          reject(err)
        }
      }
      img.onerror = function () {
        if (!done) { done = true; clearTimeout(timer); reject(new Error('load error')) }
      }
      img.src = srcUrl
    })
  }

  var sampleSeq = 0
  var pendingSamples = {}
  window.addEventListener('message', function (ev) {
    if (ev.source !== window.parent) return
    var d = ev.data
    if (!d || d.type !== 'fanke:image:sample:result') return
    var entry = pendingSamples[d.id]
    if (!entry) return
    delete pendingSamples[d.id]
    clearTimeout(entry.timer)
    if (d.ok && d.rgba && d.w && d.h) {
      entry.resolve({ rgba: d.rgba, w: d.w, h: d.h })
    } else {
      entry.reject(new Error(d.error || 'host sample failed'))
    }
  })

  function samplePixelsViaHost(rawUrl, maxSide) {
    if (!window.parent || window.parent === window) {
      return Promise.reject(new Error('no host'))
    }
    return new Promise(function (resolve, reject) {
      var id = 'smp_' + (++sampleSeq)
      var timer = setTimeout(function () {
        if (pendingSamples[id]) {
          delete pendingSamples[id]
          reject(new Error('host sample timeout'))
        }
      }, 10000)
      pendingSamples[id] = { resolve: resolve, reject: reject, timer: timer }
      window.parent.postMessage({ type: 'fanke:image:sample', id: id, url: rawUrl, maxSide: maxSide || 160 }, '*')
    })
  }

  function analyzeImageFocus(rawUrl) {
    var abs = toAbsUrl(rawUrl)
    return samplePixelsViaHost(rawUrl, 160).catch(function () {
      return loadCanvasPixels(abs)
    }).then(function (pix) {
      return { focus: computeSaliencyFocus(pix.rgba, pix.w, pix.h), fallback: false }
    }).catch(function () {
      return { focus: defaultFocus(true), fallback: true }
    })
  }

  // ---------- 批量智能选焦点 ----------
  var smartStopped = false
  var smartRunning = false

  function setSmartRunning(running) {
    smartRunning = running
    $('smartMissingBtn').disabled = running
    $('smartAllBtn').disabled = running
    if (running) $('stopSmartBtn').classList.remove('hidden')
    else $('stopSmartBtn').classList.add('hidden')
  }

  $('stopSmartBtn').addEventListener('click', function () {
    smartStopped = true
    $('smartMsg').textContent = '正在停止，等待当前批次落库…'
  })

  function runSmartBatch(mode) {
    if (smartRunning) return
    smartStopped = false
    setSmartRunning(true)
    $('smartProgWrap').classList.remove('hidden')
    $('smartProg').style.width = '0%'
    $('smartMsg').textContent = '读取媒体库与已有焦点记录…'

    var includeManual = !!$('includeManualChk').checked
    Promise.all([
      hook('media.list', { mime_prefix: 'image/' }),
      hook('store.list')
    ]).then(function (rs) {
      var mediaItems = (rs[0] && rs[0].items) || []
      var existingMap = {}
      var storeItems = (rs[1] && rs[1].items) || []
      for (var i = 0; i < storeItems.length; i++) {
        existingMap[storeItems[i].key] = storeItems[i].value
      }
      if (!mediaItems.length) {
        $('smartMsg').textContent = '媒体库暂无图片'
        $('smartProgWrap').classList.add('hidden')
        setSmartRunning(false)
        return
      }

      var queue = []
      var skippedManual = 0
      for (var j = 0; j < mediaItems.length; j++) {
        var url = mediaItems[j].url
        var cur = existingMap[url]
        if (mode === 'missing') {
          if (isDefaultPlaceholder(cur)) queue.push(url)
        } else {
          if (cur && !isDefaultPlaceholder(cur) && !cur.auto && !includeManual) {
            skippedManual++
          } else {
            queue.push(url)
          }
        }
      }

      if (!queue.length) {
        $('smartMsg').textContent = '无需处理（跳过手动精调 ' + skippedManual + ' 张）'
        $('smartProgWrap').classList.add('hidden')
        setSmartRunning(false)
        return
      }

      var total = queue.length
      var doneCount = 0
      var okCount = 0
      var fallbackCount = 0
      var pendingSave = []
      var cursor = 0

      function flushBatch() {
        if (!pendingSave.length) return Promise.resolve()
        var batch = pendingSave.splice(0, pendingSave.length)
        return hook('store.import', { items: batch, overwrite: true })
      }

      function worker() {
        if (smartStopped || cursor >= queue.length) return Promise.resolve()
        var u = queue[cursor++]
        return analyzeImageFocus(u).then(function (res) {
          doneCount++
          if (res.fallback) fallbackCount++
          else okCount++
          pendingSave.push({ key: u, value: res.focus })
          $('smartProg').style.width = Math.round((doneCount / total) * 100) + '%'
          $('smartMsg').textContent = '识别中 ' + doneCount + '/' + total + '（成功 ' + okCount + ' · 跳过手动 ' + skippedManual + ' · 回落默认 ' + fallbackCount + '）'
          if (pendingSave.length >= 20) {
            return flushBatch().then(worker)
          }
          return worker()
        })
      }

      var workers = []
      for (var w = 0; w < 4; w++) workers.push(worker())
      return Promise.all(workers).then(flushBatch).then(function () {
        var prefix = smartStopped ? '已停止：' : '完成：'
        $('smartMsg').textContent = prefix + '成功 ' + okCount + ' 张，跳过手动 ' + skippedManual + ' 张，回落默认 ' + fallbackCount + ' 张'
        toast(smartStopped ? '已停止批量识别' : '批量智能选焦点完成')
        refreshStats()
        setSmartRunning(false)
      })
    }).catch(function (e) {
      $('smartMsg').textContent = '批量识别失败：' + (e && e.message ? e.message : '未知错误')
      setSmartRunning(false)
    })
  }

  $('smartMissingBtn').addEventListener('click', function () {
    runSmartBatch('missing')
  })

  $('smartAllBtn').addEventListener('click', function () {
    askConfirm('确认对媒体库全部图片重新执行智能选焦点？未勾选「包含已手动精调」时，手工标注会被自动跳过保护。').then(function (ok) {
      if (ok) runSmartBatch('all')
    })
  })

  // ---------- 导出 ----------
  $('exportBtn').addEventListener('click', function () {
    var btn = this
    btn.disabled = true
    hook('store.export').then(function (d) {
      var blob = new Blob([JSON.stringify(d, null, 2)], { type: 'application/json' })
      var a = document.createElement('a')
      var blobUrl = URL.createObjectURL(blob)
      a.href = blobUrl
      a.download = 'image-focus-export-' + new Date().toISOString().slice(0, 10) + '.json'
      a.click()
      setTimeout(function () { URL.revokeObjectURL(blobUrl) }, 10000)
      $('manageMsg').textContent = '已导出 ' + d.count + ' 条'
    }).catch(function (e) {
      $('manageMsg').textContent = '导出失败:' + e.message
    }).finally(function () { btn.disabled = false })
  })

  // ---------- 导入 ----------
  $('importBtn').addEventListener('click', function () { $('importFile').click() })
  $('importFile').addEventListener('change', function () {
    var f = this.files && this.files[0]
    if (!f) return
    var reader = new FileReader()
    reader.onload = function () {
      var json
      try { json = JSON.parse(reader.result) } catch (e) {
        $('manageMsg').textContent = '文件不是合法 JSON'
        return
      }
      var items = json && (json.items || json)
      if (!Array.isArray(items)) {
        $('manageMsg').textContent = '格式错误:期望 {items:[{key,value}...]}'
        return
      }
      // 兼容旧版导出格式 {url, focus}
      items = items.map(function (it) {
        if (it && it.key !== undefined) return { key: it.key, value: it.value }
        if (it && it.url !== undefined) return { key: it.url, value: it.focus }
        return { key: '', value: null }
      })
      hook('store.import', { items: items }).then(function (d) {
        $('manageMsg').textContent = '导入完成:' + d.imported + ' 条' + (d.skipped ? ',跳过 ' + d.skipped + ' 条' : '')
        toast('导入完成')
        refreshStats()
      }).catch(function (e) {
        $('manageMsg').textContent = '导入失败:' + e.message
      })
    }
    reader.readAsText(f)
    this.value = ''
  })

  // ---------- 去重 ----------
  $('dedupBtn').addEventListener('click', function () {
    var btn = this
    btn.disabled = true
    hook('store.dedup').then(function (d) {
      $('manageMsg').textContent = '去重完成:移除 ' + d.removed + ' 条,现存 ' + d.total + ' 条'
      refreshStats()
    }).catch(function (e) {
      $('manageMsg').textContent = '去重失败:' + e.message
    }).finally(function () { btn.disabled = false })
  })

  // ---------- 无效链接检测 ----------
  var badUrls = []

  // 浏览器侧探测:<img> 加载成功即浏览器可达
  function browserProbe(url) {
    return new Promise(function (resolve) {
      var done = false
      var finish = function (ok) { if (!done) { done = true; resolve(ok) } }
      var img = new Image()
      img.onload = function () { finish(true) }
      img.onerror = function () { finish(false) }
      setTimeout(function () { finish(false) }, 6000)
      img.src = url
    })
  }

  // 并发池
  function pool(items, size, worker, onStep) {
    var i = 0
    var results = {}
    return new Promise(function (resolve) {
      var running = 0
      function next() {
        while (running < size && i < items.length) {
          ;(function (item) {
            i++; running++
            worker(item).then(function (r) {
              results[item] = r
              running--
              if (onStep) onStep()
              next()
            })
          })(items[i])
        }
        if (i >= items.length && running === 0) resolve(results)
      }
      next()
    })
  }

  $('checkBtn').addEventListener('click', function () {
    var btn = this
    btn.disabled = true
    badUrls = []
    $('badList').classList.add('hidden')
    $('badActions').classList.add('hidden')
    $('checkProgWrap').classList.remove('hidden')
    $('checkProg').style.width = '0%'
    $('checkMsg').textContent = '读取记录…'

    hook('store.list').then(function (d) {
      var urls = (d.items || []).map(function (it) { return it.key })
      if (!urls.length) {
        $('checkMsg').textContent = '暂无记录'
        btn.disabled = false
        $('checkProgWrap').classList.add('hidden')
        return
      }
      var total = urls.length
      var doneCount = 0
      var step = function () {
        doneCount++
        $('checkProg').style.width = Math.round(doneCount / total * 100) + '%'
        $('checkMsg').textContent = '检测中 ' + doneCount + '/' + total
      }

      // 后端分批(≤100/批)
      var backendMap = {}
      var batches = []
      for (var i = 0; i < urls.length; i += 100) batches.push(urls.slice(i, i + 100))
      var backendP = batches.reduce(function (p, batch) {
        return p.then(function () {
          return hook('http.check_url', { urls: batch }).then(function (r) {
            Object.assign(backendMap, r.reachable || {})
          })
        })
      }, Promise.resolve())

      // 浏览器逐条(并发 8)
      var browserP = pool(urls, 8, browserProbe, step).then(function (m) { return m })

      Promise.all([backendP, browserP]).then(function (rs) {
        var browserMap = rs[1]
        badUrls = urls.filter(function (u) {
          var bOk = !!browserMap[u]
          var sOk = !!backendMap[u]
          return !bOk && !sOk // 双不可达才无效
        })
        $('checkProgWrap').classList.add('hidden')
        if (!badUrls.length) {
          $('checkMsg').innerHTML = '<span class="ok">全部链接有效(' + total + ' 条)</span>'
          toast('链接检测完成,全部有效')
        } else {
          $('checkMsg').innerHTML = '<span class="warn">发现 ' + badUrls.length + ' / ' + total + ' 条无效链接</span>'
          $('badList').innerHTML = badUrls.map(function (u) {
            var d = document.createElement('div')
            d.textContent = u
            return d.outerHTML
          }).join('')
          $('badList').classList.remove('hidden')
          $('badActions').classList.remove('hidden')
        }
        btn.disabled = false
      }).catch(function (e) {
        $('checkMsg').textContent = '检测失败:' + e.message
        $('checkProgWrap').classList.add('hidden')
        btn.disabled = false
      })
    }).catch(function (e) {
      $('checkMsg').textContent = '读取记录失败:' + e.message
      btn.disabled = false
    })
  })

  $('deleteBadBtn').addEventListener('click', function () {
    if (!badUrls.length) return
    var btn = this
    askConfirm('确认删除 ' + badUrls.length + ' 条无效焦点记录?此操作不可恢复。').then(function (ok) {
      if (!ok) return
      btn.disabled = true
      hook('store.delete', { keys: badUrls }).then(function (d) {
        $('checkMsg').textContent = '已删除 ' + d.deleted + ' 条'
        $('badList').classList.add('hidden')
        $('badActions').classList.add('hidden')
        toast('已清理无效记录')
        refreshStats()
      }).catch(function (e) {
        $('checkMsg').textContent = '删除失败:' + e.message
      }).finally(function () { btn.disabled = false })
    })
  })
  $('cancelBadBtn').addEventListener('click', function () {
    $('badList').classList.add('hidden')
    $('badActions').classList.add('hidden')
  })

  // 页面加载即刷新统计
  if (window.Fanke) refreshStats()
})()
