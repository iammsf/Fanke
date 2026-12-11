interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit: (name: string, payload?: unknown) => void
  initDone?: () => void
  isInit?: boolean
}
interface Window {
  Fanke?: FankeBridge
}

interface RevisionItem {
  rev_id: string
  post_id: number
  slug: string
  title: string
  summary: string
  content_md: string
  content_html: string
  editor_mode?: string
  saved_at: string
  note?: string
}

;(function () {
  var F = window.Fanke
  var isPanel = new URLSearchParams(location.search).get('panel') === '1'
  var sameOrigin = location.origin && location.origin !== 'null' ? location.origin : ''
  var targetOrigin = sameOrigin || '*'

  if (isPanel) {
    document.body.classList.add('panel-mode')
  }

  var $ = function (id: string) {
    return document.getElementById(id)
  }

  function toast(msg: string, ok?: boolean) {
    if (F && typeof F.emit === 'function') {
      F.emit('toast', { message: msg, ok: ok !== false })
    }
  }

  var confirmSeq = 0
  var confirmPending = new Map<string, (ok: boolean) => void>()

  function askConfirm(message: string): Promise<boolean> {
    if (window.parent === window) return Promise.resolve(confirm(message))
    return new Promise(function (resolve) {
      var id = 'pr-confirm-' + Date.now() + '-' + (++confirmSeq)
      confirmPending.set(id, resolve)
      window.parent.postMessage({ type: 'fanke:confirm', id: id, message: message }, targetOrigin)
    })
  }

  var editorState = {
    post_id: 0,
    title: '',
    summary: '',
    content: '',
  }
  var revisions: RevisionItem[] = []
  var selectedRev: RevisionItem | null = null
  var lastLoadedPostId = -1
  var hasAppliedUndo = false

  function fmtTime(iso: string): string {
    if (!iso) return '—'
    var d = new Date(iso)
    if (isNaN(d.getTime())) return iso
    return d.toISOString().slice(0, 19).replace('T', ' ')
  }

  function stripHtml(html: string): string {
    return String(html || '')
      .replace(/<br\s*\/?>/gi, '\n')
      .replace(/<\/(p|div|li|h[1-6]|blockquote|pre)>/gi, '\n')
      .replace(/<[^>]+>/g, '')
      .trim()
  }

  function getRevText(rev: RevisionItem): string {
    if (rev.content_md && rev.content_md.trim()) return rev.content_md
    if (rev.content_html && rev.content_html.trim()) return stripHtml(rev.content_html)
    return ''
  }

  function computeLineDiff(oldText: string, newText: string): Array<{ type: 'ctx' | 'add' | 'del'; text: string }> {
    var a = String(oldText || '').split('\n')
    var b = String(newText || '').split('\n')
    if (a.length === 1 && a[0] === '') a = []
    if (b.length === 1 && b[0] === '') b = []

    // 行数过多时使用首尾裁剪避免 O(N*M) 过大
    if (a.length * b.length > 40000) {
      var fallback: Array<{ type: 'ctx' | 'add' | 'del'; text: string }> = []
      for (var i = 0; i < a.length; i++) fallback.push({ type: 'del', text: a[i] })
      for (var j = 0; j < b.length; j++) fallback.push({ type: 'add', text: b[j] })
      return fallback
    }

    var m = a.length
    var n = b.length
    var dp: number[][] = []
    for (var r = 0; r <= m; r++) {
      dp[r] = new Array(n + 1).fill(0)
    }
    for (var x = m - 1; x >= 0; x--) {
      for (var y = n - 1; y >= 0; y--) {
        if (a[x] === b[y]) {
          dp[x][y] = dp[x + 1][y + 1] + 1
        } else {
          dp[x][y] = dp[x + 1][y] >= dp[x][y + 1] ? dp[x + 1][y] : dp[x][y + 1]
        }
      }
    }

    var ops: Array<{ type: 'ctx' | 'add' | 'del'; text: string }> = []
    var ix = 0
    var iy = 0
    while (ix < m && iy < n) {
      if (a[ix] === b[iy]) {
        ops.push({ type: 'ctx', text: a[ix] })
        ix++
        iy++
      } else if (dp[ix + 1][iy] >= dp[ix][iy + 1]) {
        ops.push({ type: 'del', text: a[ix] })
        ix++
      } else {
        ops.push({ type: 'add', text: b[iy] })
        iy++
      }
    }
    while (ix < m) {
      ops.push({ type: 'del', text: a[ix] })
      ix++
    }
    while (iy < n) {
      ops.push({ type: 'add', text: b[iy] })
      iy++
    }
    return ops
  }

  function appendDiffBlock(container: HTMLElement, label: string, currentVal: string, revVal: string) {
    var sec = document.createElement('div')
    sec.className = 'diff-section'
    var lbl = document.createElement('div')
    lbl.className = 'diff-label'
    lbl.textContent = label + '（红色=当前编辑器，绿色=选中历史版本）'
    var box = document.createElement('div')
    box.className = 'diff-box'

    var ops = computeLineDiff(currentVal, revVal)
    if (!ops.length) {
      var empty = document.createElement('div')
      empty.className = 'diff-line diff-ctx'
      empty.textContent = '（内容为空）'
      box.appendChild(empty)
    } else {
      for (var i = 0; i < ops.length; i++) {
        var op = ops[i]
        var line = document.createElement('div')
        line.className = 'diff-line diff-' + op.type
        var prefix = op.type === 'add' ? '+ ' : op.type === 'del' ? '- ' : '  '
        line.textContent = prefix + op.text
        box.appendChild(line)
      }
    }
    sec.append(lbl, box)
    container.appendChild(sec)
  }

  function renderDiff(rev: RevisionItem) {
    selectedRev = rev
    var card = $('diffCard')
    var container = $('diffContainer')
    var actions = $('diffActions')
    if (!card || !container || !actions) return

    card.style.display = ''
    var dt = $('diffTitle')
    if (dt) dt.textContent = '版本对比：' + (rev.title || rev.slug || '#' + rev.post_id)
    var dtm = $('diffTime')
    if (dtm) dtm.textContent = fmtTime(rev.saved_at)

    container.innerHTML = ''
    if (isPanel) {
      appendDiffBlock(container, '标题', editorState.title, rev.title || '')
      appendDiffBlock(container, '摘要', editorState.summary, rev.summary || '')
      appendDiffBlock(container, '正文', editorState.content, getRevText(rev))
    } else {
      appendDiffBlock(container, '标题', '', rev.title || '')
      appendDiffBlock(container, '摘要', '', rev.summary || '')
      appendDiffBlock(container, '正文', '', getRevText(rev))
    }

    actions.innerHTML = ''
    if (isPanel) {
      var applyBtn = document.createElement('button')
      applyBtn.type = 'button'
      applyBtn.className = 'primary'
      applyBtn.textContent = '回填到编辑器（可撤销）'
      applyBtn.addEventListener('click', function () {
        window.parent.postMessage(
          {
            type: 'fanke:editor:apply',
            payload: {
              title: rev.title || '',
              summary: rev.summary || '',
              content_html: rev.content_html || '',
              allow_empty: true,
            },
          },
          targetOrigin,
        )
        hasAppliedUndo = true
        toast('已将历史版本回填到编辑器')
        renderDiff(rev)
      })
      actions.appendChild(applyBtn)

      if (hasAppliedUndo) {
        var undoBtn = document.createElement('button')
        undoBtn.type = 'button'
        undoBtn.textContent = '撤销回填'
        undoBtn.addEventListener('click', function () {
          window.parent.postMessage({ type: 'fanke:editor:undo' }, targetOrigin)
          hasAppliedUndo = false
          toast('已发送撤销回填指令')
          renderDiff(rev)
        })
        actions.appendChild(undoBtn)
      }
    }

    var restoreBtn = document.createElement('button')
    restoreBtn.type = 'button'
    restoreBtn.className = isPanel ? '' : 'primary'
    restoreBtn.textContent = '直接回滚并入库'
    restoreBtn.addEventListener('click', function () {
      if (!F) return
      askConfirm('确认将文章回滚到 ' + fmtTime(rev.saved_at) + ' 的快照并直接写入数据库？（当前内容会自动先备份）').then(function (ok) {
        if (!ok) return
        restoreBtn.disabled = true
        F!.callHook('revisions.manage', {
          action: 'restore',
          post_id: rev.post_id,
          rev_id: rev.rev_id,
        })
          .then(function () {
            toast('文章已回滚并入库')
            if (isPanel) {
              window.parent.postMessage(
                {
                  type: 'fanke:editor:apply',
                  payload: {
                    title: rev.title || '',
                    summary: rev.summary || '',
                    content_html: rev.content_html || '',
                    allow_empty: true,
                  },
                },
                targetOrigin,
              )
            }
            loadRevisions(isPanel ? editorState.post_id : 0)
          })
          .catch(function (e) {
            toast('回滚失败：' + (e && e.message ? e.message : '未知错误'), false)
          })
          .finally(function () {
            restoreBtn.disabled = false
          })
      })
    })
    actions.appendChild(restoreBtn)

    var delBtn = document.createElement('button')
    delBtn.type = 'button'
    delBtn.className = 'danger'
    delBtn.textContent = '删除此快照'
    delBtn.addEventListener('click', function () {
      if (!F) return
      askConfirm('确认删除该历史快照？').then(function (ok) {
        if (!ok) return
        delBtn.disabled = true
        F!.callHook('revisions.manage', {
          action: 'delete',
          post_id: rev.post_id,
          rev_id: rev.rev_id,
        })
          .then(function () {
            toast('已删除历史快照')
            selectedRev = null
            var dc = $('diffCard')
            if (dc) dc.style.display = 'none'
            loadRevisions(isPanel ? editorState.post_id : 0)
          })
          .catch(function (e) {
            toast('删除失败：' + (e && e.message ? e.message : '未知错误'), false)
          })
          .finally(function () {
            delBtn.disabled = false
          })
      })
    })
    actions.appendChild(delBtn)
  }

  function renderList() {
    var listEl = $('revList')
    if (!listEl) return
    listEl.innerHTML = ''
    if (!revisions.length) {
      var empty = document.createElement('div')
      empty.className = 'muted'
      empty.textContent = isPanel ? '当前文章暂无历史快照' : '全站暂无历史快照'
      listEl.appendChild(empty)
      return
    }
    for (var i = 0; i < revisions.length; i++) {
      ;(function (rev: RevisionItem) {
        var row = document.createElement('div')
        row.className = 'rev-item' + (selectedRev && selectedRev.rev_id === rev.rev_id ? ' active' : '')

        var meta = document.createElement('div')
        meta.className = 'rev-meta'
        var title = document.createElement('div')
        title.className = 'rev-title'
        title.textContent = rev.title || rev.slug || '未命名文章'
        var sub = document.createElement('div')
        sub.className = 'rev-sub'
        sub.textContent = fmtTime(rev.saved_at) + (rev.note ? ' · ' + rev.note : '') + (isPanel ? '' : ' · 文章 #' + rev.post_id)
        meta.append(title, sub)

        var acts = document.createElement('div')
        acts.className = 'rev-acts'
        var cmpBtn = document.createElement('button')
        cmpBtn.type = 'button'
        cmpBtn.className = 'sm'
        cmpBtn.textContent = '对比'
        cmpBtn.addEventListener('click', function (ev) {
          ev.stopPropagation()
          renderDiff(rev)
          renderList()
        })
        acts.appendChild(cmpBtn)

        row.addEventListener('click', function () {
          renderDiff(rev)
          renderList()
        })
        row.append(meta, acts)
        listEl.appendChild(row)
      })(revisions[i])
    }
  }

  function loadRevisions(postId: number) {
    if (!F) return
    var listEl = $('revList')
    if (listEl) listEl.textContent = '加载中…'
    var payload = postId > 0 ? { action: 'list', post_id: postId } : { action: 'list' }
    F.callHook('revisions.manage', payload)
      .then(function (res) {
        revisions = res && Array.isArray(res.items) ? res.items : []
        renderList()
        if (selectedRev) {
          var found = revisions.find(function (r) {
            return r.rev_id === selectedRev!.rev_id
          })
          if (found) renderDiff(found)
        }
      })
      .catch(function (e) {
        if (listEl) listEl.textContent = '加载失败：' + (e && e.message ? e.message : '未知错误')
      })
  }

  function loadConfig() {
    if (!F) return
    F.callHook('revisions.manage', { action: 'get_config' })
      .then(function (res) {
        var cfg = res && res.config ? res.config : res
        if (cfg && cfg.max_revisions !== undefined) {
          ;($('maxRevisionsInput') as HTMLInputElement).value = String(cfg.max_revisions)
        }
      })
      .catch(function () {})
  }

  window.addEventListener('message', function (ev) {
    if (ev.source !== window.parent) return
    if (sameOrigin && ev.origin !== sameOrigin) return
    var d = ev.data
    if (!d || typeof d !== 'object') return

    if (d.type === 'fanke:confirm:result' && confirmPending.has(d.id)) {
      var done = confirmPending.get(d.id)!
      confirmPending.delete(d.id)
      done(!!d.confirmed)
      return
    }

    if (d.type === 'fanke:editor:content' && d.payload) {
      var p = d.payload
      var pid = Number(p.post_id || 0)
      editorState.post_id = pid
      editorState.title = String(p.title || '')
      editorState.summary = String(p.summary || '')
      editorState.content = String(p.content || '')

      if (isPanel) {
        var hint = $('listHint')
        var listTitle = $('listTitle')
        if (listTitle) listTitle.textContent = '当前文章历史快照'
        if (pid <= 0) {
          if (hint) {
            hint.style.display = ''
            hint.textContent = '新建文章尚未保存，首次保存并再次编辑时会自动生成历史版本快照。'
          }
          revisions = []
          selectedRev = null
          var dc = $('diffCard')
          if (dc) dc.style.display = 'none'
          renderList()
        } else {
          if (hint) hint.style.display = 'none'
          if (pid !== lastLoadedPostId) {
            lastLoadedPostId = pid
            loadRevisions(pid)
          } else if (selectedRev) {
            renderDiff(selectedRev)
          }
        }
      }
    }
  })

  var saveCfgBtn = $('saveCfgBtn') as HTMLButtonElement | null
  if (saveCfgBtn) {
    saveCfgBtn.addEventListener('click', function () {
      if (!F || F.isInit) return
      var raw = Number(($('maxRevisionsInput') as HTMLInputElement).value)
      var maxRev = Number.isFinite(raw) ? Math.max(5, Math.min(100, Math.round(raw))) : 20
      ;($('maxRevisionsInput') as HTMLInputElement).value = String(maxRev)
      saveCfgBtn.disabled = true
      var msgEl = $('cfgMsg')
      if (msgEl) msgEl.textContent = '正在保存…'
      F.callHook('revisions.manage', {
        action: 'save_config',
        config: { max_revisions: maxRev },
      })
        .then(function () {
          if (msgEl) msgEl.textContent = '已保存'
          toast('版本保留策略已保存')
        })
        .catch(function (e) {
          var err = e && e.message ? e.message : '未知错误'
          if (msgEl) msgEl.textContent = '保存失败：' + err
          toast('保存失败：' + err, false)
        })
        .finally(function () {
          saveCfgBtn.disabled = false
        })
    })
  }

  var refreshBtn = $('refreshBtn') as HTMLButtonElement | null
  if (refreshBtn) {
    refreshBtn.addEventListener('click', function () {
      if (!F || F.isInit) return
      if (isPanel) {
        if (editorState.post_id > 0) loadRevisions(editorState.post_id)
      } else {
        loadRevisions(0)
      }
    })
  }

  if (F) {
    if (F.isInit) {
      var banner = $('initBanner')
      if (banner) banner.classList.add('show')
      if (saveCfgBtn) saveCfgBtn.disabled = true
      if (refreshBtn) refreshBtn.disabled = true
      if (typeof F.initDone === 'function') {
        F.initDone()
      }
    } else if (isPanel) {
      var cfgCard = $('configCard')
      if (cfgCard) cfgCard.style.display = 'none'
      var lt = $('listTitle')
      if (lt) lt.textContent = '当前文章历史快照'
      var listEl = $('revList')
      if (listEl) listEl.textContent = '等待编辑器同步文章内容…'
    } else {
      loadConfig()
      loadRevisions(0)
    }
  }
})()
