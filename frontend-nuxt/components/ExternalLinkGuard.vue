<script setup lang="ts">
// 前台外链跳转风险提示：捕获阶段拦截公开页面中的非白名单/黑名单外部链接点击。
import type { LinkGuardSettings } from '~/types'
import {
  classifyExternalLink,
  readSkipPreference,
  writeSkipPreference,
  type LinkGuardVerdict,
} from '~/utils/linkGuard'

interface PendingNavigation {
  verdict: Exclude<LinkGuardVerdict, 'allow'>
  href: string
  host: string
  target: string
  hasCredentials: boolean
}

const { settings } = useSettings()
const { push } = useToast()
const route = useRoute()

const cfg = computed<LinkGuardSettings | null>(() => {
  const raw = settings.value?.link_guard
  if (!raw || typeof raw !== 'object') return null
  return raw
})

const pending = ref<PendingNavigation | null>(null)
const dontRemind = ref(false)
const cancelBtnRef = ref<HTMLButtonElement | null>(null)
let prevBodyOverflow: string | null = null

const isDanger = computed(() => pending.value?.verdict === 'danger')
const canRememberSkip = computed(() => Boolean(cfg.value?.lenient) && !isDanger.value)

function lockScroll() {
  if (prevBodyOverflow === null) {
    prevBodyOverflow = document.body.style.overflow
  }
  document.body.style.overflow = 'hidden'
}

function unlockScroll() {
  if (prevBodyOverflow !== null) {
    document.body.style.overflow = prevBodyOverflow
    prevBodyOverflow = null
  }
}

function close() {
  pending.value = null
  dontRemind.value = false
  unlockScroll()
}

function proceed() {
  const item = pending.value
  if (!item) return
  if (canRememberSkip.value && dontRemind.value) {
    writeSkipPreference(true)
  }
  close()
  if (item.target && item.target !== '_self') {
    window.open(item.href, item.target, 'noopener,noreferrer')
  } else {
    window.location.assign(item.href)
  }
}

async function copyHref() {
  const href = pending.value?.href
  if (!href) return
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(href)
      push('已复制目标链接', true)
      return
    }
  } catch {
    // 回退到临时 textarea 复制
  }
  try {
    const ta = document.createElement('textarea')
    ta.value = href
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    push(ok ? '已复制目标链接' : '复制失败，请手动选中复制', ok)
  } catch {
    push('复制失败，请手动选中复制', false)
  }
}

function onDocumentClick(event: MouseEvent) {
  if (event.defaultPrevented) return
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return

  const currentCfg = cfg.value
  if (!currentCfg?.enabled) return

  const node = event.target instanceof Element ? event.target : null
  const anchor = node?.closest('a[href]') as HTMLAnchorElement | null
  if (!anchor || anchor.closest('[data-link-guard-ignore]')) return

  const rawHref = anchor.getAttribute('href') || ''
  const info = classifyExternalLink(rawHref, window.location.origin, currentCfg)
  if (info.verdict === 'allow') return

  // 仅在后台开启宽松模式时，对普通非白名单外链生效「不再提醒」；黑名单域名始终提醒。
  if (info.verdict === 'warn' && currentCfg.lenient && readSkipPreference()) {
    return
  }

  event.preventDefault()
  event.stopPropagation()
  dontRemind.value = false
  pending.value = {
    verdict: info.verdict,
    href: info.href,
    host: info.host,
    target: (anchor.getAttribute('target') || '').trim(),
    hasCredentials: info.hasCredentials,
  }
  lockScroll()
  nextTick(() => cancelBtnRef.value?.focus())
}

function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape' && pending.value) {
    event.preventDefault()
    close()
  }
}

watch(() => route.fullPath, () => {
  if (pending.value) close()
})

watch(
  () => cfg.value?.enabled,
  (enabled) => {
    if (!enabled && pending.value) close()
  },
)

onMounted(() => {
  document.addEventListener('click', onDocumentClick, true)
  window.addEventListener('keydown', onKeyDown)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick, true)
  window.removeEventListener('keydown', onKeyDown)
  unlockScroll()
})
</script>

<template>
  <Teleport to="body">
    <Transition name="lg">
      <div
        v-if="pending"
        class="lg-mask"
        data-link-guard-ignore
        @click.self="close"
      >
        <div
          class="lg-panel"
          :class="{ 'is-danger': isDanger }"
          role="alertdialog"
          aria-modal="true"
          aria-labelledby="lg-title"
          aria-describedby="lg-desc"
        >
          <div class="lg-head">
            <span class="lg-icon" :class="{ 'is-danger': isDanger }" aria-hidden="true">
              <svg
                v-if="isDanger"
                viewBox="0 0 24 24"
                width="20"
                height="20"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
                <path d="M12 8v4" />
                <path d="M12 16h.01" />
              </svg>
              <svg
                v-else
                viewBox="0 0 24 24"
                width="20"
                height="20"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                <polyline points="15 3 21 3 21 9" />
                <line x1="10" y1="14" x2="21" y2="3" />
              </svg>
            </span>
            <div class="lg-head-text">
              <h3 id="lg-title" class="lg-title">
                {{ isDanger ? '高风险外部链接警告' : '即将离开本站' }}
              </h3>
              <p id="lg-desc" class="lg-desc">
                {{
                  isDanger
                    ? '该域名已被本站列入风险黑名单，强烈建议停止访问；如确需前往，请自行核实安全性。'
                    : '你将前往外部网站，请注意账号安全与信息甄别，谨防钓鱼或虚假内容。'
                }}
              </p>
            </div>
          </div>

          <div class="lg-target" :class="{ 'is-danger': isDanger }">
            <div class="lg-host-row">
              <span class="lg-host" :title="pending.host">{{ pending.host }}</span>
              <span class="lg-badge" :class="{ 'is-danger': isDanger }">
                {{ isDanger ? '黑名单域名' : '外部域名' }}
              </span>
            </div>
            <div class="lg-url" :title="pending.href">{{ pending.href }}</div>
            <p v-if="pending.hasCredentials" class="lg-cred-warn">
              注意：该链接包含 <code>@</code> 凭据片段，实际访问的主机为 <strong>{{ pending.host }}</strong>。
            </p>
            <div class="lg-target-tools">
              <button type="button" class="lg-copy" @click="copyHref">复制链接</button>
              <span v-if="pending.target && pending.target !== '_self'" class="lg-newtab">将在新标签页打开</span>
            </div>
          </div>

          <label v-if="canRememberSkip" class="lg-check">
            <input v-model="dontRemind" type="checkbox" />
            <span>本浏览器不再提醒普通外链跳转（黑名单域名仍会提示）</span>
          </label>
          <p v-else-if="isDanger" class="lg-fixed-note">
            黑名单域名始终提示，不受「不再提醒」设置影响。
          </p>

          <div class="lg-actions">
            <button
              ref="cancelBtnRef"
              type="button"
              class="lg-btn"
              :class="isDanger ? 'lg-btn-primary' : 'lg-btn-ghost'"
              @click="close"
            >
              {{ isDanger ? '取消返回' : '取消' }}
            </button>
            <button
              type="button"
              class="lg-btn"
              :class="isDanger ? 'lg-btn-danger' : 'lg-btn-primary'"
              @click="proceed"
            >
              {{ isDanger ? '仍要继续访问' : '继续访问' }}
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.lg-mask {
  position: fixed;
  inset: 0;
  z-index: 2100;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(15, 23, 42, 0.46);
  backdrop-filter: blur(4px);
}

.lg-panel {
  width: 100%;
  max-width: 460px;
  padding: 20px;
  background: var(--surface);
  color: var(--text);
  border: 1px solid var(--border);
  border-radius: 16px;
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.24);
  font-family: var(--font);
}

.lg-panel.is-danger {
  border-color: rgba(220, 38, 38, 0.42);
}

.lg-head {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.lg-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 38px;
  height: 38px;
  border-radius: 10px;
  background: rgba(245, 158, 11, 0.14);
  color: #d97706;
}

.lg-icon.is-danger {
  background: rgba(220, 38, 38, 0.14);
  color: #dc2626;
}

.lg-head-text {
  min-width: 0;
  flex: 1;
}

.lg-title {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  line-height: 1.35;
  color: var(--text);
}

.lg-desc {
  margin: 4px 0 0;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--muted);
}

.lg-target {
  margin-top: 14px;
  padding: 12px;
  border-radius: 10px;
  background: var(--surface-2);
  border: 1px solid var(--border);
}

.lg-target.is-danger {
  background: rgba(220, 38, 38, 0.06);
  border-color: rgba(220, 38, 38, 0.26);
}

.lg-host-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.lg-host {
  font-size: 14.5px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}

.lg-badge {
  flex: none;
  padding: 1px 8px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.5;
  background: rgba(245, 158, 11, 0.16);
  color: #92400e;
}

.lg-badge.is-danger {
  background: rgba(220, 38, 38, 0.16);
  color: #991b1b;
}

.lg-url {
  margin-top: 6px;
  max-height: 76px;
  overflow-y: auto;
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.5;
  color: var(--muted);
  overflow-wrap: anywhere;
  word-break: break-word;
  user-select: all;
}

.lg-cred-warn {
  margin: 8px 0 0;
  font-size: 12px;
  line-height: 1.45;
  color: #b45309;
}

.lg-target-tools {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--border);
}

.lg-copy {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--primary);
  font-size: 12.5px;
  font-weight: 500;
  font-family: var(--font);
  cursor: pointer;
}

.lg-copy:hover {
  text-decoration: underline;
}

.lg-newtab {
  font-size: 12px;
  color: var(--muted);
}

.lg-check {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 14px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--muted);
  cursor: pointer;
  user-select: none;
}

.lg-check input {
  margin-top: 2px;
  width: 15px;
  height: 15px;
  flex: none;
  accent-color: var(--primary);
  cursor: pointer;
}

.lg-fixed-note {
  margin: 12px 0 0;
  font-size: 12.5px;
  line-height: 1.45;
  color: #b91c1c;
}

.lg-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 18px;
}

.lg-btn {
  padding: 8px 16px;
  border-radius: 8px;
  font-size: 14px;
  font-weight: 500;
  font-family: var(--font);
  line-height: 1.3;
  cursor: pointer;
  border: 1px solid transparent;
  transition: opacity 0.12s ease, background 0.12s ease, border-color 0.12s ease;
}

.lg-btn:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}

.lg-btn-ghost {
  background: transparent;
  color: var(--text);
  border-color: var(--border);
}

.lg-btn-ghost:hover {
  background: var(--surface-2);
}

.lg-btn-primary {
  background: var(--primary);
  color: #ffffff;
}

.lg-btn-primary:hover {
  opacity: 0.9;
}

.lg-btn-danger {
  background: rgba(220, 38, 38, 0.1);
  color: #dc2626;
  border-color: rgba(220, 38, 38, 0.36);
}

.lg-btn-danger:hover {
  background: rgba(220, 38, 38, 0.18);
}

:global([data-theme='dark']) .lg-icon {
  color: #fbbf24;
  background: rgba(245, 158, 11, 0.18);
}

:global([data-theme='dark']) .lg-icon.is-danger {
  color: #f87171;
  background: rgba(248, 113, 113, 0.18);
}

:global([data-theme='dark']) .lg-badge {
  background: rgba(251, 191, 36, 0.2);
  color: #fde68a;
}

:global([data-theme='dark']) .lg-badge.is-danger {
  background: rgba(248, 113, 113, 0.22);
  color: #fecaca;
}

:global([data-theme='dark']) .lg-cred-warn {
  color: #fcd34d;
}

:global([data-theme='dark']) .lg-fixed-note {
  color: #fca5a5;
}

:global([data-theme='dark']) .lg-btn-primary {
  background: var(--el-color-primary-light-5, #4f7cff);
  color: #ffffff;
}

:global([data-theme='dark']) .lg-btn-danger {
  background: rgba(248, 113, 113, 0.14);
  color: #fca5a5;
  border-color: rgba(248, 113, 113, 0.38);
}

:global([data-theme='dark']) .lg-btn-danger:hover {
  background: rgba(248, 113, 113, 0.22);
}

.lg-enter-active,
.lg-leave-active {
  transition: opacity 0.16s ease;
}

.lg-enter-active .lg-panel,
.lg-leave-active .lg-panel {
  transition: transform 0.16s ease, opacity 0.16s ease;
}

.lg-enter-from,
.lg-leave-to {
  opacity: 0;
}

.lg-enter-from .lg-panel,
.lg-leave-to .lg-panel {
  opacity: 0;
  transform: scale(0.96) translateY(6px);
}

@media (max-width: 480px) {
  .lg-panel {
    padding: 16px;
  }
  .lg-actions {
    flex-direction: column-reverse;
  }
  .lg-btn {
    width: 100%;
    padding: 10px 14px;
  }
}
</style>
