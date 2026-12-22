<script setup lang="ts">
// 评论区:经典两级楼中楼列表 + 内联回复表单 + 主提交表单(文章详情页使用)
import type { CommentItem } from '~/types'

const props = defineProps<{ slug: string; allow: boolean }>()

const PLACEHOLDER =
  '欢迎围绕本文交流，请理性文明发言，严禁发布违法违规、低俗、攻击、广告及不良言论，评论经审核后展示。'

const api = usePublicApi()
const { policy: icpPolicy } = useIcpPolicy()
const items = ref<CommentItem[]>([])
const loading = ref(true)
const error = ref<any>(null)
// 评论开关以后端响应为准(全局策略 × 文章开关 × 备案地区策略)
const allowForm = ref(false)
const commentsHidden = ref(false)
const disabledNotice = ref('')

// 共享访客信息 + 主表单状态
const form = reactive({ author_name: '', author_email: '', content: '', website: '' })
const status = ref('')
const submitting = ref(false)

// 楼中楼内联回复状态
interface ReplyTarget {
  rootId: number
  replyToId: number
  authorName: string
}
const replyTarget = ref<ReplyTarget | null>(null)
const replyContent = ref('')
const replyStatus = ref('')
const replySubmitting = ref(false)
const replyInputRef = ref<any>(null)

const effectiveHidden = computed(() => commentsHidden.value || Boolean(icpPolicy.value?.hide_existing_comments))
const effectiveAllowForm = computed(() => allowForm.value && !icpPolicy.value?.disable_comments)
const effectiveNotice = computed(
  () => disabledNotice.value || (icpPolicy.value?.disable_comments ? icpPolicy.value.comment_disabled_text || '' : ''),
)

interface CommentThread {
  root: CommentItem
  replies: CommentItem[]
}

const threadedComments = computed<CommentThread[]>(() => {
  const byId = new Map<number, CommentItem>()
  for (const c of items.value) byId.set(c.id, c)

  const findRootId = (c: CommentItem): number | null => {
    if (c.parent_id == null) return null
    let cur: CommentItem | undefined = byId.get(c.parent_id)
    if (!cur) return null
    for (let hops = 0; cur.parent_id != null && hops < 10; hops++) {
      const next = byId.get(cur.parent_id)
      if (!next) break
      cur = next
    }
    return cur.id
  }

  const threads: CommentThread[] = []
  const threadMap = new Map<number, CommentThread>()

  for (const c of items.value) {
    if (c.parent_id == null || !byId.has(c.parent_id)) {
      const t: CommentThread = { root: c, replies: [] }
      threads.push(t)
      threadMap.set(c.id, t)
    }
  }

  for (const c of items.value) {
    if (c.parent_id == null) continue
    const rootId = findRootId(c)
    if (rootId == null) continue
    const t = threadMap.get(rootId)
    if (t) t.replies.push(c)
  }

  return threads
})

const avatarChar = (name: string) => {
  const s = (name || '').trim()
  return s ? Array.from(s)[0].toUpperCase() : '访'
}

const replyToLabel = (reply: CommentItem, root: CommentItem) => {
  if (reply.reply_to_id && reply.reply_to_id !== root.id && reply.reply_to_author) {
    return reply.reply_to_author
  }
  return ''
}

const openReply = async (root: CommentItem, target: CommentItem) => {
  if (replyTarget.value?.replyToId === target.id) {
    cancelReply()
    return
  }
  replyTarget.value = {
    rootId: root.id,
    replyToId: target.id,
    authorName: target.author_name,
  }
  replyStatus.value = ''
  await nextTick()
  const inst = Array.isArray(replyInputRef.value) ? replyInputRef.value[0] : replyInputRef.value
  if (inst && typeof inst.focus === 'function') {
    inst.focus()
  }
}

const cancelReply = () => {
  replyTarget.value = null
  replyContent.value = ''
  replyStatus.value = ''
}

const load = async () => {
  loading.value = true
  error.value = null
  if (!props.allow) {
    items.value = []
    allowForm.value = false
    loading.value = false
    return
  }
  const res = (await api.comments(props.slug)) as any
  if (res) {
    items.value = Array.isArray(res.items) ? res.items : []
    allowForm.value = res.allow_comments !== false
    commentsHidden.value = Boolean(res.comments_hidden)
    disabledNotice.value = String(res.comment_disabled_text || '')
  } else {
    error.value = new Error('评论加载失败')
  }
  loading.value = false
}
onMounted(load)

const buildHeaders = () => {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  const token = sessionStorage.getItem('fanke_access')
  if (token) headers.Authorization = `Bearer ${token}`
  const uTok = api.getUnlockToken(props.slug)
  if (uTok) headers['X-Post-Unlock'] = uTok
  return headers
}

const apiPostUrl = () => {
  const base = (useRuntimeConfig().public.apiBase || '/api/v1').replace(/\/+$/, '')
  return `${base}/posts/${encodeURIComponent(props.slug)}/comments`
}

const submit = async () => {
  if (submitting.value) return
  submitting.value = true
  status.value = '提交中…'
  try {
    const res = await fetch(apiPostUrl(), {
      method: 'POST',
      headers: buildHeaders(),
      credentials: 'include',
      body: JSON.stringify(form),
    })
    if (res.status === 201) {
      status.value = '已发表'
      form.content = ''
      load() // 不整页刷新,直接重新拉取评论列表
    } else if (res.status === 202) {
      status.value = '已提交,等待博主审核'
      form.content = ''
    } else if (res.status === 429) {
      status.value = '手速太快,稍后再来'
    } else {
      const j = await res.json().catch(() => ({}))
      status.value = '失败:' + (j.error || res.status)
    }
  } catch {
    status.value = '网络错误'
  } finally {
    submitting.value = false
  }
}

const submitReply = async () => {
  if (replySubmitting.value || !replyTarget.value) return
  replySubmitting.value = true
  replyStatus.value = '提交中…'
  try {
    const payload = {
      author_name: form.author_name,
      author_email: form.author_email,
      content: replyContent.value,
      website: form.website,
      parent_id: replyTarget.value.rootId,
      reply_to_id: replyTarget.value.replyToId,
    }
    const res = await fetch(apiPostUrl(), {
      method: 'POST',
      headers: buildHeaders(),
      credentials: 'include',
      body: JSON.stringify(payload),
    })
    if (res.status === 201) {
      replyContent.value = ''
      replyTarget.value = null
      replyStatus.value = ''
      status.value = '回复已发表'
      load()
    } else if (res.status === 202) {
      replyContent.value = ''
      replyStatus.value = '已提交,等待博主审核'
    } else if (res.status === 429) {
      replyStatus.value = '手速太快,稍后再来'
    } else {
      const j = await res.json().catch(() => ({}))
      replyStatus.value = '失败:' + (j.error || res.status)
    }
  } catch {
    replyStatus.value = '网络错误'
  } finally {
    replySubmitting.value = false
  }
}
</script>

<template>
  <section v-if="!effectiveHidden" id="comments" class="comments card">
    <h3>评论({{ items.length }})</h3>
    <el-skeleton v-if="loading" :rows="6" animated />
    <ErrorBox v-else-if="error" :error="error" retry @retry="load" />
    <template v-else>
      <p v-if="!items.length && effectiveAllowForm" class="muted">还没有评论,来坐沙发。</p>
      <ul v-if="threadedComments.length" class="clist">
        <li v-for="thread in threadedComments" :key="thread.root.id" class="citem">
          <!-- 根评论 -->
          <div class="cbody">
            <div class="cavatar" aria-hidden="true">{{ avatarChar(thread.root.author_name) }}</div>
            <div class="cmain">
              <div class="cmeta">
                <span class="cmeta-info muted">
                  <strong class="cauthor">{{ thread.root.author_name }}</strong>
                  <span class="cdot" aria-hidden="true">·</span>
                  <span class="cdate">{{ fmtDate(thread.root.created_at) }}</span>
                </span>
                <button
                  v-if="effectiveAllowForm"
                  type="button"
                  class="creply-btn"
                  :class="{ 'is-active': replyTarget?.replyToId === thread.root.id }"
                  @click="openReply(thread.root, thread.root)"
                >
                  <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <path d="M6.5 3.5L2.5 7.5l4 4" />
                    <path d="M2.5 7.5h7a4 4 0 0 1 4 4v1" />
                  </svg>
                  <span>{{ replyTarget?.replyToId === thread.root.id ? '收起' : '回复' }}</span>
                </button>
              </div>
              <div class="ctext prose" v-html="thread.root.content" />

              <!-- 根评论下的内联回复表单 -->
              <form
                v-if="effectiveAllowForm && replyTarget?.replyToId === thread.root.id"
                class="cform creply-form"
                autocomplete="off"
                @submit.prevent="submitReply"
              >
                <div class="creply-head">
                  <span class="creply-hint">正在回复 <strong>@{{ replyTarget.authorName }}</strong></span>
                  <button type="button" class="creply-cancel" @click="cancelReply">取消</button>
                </div>
                <input v-model="form.website" type="text" name="website" class="hp" tabindex="-1" aria-hidden="true" />
                <div class="row">
                  <el-input v-model="form.author_name" placeholder="昵称 *" maxlength="60" required />
                  <el-input v-model="form.author_email" type="email" placeholder="邮箱(选填,不公开)" maxlength="120" />
                </div>
                <el-input
                  ref="replyInputRef"
                  v-model="replyContent"
                  type="textarea"
                  :placeholder="PLACEHOLDER"
                  :autosize="{ minRows: 2, maxRows: 10 }"
                  required
                  maxlength="4000"
                />
                <div class="row end">
                  <span class="status muted">{{ replyStatus }}</span>
                  <el-button size="small" @click="cancelReply">取消</el-button>
                  <el-button size="small" type="primary" native-type="submit" :disabled="replySubmitting">发表回复</el-button>
                </div>
              </form>

              <!-- 楼中楼子评论列表 -->
              <ul v-if="thread.replies.length" class="creplies">
                <li v-for="reply in thread.replies" :key="reply.id" class="creply-item">
                  <div class="cbody">
                    <div class="cavatar cavatar-sm" aria-hidden="true">{{ avatarChar(reply.author_name) }}</div>
                    <div class="cmain">
                      <div class="cmeta">
                        <span class="cmeta-info muted">
                          <strong class="cauthor">{{ reply.author_name }}</strong>
                          <span v-if="replyToLabel(reply, thread.root)" class="creply-to">
                            回复 <span class="creply-at">@{{ replyToLabel(reply, thread.root) }}</span>
                          </span>
                          <span class="cdot" aria-hidden="true">·</span>
                          <span class="cdate">{{ fmtDate(reply.created_at) }}</span>
                        </span>
                        <button
                          v-if="effectiveAllowForm"
                          type="button"
                          class="creply-btn"
                          :class="{ 'is-active': replyTarget?.replyToId === reply.id }"
                          @click="openReply(thread.root, reply)"
                        >
                          <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                            <path d="M6.5 3.5L2.5 7.5l4 4" />
                            <path d="M2.5 7.5h7a4 4 0 0 1 4 4v1" />
                          </svg>
                          <span>{{ replyTarget?.replyToId === reply.id ? '收起' : '回复' }}</span>
                        </button>
                      </div>
                      <div class="ctext prose" v-html="reply.content" />

                      <!-- 子评论下的内联回复表单 -->
                      <form
                        v-if="effectiveAllowForm && replyTarget?.replyToId === reply.id"
                        class="cform creply-form"
                        autocomplete="off"
                        @submit.prevent="submitReply"
                      >
                        <div class="creply-head">
                          <span class="creply-hint">正在回复 <strong>@{{ replyTarget.authorName }}</strong></span>
                          <button type="button" class="creply-cancel" @click="cancelReply">取消</button>
                        </div>
                        <input v-model="form.website" type="text" name="website" class="hp" tabindex="-1" aria-hidden="true" />
                        <div class="row">
                          <el-input v-model="form.author_name" placeholder="昵称 *" maxlength="60" required />
                          <el-input v-model="form.author_email" type="email" placeholder="邮箱(选填,不公开)" maxlength="120" />
                        </div>
                        <el-input
                          ref="replyInputRef"
                          v-model="replyContent"
                          type="textarea"
                          :placeholder="PLACEHOLDER"
                          :autosize="{ minRows: 2, maxRows: 10 }"
                          required
                          maxlength="4000"
                        />
                        <div class="row end">
                          <span class="status muted">{{ replyStatus }}</span>
                          <el-button size="small" @click="cancelReply">取消</el-button>
                          <el-button size="small" type="primary" native-type="submit" :disabled="replySubmitting">发表回复</el-button>
                        </div>
                      </form>
                    </div>
                  </div>
                </li>
              </ul>
            </div>
          </div>
        </li>
      </ul>
    </template>

    <form v-if="effectiveAllowForm" class="cform" autocomplete="off" @submit.prevent="submit">
      <input v-model="form.website" type="text" name="website" class="hp" tabindex="-1" aria-hidden="true" />
      <div class="row">
        <el-input v-model="form.author_name" placeholder="昵称 *" maxlength="60" required />
        <el-input v-model="form.author_email" type="email" placeholder="邮箱(选填,不公开)" maxlength="120" />
      </div>
      <el-input
        v-model="form.content"
        type="textarea"
        :placeholder="PLACEHOLDER"
        :autosize="{ minRows: 3, maxRows: 12 }"
        required
        maxlength="4000"
      />
      <div class="row end">
        <span class="status muted">{{ status }}</span>
        <el-button type="primary" native-type="submit" :disabled="submitting">发表评论</el-button>
      </div>
    </form>
    <p v-else-if="!loading && effectiveNotice" class="cnotice muted">{{ effectiveNotice }}</p>
  </section>
</template>

<style scoped>
.comments {
  margin-top: 32px;
  padding: 22px 24px;
}
.comments h3 {
  margin: 0 0 14px;
}
.clist {
  list-style: none;
  padding: 0;
  margin: 0;
}
.citem {
  padding: 16px 0;
  border-top: 1px solid var(--border);
}
.cbody {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.cavatar {
  flex: 0 0 34px;
  width: 34px;
  height: 34px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  line-height: 1;
  font-size: 13px;
  font-weight: 600;
  color: var(--primary);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--primary) 20%, var(--border));
  user-select: none;
}
.cavatar-sm {
  flex: 0 0 28px;
  width: 28px;
  height: 28px;
  font-size: 12px;
}
.cmain {
  flex: 1 1 auto;
  min-width: 0;
}
.cmeta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  flex-wrap: wrap;
}
.cmeta-info {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  line-height: 1.3;
  font-size: 13.5px;
}
.cauthor {
  color: var(--text);
  font-weight: 600;
}
.cdot {
  opacity: 0.6;
}
.cdate {
  font-size: 12.5px;
}
.creply-to {
  font-size: 12.5px;
  color: var(--muted);
}
.creply-at {
  color: var(--primary);
  font-weight: 500;
}
.creply-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  line-height: 1;
  padding: 4px 8px;
  border-radius: 6px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--muted);
  font-size: 12.5px;
  cursor: pointer;
  transition: color 0.15s ease, background-color 0.15s ease, border-color 0.15s ease;
}
.creply-btn:hover,
.creply-btn.is-active {
  color: var(--primary);
  background: color-mix(in srgb, var(--primary) 8%, transparent);
  border-color: color-mix(in srgb, var(--primary) 22%, transparent);
}
.ctext {
  font-size: 15px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.ctext :deep(p:first-child) {
  margin-top: 0;
}
.ctext :deep(p:last-child) {
  margin-bottom: 0;
}
.creplies {
  list-style: none;
  margin: 12px 0 0;
  padding: 6px 12px 6px 14px;
  border-left: 2px solid color-mix(in srgb, var(--primary) 28%, var(--border));
  background: color-mix(in srgb, var(--border) 18%, transparent);
  border-radius: 0 8px 8px 0;
}
.creply-item {
  padding: 10px 0;
}
.creply-item + .creply-item {
  border-top: 1px dashed color-mix(in srgb, var(--border) 80%, transparent);
}
.cform {
  margin-top: 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.creply-form {
  margin-top: 12px;
  padding: 12px 14px;
  border-radius: 8px;
  border: 1px solid var(--border);
  background: var(--bg-card, var(--surface, transparent));
}
.creply-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 13px;
  color: var(--muted);
}
.creply-hint strong {
  color: var(--primary);
  font-weight: 600;
}
.creply-cancel {
  display: inline-flex;
  align-items: center;
  line-height: 1;
  border: none;
  background: transparent;
  color: var(--muted);
  font-size: 12.5px;
  cursor: pointer;
  padding: 2px 6px;
  border-radius: 4px;
}
.creply-cancel:hover {
  color: var(--text);
  background: color-mix(in srgb, var(--border) 40%, transparent);
}
.cform .hp {
  position: absolute;
  left: -9999px;
}
.cnotice {
  margin: 14px 0 0;
  font-size: 13px;
}
.row {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}
.row .el-input {
  flex: 1;
  min-width: 180px;
}
.row.end {
  justify-content: flex-end;
  align-items: center;
}
@media (max-width: 640px) {
  .comments {
    padding: 18px 14px;
  }
  .cbody {
    gap: 10px;
  }
  .cavatar {
    flex: 0 0 30px;
    width: 30px;
    height: 30px;
    font-size: 12px;
  }
  .cavatar-sm {
    flex: 0 0 24px;
    width: 24px;
    height: 24px;
    font-size: 11px;
  }
  .creplies {
    padding: 4px 8px 4px 10px;
    margin-top: 10px;
  }
  .creply-form {
    padding: 10px;
  }
}
</style>
