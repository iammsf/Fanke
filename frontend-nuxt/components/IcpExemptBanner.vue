<script setup lang="ts">
// 合规豁免提示条：仅在 icp-compliance 启用且当前访客处于豁免状态时展示
const { policy } = useIcpPolicy()
const auth = useAuth()
const dismissed = useState<boolean>('icp_exempt_banner_dismissed', () => false)

const isExempt = computed(() => Boolean(policy.value?.active && policy.value?.exempt))
const visible = computed(() => isExempt.value && !dismissed.value)

// 从非豁免重新进入豁免状态（如退出后重新登录）时重新显示提示
watch(isExempt, (next, prev) => {
  if (next && !prev) dismissed.value = false
})

const copy = computed(() => {
  const strict = Boolean(policy.value?.strict_mode)
  const reason = policy.value?.exempt_reason
  if (reason === 'admin') {
    return {
      badge: '管理员豁免',
      text: `当前以管理员身份跳过合规过滤，已展示仅境外与受限内容，${strict ? '普通访客' : '普通中国大陆访客'}不可见。`,
    }
  }
  if (reason === 'lan') {
    return {
      badge: '局域网豁免',
      text: `当前为局域网 IP 豁免视角，已展示仅境外与受限内容，${strict ? '外部普通访客' : '外部中国大陆访客'}不可见。`,
    }
  }
  if (reason === 'whitelist') {
    return {
      badge: '白名单豁免',
      text: `当前为白名单 IP 豁免视角，已展示仅境外与受限内容，${strict ? '普通访客' : '普通中国大陆访客'}不可见。`,
    }
  }
  return {
    badge: '合规豁免',
    text: `当前处于合规豁免视角，已展示仅境外与受限内容，${strict ? '普通访客' : '普通中国大陆访客'}不可见。`,
  }
})

const showSettingsLink = computed(
  () => policy.value?.exempt_reason === 'admin' || Boolean(auth.token.value),
)
</script>

<template>
  <div v-if="visible" class="container icp-exempt-wrap">
    <div class="icp-exempt-banner" role="status" aria-live="polite">
      <svg
        class="icp-exempt-icon"
        viewBox="0 0 24 24"
        width="16"
        height="16"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
        <path d="M12 8v4" />
        <path d="M12 16h.01" />
      </svg>
      <p class="icp-exempt-text">
        <strong class="icp-exempt-badge">{{ copy.badge }}</strong>
        <span>{{ copy.text }}</span>
      </p>
      <div class="icp-exempt-actions">
        <NuxtLink
          v-if="showSettingsLink"
          class="icp-exempt-link"
          to="/admin/plugins/icp-compliance"
        >
          合规设置
        </NuxtLink>
        <button
          class="icp-exempt-close"
          type="button"
          aria-label="本次会话隐藏合规豁免提示"
          title="本次会话隐藏"
          @click="dismissed = true"
        >
          <svg
            viewBox="0 0 24 24"
            width="14"
            height="14"
            fill="none"
            stroke="currentColor"
            stroke-width="2.2"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <path d="M18 6 6 18" />
            <path d="m6 6 12 12" />
          </svg>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.icp-exempt-wrap {
  margin: 14px auto -8px;
}

.icp-exempt-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 14px;
  border-radius: min(var(--radius, 10px), 10px);
  border: 1px solid rgba(217, 119, 6, 0.34);
  background: rgba(245, 158, 11, 0.12);
  color: #92400e;
  font-size: 13px;
  line-height: 1.5;
}

.icp-exempt-icon {
  flex-shrink: 0;
  color: #d97706;
}

.icp-exempt-text {
  flex: 1;
  min-width: 0;
  margin: 0;
}

.icp-exempt-badge {
  display: inline-block;
  margin-right: 8px;
  padding: 1px 7px;
  border-radius: 999px;
  background: rgba(217, 119, 6, 0.16);
  color: #78350f;
  font-size: 12px;
  font-weight: 600;
  line-height: 1.45;
  vertical-align: 1px;
}

.icp-exempt-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.icp-exempt-link {
  color: #b45309;
  font-weight: 600;
  white-space: nowrap;
  text-decoration: none;
}

.icp-exempt-link:hover {
  text-decoration: underline;
}

.icp-exempt-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: inherit;
  opacity: 0.72;
  cursor: pointer;
}

.icp-exempt-close:hover {
  opacity: 1;
  background: rgba(217, 119, 6, 0.14);
}

:global([data-theme='dark']) .icp-exempt-banner {
  border-color: rgba(251, 191, 36, 0.32);
  background: rgba(245, 158, 11, 0.14);
  color: #fde68a;
}

:global([data-theme='dark']) .icp-exempt-icon {
  color: #fbbf24;
}

:global([data-theme='dark']) .icp-exempt-badge {
  background: rgba(251, 191, 36, 0.2);
  color: #fef3c7;
}

:global([data-theme='dark']) .icp-exempt-link {
  color: #fcd34d;
}

:global([data-theme='dark']) .icp-exempt-close:hover {
  background: rgba(251, 191, 36, 0.18);
}

@media (max-width: 640px) {
  .icp-exempt-wrap {
    margin: 10px auto -10px;
  }

  .icp-exempt-banner {
    align-items: flex-start;
    gap: 8px;
    padding: 8px 12px;
    font-size: 12.5px;
  }

  .icp-exempt-icon {
    margin-top: 2px;
  }

  .icp-exempt-badge {
    margin-right: 6px;
    font-size: 11.5px;
  }
}
</style>
