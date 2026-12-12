// Enlighter 风格代码高亮、语言自动检测与按语言规则格式化引擎（零外部依赖）

export interface CodeThemeMeta {
  id: string
  label: string
  mode: 'light' | 'dark' | 'auto'
  desc: string
}

export interface CodeLangMeta {
  id: string
  label: string
  aliases?: string[]
}

export interface CodeHighlightConfig {
  theme: string
  replace_pre: boolean
  line_numbers: boolean
  show_copy: boolean
  show_raw: boolean
  show_wrap: boolean
  show_lang: boolean
  word_wrap: boolean
  auto_detect: boolean
  font_size: number
  tab_size: number
}

export const DEFAULT_CODE_CONFIG: CodeHighlightConfig = {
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
}

export const CODE_THEMES: CodeThemeMeta[] = [
  { id: 'auto', label: '跟随站点明暗', mode: 'auto', desc: '亮色使用 Enlighter，暗色自动切换 Tokyo Night' },
  { id: 'enlighter', label: 'Enlighter 经典', mode: 'light', desc: 'WordPress EnlighterJS 经典浅灰白底与钴蓝高亮' },
  { id: 'beyond', label: 'Beyond 清爽蓝', mode: 'light', desc: '极简清爽白底，高可读技术文档风' },
  { id: 'github-light', label: 'GitHub Light', mode: 'light', desc: 'GitHub 官方浅色代码配色' },
  { id: 'github-dark', label: 'GitHub Dark', mode: 'dark', desc: 'GitHub 深色护眼配色' },
  { id: 'dracula', label: 'Dracula 暗紫', mode: 'dark', desc: '经典高对比暗紫荧光配色' },
  { id: 'monokai', label: 'Monokai Pro', mode: 'dark', desc: '暖暗底色与经典高亮对比' },
  { id: 'one-dark', label: 'One Dark Pro', mode: 'dark', desc: 'VS Code / Atom 经典深色方案' },
  { id: 'tokyo-night', label: 'Tokyo Night', mode: 'dark', desc: '靛蓝夜色调，层次柔和耐看' },
]

export const CODE_LANGUAGES: CodeLangMeta[] = [
  { id: 'auto', label: '自动检测' },
  { id: 'bash', label: 'Bash / Shell', aliases: ['sh', 'shell', 'zsh', 'console', 'terminal'] },
  { id: 'go', label: 'Go', aliases: ['golang'] },
  { id: 'javascript', label: 'JavaScript', aliases: ['js', 'jsx', 'mjs', 'cjs'] },
  { id: 'typescript', label: 'TypeScript', aliases: ['ts', 'tsx', 'mts'] },
  { id: 'vue', label: 'Vue', aliases: ['svelte'] },
  { id: 'html', label: 'HTML / XML', aliases: ['xml', 'svg', 'markup'] },
  { id: 'css', label: 'CSS / SCSS', aliases: ['scss', 'less', 'sass'] },
  { id: 'json', label: 'JSON', aliases: ['jsonc', 'json5'] },
  { id: 'yaml', label: 'YAML', aliases: ['yml'] },
  { id: 'toml', label: 'TOML / INI', aliases: ['ini', 'systemd', 'service', 'cfg', 'env', 'dotenv'] },
  { id: 'sql', label: 'SQL', aliases: ['mysql', 'pgsql', 'postgresql', 'sqlite'] },
  { id: 'python', label: 'Python', aliases: ['py', 'python3'] },
  { id: 'c', label: 'C', aliases: ['h'] },
  { id: 'cpp', label: 'C++', aliases: ['c++', 'cxx', 'cc', 'hpp'] },
  { id: 'rust', label: 'Rust', aliases: ['rs'] },
  { id: 'java', label: 'Java', aliases: ['kotlin', 'kt'] },
  { id: 'php', label: 'PHP' },
  { id: 'nginx', label: 'Nginx / Conf', aliases: ['conf', 'apache', 'caddy'] },
  { id: 'dockerfile', label: 'Dockerfile', aliases: ['docker'] },
  { id: 'markdown', label: 'Markdown', aliases: ['md'] },
  { id: 'diff', label: 'Diff / Patch', aliases: ['patch'] },
  { id: 'plaintext', label: 'Plain Text', aliases: ['text', 'txt', 'plain', 'code', 'none'] },
]

const ALIAS_MAP: Record<string, string> = {}
const LABEL_MAP: Record<string, string> = {}
for (const l of CODE_LANGUAGES) {
  ALIAS_MAP[l.id] = l.id
  LABEL_MAP[l.id] = l.label
  for (const a of l.aliases || []) ALIAS_MAP[a.toLowerCase()] = l.id
}

export function normalizeCodeLang(raw?: string | null): string {
  const s = String(raw || '').trim().toLowerCase().replace(/^language-|^lang-/, '')
  if (!s) return 'auto'
  return ALIAS_MAP[s] || 'plaintext'
}

export function getCodeLangLabel(lang: string): string {
  const norm = normalizeCodeLang(lang)
  return LABEL_MAP[norm] || norm.toUpperCase()
}

export function isValidCodeTheme(theme?: string | null): boolean {
  const t = String(theme || '').trim().toLowerCase()
  return CODE_THEMES.some((item) => item.id === t)
}

export function escCodeHtml(s: string): string {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

// ---------- 自动语言检测 ----------
export function detectCodeLanguage(raw: string): { lang: string; label: string; confidence: number } {
  const code = String(raw || '').replace(/\r\n?/g, '\n').trim()
  if (!code) return { lang: 'plaintext', label: LABEL_MAP.plaintext, confidence: 0 }

  if (/^#!\s*\/(?:usr\/bin\/env\s+)?(?:ba|z|da|a)?sh\b/m.test(code)) {
    return { lang: 'bash', label: LABEL_MAP.bash, confidence: 0.98 }
  }
  if (/^#!\s*\/(?:usr\/bin\/env\s+)?python/m.test(code)) {
    return { lang: 'python', label: LABEL_MAP.python, confidence: 0.98 }
  }
  if (/^<\?php\b/i.test(code)) {
    return { lang: 'php', label: LABEL_MAP.php, confidence: 0.98 }
  }
  if (/^diff --git\b|^@@\s+-\d+(?:,\d+)?\s+\+\d+(?:,\d+)?\s+@@/m.test(code)) {
    return { lang: 'diff', label: LABEL_MAP.diff, confidence: 0.95 }
  }
  if (/^\s*FROM\s+\S+/m.test(code) && /\b(?:RUN|WORKDIR|COPY|ENTRYPOINT|CMD|EXPOSE)\s+/m.test(code)) {
    return { lang: 'dockerfile', label: LABEL_MAP.dockerfile, confidence: 0.95 }
  }
  if ((code.startsWith('{') && code.endsWith('}')) || (code.startsWith('[') && code.endsWith(']'))) {
    try {
      JSON.parse(code)
      return { lang: 'json', label: LABEL_MAP.json, confidence: 0.99 }
    } catch {
      // fall through
    }
  }

  const scores: Record<string, number> = {}
  const add = (lang: string, pts: number) => {
    scores[lang] = (scores[lang] || 0) + pts
  }

  if (/<template[\s>]/i.test(code) && (/<script[\s>]/i.test(code) || /<style[\s>]/i.test(code))) {
    add('vue', 14)
  }
  if (/<!DOCTYPE\s+html>/i.test(code)) add('html', 12)
  const htmlTags = code.match(/<\/?(?:html|head|body|div|span|p|a|img|figure|section|article|header|footer|table|tr|td|ul|ol|li|form|input|button|script|style|fanke-[a-z-]+|social-card)\b[^>]*>/gi)
  if (htmlTags && htmlTags.length >= 2) add('html', Math.min(12, htmlTags.length * 2))

  if (/^\s*package\s+[a-z_]\w*/m.test(code)) add('go', 9)
  if (/\bfunc\s+(?:\([^)]+\)\s*)?[A-Za-z_]\w*\s*\(/m.test(code)) add('go', 7)
  if (/:=/.test(code)) add('go', 4)
  if (/\b(?:go\s+func|defer\s+|chan\s+|fmt\.Print|http\.Handler|context\.Context)\b/.test(code)) add('go', 6)

  if (/\bfn\s+[a-z_]\w*\s*\(/.test(code)) add('rust', 7)
  if (/\blet\s+mut\s+|\bimpl\s+|\bpub\s+(?:fn|struct|enum|mod)\b|println!\(/.test(code)) add('rust', 8)

  if (/\b(?:interface|type)\s+[A-Z]\w*\s*(?:=|\{)/.test(code)) add('typescript', 8)
  if (/:\s*(?:string|number|boolean|unknown|any|void|Record<|Promise<)\b/.test(code)) add('typescript', 6)
  if (/\b(?:const|let|var)\s+[a-zA-Z_$]\w*\s*=/.test(code)) {
    add('javascript', 5)
    add('typescript', 4)
  }
  if (/\b(?:async\s+function|export\s+(?:default\s+)?(?:function|const|class)|import\s+.+\s+from\s+['"]|console\.log\(|document\.querySelector|=>\s*\{)/.test(code)) {
    add('javascript', 6)
    add('typescript', 5)
  }

  if (/^\s*(?:def|class)\s+[A-Za-z_]\w*\s*(?:\([^)]*\))?\s*:/m.test(code)) add('python', 9)
  if (/^\s*(?:from\s+[\w.]+\s+import|import\s+[\w.]+)/m.test(code)) add('python', 5)
  if (/\bif\s+__name__\s*==\s*['"]__main__['"]|elif\s+|print\(/.test(code)) add('python', 6)

  if (/^\s*#include\s*[<"]/m.test(code)) {
    add('c', 7)
    add('cpp', 7)
  }
  if (/\b(?:std::|iostream|vector<|nullptr|namespace\s+|template\s*<|cout\s*<<)/.test(code)) add('cpp', 9)
  if (/\b(?:printf\(|malloc\(|sizeof\(|int\s+main\s*\()/.test(code)) add('c', 5)

  if (/\b(?:public|private|protected)\s+(?:static\s+)?(?:class|interface|void|int|String)\b/.test(code)) add('java', 9)
  if (/System\.out\.println\(/.test(code)) add('java', 7)

  if (/\$[a-zA-Z_]\w*\s*=|->\w+\(|echo\s+['"]/.test(code)) add('php', 5)

  if (/\b(?:SELECT|INSERT\s+INTO|UPDATE\s+\w+\s+SET|DELETE\s+FROM|CREATE\s+TABLE|ALTER\s+TABLE)\b/i.test(code)) {
    add('sql', 9)
  }
  if (/\b(?:FROM|WHERE|JOIN|GROUP\s+BY|ORDER\s+BY|LIMIT|VALUES|PRIMARY\s+KEY)\b/i.test(code)) {
    add('sql', 4)
  }

  if (/\b(?:server\s*\{|location\s+[^\n{]+\{|proxy_pass\s+|listen\s+\d+|server_name\s+|upstream\s+)/.test(code)) {
    add('nginx', 10)
  }

  if (/[.#@a-zA-Z][\w\s,>~+*:\-[\]="']*\{\s*[\r\n]*\s*[a-z-]+\s*:\s*[^;{}]+;/m.test(code) && !/\b(?:server|location|func|function)\b/.test(code)) {
    add('css', 9)
  }
  if (/\b(?:display|background|padding|margin|border-radius|grid-template|flex-direction|var\(--)\s*:/.test(code)) {
    add('css', 5)
  }

  const bashCmds = /^\s*(?:sudo\s+)?(?:apt(?:-get)?|dnf|yum|pacman|brew|systemctl|journalctl|docker(?:\s+compose)?|git|curl|wget|chmod|chown|mkdir|rm|cp|mv|ln|cat|echo|export|source|cd|ls|tar|unzip|ssh|scp|rsync|ufw|firewall-cmd|nginx|certbot|npm|pnpm|yarn|go|python3|pip3?)\b/gm
  const bashHits = code.match(bashCmds)
  if (bashHits && bashHits.length > 0) add('bash', Math.min(12, 4 + bashHits.length * 3))
  if (/\|\s*(?:grep|awk|sed|xargs|tee|head|tail|sort|wc|jq|bash|sh)\b|<<\s*['"]?EOF|\$\{[A-Za-z_]\w*\}|\[\[\s+/.test(code)) {
    add('bash', 5)
  }

  if (/^\s*\[(?:Unit|Service|Install|[\w.-]+)\]\s*$/m.test(code) && /^\s*[\w.-]+\s*=\s*.+$/m.test(code)) {
    add('toml', 9)
  }

  const yamlLines = code.split('\n').filter((l) => /^\s*(?:-\s+)?[A-Za-z_][\w.-]*\s*:\s*(?:\S.*)?$/.test(l))
  if (yamlLines.length >= 2 && !/[;{}]/.test(code)) {
    add('yaml', Math.min(10, 3 + yamlLines.length * 2))
  }

  if (/^#{1,6}\s+.+/m.test(code) && (/\[[^\]]+\]\([^)]+\)|^\s*[-*]\s+/m.test(code))) {
    add('markdown', 6)
  }

  let bestLang = 'plaintext'
  let bestScore = 0
  for (const [lang, score] of Object.entries(scores)) {
    if (score > bestScore) {
      bestScore = score
      bestLang = lang
    }
  }
  const confidence = bestScore >= 10 ? 0.92 : bestScore >= 6 ? 0.78 : bestScore >= 4 ? 0.6 : 0.3
  return {
    lang: bestScore >= 4 ? bestLang : 'plaintext',
    label: LABEL_MAP[bestScore >= 4 ? bestLang : 'plaintext'] || 'Plain Text',
    confidence,
  }
}

// ---------- 按语言规则格式化代码 ----------
function dedentLines(code: string): string {
  const lines = code.replace(/\r\n?/g, '\n').replace(/\t/g, '  ').split('\n')
  while (lines.length && !lines[0].trim()) lines.shift()
  while (lines.length && !lines[lines.length - 1].trim()) lines.pop()
  let minIndent = Infinity
  for (const line of lines) {
    if (!line.trim()) continue
    const m = line.match(/^(\s*)/)
    if (m && m[1].length < minIndent) minIndent = m[1].length
  }
  if (!Number.isFinite(minIndent) || minIndent === 0) {
    return lines.map((l) => l.replace(/[ \t]+$/, '')).join('\n')
  }
  return lines.map((l) => l.slice(minIndent).replace(/[ \t]+$/, '')).join('\n')
}

function collapseBlankLines(text: string): string {
  return text.replace(/\n{3,}/g, '\n\n')
}

function formatBraceLanguage(code: string, indentStr: string): string {
  const lines = dedentLines(code).split('\n')
  let depth = 0
  let inBlockComment = false
  const out: string[] = []

  for (const rawLine of lines) {
    const trimmed = rawLine.trim()
    if (!trimmed) {
      out.push('')
      continue
    }

    let leadClose = 0
    for (let i = 0; i < trimmed.length; i++) {
      const ch = trimmed[i]
      if (ch === '}' || ch === ')' || ch === ']') leadClose++
      else break
    }
    const lineDepth = Math.max(0, depth - (inBlockComment ? 0 : leadClose))
    out.push(indentStr.repeat(lineDepth) + trimmed)

    let opens = 0
    let closes = 0
    let quote: string | null = null
    for (let i = 0; i < trimmed.length; i++) {
      const ch = trimmed[i]
      const next = trimmed[i + 1]
      if (inBlockComment) {
        if (ch === '*' && next === '/') {
          inBlockComment = false
          i++
        }
        continue
      }
      if (quote) {
        if (ch === '\\') {
          i++
          continue
        }
        if (ch === quote) quote = null
        continue
      }
      if (ch === '/' && next === '/') break
      if (ch === '/' && next === '*') {
        inBlockComment = true
        i++
        continue
      }
      if (ch === '"' || ch === "'" || ch === '`') {
        quote = ch
        continue
      }
      if (ch === '{' || ch === '[' || ch === '(') opens++
      else if (ch === '}' || ch === ']' || ch === ')') closes++
    }
    depth = Math.max(0, depth + opens - closes)
  }
  return collapseBlankLines(out.join('\n'))
}

const VOID_HTML_TAGS = new Set([
  'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'param', 'source', 'track', 'wbr',
])

function formatMarkupLanguage(code: string, indentStr: string): string {
  const lines = dedentLines(code).split('\n')
  let depth = 0
  const out: string[] = []
  for (const rawLine of lines) {
    const trimmed = rawLine.trim()
    if (!trimmed) {
      out.push('')
      continue
    }
    const startsClose = /^<\/[a-zA-Z]/.test(trimmed)
    if (startsClose) depth = Math.max(0, depth - 1)
    out.push(indentStr.repeat(depth) + trimmed)

    const opens = trimmed.match(/<([a-zA-Z][\w:-]*)(?:\s[^<>]*)?(?<!\/)>/g) || []
    const closes = trimmed.match(/<\/([a-zA-Z][\w:-]*)\s*>/g) || []
    let delta = 0
    for (const tag of opens) {
      const name = (tag.match(/^<([a-zA-Z][\w:-]*)/)?.[1] || '').toLowerCase()
      if (!VOID_HTML_TAGS.has(name)) delta++
    }
    delta -= closes.length
    if (startsClose) delta += 1
    depth = Math.max(0, depth + delta)
  }
  return collapseBlankLines(out.join('\n'))
}

function formatSqlLanguage(code: string): string {
  let s = dedentLines(code)
  const keywords = [
    'SELECT', 'FROM', 'WHERE', 'INNER JOIN', 'LEFT JOIN', 'RIGHT JOIN', 'FULL JOIN', 'JOIN',
    'GROUP BY', 'ORDER BY', 'HAVING', 'LIMIT', 'OFFSET', 'UNION ALL', 'UNION',
    'INSERT INTO', 'VALUES', 'UPDATE', 'SET', 'DELETE FROM', 'CREATE TABLE', 'ALTER TABLE',
    'DROP TABLE', 'ON', 'AND', 'OR', 'AS', 'DISTINCT', 'PRIMARY KEY', 'NOT NULL', 'DEFAULT',
  ]
  for (const kw of keywords) {
    const re = new RegExp(`\\b${kw.replace(/\s+/g, '\\s+')}\\b`, 'gi')
    s = s.replace(re, kw)
  }
  if (!s.includes('\n') && s.length > 56) {
    s = s.replace(/\s+(FROM|WHERE|LEFT JOIN|RIGHT JOIN|INNER JOIN|JOIN|GROUP BY|ORDER BY|HAVING|LIMIT|VALUES|SET)\b/g, '\n$1')
  }
  return collapseBlankLines(s)
}

export function formatCodeByLanguage(
  raw: string,
  langInput = 'auto',
  tabSize = 2,
): { code: string; lang: string; label: string; detected: boolean } {
  const input = String(raw || '').replace(/\r\n?/g, '\n')
  let lang = normalizeCodeLang(langInput)
  let detected = false
  if (lang === 'auto') {
    const d = detectCodeLanguage(input)
    lang = d.lang
    detected = true
  }
  const indent = ' '.repeat(Math.max(2, Math.min(8, Number(tabSize) || 2)))

  let formatted = input
  if (lang === 'json') {
    try {
      formatted = JSON.stringify(JSON.parse(input), null, indent)
    } catch {
      formatted = formatBraceLanguage(input, indent)
    }
  } else if (['javascript', 'typescript', 'go', 'java', 'c', 'cpp', 'rust', 'php', 'css', 'nginx'].includes(lang)) {
    formatted = formatBraceLanguage(input, lang === 'go' ? '\t' : indent)
  } else if (['html', 'vue'].includes(lang)) {
    formatted = formatMarkupLanguage(input, indent)
  } else if (lang === 'sql') {
    formatted = formatSqlLanguage(input)
  } else if (lang === 'python') {
    formatted = collapseBlankLines(dedentLines(input.replace(/\t/g, '    ')))
  } else {
    formatted = collapseBlankLines(dedentLines(input))
  }

  return {
    code: formatted,
    lang,
    label: getCodeLangLabel(lang),
    detected,
  }
}

// ---------- 高亮行号解析（如 "2,5-7,10"） ----------
export function parseHighlightLines(spec?: string | null): Set<number> {
  const out = new Set<number>()
  const s = String(spec || '').trim()
  if (!s) return out
  for (const part of s.split(/[,，\s]+/)) {
    if (!part) continue
    const range = part.match(/^(\d+)-(\d+)$/)
    if (range) {
      const a = Math.min(Number(range[1]), Number(range[2]))
      const b = Math.max(Number(range[1]), Number(range[2]))
      for (let i = a; i <= Math.min(b, a + 200); i++) out.add(i)
    } else if (/^\d+$/.test(part)) {
      out.add(Number(part))
    }
  }
  return out
}

// ---------- 轻量高精度语法高亮分词器 ----------
const LANG_KEYWORDS: Record<string, Set<string>> = {
  javascript: new Set([
    'async', 'await', 'break', 'case', 'catch', 'class', 'const', 'continue', 'debugger', 'default', 'delete',
    'do', 'else', 'export', 'extends', 'false', 'finally', 'for', 'from', 'function', 'if', 'import', 'in',
    'instanceof', 'let', 'new', 'null', 'of', 'return', 'static', 'super', 'switch', 'this', 'throw', 'true',
    'try', 'typeof', 'undefined', 'var', 'void', 'while', 'yield',
  ]),
  typescript: new Set([
    'abstract', 'any', 'as', 'async', 'await', 'boolean', 'break', 'case', 'catch', 'class', 'const', 'continue',
    'declare', 'default', 'delete', 'do', 'else', 'enum', 'export', 'extends', 'false', 'finally', 'for', 'from',
    'function', 'if', 'implements', 'import', 'in', 'infer', 'instanceof', 'interface', 'is', 'keyof', 'let',
    'module', 'namespace', 'never', 'new', 'null', 'number', 'object', 'of', 'override', 'private', 'protected',
    'public', 'readonly', 'return', 'satisfies', 'static', 'string', 'super', 'switch', 'symbol', 'this', 'throw',
    'true', 'try', 'type', 'typeof', 'undefined', 'unknown', 'var', 'void', 'while', 'yield',
  ]),
  go: new Set([
    'break', 'case', 'chan', 'const', 'continue', 'default', 'defer', 'else', 'fallthrough', 'for', 'func', 'go',
    'goto', 'if', 'import', 'interface', 'map', 'package', 'range', 'return', 'select', 'struct', 'switch', 'type',
    'var', 'true', 'false', 'nil', 'iota', 'error', 'string', 'int', 'int64', 'uint64', 'float64', 'bool', 'byte', 'any',
  ]),
  python: new Set([
    'and', 'as', 'assert', 'async', 'await', 'break', 'class', 'continue', 'def', 'del', 'elif', 'else', 'except',
    'False', 'finally', 'for', 'from', 'global', 'if', 'import', 'in', 'is', 'lambda', 'None', 'nonlocal', 'not',
    'or', 'pass', 'raise', 'return', 'True', 'try', 'while', 'with', 'yield', 'self',
  ]),
  rust: new Set([
    'as', 'async', 'await', 'break', 'const', 'continue', 'crate', 'dyn', 'else', 'enum', 'extern', 'false', 'fn',
    'for', 'if', 'impl', 'in', 'let', 'loop', 'match', 'mod', 'move', 'mut', 'pub', 'ref', 'return', 'self', 'Self',
    'static', 'struct', 'super', 'trait', 'true', 'type', 'unsafe', 'use', 'where', 'while',
  ]),
  java: new Set([
    'abstract', 'boolean', 'break', 'byte', 'case', 'catch', 'char', 'class', 'const', 'continue', 'default', 'do',
    'double', 'else', 'enum', 'extends', 'false', 'final', 'finally', 'float', 'for', 'if', 'implements', 'import',
    'instanceof', 'int', 'interface', 'long', 'new', 'null', 'package', 'private', 'protected', 'public', 'return',
    'short', 'static', 'super', 'switch', 'this', 'throw', 'throws', 'true', 'try', 'void', 'while',
  ]),
  c: new Set([
    'auto', 'break', 'case', 'char', 'const', 'continue', 'default', 'do', 'double', 'else', 'enum', 'extern',
    'float', 'for', 'goto', 'if', 'inline', 'int', 'long', 'register', 'return', 'short', 'signed', 'sizeof',
    'static', 'struct', 'switch', 'typedef', 'union', 'unsigned', 'void', 'volatile', 'while', 'NULL', 'true', 'false',
  ]),
  cpp: new Set([
    'auto', 'bool', 'break', 'case', 'catch', 'char', 'class', 'const', 'constexpr', 'continue', 'default', 'delete',
    'do', 'double', 'else', 'enum', 'explicit', 'extern', 'false', 'float', 'for', 'friend', 'if', 'inline', 'int',
    'long', 'namespace', 'new', 'noexcept', 'nullptr', 'operator', 'override', 'private', 'protected', 'public',
    'return', 'short', 'signed', 'sizeof', 'static', 'struct', 'switch', 'template', 'this', 'throw', 'true', 'try',
    'typedef', 'typename', 'union', 'unsigned', 'using', 'virtual', 'void', 'volatile', 'while',
  ]),
  php: new Set([
    'abstract', 'and', 'array', 'as', 'break', 'case', 'catch', 'class', 'const', 'continue', 'default', 'do',
    'echo', 'else', 'elseif', 'empty', 'extends', 'false', 'final', 'finally', 'fn', 'for', 'foreach', 'function',
    'global', 'if', 'implements', 'include', 'include_once', 'interface', 'isset', 'match', 'namespace', 'new',
    'null', 'or', 'private', 'protected', 'public', 'require', 'require_once', 'return', 'static', 'switch', 'throw',
    'trait', 'true', 'try', 'unset', 'use', 'var', 'while', 'yield',
  ]),
  bash: new Set([
    'if', 'then', 'else', 'elif', 'fi', 'for', 'in', 'do', 'done', 'while', 'until', 'case', 'esac', 'function',
    'return', 'exit', 'export', 'local', 'readonly', 'set', 'unset', 'shift', 'source', 'true', 'false', 'sudo',
    'echo', 'printf', 'cd', 'pwd', 'ls', 'cp', 'mv', 'rm', 'mkdir', 'chmod', 'chown', 'cat', 'grep', 'sed', 'awk',
    'curl', 'wget', 'tar', 'git', 'docker', 'systemctl', 'apt', 'apt-get', 'dnf', 'yum', 'npm', 'go', 'python3',
  ]),
  sql: new Set([
    'select', 'from', 'where', 'insert', 'into', 'values', 'update', 'set', 'delete', 'create', 'alter', 'drop',
    'table', 'index', 'view', 'join', 'inner', 'left', 'right', 'full', 'outer', 'on', 'as', 'and', 'or', 'not',
    'in', 'is', 'null', 'true', 'false', 'distinct', 'group', 'by', 'order', 'asc', 'desc', 'having', 'limit',
    'offset', 'union', 'all', 'primary', 'key', 'foreign', 'references', 'default', 'unique', 'returning', 'case',
    'when', 'then', 'else', 'end', 'count', 'sum', 'avg', 'min', 'max', 'exists', 'like', 'ilike', 'between',
  ]),
  nginx: new Set([
    'http', 'server', 'location', 'upstream', 'events', 'listen', 'server_name', 'root', 'index', 'try_files',
    'proxy_pass', 'proxy_set_header', 'proxy_http_version', 'proxy_read_timeout', 'add_header', 'ssl_certificate',
    'ssl_certificate_key', 'return', 'rewrite', 'include', 'gzip', 'gzip_types', 'client_max_body_size', 'if',
    'set', 'error_page', 'access_log', 'error_log', 'expires', 'allow', 'deny',
  ]),
  dockerfile: new Set([
    'FROM', 'AS', 'RUN', 'CMD', 'LABEL', 'MAINTAINER', 'EXPOSE', 'ENV', 'ADD', 'COPY', 'ENTRYPOINT', 'VOLUME',
    'USER', 'WORKDIR', 'ARG', 'ONBUILD', 'STOPSIGNAL', 'HEALTHCHECK', 'SHELL',
  ]),
}

function tokSpan(cls: string, text: string): string {
  return `<span class="ch-tok-${cls}">${escCodeHtml(text)}</span>`
}

function highlightMarkup(code: string): string {
  const re = /<!--[\s\S]*?-->|<\/?[a-zA-Z][\w:-]*(?:\s+[\s\S]*?)?\/?>/g
  let out = ''
  let last = 0
  let m: RegExpExecArray | null
  while ((m = re.exec(code)) !== null) {
    if (m.index > last) out += escCodeHtml(code.slice(last, m.index))
    const raw = m[0]
    if (raw.startsWith('<!--')) {
      out += tokSpan('cmt', raw)
    } else {
      out += raw.replace(
        /^(<\/?)([a-zA-Z][\w:-]*)([\s\S]*?)(\/?>)$/,
        (_, open, name, attrs, close) => {
          const coloredAttrs = String(attrs || '').replace(
            /([:@#]?[a-zA-Z_][\w:.-]*)(=)("[^"]*"|'[^']*'|[^\s>]+)|([:@#]?[a-zA-Z_][\w:.-]+)/g,
            (__, k, eq, v, bare) => {
              if (bare) return tokSpan('attr', bare)
              return tokSpan('attr', k) + escCodeHtml(eq) + tokSpan('str', v)
            },
          )
          return escCodeHtml(open) + tokSpan('tag', name) + coloredAttrs + escCodeHtml(close)
        },
      )
    }
    last = re.lastIndex
  }
  if (last < code.length) out += escCodeHtml(code.slice(last))
  return out
}

function highlightDiff(code: string): string {
  return code
    .split('\n')
    .map((line) => {
      if (line.startsWith('+++') || line.startsWith('---') || line.startsWith('diff ')) return tokSpan('meta', line)
      if (line.startsWith('@@')) return tokSpan('kw', line)
      if (line.startsWith('+')) return tokSpan('ins', line)
      if (line.startsWith('-')) return tokSpan('del', line)
      return escCodeHtml(line)
    })
    .join('\n')
}

function highlightYamlOrToml(code: string, isToml: boolean): string {
  return code
    .split('\n')
    .map((line) => {
      if (/^\s*#/.test(line)) return tokSpan('cmt', line)
      if (isToml && /^\s*\[.*\]\s*$/.test(line)) return tokSpan('tag', line)
      const m = line.match(isToml ? /^(\s*[\w.-]+\s*)(=)(.*)$/ : /^(\s*(?:-\s+)?[\w.-]+)(:)(.*)$/)
      if (!m) return escCodeHtml(line)
      const [, key, s, rest] = m
      let val = rest
      const cmtIdx = val.indexOf(' #')
      let cmt = ''
      if (cmtIdx >= 0) {
        cmt = tokSpan('cmt', val.slice(cmtIdx))
        val = val.slice(0, cmtIdx)
      }
      const trimmedVal = val.trim()
      let valHtml = escCodeHtml(val)
      if (/^["'].*["']$/.test(trimmedVal)) valHtml = tokSpan('str', val)
      else if (/^(?:true|false|null|~|yes|no)$/i.test(trimmedVal)) valHtml = tokSpan('kw', val)
      else if (/^-?\d+(?:\.\d+)?$/.test(trimmedVal)) valHtml = tokSpan('num', val)
      return tokSpan('attr', key) + escCodeHtml(s) + valHtml + cmt
    })
    .join('\n')
}

function highlightCss(code: string): string {
  const re = /\/\*[\s\S]*?\*\/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|@[a-z-]+|#[0-9a-fA-F]{3,8}\b|\b\d+(?:\.\d+)?(?:px|em|rem|%|vh|vw|s|ms|deg)?\b|([a-z-]+)(\s*:)/g
  let out = ''
  let last = 0
  let m: RegExpExecArray | null
  while ((m = re.exec(code)) !== null) {
    if (m.index > last) out += escCodeHtml(code.slice(last, m.index))
    const raw = m[0]
    if (raw.startsWith('/*')) out += tokSpan('cmt', raw)
    else if (raw.startsWith('"') || raw.startsWith("'")) out += tokSpan('str', raw)
    else if (raw.startsWith('@')) out += tokSpan('kw', raw)
    else if (raw.startsWith('#') || /^\d/.test(raw)) out += tokSpan('num', raw)
    else if (m[1]) out += tokSpan('attr', m[1]) + escCodeHtml(m[2])
    else out += escCodeHtml(raw)
    last = re.lastIndex
  }
  if (last < code.length) out += escCodeHtml(code.slice(last))
  return out
}

function highlightJson(code: string): string {
  const re = /("(?:\\.|[^"\\])*")(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g
  let out = ''
  let last = 0
  let m: RegExpExecArray | null
  while ((m = re.exec(code)) !== null) {
    if (m.index > last) out += escCodeHtml(code.slice(last, m.index))
    const raw = m[0]
    if (m[1] && m[2]) out += tokSpan('attr', m[1]) + escCodeHtml(m[2])
    else if (m[1]) out += tokSpan('str', m[1])
    else if (/^(?:true|false|null)$/.test(raw)) out += tokSpan('kw', raw)
    else out += tokSpan('num', raw)
    last = re.lastIndex
  }
  if (last < code.length) out += escCodeHtml(code.slice(last))
  return out
}

function highlightGeneric(code: string, lang: string): string {
  const kwSet = LANG_KEYWORDS[lang] || LANG_KEYWORDS.javascript
  const isSql = lang === 'sql'
  const hashCmt = ['python', 'bash', 'nginx', 'dockerfile', 'php'].includes(lang)
  const slashCmt = !['python', 'bash', 'nginx', 'dockerfile', 'sql'].includes(lang)
  const dashCmt = lang === 'sql'

  const parts: string[] = []
  if (slashCmt) parts.push('/\\*[\\s\\S]*?\\*/', '//[^\\n]*')
  if (hashCmt) parts.push('#[^\\n]*')
  if (dashCmt) parts.push('--[^\\n]*')
  if (lang === 'c' || lang === 'cpp') parts.push('^\\s*#[a-zA-Z_]+[^\\n]*')
  parts.push(
    '`(?:\\\\.|[^`\\\\])*`',
    '"(?:\\\\.|[^"\\\\])*"',
    "'(?:\\\\.|[^'\\\\])*'",
    '\\$\\{?[A-Za-z_][\\w]*\\}?',
    '\\b0x[0-9a-fA-F]+\\b|\\b\\d+(?:\\.\\d+)?\\b',
    '\\b[A-Za-z_][\\w]*\\b',
  )
  const re = new RegExp(parts.join('|'), 'gm')
  let out = ''
  let last = 0
  let m: RegExpExecArray | null
  while ((m = re.exec(code)) !== null) {
    if (m.index > last) out += escCodeHtml(code.slice(last, m.index))
    const raw = m[0]
    if (raw.startsWith('/*') || raw.startsWith('//') || (hashCmt && raw.startsWith('#')) || (dashCmt && raw.startsWith('--'))) {
      out += tokSpan('cmt', raw)
    } else if ((lang === 'c' || lang === 'cpp') && /^\s*#/.test(raw)) {
      out += tokSpan('meta', raw)
    } else if (raw.startsWith('"') || raw.startsWith("'") || raw.startsWith('`')) {
      out += tokSpan('str', raw)
    } else if (raw.startsWith('$')) {
      out += tokSpan('var', raw)
    } else if (/^\d/.test(raw)) {
      out += tokSpan('num', raw)
    } else if (kwSet.has(isSql ? raw.toLowerCase() : raw)) {
      out += tokSpan('kw', raw)
    } else if (/^[A-Z][A-Za-z0-9_]*$/.test(raw) && !isSql) {
      out += tokSpan('type', raw)
    } else if (code[re.lastIndex] === '(') {
      out += tokSpan('fn', raw)
    } else {
      out += escCodeHtml(raw)
    }
    last = re.lastIndex
  }
  if (last < code.length) out += escCodeHtml(code.slice(last))
  return out
}

export function highlightCodeHtml(raw: string, langInput: string): string {
  const code = String(raw || '').replace(/\r\n?/g, '\n')
  const lang = normalizeCodeLang(langInput)
  if (!code || lang === 'plaintext') return escCodeHtml(code)
  if (lang === 'html' || lang === 'vue') return highlightMarkup(code)
  if (lang === 'json') return highlightJson(code)
  if (lang === 'css') return highlightCss(code)
  if (lang === 'yaml') return highlightYamlOrToml(code, false)
  if (lang === 'toml') return highlightYamlOrToml(code, true)
  if (lang === 'diff') return highlightDiff(code)
  return highlightGeneric(code, lang)
}

/** 将高亮后的 HTML 按换行安全切分为逐行 HTML（自动闭合跨行 span） */
export function splitHighlightedLines(highlightedHtml: string): string[] {
  const rawLines = highlightedHtml.split('\n')
  const out: string[] = []
  const stack: string[] = []
  const tagRe = /<\/?span(?:\s+class="[^"]*")?>/g

  for (const line of rawLines) {
    const prefix = stack.join('')
    let m: RegExpExecArray | null
    tagRe.lastIndex = 0
    while ((m = tagRe.exec(line)) !== null) {
      if (m[0].startsWith('</')) stack.pop()
      else stack.push(m[0])
    }
    const suffix = '</span>'.repeat(stack.length)
    out.push(prefix + line + suffix)
  }
  return out
}

export interface RenderCodeBlockOptions {
  code: string
  lang?: string
  title?: string
  theme?: string
  highlight?: string
  lineNumbers?: boolean
  startLine?: number
  wordWrap?: boolean
  config?: Partial<CodeHighlightConfig>
  previewOnly?: boolean
}

export function renderCodeBlockHtml(opts: RenderCodeBlockOptions): string {
  const cfg: CodeHighlightConfig = { ...DEFAULT_CODE_CONFIG, ...(opts.config || {}) }
  const cleanCode = String(opts.code || '').replace(/\r\n?/g, '\n').replace(/\n$/, '')
  let lang = normalizeCodeLang(opts.lang)
  if (lang === 'auto') {
    lang = cfg.auto_detect ? detectCodeLanguage(cleanCode).lang : 'plaintext'
  }
  const theme = isValidCodeTheme(opts.theme) ? String(opts.theme).trim().toLowerCase() : (isValidCodeTheme(cfg.theme) ? cfg.theme : 'enlighter')
  const showLines = opts.lineNumbers !== undefined ? opts.lineNumbers : cfg.line_numbers
  const startLine = Math.max(1, Number(opts.startLine) || 1)
  const wordWrap = opts.wordWrap !== undefined ? opts.wordWrap : cfg.word_wrap
  const hlSet = parseHighlightLines(opts.highlight)
  const title = String(opts.title || '').trim()
  const langLabel = getCodeLangLabel(lang)

  const highlighted = highlightCodeHtml(cleanCode, lang)
  const lines = splitHighlightedLines(highlighted)
  const lineRows = lines
    .map((lineHtml, idx) => {
      const num = startLine + idx
      const hlCls = hlSet.has(num) ? ' is-hl' : ''
      const gutter = showLines ? `<span class="ch-ln" aria-hidden="true">${num}</span>` : ''
      return `<div class="ch-line${hlCls}">${gutter}<span class="ch-code">${lineHtml || ' '}</span></div>`
    })
    .join('')

  const actions: string[] = []
  if (!opts.previewOnly) {
    if (cfg.show_wrap) {
      actions.push(`<button type="button" class="ch-btn ch-btn-wrap${wordWrap ? ' is-active' : ''}" data-ch-action="wrap" title="切换自动换行">换行</button>`)
    }
    if (cfg.show_raw) {
      actions.push(`<button type="button" class="ch-btn ch-btn-raw" data-ch-action="raw" title="切换纯文本视图">纯文本</button>`)
    }
    if (cfg.show_copy) {
      actions.push(`<button type="button" class="ch-btn ch-btn-copy" data-ch-action="copy" title="复制代码">复制</button>`)
    }
  }

  const headLeft: string[] = ['<span class="ch-dots" aria-hidden="true"><i></i><i></i><i></i></span>']
  if (title) headLeft.push(`<span class="ch-title">${escCodeHtml(title)}</span>`)
  if (cfg.show_lang) headLeft.push(`<span class="ch-lang">${escCodeHtml(langLabel)}</span>`)

  const wrapCls = wordWrap ? ' is-wrap' : ''
  const linesCls = showLines ? ' has-lines' : ''
  const fsStyle = (cfg.font_size && cfg.font_size !== 13.5) || (cfg.tab_size && cfg.tab_size !== 2)
    ? ` style="--ch-fs:${cfg.font_size || 13.5}px;--ch-tab:${cfg.tab_size || 2}"`
    : ''

  return (
    `<div class="ch-block${wrapCls}${linesCls}" data-ch-theme="${escCodeHtml(theme)}" data-ch-lang="${escCodeHtml(lang)}"${fsStyle}>` +
    `<div class="ch-bar"><div class="ch-bar-l">${headLeft.join('')}</div><div class="ch-bar-r">${actions.join('')}</div></div>` +
    `<div class="ch-body"><div class="ch-lines" role="region" aria-label="${escCodeHtml(langLabel)} 代码块">${lineRows}</div>` +
    `<pre class="ch-raw" hidden><code>${escCodeHtml(cleanCode)}</code></pre></div>` +
    `</div>`
  )
}
