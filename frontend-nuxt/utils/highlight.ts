// 搜索关键词安全高亮：先在原文上匹配切段，再逐段 HTML 转义并包裹 <mark>，避免 XSS 与实体字符被误高亮。

export function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!)
}

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

export function highlightTerms(text: string, query: string): string {
  if (!text) return ''
  const rawTerms = query
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 6)
  if (!rawTerms.length) return escapeHtml(text)
  const uniq = Array.from(new Set(rawTerms)).sort((a, b) => b.length - a.length)
  const re = new RegExp(`(${uniq.map(escapeRegExp).join('|')})`, 'gi')

  let out = ''
  let last = 0
  for (const m of text.matchAll(re)) {
    const idx = m.index ?? 0
    if (idx > last) out += escapeHtml(text.slice(last, idx))
    out += `<mark>${escapeHtml(m[0])}</mark>`
    last = idx + m[0].length
  }
  if (last < text.length) out += escapeHtml(text.slice(last))
  return out
}
