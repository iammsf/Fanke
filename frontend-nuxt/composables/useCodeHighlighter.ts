// 代码高亮展示插件 (code-highlighter · Enlighter 风格) 前端集成。
// 认领 <fanke-code> 标签；开启 replace_pre 后同时接管正文里的默认 <pre><code> 代码块。
import {
  DEFAULT_CODE_CONFIG,
  detectCodeLanguage,
  isValidCodeTheme,
  normalizeCodeLang,
  renderCodeBlockHtml,
  type CodeHighlightConfig,
} from '~/utils/codeHighlighter'

const SLUG = 'code-highlighter'

function parseBoolAttr(raw: string | null, fallback: boolean): boolean {
  if (raw === null || raw === undefined || raw === '') return fallback
  const s = String(raw).trim().toLowerCase()
  if (s === 'true' || s === '1' || s === 'yes' || s === 'on') return true
  if (s === 'false' || s === '0' || s === 'no' || s === 'off') return false
  return fallback
}

function detectPreLang(pre: Element): string {
  const attrLang = pre.getAttribute('data-lang') || pre.getAttribute('data-language') || pre.getAttribute('lang')
  if (attrLang && attrLang.trim()) return normalizeCodeLang(attrLang)
  const code = pre.querySelector('code')
  const codeAttr = code?.getAttribute('data-lang') || code?.getAttribute('data-language')
  if (codeAttr && codeAttr.trim()) return normalizeCodeLang(codeAttr)
  const cls = `${pre.className || ''} ${code?.className || ''}`
  const m = cls.match(/(?:language-|lang-)([a-zA-Z0-9_+-]+)/)
  if (m?.[1]) return normalizeCodeLang(m[1])
  return 'auto'
}

export function useCodeHighlighter() {
  useCoreTagRenderers().claim('fanke-code')
  const { ensurePublic, isEnabled, syncExtensionStyles } = useExtensions()
  const { publicHook } = usePublicApi()
  const config = useState<CodeHighlightConfig>('fanke_ch_config', () => ({ ...DEFAULT_CODE_CONFIG }))
  const cfgLoaded = useState<boolean>('fanke_ch_loaded', () => false)

  async function load(force = false) {
    await ensurePublic()
    syncExtensionStyles()
    if (!isEnabled(SLUG)) return
    if (cfgLoaded.value && !force) return
    try {
      const res = await publicHook<{ items?: Record<string, any> }>(SLUG, 'store.get_batch', { keys: ['config'] })
      const raw = res?.items?.config
      if (raw && typeof raw === 'object') {
        config.value = {
          ...DEFAULT_CODE_CONFIG,
          ...raw,
          theme: isValidCodeTheme(raw.theme) ? String(raw.theme).toLowerCase() : DEFAULT_CODE_CONFIG.theme,
          font_size: Number(raw.font_size) >= 11 && Number(raw.font_size) <= 22 ? Number(raw.font_size) : DEFAULT_CODE_CONFIG.font_size,
          tab_size: Number(raw.tab_size) >= 2 && Number(raw.tab_size) <= 8 ? Number(raw.tab_size) : DEFAULT_CODE_CONFIG.tab_size,
        }
      }
      cfgLoaded.value = true
    } catch {
      // 读取失败沿用默认配置
    }
  }

  function transform(html: string): string {
    if (!html || !import.meta.client || !isEnabled(SLUG)) return html
    const cfg = config.value
    const hasCustom = /<fanke-code\b/i.test(html)
    const hasPre = cfg.replace_pre && /<pre\b/i.test(html)
    if (!hasCustom && !hasPre) return html

    const doc = new DOMParser().parseFromString(`<div id="__fanke_ch_root__">${html}</div>`, 'text/html')
    const root = doc.getElementById('__fanke_ch_root__')
    if (!root) return html

    // 1. 转换 <fanke-code>
    for (const el of Array.from(root.querySelectorAll('fanke-code'))) {
      const rawCode = el.textContent || ''
      const langAttr = el.getAttribute('lang') || el.getAttribute('language') || 'auto'
      const title = el.getAttribute('title') || ''
      const theme = el.getAttribute('theme') || ''
      const highlight = el.getAttribute('highlight') || ''
      const lineNumbers = parseBoolAttr(el.getAttribute('linenumbers'), cfg.line_numbers)
      const startLine = Number(el.getAttribute('startline') || 1) || 1
      const wordWrap = parseBoolAttr(el.getAttribute('wrap'), cfg.word_wrap)

      const rendered = renderCodeBlockHtml({
        code: rawCode,
        lang: langAttr,
        title,
        theme,
        highlight,
        lineNumbers,
        startLine,
        wordWrap,
        config: cfg,
      })
      const tpl = doc.createElement('template')
      tpl.innerHTML = rendered
      el.replaceWith(...Array.from(tpl.content.childNodes))
    }

    // 2. 可选接管默认 <pre><code>
    if (cfg.replace_pre) {
      for (const pre of Array.from(root.querySelectorAll('pre'))) {
        if (!pre.isConnected) continue
        if (pre.closest('.ch-block') || pre.classList.contains('ch-raw')) continue
        const codeEl = pre.querySelector('code')
        const rawCode = (codeEl ? codeEl.textContent : pre.textContent) || ''
        if (!rawCode.trim()) continue

        let lang = detectPreLang(pre)
        if (lang === 'auto' && cfg.auto_detect) {
          lang = detectCodeLanguage(rawCode).lang
        }
        const title = pre.getAttribute('data-title') || ''
        const theme = pre.getAttribute('data-theme') || ''
        const highlight = pre.getAttribute('data-highlight') || ''

        const rendered = renderCodeBlockHtml({
          code: rawCode,
          lang,
          title,
          theme,
          highlight,
          config: cfg,
        })
        const tpl = doc.createElement('template')
        tpl.innerHTML = rendered
        pre.replaceWith(...Array.from(tpl.content.childNodes))
      }
    }

    return root.innerHTML
  }

  /** 为容器内的 .ch-block 绑定复制 / 纯文本切换 / 换行切换事件（幂等，事件委托） */
  function bindInteractions(container: Element | null | undefined) {
    if (!import.meta.client || !container) return
    const host = container as HTMLElement
    if (host.dataset.chBound === '1') return
    host.dataset.chBound = '1'

    host.addEventListener('click', async (e: Event) => {
      const btn = (e.target as HTMLElement | null)?.closest?.('[data-ch-action]') as HTMLButtonElement | null
      if (!btn) return
      const block = btn.closest('.ch-block') as HTMLElement | null
      if (!block) return
      const action = btn.dataset.chAction

      if (action === 'wrap') {
        const next = !block.classList.contains('is-wrap')
        block.classList.toggle('is-wrap', next)
        btn.classList.toggle('is-active', next)
      } else if (action === 'raw') {
        const linesEl = block.querySelector('.ch-lines') as HTMLElement | null
        const rawEl = block.querySelector('.ch-raw') as HTMLElement | null
        if (!linesEl || !rawEl) return
        const showRaw = rawEl.hasAttribute('hidden')
        if (showRaw) {
          rawEl.removeAttribute('hidden')
          linesEl.setAttribute('hidden', '')
          btn.classList.add('is-active')
          btn.textContent = '高亮'
        } else {
          rawEl.setAttribute('hidden', '')
          linesEl.removeAttribute('hidden')
          btn.classList.remove('is-active')
          btn.textContent = '纯文本'
        }
      } else if (action === 'copy') {
        const rawText = block.querySelector('.ch-raw code')?.textContent ?? block.querySelector('.ch-lines')?.textContent ?? ''
        let ok = false
        try {
          if (navigator.clipboard?.writeText) {
            await navigator.clipboard.writeText(rawText)
            ok = true
          }
        } catch {
          // fallback
        }
        if (!ok) {
          try {
            const ta = document.createElement('textarea')
            ta.value = rawText
            ta.setAttribute('readonly', '')
            ta.style.position = 'fixed'
            ta.style.opacity = '0'
            document.body.appendChild(ta)
            ta.select()
            ok = document.execCommand('copy')
            document.body.removeChild(ta)
          } catch {
            ok = false
          }
        }
        if (ok) {
          btn.textContent = '已复制 ✓'
          btn.classList.add('is-copied')
          window.setTimeout(() => {
            btn.textContent = '复制'
            btn.classList.remove('is-copied')
          }, 1500)
        }
      }
    })
  }

  return {
    active: computed(() => isEnabled(SLUG)),
    config,
    load,
    transform,
    bindInteractions,
  }
}
