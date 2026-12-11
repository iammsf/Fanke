// 文章互动与专题系列后台脚本（单文件无 import）
interface FankeBridge {
  callHook: (name: string, payload?: unknown) => Promise<any>
  emit?: (name: string, payload?: unknown) => void
  initDone?: () => void
  isInit?: boolean
}
interface Window {
  Fanke?: FankeBridge
}

interface TipQR {
  label: string
  url: string
  qr_url?: string
  platform?: string
  launch_url?: string
}

interface InteractConfig {
  reactions_enabled: boolean
  reaction_types: string[]
  tip_enabled: boolean
  tip_title: string
  tip_description: string
  tip_qrcodes: TipQR[]
  series_enabled: boolean
}

interface SeriesItem {
  id: string
  name: string
  description: string
  slugs: string[]
}

(function () {
  let config: InteractConfig = {
    reactions_enabled: true,
    reaction_types: ['like', 'insightful', 'cheer'],
    tip_enabled: false,
    tip_title: '请作者喝杯咖啡',
    tip_description: '如果这篇文章对你有帮助，欢迎赞赏支持。',
    tip_qrcodes: [],
    series_enabled: true,
  }
  let seriesList: SeriesItem[] = []

  function $(id: string): HTMLElement {
    return document.getElementById(id) as HTMLElement
  }

  function showToast(msg: string, ok = true) {
    const el = $('toast')
    el.textContent = msg
    el.className = 'toast show' + (ok ? '' : ' err')
    setTimeout(() => el.classList.remove('show'), 2600)
  }

  function platformLabel(p?: string): string {
    if (p === 'alipay') return '支付宝'
    if (p === 'wechat') return '微信'
    if (p === 'qq') return 'QQ钱包'
    return '通用'
  }

  function renderQRs() {
    const box = $('qrList')
    box.textContent = ''
    if (!config.tip_qrcodes.length) {
      const p = document.createElement('p')
      p.className = 'muted'
      p.style.margin = '0'
      p.textContent = '暂无二维码，点击上方「+ 添加二维码」配置微信/支付宝收款码。'
      box.appendChild(p)
      return
    }
    config.tip_qrcodes.forEach((qr, idx) => {
      const row = document.createElement('div')
      row.className = 'qr-item'

      const top = document.createElement('div')
      top.className = 'qr-item-top'

      const labelIn = document.createElement('input')
      labelIn.type = 'text'
      labelIn.placeholder = '例如：微信赞赏'
      labelIn.value = qr.label || ''
      labelIn.addEventListener('input', () => {
        config.tip_qrcodes[idx].label = labelIn.value
      })

      const urlIn = document.createElement('input')
      urlIn.type = 'url'
      urlIn.placeholder = '二维码图片 URL'
      urlIn.value = qr.url || ''

      const img = document.createElement('img')
      img.className = 'qr-thumb'
      img.alt = qr.label || 'QR'
      if (qr.url) img.src = qr.url
      else img.classList.add('hidden')

      const decodeBtn = document.createElement('button')
      decodeBtn.type = 'button'
      decodeBtn.textContent = '解析链接'

      const delBtn = document.createElement('button')
      delBtn.type = 'button'
      delBtn.className = 'danger'
      delBtn.textContent = '移除'
      delBtn.addEventListener('click', () => {
        config.tip_qrcodes.splice(idx, 1)
        renderQRs()
      })

      top.appendChild(labelIn)
      top.appendChild(urlIn)
      top.appendChild(img)
      top.appendChild(decodeBtn)
      top.appendChild(delBtn)

      const bottom = document.createElement('div')
      bottom.className = 'qr-item-bottom'

      const platPill = document.createElement('span')
      platPill.className = 'qr-plat ' + (qr.platform || '')
      platPill.textContent = platformLabel(qr.platform)

      const launchIn = document.createElement('input')
      launchIn.type = 'text'
      launchIn.placeholder = '移动端调起协议（保存或点解析自动生成，如 alipays://... / weixin://scanqrcode）'
      launchIn.value = qr.launch_url || ''
      launchIn.addEventListener('input', () => {
        config.tip_qrcodes[idx].launch_url = launchIn.value
      })

      bottom.appendChild(platPill)
      bottom.appendChild(launchIn)

      const rawHint = document.createElement('div')
      rawHint.className = 'qr-raw'
      rawHint.textContent = qr.qr_url
        ? '已解码内容：' + qr.qr_url
        : '提示：保存配置时后端会自动下载图片解析二维码链接，也可点右侧「解析链接」立即测试。'

      urlIn.addEventListener('input', () => {
        const v = urlIn.value.trim()
        config.tip_qrcodes[idx].url = v
        config.tip_qrcodes[idx].qr_url = ''
        if (v) {
          img.src = v
          img.classList.remove('hidden')
        } else {
          img.classList.add('hidden')
        }
      })

      decodeBtn.addEventListener('click', async () => {
        const u = urlIn.value.trim()
        if (!u || !window.Fanke) {
          showToast('请先填写二维码图片 URL', false)
          return
        }
        decodeBtn.disabled = true
        decodeBtn.textContent = '解析中…'
        try {
          const res = await window.Fanke.callHook('interact.manage', {
            action: 'decode_qr',
            url: u,
            label: labelIn.value.trim(),
          })
          config.tip_qrcodes[idx].qr_url = res?.qr_url || ''
          config.tip_qrcodes[idx].platform = res?.platform || 'custom'
          config.tip_qrcodes[idx].launch_url = res?.launch_url || ''
          renderQRs()
          showToast('二维码解析成功')
        } catch (e: any) {
          showToast('解析失败：' + (e?.message || e), false)
        } finally {
          decodeBtn.disabled = false
          decodeBtn.textContent = '解析链接'
        }
      })

      row.appendChild(top)
      row.appendChild(bottom)
      row.appendChild(rawHint)
      box.appendChild(row)
    })
  }

  function renderSeries() {
    const box = $('seriesList')
    box.textContent = ''
    if (!seriesList.length) {
      const p = document.createElement('p')
      p.className = 'muted'
      p.style.margin = '0'
      p.textContent = '暂无专题系列，点击下方「+ 新建专题」创建。'
      box.appendChild(p)
      return
    }
    seriesList.forEach((s, idx) => {
      const card = document.createElement('div')
      card.className = 'series-item'

      const head = document.createElement('div')
      head.className = 'row between'
      const tag = document.createElement('strong')
      tag.textContent = '专题 #' + (idx + 1)
      const delBtn = document.createElement('button')
      delBtn.type = 'button'
      delBtn.className = 'danger'
      delBtn.textContent = '删除专题'
      delBtn.addEventListener('click', () => {
        seriesList.splice(idx, 1)
        renderSeries()
      })
      head.appendChild(tag)
      head.appendChild(delBtn)

      const nameField = document.createElement('label')
      nameField.className = 'field'
      nameField.textContent = '专题名称'
      const nameIn = document.createElement('input')
      nameIn.type = 'text'
      nameIn.placeholder = '例如：从零搭建个人博客'
      nameIn.value = s.name || ''
      nameIn.addEventListener('input', () => {
        seriesList[idx].name = nameIn.value
      })
      nameField.appendChild(nameIn)

      const descField = document.createElement('label')
      descField.className = 'field'
      descField.textContent = '专题简介'
      const descIn = document.createElement('input')
      descIn.type = 'text'
      descIn.placeholder = '一句话说明这个系列的主题'
      descIn.value = s.description || ''
      descIn.addEventListener('input', () => {
        seriesList[idx].description = descIn.value
      })
      descField.appendChild(descIn)

      const slugsField = document.createElement('label')
      slugsField.className = 'field'
      slugsField.textContent = '文章 slug 列表（按顺序，每行一个或用逗号分隔）'
      const slugsIn = document.createElement('textarea')
      slugsIn.placeholder = 'post-slug-1\npost-slug-2'
      slugsIn.value = (s.slugs || []).join('\n')
      slugsIn.addEventListener('input', () => {
        seriesList[idx].slugs = slugsIn.value
          .split(/[\n,]+/)
          .map((x) => x.trim())
          .filter(Boolean)
      })
      slugsField.appendChild(slugsIn)

      card.appendChild(head)
      card.appendChild(nameField)
      card.appendChild(descField)
      card.appendChild(slugsField)
      box.appendChild(card)
    })
  }

  function applyConfigUI() {
    ;($('reactionsEnabled') as HTMLInputElement).checked = !!config.reactions_enabled
    const typeSet = new Set(config.reaction_types || [])
    document.querySelectorAll<HTMLInputElement>('.react-type').forEach((chk) => {
      chk.checked = typeSet.has(chk.value)
    })
    ;($('tipEnabled') as HTMLInputElement).checked = !!config.tip_enabled
    ;($('tipTitle') as HTMLInputElement).value = config.tip_title || ''
    ;($('tipDesc') as HTMLInputElement).value = config.tip_description || ''
    ;($('seriesEnabled') as HTMLInputElement).checked = !!config.series_enabled
    renderQRs()
    renderSeries()
  }

  function collectConfig(): InteractConfig {
    const types: string[] = []
    document.querySelectorAll<HTMLInputElement>('.react-type').forEach((chk) => {
      if (chk.checked) types.push(chk.value)
    })
    return {
      reactions_enabled: ($('reactionsEnabled') as HTMLInputElement).checked,
      reaction_types: types,
      tip_enabled: ($('tipEnabled') as HTMLInputElement).checked,
      tip_title: ($('tipTitle') as HTMLInputElement).value.trim(),
      tip_description: ($('tipDesc') as HTMLInputElement).value.trim(),
      tip_qrcodes: config.tip_qrcodes
        .map((q) => ({
          label: (q.label || '').trim(),
          url: (q.url || '').trim(),
          qr_url: (q.qr_url || '').trim() || undefined,
          platform: (q.platform || '').trim() || undefined,
          launch_url: (q.launch_url || '').trim() || undefined,
        }))
        .filter((q) => q.label || q.url),
      series_enabled: ($('seriesEnabled') as HTMLInputElement).checked,
    }
  }

  async function saveConfig() {
    if (!window.Fanke) return
    config = collectConfig()
    try {
      const res = await window.Fanke.callHook('interact.manage', { action: 'save_config', config })
      if (res && res.config) {
        config = { ...config, ...res.config }
        renderQRs()
      }
      showToast('配置已保存')
    } catch (e: any) {
      showToast('保存配置失败：' + (e?.message || e), false)
    }
  }

  async function saveSeries() {
    if (!window.Fanke) return
    config = collectConfig()
    const cleanSeries = seriesList
      .map((s) => ({
        id: s.id || 's_' + Date.now().toString(36),
        name: (s.name || '').trim(),
        description: (s.description || '').trim(),
        slugs: Array.isArray(s.slugs) ? s.slugs.map((x) => x.trim()).filter(Boolean) : [],
      }))
      .filter((s) => s.name)
    try {
      await window.Fanke.callHook('interact.manage', { action: 'save_config', config })
      await window.Fanke.callHook('interact.manage', { action: 'save_series', series: cleanSeries })
      seriesList = cleanSeries
      renderSeries()
      showToast('专题设置已保存')
    } catch (e: any) {
      showToast('保存专题失败：' + (e?.message || e), false)
    }
  }

  async function loadAll() {
    if (!window.Fanke) return
    try {
      const res = await window.Fanke.callHook('interact.manage', { action: 'get_all' })
      if (res && res.config) config = { ...config, ...res.config }
      if (!Array.isArray(config.tip_qrcodes)) config.tip_qrcodes = []
      if (!Array.isArray(config.reaction_types)) config.reaction_types = ['like', 'insightful', 'cheer']
      seriesList = Array.isArray(res && res.series) ? res.series : []
      applyConfigUI()
    } catch (e: any) {
      showToast('加载配置失败：' + (e?.message || e), false)
    }
  }

  function boot() {
    $('saveReactBtn').addEventListener('click', () => void saveConfig())
    $('saveTipBtn').addEventListener('click', () => void saveConfig())
    $('saveSeriesBtn').addEventListener('click', () => void saveSeries())
    $('addQrBtn').addEventListener('click', () => {
      config.tip_qrcodes.push({ label: '', url: '' })
      renderQRs()
    })
    $('addSeriesBtn').addEventListener('click', () => {
      seriesList.push({
        id: 's_' + Date.now().toString(36) + '_' + Math.random().toString(36).slice(2, 5),
        name: '',
        description: '',
        slugs: [],
      })
      renderSeries()
    })

    if (!window.Fanke) {
      showToast('Fanke 环境未就绪', false)
      return
    }
    if (window.Fanke.isInit && typeof window.Fanke.initDone === 'function') {
      window.Fanke.initDone()
      return
    }
    void loadAll()
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot)
  else boot()
})()
