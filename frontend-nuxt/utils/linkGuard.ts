import type { LinkGuardSettings } from '~/types'

export const LINK_GUARD_STORAGE_KEY = 'fanke_link_guard_skip_v1'
export const LINK_GUARD_MAX_RULES = 500

/** 全局内置白名单：官方备案查询域名（始终放行，除非被黑名单显式覆盖） */
export const LINK_GUARD_BUILTIN_WHITELIST: readonly string[] = [
  'beian.miit.gov.cn', // 工信部 ICP 备案查询
  'beian.mps.gov.cn', // 公安部联网备案查询
  'www.beian.gov.cn', // 公安部旧版/跳转域名
  'beian.gov.cn', // 公安部根域名
]

export type LinkGuardVerdict = 'allow' | 'warn' | 'danger'

export interface ExternalLinkInfo {
  verdict: LinkGuardVerdict
  href: string
  host: string
  hasCredentials: boolean
}

const CONTROL_OR_SPACE_RE = /[\u0000-\u0020\u007f]/
const IPV4_RE = /^\d{1,3}(?:\.\d{1,3}){3}$/

function stripHostBracketsAndDot(host: string): string {
  let h = host.trim().toLowerCase()
  if (h.startsWith('[') && h.endsWith(']')) {
    h = h.slice(1, -1)
  }
  while (h.endsWith('.')) {
    h = h.slice(0, -1)
  }
  return h
}

function isIPLiteral(host: string): boolean {
  if (host.includes(':')) return true
  if (!IPV4_RE.test(host)) return false
  return host.split('.').every((seg) => Number(seg) <= 255)
}

/**
 * 规范化单条域名规则：提取粘贴 URL 中的主机名、转小写/Punycode、去尾点，
 * 支持精确域名（example.com）与子域名通配（*.example.com，不含根域名）。
 */
export function normalizeDomainRule(raw: string): string {
  let s = String(raw || '').trim()
  if (!s || CONTROL_OR_SPACE_RE.test(s)) return ''

  let wildcard = false
  if (s.startsWith('*.')) {
    wildcard = true
    s = s.slice(2)
    if (s.includes('://') || s.startsWith('//')) return ''
  } else if (s.startsWith('*')) {
    return ''
  }

  let candidate = s
  if (/^https?:\/\//i.test(candidate)) {
    // 已含协议
  } else if (candidate.startsWith('//')) {
    candidate = `https:${candidate}`
  } else {
    candidate = `https://${candidate}`
  }

  let host = ''
  try {
    host = new URL(candidate).hostname
  } catch {
    return ''
  }

  host = stripHostBracketsAndDot(host)
  if (!host || host.length > 253) return ''
  if (host.includes('*') || host.includes('..') || host.startsWith('.')) return ''
  if (CONTROL_OR_SPACE_RE.test(host)) return ''
  if (wildcard && isIPLiteral(host)) return ''

  return wildcard ? `*.${host}` : host
}

/** 从多行/逗号/分号/空格分隔文本解析去重后的域名规则列表。 */
export function parseDomainList(text: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const token of String(text || '').split(/[\r\n,，;；\s]+/)) {
    const rule = normalizeDomainRule(token)
    if (!rule || seen.has(rule)) continue
    seen.add(rule)
    out.push(rule)
    if (out.length >= LINK_GUARD_MAX_RULES) break
  }
  return out
}

export function matchesDomainRule(hostname: string, rule: string): boolean {
  const host = stripHostBracketsAndDot(hostname)
  const norm = String(rule || '').trim().toLowerCase()
  if (!host || !norm) return false
  if (norm.startsWith('*.')) {
    const base = norm.slice(2)
    return !!base && host.length > base.length + 1 && host.endsWith(`.${base}`)
  }
  return host === norm
}

/**
 * 判定目标链接的放行/提醒级别：
 * - 非 http(s)、空链接、锚点、当前站点同域名一律 allow；
 * - 黑名单优先于白名单，命中返回 danger；
 * - 全局内置白名单或用户白名单命中返回 allow；
 * - 其余外链返回 warn。
 */
export function classifyExternalLink(
  rawHref: string,
  currentOrigin: string,
  cfg: LinkGuardSettings | null | undefined,
): ExternalLinkInfo {
  const empty: ExternalLinkInfo = { verdict: 'allow', href: '', host: '', hasCredentials: false }
  if (!cfg?.enabled) return empty

  const s = String(rawHref || '').trim()
  if (!s || s.startsWith('#') || /[\u0000-\u001f\u007f]/.test(s)) return empty

  // 相对路径（单斜杠或无协议）与非 http(s) 协议（mailto/tel 等）直接放行
  if (/^[a-zA-Z][a-zA-Z\d+\-.]*:/.test(s) && !/^https?:/i.test(s)) {
    return empty
  }

  let base: URL
  let target: URL
  try {
    base = new URL(currentOrigin || 'http://localhost')
    target = new URL(s, base)
  } catch {
    return empty
  }
  if (target.protocol !== 'http:' && target.protocol !== 'https:') {
    return empty
  }

  const selfHost = stripHostBracketsAndDot(base.hostname)
  const targetHost = stripHostBracketsAndDot(target.hostname)
  if (!targetHost || targetHost === selfHost) {
    return empty
  }

  const hasCredentials = Boolean(target.username || target.password)
  const blacklist = Array.isArray(cfg.blacklist) ? cfg.blacklist : []
  if (blacklist.some((rule) => matchesDomainRule(targetHost, rule))) {
    return { verdict: 'danger', href: target.href, host: targetHost, hasCredentials }
  }

  if (LINK_GUARD_BUILTIN_WHITELIST.some((rule) => matchesDomainRule(targetHost, rule))) {
    return empty
  }

  const whitelist = Array.isArray(cfg.whitelist) ? cfg.whitelist : []
  if (whitelist.some((rule) => matchesDomainRule(targetHost, rule))) {
    return empty
  }

  return { verdict: 'warn', href: target.href, host: targetHost, hasCredentials }
}

export function readSkipPreference(): boolean {
  if (typeof window === 'undefined') return false
  try {
    return window.localStorage.getItem(LINK_GUARD_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

export function writeSkipPreference(skip: boolean): void {
  if (typeof window === 'undefined') return
  try {
    if (skip) {
      window.localStorage.setItem(LINK_GUARD_STORAGE_KEY, '1')
    } else {
      window.localStorage.removeItem(LINK_GUARD_STORAGE_KEY)
    }
  } catch {
    // 隐私模式或禁用存储时忽略
  }
}
