# fanke 更新记录

本文件记录系统本身的变更（后端 / 前端 / 文档）。插件各自的更新记录写在插件详情页，见文末索引。

---

## 2026.12.25

- 修复 `FocusImg.vue` 门控超时兜底失效导致首页封面偶发永久停留在 `1×1` 透明占位像素，并修复文章 `#65`（`my-remote-mcp-guide`）两处单数 `/post/` 死链：
  - `FocusImg.vue`：`ready` 接入 `gateTimedOut.value`（1500ms 后 fail-open 放行真实图），并在 `ready` 变为 `true` 及 `onImgLoad` 时清理门控定时器。
  - 将文章 `#65` 中两处 `href="/post/ai-tools-navigation"` 修正为 `href="/posts/ai-tools-navigation"`。
- 修复文章 `#64`（`ai-tools-navigation`）目录表 `01` 行死链及移动端正文表格被压成 1–2 字竖条问题：
  - 将 `#64` 中 `href="/post/my-remote-mcp-guide"` 修正为 `href="/posts/my-remote-mcp-guide"`（匹配 `#65` 实际路由）。
  - 在 `pages/posts/[slug].vue` 为 `.prose :deep(table)` 增加移动端横向滚动（`display: block; width: 100%; overflow-x: auto; -webkit-overflow-scrolling: touch;`）及小屏单元格最小宽度（首列 `56px`、表头不换行、常规列 `110px`），保持桌面端表格布局不变。
- 修复移动端打开含多比例自适应 `<video>` 文章时先请求 `16:9` 再切到 `9:16` 导致转圈闪跳的问题：
  - 根因：`v-html` 在 `initAdaptiveVideos()` 执行前已把原始 `<video src="...16x9.mp4" preload="none">` 挂载进 DOM，移动端浏览器会立即按横屏 `src` 开始解析。
  - 修复：`useAdaptiveVideo.ts` 新增纯函数 `rewriteAdaptiveVideoHtml(html, ratio)`，`pages/posts/[slug].vue` 在客户端传给 `v-html` 前按当前视口比例直接重写初始 `src` / `poster` 与 `preload="metadata"`，保留全部 `data-src-*` / `data-poster-*` 供横竖屏切换使用（数据库与 RSS/无 JS 保持原始回退 `src` 与 `preload="none"`）。
- 修复 TinyMCE 8 中 `<video>` 居中保存后重开回弹左对齐的问题，以及编辑弹窗读取 `data-mce-p-*` 包装层属性缺失：
  - 根因：后端 `internal/render/render.go` 未将 `video` 加入 `AllowAttrs("style")` 且未放行 `display` / `margin-left` / `margin-right` / `margin`，导致 TinyMCE 居中按钮写入的 `style="display: block; margin-left: auto; margin-right: auto;"` 在保存时被 `bluemonday` 剥离；同时 `RichTextEditor.vue` `content_style` 中 `video` 使用了 `margin: .9em 0`（左对齐）且未居中 `span.mce-preview-object[data-mce-object="video"]`。
  - 修复：`render.go` 对 `video` 仅通过严格正则放行 `display: block|inline-block`、`margin-left`/`margin-right: auto|0|0px` 与安全 `margin` 居中值（继续拒绝任意 CSS），补充单测；`RichTextEditor.vue` 默认居中 `<video>` 与 TinyMCE 预览包装层（与前台 `.prose :deep(video)` 一致），并尊重显式左/右对齐样式。
- 修复 `s3CredsFrom` 漏补 `AccessKey` 导致 S3/R2 插件「测试读写 / 获取桶列表」报错，并修复编辑页直传绕过 S3 默认桶及 TinyMCE `<video>` 不可编辑问题：
  - **S3 凭据保留与测试接口**（`backend/internal/app/handlers_s3.go`）：`s3CredsFrom()` 改用 `preserveBucketCredentials()`，确保 `AccessKey`、`SecretKey`、`SessionToken`、`ForcePathStyle` 与 `Allowed` 在前端留空（`已保存，留空保留`）或传掩码时均从库内完整恢复，不再因漏补 `AccessKey` 报 `endpoint/access_key/secret_key/bucket required`；同步在 `preserveBucketCredentials()` 中保留原有 `Allowed` 策略，防止通过插件设置页保存时把 `allowed` 清空降级为仅允许图片。
  - **默认上传目标**（`composables/useMediaUpload.ts`、`components/admin/MediaLibrary.vue`）：`target` 初始改为未定态 `''`，在 `contributions` 加载完成后自动选中 `is_default`（或首个启用的）S3/R2 桶；`uploadWithRetry()` 发送前强制 `await ensureContributions()`，确保所有上传入口均遵守默认目标且不静默落盘本地。`MediaLibrary.vue` 的 `pick` 模式顶部工具栏补充存储目标下拉框（默认 R2，可手动切回本地）。
  - **TinyMCE `<video>` 可视化编辑**（`components/admin/RichTextEditor.vue`、`AdaptiveVideoDialog.vue`、`PostEditor.vue`）：画布内 `<video>` 增加暗色背景、最小高度 `120px` 与选中蓝框，编辑器内临时将 `preload` 切为 `metadata` 渲染首帧预览并通过 `data-fanke-orig-preload` 在落库 HTML（`fromEditorHtml`）无损还原 `preload="none"`；新增 `<video>` 上下文工具栏（`编辑/替换视频`、`删除视频`）与双击打开编辑弹窗，`AdaptiveVideoDialog.vue` 支持 `mode="edit"` 回填与 `replaceVideo()` 原位替换。
- 修复 `AdaptiveVideoDialog.vue` 嵌套媒体库弹窗 `ResizeObserver` 无限撑高与连续拉取 API 的 Bug：
  - 根因：`AdaptiveVideoDialog.vue` 缺少 scoped `.media-slot` flex 高度约束（原仅定义在 `PostEditor.vue`），打开封面图片选择器时 `MediaLibrary` 高度随内容撑开触发 `ResizeObserver` → `PER` 递增 → 不断重新请求 `/api/v1/admin/media`（响应从 2.5KB 一路涨到 22.5KB+）。
  - 修复：在 `AdaptiveVideoDialog.vue` 补齐 `.media-slot { flex: 1; min-height: 0; overflow: hidden; display: flex; flex-direction: column; }`；同时在 `MediaLibrary.vue` `updateGrid()` 中扣除 pick 模式顶部上传工具栏高度（`44px`）并对列/行数加安全上限（最多 8×6），防止任何未约束容器再次触发无限循环。
- 新增多比例自适应 `<video>` 播放（横屏 16:9 / 竖屏 9:16 / 方形·平板 1:1 或 4:3）：
  - 后端 `internal/render/render.go` 在 `<video>` 上放行 `data-src-{landscape,portrait,square}` 与 `data-poster-{landscape,portrait,square}`（复用 `safeSocialURLRe` 拒绝 `javascript:` / `data:` / `//`），补充正反例单测。
  - 新增 `composables/useAdaptiveVideo.ts` 实现确定性回退链（竖屏 `<0.85`：`portrait → square → landscape → src`；近方形 `0.85–1.25`：`square → landscape → portrait → src`；横屏 `>1.25`：`landscape → square → portrait → src`）、首帧 `preload="none"` 延迟赋值避免移动端双下载、200ms 防抖 `resize`/`orientationchange` 分桶切换、`loadedmetadata` 恢复播放进度与状态及卸载清理。
  - `pages/posts/[slug].vue` 接入 `initAdaptiveVideos` 并增加 `.prose :deep(video) { max-height: 75vh; width: auto; }` 防止竖屏视频在桌面端过高；`AdaptiveVideoDialog.vue` 支持可选三档视频与封面拾取且不输出 `<source>` 子节点。
- 修复“插入视频”媒体库弹窗空白 Bug（`MediaLibrary.vue` 此前仅在前端过滤第 1 页导致只显示空白与 `共 126 条` 分页）：
  - 后端 `GET /api/v1/admin/media` 新增可选 `?type=image|video`（兼容 `?mime_prefix=image/|video/`）参数，`repo.ListMediaFiltered` 在 SQL 层用 `WHERE mime LIKE ...` 同步过滤列表与总数，非法值返回 `400`；补充 `TestParseMediaMIMEPrefix` 与 `TestListMediaInvalidType` 单测。
  - 前端 `MediaLibrary.vue` 在 `accept !== 'all'` 时透传服务端 `type` 过滤参数并监听 `accept` 变化重置到第 1 页；在 `mode === 'pick'` 顶部新增内嵌上传工具栏（`video` 限定 `.mp4,.webm,.mov`、`image` 限定 `image/*`），空列表展示 `el-empty` 与直传按钮，并在 `total <= PER` 或空列表时隐藏分页器。
- 新增文章视频支持（原生 `<video controls>` + 来源白名单 B站/YouTube `<iframe>`）：
  - 后端 `internal/render/render.go` 在核心消毒策略放行 `<video>`/`<source>`（拒绝 `javascript:`/`data:`/`//` 协议相对 URL）及仅限 `player.bilibili.com` / `www.youtube.com` / `www.youtube-nocookie.com` 的 HTTPS `<iframe>`，并增加 `applyIframePolicy` 后置剥离无合法 `src` 的空 `<iframe>` 且强制 `sandbox` / `referrerpolicy` / `loading="lazy"`；补充 `TestSanitizeVideoAndIframe` 单测。
  - `MediaLibrary.vue` 增加 `accept` 属性（`all`/`image`/`video`）、视频 `<video preload="metadata" muted>` 缩略图与“插入视频”按钮；`PostEditor.vue` 与 `settings.vue` 在封面/图片选择场景强制 `accept="image"` 并在 `pickCover` 校验图片 MIME。
  - `RichTextEditor.vue` 启用内置 TinyMCE 8 `media` 插件，在 `fankeInsert` 菜单新增“插入视频（媒体库）”与“嵌入 B站 / YouTube”，并暴露 `insertVideo()`；`pages/posts/[slug].vue` 增加响应式 `video` / `iframe` 样式。
- 修复后台文章列表（`pages/admin/posts/index.vue`）`操作` 列宽过窄（`236px` → `268px`，按钮 `gap: 10px` 且 `white-space: nowrap`）导致右侧 `删除` 按钮被截断出现省略号的问题。

## 2026.12.24（分支 `feat/editor-plugin-contract-v2`）

### P0 + P1：生产基线备份、TinyMCE 8 编辑器解耦与 Plugin Contract v2

- **已确认架构决策**：**保留并升级 TinyMCE 8**（不迁移 Tiptap v3）；博客永久告别 Markdown，**P2 将彻底移除全部 Markdown 痕迹（包含 `.md` 导出与 `.md` 导入）**。
- **P0 只读基线备份**：对生产 `FankePG` 执行只读 `pg_dump -Fc` 并导出 27 篇文章 JSON/HTML 快照至仓库外备份目录 `Fanke-backups/`，校验 `pg_restore --list` 与行数（`27` 篇 / `23` 公开）零修改。
- **P1 核心解耦**：
  - 新增 `frontend-nuxt/composables/useFankeEditorCore.ts`，抽离 HTML ⇄ 画布转换、`custom_elements` / `valid_children` / `extended_valid_elements` / 工具栏按钮 / 画布样式动态构建、节点打开类型分发、词边界高亮正则等共享逻辑。
  - 新增 `frontend-nuxt/components/admin/CodeBlockDialog.vue`，从 `PostEditor.vue` 剥离代码块弹窗 UI 与逻辑。
- **P1 Plugin Contract v2 与移除 3 处核心硬编码泄漏**：
  - `useEditorRegistry.ts` 新增 `window.FankeEditor.defineNode()`（支持 `kind`、`preserveWhitespace`、`openEditor`、`customEditorId`、`validChildren`、`editorStyles`、`toolbarButton`、`wrapAction`），保留 `registerNode()` 作为 v1 兼容垫片（至 P4）。
  - **泄漏 1（`fanke-code` → `codeDlgOpen`）**：`extensions/code-highlighter/editor.ts` 声明 `openEditor: 'custom'` + `customEditorId: 'code-block'` + `preserveWhitespace: true` + `toolbarButton`，`PostEditor.vue` 改为按协议通用分发。
  - **泄漏 2（`fanke-img` → 媒体库）**：`extensions/image-viewer/editor.ts` 声明 `kind: 'media'` + `openEditor: 'media'` + `attrsFromMedia`，`PostEditor.vue` 移除 `tag === 'fanke-img'` 判断。
  - **泄漏 3（`icp-overseas`）**：新增 `extensions/icp-compliance/editor.ts` 并在 `info.json` 添加 `editor.register`（`sanitize_tags` 保持 Go 单一事实源），将 `valid_children`、`editorStyles`、`fankeOverseas` 工具栏按钮与 `wrapOverseas` 包裹逻辑全部迁出 `RichTextEditor.vue`。
- **P2 永久移除 Markdown + 修复站内链接 `rel="nofollow"`**：
  - **数据库迁移**：新增 `backend/internal/repo/migrations/0018_drop_content_md.sql`（删除 `posts.content_md` 与旧 `posts_content_trgm_idx`，重建 `posts_content_html_trgm_idx` GIN trigram 索引于 `content_html`）。已在隔离库 `fanke_staging_p2` 完整验证零丢失（`27` 篇 / `23` 公开，`ILIKE` 搜索与字数统计正常），随后删除临时库；生产 `fanke` 未作任何改动。
  - **后端彻底清理**：移除 `go.mod` / `go.sum` 中 `github.com/yuin/goldmark`（`go mod tidy`），删除 `backend/internal/migrate/html2md.go`，清理 `render.Markdown()` 与全部 `content_md` 引用（`models.go`、`posts.go`、`media.go`、`lifecycle.go`、`handlers_posts.go`、`hooks_icp.go`、`hooks_revisions.go`、`search_snippet.go`、`migrate.go` 及对应测试）。
  - **备份导出改为原生 HTML**：`handlers_backup.go` 将 `renderPostBackupMarkdown`（`.md`）替换为 `renderPostBackupHTML`（`.html`，HTML 注释头保存元数据 + 正文 HTML），确认仓库无 `.md` 导入端点；同步更新 `pages/admin/settings.vue` 文案、`extensions/post-revisions/app.ts`、`frontend-nuxt/types/index.ts` 与 `PostEditor.vue` 注释。
  - **修复站内链接误加 `rel="nofollow"`**：`internal/render/render.go` 中 `bluemonday.UGCPolicy()` 改为 `RequireNoFollowOnLinks(false)`，新增 `SetSiteHost(cfg.SiteURL)`（在 `app.New` 初始化）与 `applyExternalLinkPolicy`，仅对外部及协议相对外链附加 `rel="nofollow noopener"` 与 `target="_blank"`，相对路径/锚点/同站链接不再被误标 `nofollow`。补充 `TestLinkNoFollowPolicy` 5 组单测全绿。
  - **CI 回归守卫**：新增 `scripts/check-no-markdown.sh` 禁止 `content_md|goldmark|html2md` 回归（排除历史迁移与文档），并接入 `.github/workflows/release.yml` 的 `test` job。
- **P3 浮动选区气泡工具栏与移动端 `visualViewport` 适配**：
  - **TinyMCE 8 `quickbars` 自托管打包**：同步 `node_modules/tinymce/plugins/quickbars/`（v8.10.0）至 `frontend-nuxt/public/tinymce/plugins/quickbars/` 并在 `RichTextEditor.vue` 动态 `import('tinymce/plugins/quickbars')`，消除缺失插件与外链风险。
  - **核心模块化（`frontend-nuxt/composables/useEditorFloatingToolbar.ts`）**：
    - 桌面选区气泡（`quickbars_selection_toolbar`）：`blocks bold italic underline strikethrough | forecolor backcolor | quicklink | alignleft aligncenter alignright | removeformat`；禁用 `quickbars_insert_toolbar` 与 `quickbars_image_toolbar`。
    - 动态插件节点上下文栏（`addContextToolbar`）：选中任意 `[data-fanke-node]` 弹出「编辑 / 删除」及插件通过 Plugin Contract v2 `contextActions` 声明的自定义按钮（零硬编码标签名）；选中 `.fanke-fallback-box` / `[data-fanke-fallback]` 弹出「插件停用(已保留原标签) / 删除」，保护 `data-fanke-orig`。
    - 移动端 / 窄屏 `visualViewport` 快捷栏：监听 `window.visualViewport`（`resize`/`scroll`）动态避让软键盘，提供 `B / I / U / S / 引用 / 无序列表 / 有序列表 / 链接 / 清除格式`；全部按钮绑定 `@pointerdown.prevent` + `@mousedown.prevent`，并通过 TinyMCE `selection.getBookmark(2, true)` / `moveToBookmark` 保持焦点与选区不丢失。
  - **验证**：`scripts/check-no-markdown.sh` 通过，核心编辑器 5 文件零插件硬编码分支，`npm run build`（`nuxt generate`）通过且 `.output/public/tinymce/plugins/quickbars/` 完整就位。
- **P4 收口清理与文档定稿（P0–P4 全部完成）**：
  - 全面迁移 `friend-links`、`social-card`、`code-highlighter`、`image-viewer`、`icp-compliance` 至纯 `window.FankeEditor.defineNode()`。
  - 移除 `useEditorRegistry.ts` 中 v1 `registerNode` 兼容垫片，以及 `RichTextEditor.vue` / `PostEditor.vue` 中旧 `wrapOverseas` 转发入口（统一走 `runWrapAction`）。
  - 补齐 `doc/plugins.md` 的 `contextActions` 文档与 `AGENTS.md` 上线前检查清单（含重打包插件 zip、静态发布 `quickbars`、新前后端上线后再跑 `0018_drop_content_md.sql`）。
- **文档与路线图**：同步更新 `AGENTS.md`、`doc/plugins.md`、`doc/changelog.md`（P1 `006ef94`、P2 `f24ee16`、P3 `420c836`、P4 `02ca251`）。
- **B师兄验收跟进修复**：修正 `AGENTS.md` 上线检查清单（补充 `SITE_URL` 检查，明确 `db.Migrate()` 启动自动执行需「停旧启新」而非滚动发布），将 `useEditorFloatingToolbar.ts` 纳入核心零硬编码清单；窄屏/触屏禁用 `quickbars_selection_toolbar` 避免与移动端快捷栏重叠；清理 `normalize_images.go` 残留 Markdown 注释。

### 扩展功能：`.docx` 文章导出（`wechat-mp-sync` v2.1）

- 在唯一图文导出插件 `extensions/wechat-mp-sync/`（「多平台图文推送」v2.0 → v2.1）中新增 **「导出 .docx」** 按钮（面向抖音创作者中心「发布文章 → 一键导入」等场景）。
- 新增 `backend/internal/app/hooks_docx_export.go`（注册非公开 Hook `docx_export.generate` 并在 `middleware.go` 配置限流 `30/min`）：直接基于纯 `content_html` 生成标准 OOXML `.docx` ZIP（`[Content_Types].xml`、`_rels/.rels`、`word/document.xml`、`word/styles.xml`、`word/media/*`），支持标题/对齐/颜色/加粗斜体/引用/列表/链接/表格/`<pre>`/`<fanke-code>`/`<fanke-img>`/`<social-card>`/`<fanke-friend-links>`，按 `strip_tags` 剥离 `<icp-overseas>`；支持嵌入 `data:` URI、本地 `/uploads/` 及经 `netutil.ValidateURL` + `netutil.SafeDialContext("")` 校验的安全 HTTP 图片。
- 新增 `TestDocxExportGenerateValidOOXML` 单测并通过。

### A师兄 (`gemini-4-carbon-high`) 验收跟进修复（全部 3 项高危阻塞 + 4 项中危 Bug + 清理与文档）

- **高危 1**：`extensions/friend-links/editor.ts` 将 `read` / `apply` 从 `panel.sections[0].fields[i]` 提升至顶层 `defineNode({...})`，修复双击/编辑友链墙无法读取与保存属性的问题。
- **高危 2**：`frontend-nuxt/composables/useEditorFloatingToolbar.ts` 改为按 `reg.tag` 独立注册 `addContextToolbar`（仅在存在 `read` 或 `custom` 编辑器时显示「编辑」），彻底杜绝 `contextActions` 跨插件串台；未在 setup 时注册的节点走通用兜底。
- **高危 3**：为全部 6 个已修改插件同步递增 `info.json` 的 `version` 与 `date`（`code-highlighter` `1.1.0`、`image-viewer` `1.8`、`icp-compliance` `2.1.0`、`friend-links` `1.1.0`、`social-card` `1.2.0`、`post-revisions` `1.1.0`）；在 `AGENTS.md` 上线前检查清单补充 `icp-compliance`（`EXCLUDED_PLUGINS`）手动升级路径与 `ensureExtensionJS` 不覆盖旧 `.js` 提醒。
- **中危修复与单测**：
  - `useEditorFloatingToolbar.ts`：执行 `mceLink` 时不再强制 `ed.focus?.()`，防止移动端链接弹窗失焦。
  - `handlers_backup.go`：`yamlQuote` 将 `--` 转义为 `\u002d\u002d`，防止标题/摘要/标签含 `-->` 时提前闭合 HTML 注释头（新增 `TestRenderPostBackupHTMLEscapesCommentClose`）。
  - `render.go`：`SetSiteHost` 对裸 `host:port`（含 IPv6 `[::1]:port`）剥离端口，避免误判同站链接（新增 `TestSetSiteHostBareHostPort`）。
  - `search_snippet.go`：移除残留 Markdown 正则，避免误伤 `posts_content_html`、`__init__`、`~/dir`（新增 `TestExtractSearchSnippetPreservesTechnicalSymbols`）。
- **清理与文档**：移除 `code-highlighter/editor.ts` 废弃的 `customEditor` 重复字段；`RichTextEditor.vue` 的 `codeModeToolbarItems` 改为按 `button.action` 分发 `insert` / `wrap`，临时高亮标记改为通用的 `fanke-transient-mark` / `data-fanke-mark-term`（`icp-compliance/editor.ts` 兼容新旧属性）；更新 `doc/hooks.md` 与 `doc/plugins.md`（清理过时 Markdown / `registerNode` 描述，补齐 `textarea` 字段类型）。

---

## 2026.12.20

### 修复窄屏卡片标题截断、封面发糊裁切与悬浮按钮压正文

- **qimo 主题窄屏卡片**（`themes/qimo/site.css`）：标题字号 19px→17px、行数上限 2→3，长标题完整显示不再省略号截断；封面比例 16/10→16/9，与多数封面原图一致，`object-fit` 裁切最少、封面文字不再被切边缘，封面高度也更克制。
- **封面选图尺寸按主题**（`frontend-nuxt/components/PostCard.vue`）：杂志主题（qimo/sujian）窄屏封面为整卡宽，此前 `sizes` 却按内置主题的 120px 左图给出，浏览器选中小档缩图整宽拉伸导致发糊；现按站点主题给出 92vw，内置/material 主题保持 120px 不多下载。
- **文章页悬浮按钮自动避让**（`frontend-nuxt/pages/posts/[slug].vue`）：向下滚动阅读时目录/回顶按钮组滑出屏幕右侧，不再压住正文行尾；向上滑或停下 700ms 后滑回。按钮 44px→40px、更贴右缘。

### 修复首页首屏闪屏（SEO 注入列表露脸、标题回退与返回首页骨架）

- **首屏关键 CSS 与主题/设置本地缓存**（`frontend-nuxt/nuxt.config.ts`、`composables/useThemeCss.ts`、`composables/useSettings.ts`、`composables/useTheme.ts`）：
  - 此前纯静态 SPA 在 JS 接管前会先把后端注入 `#__nuxt` 的 SEO 语义列表以无样式蓝链形式画出来，随后又因设置与站点主题接口未返回而闪默认标题 `fanke` 与内置主题；
  - 首屏脚本新增 `fanke-js` 标记，内联关键 CSS 对 JS 用户隐藏 `.seo-ssr` 并以同宽骨架块占位（无 JS 爬虫仍可读到 SEO 原文），Vue 挂载后占位自动消失；
  - 站点主题 CSS 与明暗两套 CSS 变量缓存至 `localStorage`（`fanke-theme-css-site`），首屏脚本在 body 解析前恢复主题与内联变量，明暗切换时同步变量，主题切回内置或拉取失败时清除缓存；主题 `<style>` 节点统一挪到 head 末尾，避免被 `entry.css` 同名令牌覆盖；
  - 公开设置缓存至 `localStorage`（`fanke-site-settings`）作首屏种子，站名/副标题/主题名在 API 返回前就位，`load()` 仍拉取最新值覆盖。
- **首页列表会话缓存与标题保留**（`frontend-nuxt/pages/index.vue`）：
  - 文章列表按页码与每页条数缓存于 `useState`，从文章页返回首页先展示上次列表、后台静默刷新，不再整屏骨架；首次访问无缓存时仍走骨架；
  - 设置未返回前保留后端注入的真实标题，不再回退成默认 `fanke`。

## 2026.12.19

### `social-card` 支持自定义域名/关键词图标映射（内置 PixPin 官方图标）

- **新增 `custom_icons` 映射能力**（`backend/internal/app/hooks_social.go`、`hooks_social_test.go`、`extensions/social-card/info.json`、`index.html`、`frontend-nuxt/composables/useSocialCard.ts`）：
  - 后端注册公开只读 Hook `social_card.icons`，合并默认映射（`pixpin.com` → `/uploads/2026/12/icon-pixpin.png`）与 `ext_data_social_card` 持久化配置；`link.unfurl` 在未抓到头像时自动按域名/子域名/关键词回填自定义图标；
  - 前台 `useSocialCard` 内置同名默认映射并在客户端异步同步 `social_card.icons`，当 `<social-card>` 未显式传 `avatar` 或外链头像加载失败时自动使用本地自定义图标（避免闪烁或回退通用地球图标）；
  - 插件详情页新增「自定义图标映射」编辑面板（`域名或关键词 = 图标 URL` 逐行配置并持久化保存）；
  - 从 PixPin 官网获取官方 `favicon.webp` 转换为本地 128×128 PNG `/uploads/2026/12/icon-pixpin.png`（不依赖外链防盗链）。

### 修复微信公众号同步插件列表排版错乱（空圆点/空序号与加粗标题换行）

- **修复 `renderWeChatHTML` 对 `<ul>` / `<ol>` / `<li>` 与表格的空白节点处理**（`backend/internal/app/hooks_wechat_mp.go`、`hooks_wechat_mp_test.go`）：
  - `<ul>` 与 `<ol>` 仅遍历 `<li>`/`<ul>`/`<ol>` 子元素，彻底忽略标签间的换行空白文本节点（此前微信草稿箱将 `\n` 误渲染为空圆点 `•` 与空序号 `1.` / `3.`），并补齐显式 `list-style-type`；
  - `<li>` 跳过空项并将连续行内节点统一包裹在单个 `<p style="margin:0;line-height:1.8;...">` 中（对齐微信公众平台原生 DOM），修复 `<strong>标题</strong>：正文` 被微信客户端拆成多行的问题；同时兼容宽松列表 `<p>` 与嵌套列表/块级元素，并清理表格容器标签间多余空白文本节点。

### 访问统计支持按需记录访客 IP 与离线归属地

- **`visit-analytics` 新增可配置开关与明细展示**（`backend/internal/repo/migrations/0016_visit_events_ip_geo.sql`、`backend/internal/app/hooks_analytics.go`、`hooks_analytics_test.go`、`extensions/visit-analytics/info.json`、`init.ts`、`index.html`、`app.ts`）：
  - 新增数据库迁移 `0016_visit_events_ip_geo.sql`，为 `visit_events` 安全追加可兼容旧行的 `client_ip` 与 `ip_region` 列（默认空字符串）；
  - 新增两个默认关闭的独立设置开关：**记录访客 IP 地址**（`record_ip`）与 **记录 IP 归属地**（`record_ip_geo`）；关闭 `record_ip` 时不持久化也不在报表返回明文 IP，仅信任 OpenResty 注入的 `X-Real-IP`；
  - IP 归属地复用内置 `isLANOrLocalIP` 与 `isMainlandChinaIP`（中国大陆 IPv4/IPv6 网段库）离线解析为 `中国大陆` / `海外` / `局域网`，零外部依赖、零网络延迟；
  - 管理端统计面板新增「IP 归属地分布」与「最近访问明细」卡片（随开关动态显示/隐藏），保存设置后自动刷新视图。

---

## 2026.12.18

### 缩图端点跳过不可解码格式（消除 WebP 302 重定向提示）

- **前后端统一仅对 `jpg` / `jpeg` / `png` 走 `/img` 缩图端点**（`backend/internal/media/thumb.go`、`thumb_test.go`、`backend/internal/app/handlers_img.go`、`frontend-nuxt/utils/thumb.ts`）：
  - `image-processing` 插件仅注册了 `image/jpeg` 与 `image/png` 解码器，此前 `.webp` 图片被 `thumbableExt` 与前端 `thumbUrl`/`thumbSrcset` 包成 `/img?src=...&w=...` 后，每次请求都会先回源解码失败再 `302` 跳回原图，既浪费回源延迟又在 Google Search Console 实时检查中触发图片「重定向错误」；
  - 现于前端 `isThumbable`、后端 `media.Thumbable` 与 `thumbFor` 三处同步收敛为仅对 `jpg`/`jpeg`/`png` 生成缩图地址，`.webp` / `.gif` / `.svg` 等格式直接输出原图 URL。

### SEO 抓取与海外分类标签修复

- **放行 `robots.txt` 对 `/api/v1/setup/status` 的只读抓取并隔离合规过滤版 `sitemap.xml` 缓存**（`backend/internal/app/handlers_sitemap.go`、`handlers_seo_test.go`、`frontend-nuxt/public/robots.txt`）：
  - 在 `Disallow: /api/v1/setup` 后追加 `Allow: /api/v1/setup/status`，按 RFC 9309 最长前缀匹配规则避免 Googlebot 等爬虫渲染器在首屏检查初始化状态时被 `robots.txt` 拦截；同步更新前端静态兜底 `robots.txt` 与单元测试；
  - `GET /sitemap.xml` 在命中 `icp-compliance` 隐藏规则过滤时改回 `Cache-Control: private, no-cache`，防止共享代理或 CDN 将境内过滤版 sitemap 误缓存给海外访客与爬虫。
- **修复海外及豁免访客请求 `GET /api/v1/terms` 返回空数组 `[]` 的 SQL `NULL` 缺陷**（`backend/internal/repo/terms.go`、`backend/internal/app/handlers_terms.go`）：
  - `ListTermsPublic` 在无隐藏文章时传入 `nil` 切片，`pgx` 编码为 `NULL::bigint[]`，导致 PostgreSQL `cardinality(NULL)` 为 `NULL` 而过滤掉全部公开文章（仅境内受限访客因存在隐藏文章 ID 可正常看到分类与标签，海外访客及搜索引擎爬虫打开 `/categories` 与 `/tags` 均为空）；改用 `COALESCE(cardinality($2::bigint[]), 0) = 0` 并在 handler 侧初始化空切片 `[]int64{}` 双重兜底。

### 外链跳转风险提示

- **新增后台「外链跳转风险提示（`link_guard`）」设置与前台拦截弹窗**（`backend/internal/app/handlers_settings.go`、`handlers_settings_test.go`、`handlers_backup.go`、`frontend-nuxt/types/index.ts`、`utils/linkGuard.ts`、`components/ExternalLinkGuard.vue`、`layouts/default.vue`、`pages/admin/settings.vue`）：
  - 后台设置支持总开关（默认关闭）、**宽松模式**开关以及**白名单/黑名单域名**列表（每行一个，支持逗号/空格分隔，精确匹配 `example.com` 与子域名通配 `*.example.com`，后端保存时校验 JSON 对象、提取粘贴链接主机名、转小写与 IDN Punycode、去重并限制每表上限 500 条）；同时加入 `PublicSettings` 公开白名单与全站导出备份安全键列表；
  - 后台保存公开站点配置后自动刷新前端 `useSettings` 缓存，且在白名单/黑名单出现重叠域名时提示黑名单优先；
  - 前台公开布局通过 `ExternalLinkGuard` 在文档捕获阶段拦截普通左键外链点击（后台 `/admin` 不拦截；当前站点自身域名、页内 `#` 锚点及非 `http(s)` 链接自动放行；黑名单优先于白名单），弹窗突出显示实际主机名（含 `@` 凭据片段提醒）、完整 URL、一键复制、取消与继续访问（新标签沿用 `target` 并附加 `noopener noreferrer`），支持浅色/暗色主题、`Esc` 关闭与路由切换自动关闭；
  - 开启**宽松模式**后，普通非白名单外链弹窗提供「本浏览器不再提醒」勾选框（写入 `localStorage`），勾选并确认后后续普通外链直接跳转；后台关闭宽松模式后隐藏该选项并忽略访客已存偏好；**黑名单域名始终使用高风险警示弹窗，不受不再提醒影响**。

### 社交信息卡头像防盗链与兜底图标

- **修复酷安等平台信息卡头像因跨站 `Referer` 触发防盗链无法显示的问题**（`frontend-nuxt/composables/useSocialCard.ts`、`useEditorRegistry.ts`、`components/admin/RichTextEditor.vue`、`extensions/social-card/editor.ts`、`index.html`、`backend/internal/app/hooks_social.go`、`hooks_social_test.go`）：
  - 前台渲染器、富文本编辑器插件脚本与插件详情页预览统一为信息卡头像 `<img>` 补充 `referrerpolicy="no-referrer"` 与 `decoding="async"`，避免浏览器携带站点 `Referer` 触发 `avatar.coolapk.com` 返回 `567`；
  - 新增图片加载失败自动回落为对应平台 SVG 图标（酷安回落为绿色 `#11ab60` 酷安图标）：前台通过文档捕获阶段 `error` 监听与已失败节点扫描替换，富文本编辑器通过 `NodeRegistration.onImageError` 通用钩子在 iframe 内就地替换展示且不修改 `data-avatar` 属性或污染撤销栈，插件详情页预览同步支持平台强调色、圆角与失败回落图标；
  - 后端 `link.unfurl` 的酷安抓取补充 HTML 实体解码、JSON 转义斜杠兼容与 `http://` 升级；遇 `403`/`567` 或拦截页时自动改用桌面浏览器 UA 重试一次，并补充对应单元测试；
  - 针对酷安 EdgeOne WAF 拦截「空 `Referer` + 浏览器 `Accept: image/*`」直链及 Go 默认 `crypto/tls` 指纹的问题，`link.unfurl` 新增强防盗链头像自动转存（覆盖 `coolapk.com`、`hdslb.com`、`sinaimg.cn`、`qpic.cn`/`qlogo.cn`）：后端使用收敛后的现代 AEAD 密码套件与显式椭圆曲线配置（保留 TLS 1.3 协商与 `safeProbeDial` SSRF 校验），携带对应源站 `Referer` 与桌面浏览器 UA 拉取并校验位图头（上限 2 MiB），按 SHA256 去重后写入默认 S3 桶或本地媒体库；拉取/解码失败时记录日志，若酷安头像转存失败则清空 `avatar` 交由前端直接渲染酷安图标。

---

## 2026.12.17

### 标签计数、搜索片段高亮与数据清理

- **修复标签/分类空列表与计数偏差**（`backend/internal/repo/terms.go`、`backend/internal/app/handlers_terms.go`、`router.go`、`frontend-nuxt/components/TermCloud.vue`、`TermPostList.vue`、`PostCard.vue`、`pages/posts/[slug].vue`）：
  - 公开接口 `GET /api/v1/terms` 拆分为 `ListTermsPublic`，仅统计已发布、公开、非独立页面且未被当前访客 `icp-compliance` 策略隐藏的文章，并过滤 0 篇空术语；管理端 `/api/v1/admin/terms` 保留全量；
  - 前端所有 `/tags/` 与 `/categories/` 链接统一使用 `encodeURIComponent(t.slug)`；线上数据库将历史迁移遗留的 11 条百分号编码 `terms.slug` 规范解码为 UTF-8 中文原文。
- **搜索命中正文段落高亮与就地展开更多**（`backend/internal/repo/posts.go`、`models.go`、`backend/internal/app/search_snippet.go`、`search_snippet_test.go`、`handlers_posts.go`、`frontend-nuxt/utils/highlight.ts`、`components/SearchPalette.vue`、`pages/search.vue`）：
  - 后端带 `q` 查询支持空格多词 AND 检索（覆盖标题、摘要、非密码保护正文及标签/分类名称），并返回纯文本上下文片段 `match_snippet`（境内受限访客先剥离 `<icp-overseas>`，密码保护文章绝不提取正文片段）；
  - 新增安全高亮工具 `highlightTerms`（原文切段再逐段 HTML 转义，避免实体字符被误替换），搜索浮层与 `/search` 结果页均改为 2 行高亮命中片段展示；
  - 搜索浮层底部「查看全部」改为就地 **「展开更多（剩余 N 条）」** 追加加载。
- **清理源码中多余的历史迁移注释**（`backend/internal/app/handlers_posts.go`、`frontend-nuxt/utils/fmt.ts`、`utils/codeHighlighter.ts`）。

### 构建与代码清理

- **修复 `release` CI `go vet` 失败与误报密钥占位符**（`backend/internal/netutil/ssrf.go`、`extensions/wechat-mp-sync/index.html`、`backend/internal/app/hooks_icp_test.go`、`hooks_analytics_test.go`）：
  - 移除 `ssrf.go` 中 `198.18.0.0/15` 分支多余的不可达 `return true`，恢复 `go vet ./...` 全量通过；
  - 将微信公众号同步插件 `AppID` 输入框占位文本由类似真实格式的示例串改为「`wx 开头，共 18 位`」，避免触发 GitHub Secret Scanning 误报；
  - 将单元测试中的示例 IP 统一替换为公共 DNS 与常规私网段。

### 合规提示与前台体验

- **新增前台合规豁免视角提示条**（`backend/internal/app/hooks_icp.go`、`hooks_icp_test.go`、`frontend-nuxt/components/IcpExemptBanner.vue`、`layouts/default.vue`）：
  - `icp.policy` 公开 Hook 仅在 `exempt: true` 时附带 `exempt_reason`（`admin` / `whitelist` / `lan`），普通及 `force_cn` 访客响应保持不变，不暴露内部规则标识；同步更新 `doc/hooks.md` 与 `doc/plugins.md` 并补充单元测试；
  - 前台公开布局顶栏下方新增可关闭的提示条（适配浅色/暗色模式与移动端，关闭状态仅在当前 SPA 会话生效），按豁免原因区分文案并说明普通访客不可见；管理员豁免或已登录时附带 `/admin/plugins/icp-compliance` 快捷入口。
- **修复合规策略与登录态并发续期竞态**（`frontend-nuxt/composables/useIcpPolicy.ts`、`useSiteBoot.ts`）：
  - `useIcpPolicy` 对齐 `usePublicApi`，检测到本地 `fanke_access` 过期时先共享 `auth.ensureAuth()` 续期并带 `cache: 'no-store'` 与请求序号防乱序，避免正文接口已拿到豁免内容而策略仍停留在未豁免状态；
  - 公开布局挂载与 `auth.token` 空/非空切换（登录/退出）时主动刷新合规策略，插件停用（403/404）时清空旧状态。

---

## 2026.12.16

### SEO 与收录修复

- **修复前端安装检查网络抖动误跳 `/setup` 导致爬虫抓取到「无法连接后端」**（`frontend-nuxt/composables/useSetup.ts`、`usePublicApi.ts`、`pages/setup.vue`）：
  - `useSetup.check()` 仅在 `/api/v1/setup/status` 明确返回未配置或异常状态时才引导至 `/setup`，网络超时或临时不可达（`null`）不再劫持正常公开页面；
  - `usePublicApi.getWithStatus()` 对 `GET` 请求的临时网络中断与 `502`/`503`/`504` 自动重试一次（300ms 退避），降低跨境 CDN 节点偶发丢包对首屏加载与 Googlebot 渲染的影响；
  - `/setup` 页面客户端补充 `<meta name="robots" content="noindex, nofollow">` 防御性标记。
- **动态生成 `robots.txt`**：新增 `GET/HEAD /robots.txt`（`backend/internal/app/handlers_sitemap.go`、`router.go`、`deploy/nginx.conf.template`），基于 `SITE_URL`（回落已校验 `Host` 且禁止缓存）动态输出 `Sitemap:` 声明，避免前端静态产物构建部署覆盖线上域名配置；同时补充 `HEAD /sitemap.xml`。
- **消除 SPA 软 404 与旧固定链接兼容**（`backend/internal/app/handlers_seo_html.go`、`hooks_webmaster.go`、`router.go`）：
  - 新增 `ServeSEORoot`（根路径单段地址：站长验证文件兜底 → 独立 `page` 完整 SEO HTML 注入 → 公开文章 `301` 跳转 `/posts/<slug>` → 真实 `404`）与 `ServeLegacyPostRedirect`（兼容 `/YYYY/<slug>`、`/YYYY/MM/<slug>`、`/YYYY/MM/DD/<slug>` 旧 WordPress 固定链接，命中公开文章则 `301` 跳转规范地址，否则返回 `404`）；
  - `/archives/`、`/posts/<slug>/` 与 `/posts/<page-slug>` 自动 `301` 规范化；旧版 `/?s=...` 搜索参数直接返回 `410 Gone`；
  - 所有 `>= 400` SEO HTML 响应与未匹配非 API 路径统一附加 `X-Robots-Tag: noindex, nofollow` 及 `<meta name="robots" content="noindex, nofollow">`，保留 `?preview=` 草稿预览链路（返回 `200` + `noindex`），并补充单元测试 `handlers_seo_test.go`。

### 后端与插件架构

- **新增声明式插件 HTML 标签白名单 (`sanitize_tags`)**（`backend/internal/app/extensions_sanitize_tags.go`、`backend/internal/render/render.go`、`handlers_extensions*.go`）：
  - 插件可在 `info.json` 的 `sanitize_tags` 字段声明自定义 HTML 标签与允许属性（校验带连字符的自定义元素名，拒绝 `on*`/`style`/`srcdoc` 等高危属性，默认允许无属性标签）；
  - 启动、安装与更新插件时自动同步至 `settings.tag_sanitize_rules` 并通过 `atomic.Pointer[bluemonday.Policy]` 热切换，后续新增带自定义标签的插件无需修改后端代码；
  - 为 `code-highlighter`（`<fanke-code>`）、`friend-links`（`<fanke-friend-links>`）、`icp-compliance`（`<icp-overseas>`）、`image-viewer`（`<fanke-img>`）、`social-card`（`<social-card>`）补齐声明，并修复无属性 `<icp-overseas>` 标签被 `bluemonday` 过滤的问题（补充单元测试）。
- **新增中国大陆 IPv6 离线归属判定**（`backend/internal/app/cn_ipv6_ranges.go`、`hooks_icp.go`）：内置 20 段中国大陆 IPv6 CIDR（排除阿里云/腾讯云海外段），使 `icp-compliance` 在双栈及纯 IPv6 回源环境下同样准确生效。

### 插件

- **优化 `wechat-mp-sync` 与 `seo-optimizer` 自定义标签兼容**（`backend/internal/app/hooks_wechat_mp.go`、`extensions/wechat-mp-sync/`、`extensions/seo-optimizer/app.ts`）：
  - 微信公众号同步新增可配置 `strip_tags` 过滤标签列表（默认 `["icp-overseas"]`，后台提供可视化编辑与已注册标签建议），兼容渲染 `<social-card>` / `<fanke-social-card>`，并补齐 `<fanke-img>` 的 `des` 图注回退读取；
  - `seo-optimizer` AI 提示词补齐保留全部 5 个官方插件自定义标签，避免优化改写时破坏组件结构。

---

## 2026.12.15

### 插件与编辑器

- **升级「备案域名合规优化」至 v2.0**（`extensions/icp-compliance/`、`backend/internal/app/hooks_icp.go`、`handlers_posts.go`、`handlers_seo_html.go`、`frontend-nuxt/components/admin/`）：
  - 富文本编辑器与 Vue 可视化搭建器均支持一键合规检测（词边界高亮标注，保存/切换源码时自动剥离）与 AI 改写建议；
  - 新增 `<icp-overseas>` 仅境外可见标签：境内受限访客在文章详情 API、列表摘要、`page_blocks` 与 Go SEO HTML 全链路服务端剔除包裹内容，境外/豁免访客无感直出，并在 TinyMCE 中注册为带虚线徽章的块级容器；
  - 修复 `ListPosts` 在 `Per > 100` 时静默截断导致的境内分页异常，统一在列表、归档 SEO、合规扫描与相邻文章过滤处按 100 分批分页。
- **优化 `image-viewer` 卡片圆角样式**（`extensions/image-viewer/site.css`）：统一带背景图注的图片卡片圆角视觉表现。

---

## 2026.12.13

### 站点设置与前台

- **新增页脚备案信息可选开关**（`frontend-nuxt/pages/admin/settings.vue`、`frontend-nuxt/components/AppFooter.vue`、`backend/internal/app/handlers_seo_html.go`）：
  - 在「站点信息 (`site`)」新增 `icp_enabled` 开关及 `icp_number`、`psb_number`、`psb_code` 可选字段；关闭时完全不渲染；
  - 开启后在全站页脚及原生 Go 首屏 SEO HTML (`ServeSEOHome` / `ServeSEOArchives`) 同步输出工信部 ICP 备案链接（`https://beian.miit.gov.cn/`）与可选公安联网备案链接（自动提取数字拼入 `https://beian.mps.gov.cn/#/query/webSearch?code=...`）。

### 插件

- **修复访问统计 SPA 切页标题滞后**（`backend/internal/app/hooks_analytics.go`）：根据 `/posts/<slug>` 从数据库权威解析并回填真实 `post_id` 与文章标题，避免前端切页 120ms 上报记录成首页标题。

- **新增「备案域名合规优化」插件**（`extensions/icp-compliance/` + `backend/internal/app/hooks_icp.go` + `cn_ip_data.go`）：
  - 内置 APNIC 聚合后的 4,744 段离线中国大陆 IPv4 区间，零外部 API 依赖、微秒级二分判定；
  - 新增 `icp.policy`（公开，240 次/分）与 `icp.manage`（管理员，60 次/分）Hook，并订阅 `beforeCommentCreate` 生命周期事件；
  - 支持对境内访客自动禁用评论（后端拦截 + 前台隐藏，可选同时隐藏历史评论）、隐藏 `post-interact` 赞赏卡片、隐藏顶部搜索入口，以及按文章 / 分类 / 标签全链路隐藏内容（覆盖文章列表、详情 404/451、相邻篇导航、首屏 SEO HTML 与 `sitemap.xml`）；
  - 提供备案审核一键严查模式、已登录管理员/内网/白名单豁免、强制模拟境内 IP 测试、任意 IP 归属测试器与已发布文章敏感词合规风险扫描器。
- **审查并统一全部既有插件 `info.json` 描述与作者字段**：统一 14 个第一方插件的 `author` 为 `電腦玩家Stan`，修正标点/缩进/换行，并优化 `social-card`、`image-focus`、`image-viewer`、`post-interact`、`wechat-mp-sync` 等插件的功能描述。

---

## 2026.12.12

### 插件

- **新增「代码高亮展示 (Enlighter 风格)」插件**（`extensions/code-highlighter/`）：
  - 类似 WordPress EnlighterJS，支持接管正文默认 `<pre><code>` 并提供 `<fanke-code>` 自定义标签（含禁用回落模板）；
  - 内置 9 套配色方案（`auto` 自适应、`enlighter`、`beyond`、`github-light`、`github-dark`、`dracula`、`monokai`、`one-dark`、`tokyo-night`），支持行号、重点行高亮（`highlight="2,5-7"`）、标题/文件名、自动换行、纯文本视图与一键复制；
  - 在富文本编辑器与 Vue 可视化搭建器中均内置 **自动检测代码语言** 与 **按语言规则格式化代码** 能力。
- **修复 `social-card` 编辑器节点**（`extensions/social-card/editor.ts`）：根节点添加 `contenteditable="false"`，`apply()` 写回属性后实时重建卡片内部视觉 DOM。
- **新增「微信公众号同步」插件**（`extensions/wechat-mp-sync/` + `backend/internal/app/hooks_wechat_mp.go`）：
  - 面向个人订阅号与服务号，支持通过官方 `draft/add` / `draft/update` 接口将博客文章一键推送至公众号草稿箱（并在首次发布公开文章时可选自动异步推送）；
  - 内置 Fanke → 微信内联排版转换器（青墨简约 / 暖纸书卷 / 极客深蓝 3 套主题），自动降级 `<fanke-code>`、`<fanke-img>`、`<fanke-social-card>` 并将外部链接汇总为文末「参考链接」脚注；
  - 自动将本地 `/uploads/` 或外链封面与正文图转存微信素材库（自动把 WebP 转码为 JPEG 并按 URL 哈希缓存，避免重复上传）；
  - 支持编辑器侧边栏实时预览与一键同步，同时支持配置微信 API 反代地址或 HTTP/SOCKS5 代理以解决家宽动态 IP 白名单限制（`AppSecret` 与代理凭据以 AES-256-GCM 加密存储）。

### 编辑器与后端

- **修复可视化编辑器插件样式缺失与修改无法落盘问题**（`RichTextEditor.vue` / `PostEditor.vue`）：
  - 自动将所有已启用插件的 `site.css` 同步注入 TinyMCE `iframe` 的 `<head>`，解决社交信息卡/代码块等插件在编辑器画布内无样式错乱问题；
  - 放宽 TinyMCE `extended_valid_elements` 与动态 `custom_elements`，防止序列化阶段吞掉 `data-fanke-node`、`data-*` 及 SVG 节点；
  - `applyNodeSettings` 包裹在 `undoManager.transact` 中并触发 `nodeChanged()`，保存前调用 `flush()` 强制同步落库；
  - 修复 `onPickerNode` 对所有插件盲目弹媒体库的问题：非媒体类插件直接弹出属性面板或专用代码块编辑器，并支持通用面板的 `textarea` 与 `fetchHook` 一键抓取。
- **借鉴 `cpmember` 优化富文本编辑器**（`RichTextEditor.vue`）：新增顶栏「可视化编辑 / HTML 源码」无缝切换、`toolbar_mode: wrap`、工具栏直出「代码块 / 源代码」按钮、`resolveRngBlock` 选区块解析与 `isEditorReady` 安全守卫。
- **后端白名单扩展**（`backend/internal/render/render.go`）：`bluemonday` 策略新增 `<fanke-code>` 标签及 `<pre>`/`<code>` 的 `data-lang`/`data-title`/`data-highlight`/`data-theme` 安全属性，并补充单元测试。

### 主题与前端

- **优化 `qimo` 主题宽屏布局与首页置顶标识**（`themes/qimo/site.css` / `frontend-nuxt/components/PostCard.vue`）：
  - 在宽屏断点（`>=1280px` / `>=1440px` / `>=1536px` / `>=1800px`）渐进放宽内容容器与文章阅读栏宽度，并在 `>=1440px` 下启用 6 轨三列首页文章网格，完整保留 1 个或 2 个末行缺位卡片的自适应补齐规则（竖屏与移动端样式完全不变）；
  - 为首页置顶文章新增醒目的 `置顶` 徽章与英雄卡片 `PINNED / 置顶推荐` 标识，并校准徽章文字垂直水平居中对齐。

### SEO 与搜索引擎收录

- **新增 Go 后端原生 SEO HTML 注入**（`backend/internal/app/handlers_seo_html.go` / `backend/internal/app/router.go`）：在不引入常驻 Node 进程的前提下，为首页 `/`、归档页 `/archives` 与文章页 `/posts/{slug}` 服务端注入真实 `<title>`、`<meta name="description">`、`canonical`、OpenGraph、`WebSite` / `BlogPosting` JSON-LD 及语义化正文内容；对不存在或未发布的文章返回真实 HTTP `404`。
- **修复 `robots.txt` 与 `sitemap.xml` 收录阻塞**（`frontend-nuxt/public/robots.txt` / `backend/internal/app/handlers_sitemap.go`）：放行公开内容接口 `/api/v1/`（保留后台与鉴权接口屏蔽），补充 `Sitemap` 声明，并将 `sitemap.xml` 中的中文文章 slug 统一按 RFC 3986 进行百分号编码。

---
## 2026.12.09

### 插件与站长工具

- **SEO 优化器升级至 1.7：新增一站式搜索引擎站长接入与编辑器功能独立开关**（`extensions/seo-optimizer/`）：
  - 新增「搜索引擎站长接入」模块：支持 **Google Search Console**（HTML 验证文件 `/google<hex>.html` + `<meta name="google-site-verification">`）、**必应站长工具**（一次填写同时生效 `/BingSiteAuth.xml` 与 `<meta name="msvalidate.01">`）、**Bing IndexNow**（一键随机生成 Key、自动生成 `/<key>.txt`、一键推送最近已发布公开文章，以及发文/更新自动异步推送）、复用核心 `/sitemap.xml` 的一键复制与连通自检；支持直接粘贴文件名、验证码、整段 `<meta>` 或 XML 自动解析。
  - 新增「文章编辑器功能开关」：为原有的本地 SEO 评分检查（`enable_local_check`）、AI 深度分析与改写（`enable_ai_analysis`）、AI 润色（`enable_ai_polish`）分别提供独立开关；关闭全部编辑器辅助功能不影响站长工具运行。
  - 修复 `extensions/seo-optimizer/app.ts` 选区润色分支的 `hasSel` 未定义变量问题。

### 后端

- **新增站长工具 Hook 与静态验证文件自动同步**（`backend/internal/app/hooks_webmaster.go`）：
  - 新增公开只读 Hook `webmaster.meta`（120 次/分，仅返回 Google / Bing 公开验证码，不暴露任何私有配置）与管理端 Hook `webmaster.manage`（30 次/分，负责配置校验保存、根目录验证文件同步及 IndexNow 推送）。
  - 保存站长配置时自动将验证文件原子写入 `WEB_ROOT`（严格校验白名单文件名并清理过期托管文件，绝不触碰 `index.html` 与 `robots.txt`），无需修改 Nginx 即可生效；启动、数据库热接入及本体在线升级（`replaceWebRoot`）后自动调用 `SyncWebmasterFiles` 恢复，同时在 `router.go` 提供 `/BingSiteAuth.xml` 与 `/{file}` 直出兜底。
  - 注册 `seo-optimizer` 的 `afterPostCreated` / `afterPostUpdated` 生命周期处理器，在启用自动推送且配置 `SITE_URL` 时后台异步向 IndexNow 推送公开文章 URL（不阻塞文章保存）。
  - 同步更新 `doc/hooks.md`、`doc/plugins.md` 与 `extensions/seo-optimizer/README.md`。

### 前端

- **前台按需注入站长验证 Meta**（`frontend-nuxt/composables/useSiteBoot.ts`）：当 `seo-optimizer` 启用时，一次性拉取公开 `webmaster.meta` 并注入 `<meta name="google-site-verification">` / `<meta name="msvalidate.01">`；若页面已存在用户自定义同名标签则自动跳过，避免冲突。

---

## 2026.11.25

### 前端与主题

- **新增「素笺 · Editorial」文章页主主题包**（`themes/sujian-editorial/{info.json,site.css}`）：
  - 东方纸墨杂志编辑风，支持宣纸暖白（`#f7f4ee` / `#fffdf9` + 黛青 `#2c5e50`）与沉墨夜读（`#141618` / `#1c1f23` + 浅松石青 `#6fb39c`）双色自动切换，含 Element Plus 变量桥接；
  - 精雕 `.post-full`（`max-width: 820px`）、`.prose` 正文排版节奏、毛玻璃顶栏、首页卡片渐变蒙版与 `640/768/1024` 响应式断点及 `prefers-reduced-motion` 无障碍支持，可在后台「外观」一键启用。
- **文章页阅读体验增强**（`frontend-nuxt/pages/posts/[slug].vue`）：
  - 新增顶部 2px 阅读进度条（`.reading-progress`）；
  - 新增桌面端宽屏（`>= 1280px`）右侧浮动目录（`.post-toc`），自动提取正文 `h2/h3`（>= 2 个时显示）并通过 `IntersectionObserver` 高亮当前章节；
  - 新增文末「上一篇 / 下一篇」邻篇导航卡（`.post-nav`），并监听 `route.params.slug` 变化以在同路由切换文章时自动刷新内容与状态。

### 后端

- **文章详情接口新增邻篇导航**（`GET /api/v1/posts/{slug}`）：
  - `repo` 新增 `PostNavItem` 与 `AdjacentPublicPosts`，按 `(COALESCE(published_at, created_at), id)` 严格仅在 `status = 'published' AND is_public = TRUE` 的公开文章中查询上一篇（`prev`）与下一篇（`next`）；
  - 公开文章响应新增 `prev`、`next` 字段（`{slug, title}` 或 `null`），未公开草稿预览不返回邻篇。

---

## 2026.11.17

### 插件

- **image-viewer 1.7：向核心登记 `<fanke-img>` 的回落模板**
  - `info.json` 新增 `fallback` 字段，声明插件停用/卸载/文件损坏时正文里 `<fanke-img>` 的渲染方式（`figure` + `img` + `figcaption`，占位符 `{{src}}` / `{{caption}}`）。
  - 此前插件一旦不在线，已发布文章里的 `<fanke-img>` 会退化成浏览器不认识的裸标签（既不显示图也不显示图注），编辑器里更是直接暴露原始标签文本。
  - 账本在**安装/更新插件时**登记，所以已装 1.6 的站点要升级到 1.7 才有回落（后台插件页会出现更新提示）。
- **image-viewer 1.6：修复可视化编辑器里直接改图注不入库**
  - 画布上 `figcaption` 的文字现在是图注的唯一权威来源。此前 `editor.ts` 的 `fromEditor` / `read` 优先读画布 `figure` 上的 `des` **属性**，而用户改的是 `figcaption` 的**文字**，保存时新文字被旧属性覆盖，写回数据库的仍是旧图注；取值顺序现已与文章页 `useImageViewer.ts` 对齐。
  - `render()` 改为始终输出 `figcaption`（`des_sty` 含 `hidden` 时用 `display:none`），且不再往画布 `figure` 写 `des`：清空图注会真的存成空、隐藏图注不再丢失、空图注也能直接点进去输入。
  - 顺带修复历史内容丢图注：图注写在 `des` 属性里的老文章，此前一进编辑器就被清空，保存后库里也没了。

### 后端

- **新增通用「标签回落账本」**（`backend/internal/app/extensions_fallback.go`）：核心不再为任何具体插件写死回落分支，插件在 `info.json` 声明 `fallback`（标签 → HTML 模板），安装/更新时由核心消毒后记进自己的 settings（键 `tag_fallbacks`）。
  - **卸载插件不删账本**：正文里已写入的标签是历史事实，必须永远能渲染。
  - 模板在安装时用哨兵 URL 占位后过 `render.SanitizeHTML`（script/事件属性/`javascript:` 直接被剔掉），`{{占位符}}` 不会被 URL 校验百分号编码毁掉；模板 ≤2KB，标签名须匹配 `^[a-z][a-z0-9-]{0,47}$`。
  - **标签所有权唯一**：别的插件已登记的标签再声明会被拒绝（400）；更新时先清掉本插件旧登记，新版本不再声明的标签自动移除；登记写库失败会回滚整个安装（删目录 + 删记录）。
  - `GET /api/v1/ext` 的 `enabled` 口径改为「已启用 + 已初始化 + **插件文件完好**」（详情页 `index.html` 必须在；声明了 `editor.register` 的必须有 `editor.js`/`editor.ts`），文件损坏的插件列进新增的 `unhealthy`，并随 `fallbacks` 一起下发给渲染端。这样插件文件被删/损坏也等同「不在线」，自动走回落，而不是让编辑器去加载一个 404 的脚本。
  - 覆盖上传安装与在线升级两条路径（`handlers_extensions.go` / `handlers_extensions_update.go`）。
- **多桶上传写库失败**：`media.storage` / `media_variants.storage` 的 CHECK 只允许 `'s3'`/`'local'`，而多桶上传写的是 `'s3:<桶ID>'`。在未手改过约束的库上插入会失败，并连带回删刚上传的对象与派生图。新增 `0010_media_storage_bucket.sql` 放宽为 `local | s3 | s3:%`。
- **删除 s3-storage 的保护失效**：`HasS3MediaReferences` 只匹配 `storage='s3'`，多桶记录全被漏掉，导致仍有媒体引用时也能把插件删掉。
- **热接入数据库后 AI 接口一直 500**：`attachDB` 没有重建 `ai.Client`，它仍持有启动时的 nil DB；引导/找回模式下配置完数据库后，`ai.chat` 与后台 AI 接口会 nil 解引用 panic，直到重启进程才恢复。
- **插件升级后编辑器仍跑旧代码**：插件静态文件一律发 `Cache-Control: public, max-age=3600`，而插件详情页 `index.html` 是 `no-store`。升级后一小时内浏览器直接复用缓存里的旧 `editor.js`，后台版本号已是新版、编辑器行为还是旧版（image-viewer 1.6 的图注修复装完仍「不落库」就是这个原因）。现在代码类文件（js/mjs/cjs/ts/css/html/json/map）改为 `no-cache`，靠 `Last-Modified` 回源校验，内容没变仍是 304；图片等二进制保留一小时缓存。
- `go test ./...` 不再因缺少 `extensions/s3-storage/server/bin/` 构建产物而整体失败：该用例改为跳过并打印构建命令。
- **管理页批量操作 API**（`backend/internal/app/handlers_bulk.go`）：`POST /admin/{posts,comments,users,extensions}/bulk`，统一 `{action, ids|slugs, …}` 入参、动作白名单、逐项容错返回 `{ok, failed[]}`，单次上限 500 项。
  - 纯 SQL 动作（发布/公开/置顶/评论状态）一条 `WHERE id = ANY($1)` 打完，不再逐条往返；带生命周期钩子的动作（删文章）仍逐条走，保住 `BeforePostDelete` 的否决权。
  - 批量删用户前先一次查清 `posts.author_id` / `comments.user_id` 引用（两者都是 `NO ACTION` 外键，直接删会 500），翻译成「仍有文章，请先转移作者」这类可读原因。
  - 批量置顶接着当前最大权重按勾选顺序往后排，与单条 `SetPostSticky` 的「排到队尾」语义一致。
  - 顺手把三处与单条接口重复的逻辑抽成共享实现（删文章、启用/停用插件、卸载插件），并用 `rejectedError` 区分「业务规则拒绝」（422/409）与「基础设施故障」（500）——此前钩子否决会被报成 500。
- **热路径缺索引**：新增 `0011_hot_path_indexes.sql`，补 `media(url)`、`media(key)`、`post_terms(term_id)`、`comments(status, created_at DESC)` 四个索引，分别对应媒体引用统计、媒体库对账、文章页分类标签、后台评论待审列表四条实际查询。
- **媒体库对账从作者组移到管理员组**：`/admin/media/sync/{scan,apply}` 能列整个桶、扫全表引用、删桶内对象，属于基础设施级操作；放在作者组时任何作者点一下就能触发一次全桶 `ListObjects` + 全表 `position()` 扫描。
- **作者可以改删任何人的文章（横向越权）**：路由分组只做了角色门槛，`requireRole("author")` 的实际语义是「admin 或 author 都放行」，归属从来没校验过——任何作者拿到别人的文章 id 就能改、删、发布、切公开、置顶。现在按「管理员管理所有文章，作者只能动自己的文章」落地：新增 `canEditPost` / `requireOwnPost`（`handlers_posts_authz.go`），接入全部写路径（`UpdatePost` / `DeletePost` / `PublishPost` / `SetPostPublic` / `SetPostSticky` / `SetStickyOrder` / `BulkPosts` / `GetPostAdmin`），非本人文章一律 403「只能操作自己的文章」。
  - 批量接口保持**逐项容错**：别人的 id 跳过并记进 `failed[]`，不整批拒绝；归属过滤在 `deletePostWithHooks` 之前完成（该函数被单条删除共用，自身不校验归属）。
  - 后台文章列表对作者按 `author_id` 收窄（`repo.PostQuery.AuthorID`，0 表示不过滤）。该字段只在 `ListPostsAdmin` 一处赋值，`parsePostQuery` 与 `renderPostList` 是公开列表共用的，因此 `GET /posts`、首页、分类、标签、搜索全部不受影响（已逐个调用点核对）。
  - 顺带修正：`publish` / `public` / `sticky` 单条接口对不存在的 id 从「静默 204」变成 404——归属校验必须先查库，查不到就不该报成功。
  - `CreatePost` 一直用 `currentUser(r).ID` 作作者、`UpdatePost` 一直沿用 `old.AuthorID`，所以「把文章挂到别人名下」或「改归属」从来做不到，这两处未改。
- **置顶排序能抹掉全站他人的置顶**：`SetStickyOrder` 的第一条 SQL 是 `UPDATE posts SET sticky=0 WHERE sticky>0 AND NOT (id = ANY($1))`——不分作者地把所有不在传入列表里的置顶取消掉。作者拿自己的 token 只提交自己的文章 id，能通过上面新加的归属校验（每个 id 确实都是他的），然后把管理员和其他作者的置顶全部抹掉。UI 上点不出来，API 直接可达。
  - `posts.sticky` 是**全站共用的整数序号**（公开列表按它排序），「未包含者一律取消置顶」的语义天然是全局的，所以把重排全站置顶顺序认定为站点级操作：`PUT /admin/posts-sticky` 移入管理员组。作者仍可通过 `POST /admin/posts/{id}/sticky` 置顶/取消置顶自己的文章（沿用「排到队尾」语义）。
  - `GET /admin/posts-sticky` 留在作者组但按归属收窄（`repo.ListStickyPosts(ctx, authorID)`，0 表示不过滤），作者面板只显示「我置顶的文章」。
  - 前端：非管理员隐藏「保存顺序」按钮与 ⠿ 拖拽把手，`li` 的 `draggable` 绑定为 `'false'`（枚举属性，浏览器不发起 dragstart），`dragstart`/`dragover` 处理器再兜底一层；标题与空态文案按角色区分，并说明顺序由管理员统一安排。
- **媒体删除/转移与分类标签删改收归管理员**：媒体是**全站共享池**（`media` 表没有归属列，任何作者上传的图都能被别人引用进正文），所以删除或转移到 S3 会直接破坏他人文章的配图，不是「动自己的东西」。按此把 `DELETE /admin/media/{id}`、`POST /admin/media/batch-delete`、`POST /admin/media/batch-transfer-s3` 移入管理员组；上传、列表、批量打包下载留在作者组（这三者都不改动他人数据）。
  - 分类标签同理：`PUT /admin/terms/{id}`、`DELETE /admin/terms/{id}` 移入管理员组——改名/删除会连带改掉所有引用它的文章的分类展示。`POST /admin/terms` 留在作者组，作者写文章时仍能新建分类/标签。
  - 前端媒体库对非管理员隐藏破坏性入口：批量条里的「删除」「转移到 S3」、卡片上的「删除」按钮、「同步 S3」按钮（复用同一个 `isAdmin`，不重复请求 `me`）。「下载」与「取消选择」不受限。
- **对账接口的 N+1 查询**：`SyncScan` 此前对每个孤儿对象/悬空记录各发一次引用统计（5000 个对象就是 5000 条 SQL），改为 `unnest` 批量一次查完；错误也不再被 `refs, _ :=` 静默吞掉。批量口径只用于**展示**，`SyncApply` 删除前仍逐条用原始单条查询复核，统计出错不可能变成误删。
- **每次图片请求都读库解密 S3 配置**：`thumbSource` / `mediaStorage` 是热路径，而 `repo.S3Settings` 每次都要读库并对每个桶做一次 AES-GCM 解密。新增 `App.s3Settings` 快照缓存，挂在 `publicCache` 的换代号上——配置一改自动失效，不需要单独的失效路径。
- **改 S3 配置后最长 30 秒不生效**：`PutS3Config` 既不清 `publicCache` 也不清 `s3Stores`，新桶配置要等公开缓存自然过期才被看见。
- **缩图并发合并会无限期挂住请求**：`singleflight` 的等待没有带 `ctx`，领头那个若卡在 `image.process` 子进程上，同 key 的后续请求全都放不掉（客户端早断开了也照样挂着）。
- **`ip_hash` 用固定盐等于把算法公开**：拖库之后可以离线把整个 IPv4 空间跑一遍反查评论者真实 IP。改用站点自己的 `JWT_SECRET` 做 HMAC；`ip_hash` 没有任何读取方（模型上是 `json:"-"`），换算法不影响功能，只是历史值对不上新值。
- **`sitemap.xml` 的域名来自请求头**：Host 可被伪造，会往站点地图里写进别人的域名（缓存投毒）。新增 `SITE_URL` 配置，优先用它，没有才回落 Host。
- **更新下载的 curl 通道会跟随未校验的重定向**：`curl -fsSL` 的 `-L` 无条件跟 3xx，而 `validProbeURL` 只校验了最初那个地址——一条外部 https 地址就能把请求引到内网或云元数据（SSRF）。改成不带 `-L` 手动逐跳，每跳都过 `validProbeURL`，跳数上限与已加固的 Go 探测路径一致（4 跳）。curl 通道本身保留：国内服务器直连 GitHub 常超时，它存在的意义就是能复用系统代理。
  - 顺带修掉一个 Windows 专属故障：Windows 版 curl 的 `-w` 输出是 CRLF，`Atoi("302\r")` 得 0，更新下载会被判成「返回 0」而全线失败。
- **插件包超限报的是 400**：`maxExtPackage` 超限现在回 413（`Request Entity Too Large`），前端能据此区分「包太大」和「参数错了」。
- **回落账本登记存在读-改-写竞态**：两个插件同时安装会互相覆盖 `tag_fallbacks`。新增 `repo.MutateSettingLocked`（确保行存在 → `FOR UPDATE` 行锁 → 读 → 改 → 写，单事务），并在动文件系统之前先校验声明，校验不过不落盘。

### 前端 / 文档

- **插件标签自动回落**（`utils/tagFallback.ts` + `composables/useTagFallbacks.ts`）：按后端下发的账本渲染，核心里没有针对具体插件的分支。
  - 文章页：`iv.transform(fb.render(content_html))`——插件在线时仍走 image-viewer 的完整渲染（`des_sty` 令牌合并 + 插件默认配置），不在线时按账本模板出图与图注；新增 `.fanke-fallback` 中性排版，任何插件的回落结果都不会撑破正文。
  - 后台编辑器：不在线插件的标签包成信封 `<div class="fanke-fallback-box" contenteditable="false" data-fanke-fallback data-fanke-orig="原样落库标签">模板视觉</div>`，保存时拆信原样还原，停用期间编辑正文不丢标签。信封整体锁定是刻意的：里面的视觉只是替身，改它写不回落库标签，与其悄悄丢编辑不如锁住（暖色虚线框 + 悬停提示），插件恢复后自动解锁。
  - 右键「编辑 HTML」与「工具 → 源代码」照旧只展示/接收落库形态，因此插件停用期间仍能手改标签本身。
- **三处 `/ext` 请求合并成一处**：`useExtensions`、`useEditorRegistry`、`useTagFallbacks` 此前各自 `fetch('/ext')`，现在统一由 `useExtensions.refreshPublic()` 一次拉齐 `enabled` / `editors` / `fallbacks`（带 in-flight 去重），后两者只读共享状态。
- **四个管理页支持批量选中与批量操作**（文章、评论、用户、插件）：此前这些列表只能一条一条点，删 100 条垃圾评论要点 100 次。
  - 文章：发布 / 设为公开 / 取消公开 / 置顶 / 取消置顶 / 删除；置顶后重新拉一次权重列表，取消置顶只作用于真的在置顶的项。
  - 评论：通过 / 待审 / 垃圾 / 删除，用卡片上的复选框多选，切标签页与翻页都会清空选择（避免把看不见的项一起提交）。
  - 用户：批量删除，当前登录用户那一行不可勾选。
  - 插件：批量启用/停用、批量卸载；选中项含 s3-storage 时沿用单条操作的「启用可信程序」二次确认，卸载确认文案会说明回落账本仍在（卸载后正文里的插件标签按安装时登记的模板继续渲染，不会丢内容）。
  - 搜索、切状态、翻页都清空选择，批量完成后只刷新受影响的局部数据。
- **核心不再为具体插件写死回落分支**：`useTagFallbacks` 里那张 `CORE_RENDERERS = { 'image-viewer': true }` 硬编码表换成 `useCoreTagRenderers()` 认领表——谁渲染某个落库标签，就由谁在 setup 期 `claim(tag)`（`useImageViewer` 认领 `fanke-img`）。以后任何插件的核心集成代码自己认领即可，不需要回头改回落逻辑。用 `useState` 而不是模块级变量：prerender 时模块状态会跨路由残留。
- **媒体库「同步 S3」入口只对管理员显示**：接口已移入管理员组，作者点进去只会吃一个 403。
- 后台首页「立即升级」按钮此前与「检查更新」共用 `Refresh` 图标，改为 `Top`（升级=往上走，检查更新=转圈），三个按钮图标不再撞车。
- **HTML 编辑界面回到落库标签形态**：右键「编辑 HTML」的代码块与「工具 → 源代码」此前直接暴露画布内部的 `<figure data-fanke-node=…><img><figcaption>` 包装，手写/改 HTML 又长又难读。现在两个界面都只展示与接收 `<img …>` / `<fanke-img …>说明</fanke-img>`，应用时再转回画布形态；「源代码」改由自绘对话框提供（去掉 TinyMCE code 插件），与内联编辑同一口径。开关语义不变：未勾选「替换默认 img 标签」时手打 `<img>` 保持原生、`<fanke-img>` 走插件，勾选后文章页两者都按插件渲染。
- 删除随旧编辑器预览一起失效的死代码：`useImageViewer.setTagSrc`、`transform` 的 `loose` 参数与 `.iv-editing` 样式。
- 删除未使用的 `marked` 依赖与 `usePublicApi.themeTokens`（旧主题的 `tokens.css` 由后端在 `site.css`/`admin.css` 接口内部回落，前端从未调用）。
- README 更正编辑器与主题格式的描述：编辑器是 TinyMCE 可视化 + 右键改单块 HTML（Markdown 只是导入历史内容的后端回落），主题当前格式是 `site.css` / `admin.css`。
- `doc/plugins.md` 新增「标签回落账本（`fallback`）」一节：触发条件（禁用/卸载/文件损坏）、占位符语法与取值顺序、消毒与所有权规则、文章页与编辑器两个渲染面的差异；并补 image-viewer 1.7 登记的实际模板与「回落态不生效的定制项」。顺手修好该文档里一处被写坏的 ```` ```js ```` 代码围栏。
- `doc/plugins.md` 补 Go 子进程插件的 `info.json` 字段（`protocol_version` / `trusted_process` / `entrypoint` / `capabilities` / `dependencies`）及其固定取值与构建命令；明确区分扩展包与历史遗留的内联 CSS/JS 片段系统（后者有接口无后台页面）；更新 image-viewer 的前端集成点描述。

### 运维

- **`deploy/nginx.conf.template` 补齐三处实际会踩的配置**（已部署的站点需手动同步，模板改动不会自动生效）：
  - **文本产物此前完全没压缩**：模板里没有 `gzip on`，`/api/` 的 JSON 与 JS/CSS 全部原样下发。补 5 级 gzip；`gzip_proxied any` 是必需的，nginx 默认不压缩反代响应，少了它 `/api/` 的 JSON 还是不会被压。
  - **大视频上传在 nginx 就被 413 掉**：`client_max_body_size` 只有 server 级的 `100m`，而后端 `maxUploadRequest` 是 1GiB + 1MiB。`location /api/` 单独放宽到 `1100m`，静态资源仍是 100m（那里不涉及上传）。
  - **发版后浏览器一直拿旧 `index.html`**：`location /` 此前没有任何 `Cache-Control`，SPA 外壳与预渲染 HTML 会被缓存，引用的还是旧哈希产物。改为 `no-cache`（「用前先问」，不是「不缓存」）；`try_files` 回落 `/index.html` 是内部跳转，会重新匹配到本 location，所以覆盖得到。
  - 顺带补：nginx 的 `add_header` 继承是**全有或全无**——`/_nuxt/` 一旦有自己的 `add_header`，server 级那三条安全头就一条都不继承，两个 location 都得重写一遍。
- **新增 `SITE_URL` 环境变量**：`sitemap.xml` 优先用它，不再从请求头取 Host（可被伪造）。不配则维持原行为。

---

## 2026.11.14

### 插件

- **编辑器能力注册机制**
  - 新增 `window.FankeEditor.registerNode()`：插件通过 `editor.ts` 注册标签、画布渲染、属性面板 schema、读写逻辑。
  - 核心编辑器不再硬编码 `fanke-img` / `des_pos` / `des_sty`；未装插件时插入菜单只有「普通 <img>」，多插件各注册各的 tag。
  - `/api/v1/ext` 增加 `editors` 列表（存在 `editor.ts`/`editor.js` 的启用插件），编辑器启动时按需注入 `editor.js`。
  - 属性面板改为按 schema 通用渲染，`color` 字段自动使用取色器。
  - image-viewer 的渲染与面板逻辑移入 `extensions/image-viewer/editor.ts`。
- **插件脚本 TypeScript 化**
  - 5 个内置插件（image-focus / image-processing / image-viewer / s3-storage / seo-optimizer）的内联脚本抽成 `app.ts`，`init.js` 改名为 `init.ts`；`index.html` 改为引用 `./app.js`。
  - 后端新增 esbuild 转译：上传包里的 `.ts` 在安装时编译为同名 `.js`（`.ts` 源码保留），`index.html` 中的 `.ts` 引用自动改写为 `.js`；编译失败返回 422 并带 `文件:行:列`。
  - 运行时兜底：只有 `.ts` 没有 `.js` 时，请求 `.js` 现场编译并落盘，老插件无需重装。
  - 约定：插件脚本保持单文件、无 `import`（只做类型擦除，不做打包）。

### 后端

- **鉴权与越权**
  - 未公开文章（草稿）不再凭 `X-Fanke-Internal` 自定义头放行：该头任何客户端都能伪造。现在要求请求携带有效 Bearer（公开读接口加 `optionalBearer`），且草稿预览响应改为 `no-store`，不进入浏览器/CDN 公共缓存。
  - `/admin/settings` 读写移到管理员组：设置项含可执行页脚 HTML、导航与主题，作者角色不得修改，避免越权注入脚本。
  - `JWT_SECRET` 缺失时不再导致登录/鉴权接口 nil panic：启动时生成临时密钥并告警。
- **SSRF**
  - `http.check_url` 拒绝回环/私网/链路本地/CGNAT/组播/保留网段，域名在建立连接时解析校验真实 IP（防 DNS 重绑定），重定向逐跳校验，并不走环境代理。
  - 插件「检查更新」的 `update_url` 改用同一探测客户端，防止把插件元数据指向内网。
- **上传与文件**
  - `.7z` 解包补上与 zip 一致的限制（≤200 文件、单文件 ≤2MB、总量 ≤20MB），并拒绝符号链接/非普通文件，避免软链目标被复制进公开的扩展目录。
  - 媒体 MIME 由扩展名决定，客户端声明的 `Content-Type` 仅在同类时采纳，防止 `.txt` 以 `text/html` 同源返回。
  - 插件 page/asset 路由校验 slug 格式；批量媒体操作与同步修复增加单次数量上限；批量打包下载放宽写超时。
- **敏感字段落库加密**
  - 新增 `internal/secret`：AES-256-GCM，密钥由 `RECOVERY_KEY` 经 SHA-256 派生；密文前缀 `enc:v1:`。
  - `ai_connections.api_key`、`settings.s3_buckets`（access/secret/session token）写入时自动加密、读取时自动解密；启动时把历史明文就地加密（幂等）。
  - **注意**：`RECOVERY_KEY` 一旦变更，历史密文将无法解密（读取会退回原值）。换密钥前需先导出再重录。
- **`/img` 缩图宽度限定档位**
  - 请求宽度向上吸附到固定档位（120/160/240/320/480/640/740/960/1080/1280/1600/1920/2560），避免任意宽度把缓存目录撑爆。
- **外链图代抓 SSRF 修复**
  - 重定向目标同样校验主机白名单，白名单域名 302 到内网地址会被拒绝。
- **限流来源判定**
  - `ipHash` 只信任 OpenResty 写入的 `X-Real-IP`，移除 `chimw.RealIP`，避免伪造 `X-Forwarded-For` 绕过限流。
- **浏览量累加**
  - 异步更新改用独立 context（3s），请求结束不再中断 UPDATE。
- **公开读接口缓存**
  - `/api/v1/posts`、`/posts/{slug}`、`/comments`、`/terms`、`/settings`、`/themes`、`/plugins`、`/ext` 下发 `Cache-Control: public, max-age=30, stale-while-revalidate=120` 并输出 ETag，命中 `If-None-Match` 返回 304。
- **`/sitemap.xml`**
  - 由后端按库中已发布文章实时生成（含 lastmod），OpenResty 已反代。
- **可观测性**
  - 新增访问日志（method/path/status/耗时/IP，静态图 2xx 略过）；`/healthz` 增加 2s 数据库探活，异常返回 503。
- **安全头**
  - API/图片响应增加 CSP（`default-src 'none'` 等）。
- **性能**
  - 鉴权中间件的 `pwd_changed_at` 查询加 30 秒内存缓存，改密/重置时主动失效。
  - AI 调用增加 120 秒整体超时，避免失败转移串行重试无限拖长。
  - 评论父级校验改为单条 `EXISTS` 查询。

### 数据库

- 迁移文件名去重：`0008_ai_connections.sql` → `0008a_ai_connections.sql`，`0008_s3_storage.sql` → `0008b_s3_storage.sql`（`schema_migrations` 已同步更新）。
- 删除历史备份表 `posts_bak_20261031`、`posts_html_bak_20261102`、`posts_html_bak_fanke_20261102`、`post_terms_bak_20261019`、`terms_bak_20261019`（删除前已 dump 到服务器 `/root/fanke-bak-tables-*.sql.gz`）。

### 前端

- `usePublicApi` 支持区分 404 与网络错误；请求改用浏览器缓存（后端已下发短缓存）。
- 公开读接口在已登录时附带 `Authorization`，用于草稿预览；移除已失效的「站内跳转」标记（`X-Fanke-Internal` + `plugins/internal-nav.client.ts`）。
- 文章页/首页补充 OG 与 Twitter Card 标签。
- 新增兜底路由 `pages/[...slug].vue`，未知路径展示 404 页（静态托管下状态码仍为 200，需 SSR 或边缘规则才能返回真 404）。

### 运维

- `fanke-api.service` 增加 `MemoryMax=512M`、`CPUQuota=200%`、`ProtectHome`、`PrivateDevices`、`RestrictAddressFamilies` 等加固项。

---

## 2026.10.31

### 前端

- **image-viewer 默认样式不生效（修复）**
  - 前台读取插件配置时，公开 hook `store.get_batch` 实际返回 `{"ok":true,"data":{"items":{…}}}`，旧代码按平铺的 `items` 解析，取到的默认 `des_sty` 永远为空：未自定义的图片没有任何默认样式，自定义了 `des_sty` 的图片也只剩标签里那几个 token。现改为读取 `data.items`（同时兼容旧的平铺结构）。
  - `des_sty` 与默认配置改为按 token 合并：标签写了哪些 token 就覆盖哪些，没写的（如 `fs`、`b`）继续沿用插件默认值。
- **页脚脚本定时器泄漏（修复）**
  - 页脚自定义脚本（如站点运行时长）内的 `setInterval` 在离开前台页面后仍在运行，`document.getElementById('site-uptime')` 已被卸载，控制台会周期性报 `Cannot set properties of null`。
  - 页脚脚本执行期间临时接管 `setInterval` / `setTimeout` 记录定时器 ID，页脚内容更新或组件卸载时统一清理，不再影响后台等页面。

### 插件

- `image-viewer` 升级到 **1.4**：修复默认配置读取与 `des_sty` 合并逻辑；插件详情页补充 1.4 更新记录，并说明「标签 token 覆盖默认值、未写的沿用默认」。

---

## 2026.10.29

### 后端

- **AI 连接器分组管理**
  - 新增 `POST /api/v1/admin/ai-connections/group-create`：新建空分组，名称写入 `settings.ai_groups`。
  - 新增 `POST /api/v1/admin/ai-connections/group-delete`：删除分组，`action=delete` 连同组内模型一起删除；`action=move` 把模型迁移到 `target` 分组，模型、密钥与权重全部保留。
  - 删除/重命名分组后自动修正 `settings.ai_selection`：迁移时改指目标分组；连带删除时改指剩余分组（没有剩余分组则清空）。
  - 分组列表 = 库中实际分组 ∪ `settings.ai_groups` 中的空分组。
- **写请求并发去重**
  - 新增中间件 `dedupeWrites`：管理端 `POST/PUT/PATCH/DELETE` 按「用户 ID + 方法 + 路径」判断，同一请求未完成前重复到达直接返回 `409「请求正在处理,请勿重复提交」`。
  - 只做后端兜底；前端原有的全屏忙碌遮罩保持不变。
- **AI 凭据复用与脱敏**
  - 所有 AI 连接相关响应（列表 / 详情 / 新建 / 更新 / 批量）中的 `api_key` 与 `api_url` 在服务端读取时即脱敏：密钥只保留末 4 位，URL 的 userinfo 与 `key/token/secret/password` 类查询参数被遮住，明文密钥不再返回浏览器。
  - 向已有分组添加模型时可只提交分组名与模型列表：后端复用该分组最近一条连接的 Provider / API 地址 / 密钥（新增 `GroupCredentials`），`POST /admin/ai-models` 同样支持只传 `group` 查询模型列表。
  - 编辑连接时密钥留空表示不修改，避免把脱敏串写回数据库。
- **AI 负载均衡失败转移**
  - 同组多连接不再只挑一条：按权重不放回抽样得到尝试顺序，逐个调用，任一成功即返回；只有全部失败才报错，错误里带上每条连接的分组/模型与上游原因。
  - 整体超时或调用方取消时立即停止，不再继续尝试后续模型。
- **插件通知能力 `notify.send`**
  - 新增 hook：插件申请后可通过 `Fanke.callHook('notify.send', {...})` 让宿主显示通知。
  - `scope=global` 右上角通知（ElNotification）、`inline` 插件区域内提示（宿主渲染可关闭的 el-alert）、`modal` 弹出框（ElMessageBox）。
  - 后端只做参数校验与默认值补全，渲染由编辑器面板与插件详情页的桥接完成。
- **hook 调用限流**
  - 所有 hook 按「插件 + hook」每分钟限流，超限返回 `429` 并带 `Retry-After: 60`；`ai.chat` 20 次/分钟、`store.import` 12、`http.check_url` 30 等，未单独配置默认 60。
  - 管理端与公开通道共用同一个桶，防止用公开接口绕过限制。
- 默认设置 `theme` 的内置主题名由 `material` 改为 `element-plus`。

### 前端

- **全局统一 Element Plus 风格**
  - 后台侧栏图标由 emoji/字符改为 `@element-plus/icons-vue` 组件（仪表盘、文章、媒体、评论、插件、AI 连接器、用户、设置）。
  - 原生 `button` / `checkbox` / `table` 改为 `el-button` / `el-checkbox` / `el-table`（用户管理、文章列表、媒体库、编辑器浮动按钮、主题切换、移动端菜单按钮）。
  - 原生 `confirm()` / `prompt()` 全部替换为 `ElMessageBox.confirm` / `ElMessageBox.prompt`（媒体库、用户、文章、评论、插件、AI 连接）。
  - `ElMessageBox` 消息文本支持换行（`pre-line`），多行警告保持可读。
  - 插件注册的编辑器面板按钮去掉 `size="small"`，与工具栏其它按钮同尺寸。
- **仪表盘按角色分流**
  - 管理员：问候 + 统计 + 快捷入口。
  - 非管理员：只显示「个人资料」与「修改密码」卡片，且侧栏隐藏插件 / AI 连接器 / 用户 / 设置入口。
  - 个人资料与密码修改只在「用户管理」里由管理员操作。
- **分类 / 标签页**
  - 详情页顶部切换胶囊与总览页字号、内边距完全一致（15px / 6px 16px），点击切换不再改变文字大小。
  - 当前项高亮保留。
  - 详情页内切换标签/分类不再重挂载页面（路由 `meta.key` 固定），标题、胶囊与 header 原地更新，只有下方文章列表刷新；连点切换会丢弃过期响应，切换术语时保持滚动位置，仅在翻页时回到顶部。
- **搜索改为浮层**
  - 导航里的「搜索」不再跳页，点击后弹出悬浮搜索框；`Ctrl/⌘ + K` 可随时打开，`Esc` 关闭。
  - 输入关键字（220ms 防抖）后，下方展示相关性靠前的 6 篇文章卡片，命中词高亮，点击卡片直接进入文章。
  - 卡片左侧显示文章封面（无封面时占位图标），标题单行截断并保留完整 `title` 提示。
  - 交互优化：输入框改为圆角（999px），查询中显示旋转图标且保留上一次结果不闪烁；`↑/↓` 切换高亮项（鼠标悬停同步）、`↵` 打开当前项、`Esc` 关闭；底部显示快捷键提示与结果总数；打开时锁定页面滚动并自动全选关键词，关闭后保留上次关键词。
  - 回车打开第一篇结果；「查看全部 N 条结果」进入 `/search` 完整结果页，该页仅保留输入框与分页列表。
- **文章列表布局重做**
  - 「状态 / 缩略图 / 标题」合并为一列：左侧 64×40 封面（点击放大），右侧标题 + slug + 状态标签，单行截断不撑高。
  - 「公开 / 置顶」从挤在操作区的复选框改为独立列的表头带说明的开关；操作列改为右对齐的文字按钮（编辑 / 发布或查看 / 删除），尺寸与间距统一。
- **主题文案**
  - 设置页主题描述由 "Material Design" 改为「内置 Element Plus 主题」。
- **AI 连接器页**
  - 新增「新建分组」入口；分组卡片新增「添加模型 / 重命名 / 删除分组」。
  - 分组卡片显示已保存的 API 地址与脱敏密钥。
  - 批量添加模型时，若分组已有连接，默认复用已保存凭据（可切换为重新填写）；「获取模型列表」也走复用，不再需要重复输入密钥。
  - 删除分组弹窗二选一：一并删除组内模型，或迁移到已有分组。
  - 重命名由浏览器 `prompt` 改为 EP 对话框；「当前使用」的分组选择去掉随意输入（分组必须先存在）。

### 插件

- `image-viewer` 升级到 **1.3**：默认说明位置/样式改为渲染时套用插件配置，修改默认值后已发布文章自动生效；后端保存时只补 `</img>` 闭合，不再写死 `des_pos="middle bottom"`；历史自动写入的默认位置已清理（备份表 `posts_bak_20261031`）。
- `seo-optimizer` 升级到 **1.5**：AI 分析/润色失败时通过 `notify.send` 弹框列出每条连接的分组/模型与失败原因；申请通知能力。
- `seo-optimizer` 升级到 **1.4**：新增「AI 润色」——对编辑器选中段落生成 2 个候选，差异对比（绿新增/红删除）确认后替换选中内容，支持撤销；未选中时提示先选段落，单次上限 4000 字。
- 编辑器面板消息扩充：宿主推送内容时附带 `selection`（当前选中纯文本）；插件可用 `content_text` 替换选中内容、用 `fanke:editor:undo` 撤销（走 TinyMCE 历史栈）。
- `seo-optimizer` 升级到 **1.3**：点击「应用」后不再清空 AI 分析结果，可继续应用标题/摘要等多条建议；已应用项按钮变「撤销」，支持单条撤销与「全部撤销」；编辑器内容变化（含宿主回推）不再重置面板。
- 宿主 `fanke:editor:apply` 新增 `allow_empty` 标记，供插件撤销时回填空串；普通应用仍只接受非空值。
- 插件更新记录随 `info.json` 版本写入数据库 `extensions_data`，插件详情页可查。
- `seo-optimizer` **1.2**：修复编辑器面板入口不显示；AI 分析走通用 `ai.chat`；详情页新增更新记录。
- 所有插件均为前端页面 + 通用 hook，后端没有内置任何 SEO / 业务提示词逻辑。

---

## 插件更新记录索引

| 插件 | 版本 | 位置 |
| --- | --- | --- |
| SEO 优化器 `seo-optimizer` | 1.0 → 1.2 | 插件详情页「更新记录」 |
| 更好用的 `<img>` 标签 `image-viewer` | 1.0 → 1.2 | `doc/plugins.md` 第六节 7、8 小节 |
| 图片焦点选择器 `image-focus` | 1.0 | 插件详情页 |
| 图片处理 `image-processing` | 1.0 → 1.3 | 插件详情页 |
| S3 对象存储 `s3-storage` | 1.0 → 1.3 | 插件详情页 |
