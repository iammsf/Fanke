# Fanke CMS — AGENTS.md（项目架构与硬性不变量）

> 任何在本仓库工作的 AI / 开发者在修改代码前必须先阅读本文件、`README.md`、`doc/plugins.md`、`doc/hooks.md` 与 `doc/changelog.md`。

## 1. 已确认的架构决策（禁止擅自推翻）

- **编辑器引擎**：**保留并升级 TinyMCE 8**（`@tinymce/tinymce-vue` + `tinymce` 8.x）。**禁止迁移至 Tiptap v3**。
- **彻底告别 Markdown**：博客已决定永久放弃 Markdown。P2 已完成移除**全部** Markdown 痕迹（包括 `content_md`、`goldmark`、`html2md`、`.md` 导出与 `.md` 导入），并启用 CI 回归守卫 `scripts/check-no-markdown.sh`，正文以 HTML 为唯一真实来源（`editor_mode: 'richtext' | 'builder'`）。
- **Plugin Contract v2**：
  - 插件统一通过 `window.FankeEditor.defineNode(def)` 注册编辑器节点（v1 `registerNode` 兼容垫片与旧 `wrapOverseas` 转发入口已在 P4 移除）。
  - **核心零硬编码规则**：`RichTextEditor.vue`、`PostEditor.vue`、`useFankeEditorCore.ts`、`useEditorRegistry.ts`、`useEditorFloatingToolbar.ts` 禁止写死任何具体插件标签或弹窗判断（如 `fanke-code`、`fanke-img`、`icp-overseas`）。
    - 容器标签（如 `<icp-overseas>`）通过 `kind: 'container'`、`validChildren`、`editorStyles`、`toolbarButton`、`wrapAction` 在插件自己的 `editor.ts` 声明。
    - 媒体类节点（如 `<fanke-img>`）通过 `openEditor: 'media'` 或 `attrsFromMedia` 声明。
    - 自定义弹窗节点（如 `<fanke-code>`）通过 `openEditor: 'custom'` + `customEditorId` 声明。
    - 保留原始换行缩进的节点（如代码块）通过 `preserveWhitespace: true` 声明。
- **标签安全与回落单一事实源**：
  - `sanitize_tags` 以 **Go 后端**（`extensions/*/info.json` → `settings.tag_sanitize_rules` + `bluemonday` 热切换）为唯一权威来源，前端不得另起一套白名单。
  - 标签回落账本（`settings.tag_fallbacks`、`.fanke-fallback-box`、`data-fanke-orig`）必须永久保留，确保插件禁用/卸载/损坏时历史文章可正常渲染且编辑不丢标签。
- **对象存储默认目标与凭据保留不变量**：
  - `useMediaUpload()` 必须先等待 `contributions` 加载并默认选中 S3/R2 插件的 `is_default` 存储桶，禁止在未加载完成或用户未显式选择 `local` 时静默回退到本地磁盘；所有上传入口（含 `MediaLibrary.vue` `pick` 模式直传）均须遵守。
  - 后端 `preserveBucketCredentials` 与 `s3CredsFrom`（供 `storage.test`、`storage.listBuckets` 与 `PutS3Config` 复用）在表单留空/掩码时必须同时保留已保存的 `AccessKey`、`SecretKey`、`SessionToken`、`ForcePathStyle` 与 `Allowed`，禁止因部分字段未回显而报错或误将 `allowed` 降级为空。
- **仓库与环境隔离**：
  - 禁止在未获用户明确批准时执行 `git push`。
  - 禁止直接修改生产 `fanke` 数据库（任何变更前必须做只读 `pg_dump` + 快照校验）。
  - 禁止在 Fanke 任务中修改 `fanke-xc`（政企/信创独立分支仓库）。
  - 禁止覆盖或提交用户工作区预先存在的未提交修改 `frontend-nuxt/components/FocusImg.vue`（SHA-256 基准：`cb2afa50f77b2a739ee34c134317a4fecba11d36472fc72326193bb1569204bd`）。

## 2. 验证与文档门禁

- **禁止假静态 HTML 预览**：验证必须运行真实的构建、类型检查与单元测试（如 `npm run build`、`go build ./...`、`go vet ./...`、`go test ./...`）。
- **改后必更文档**：每次任务完成后同步更新本文件（若不变量变化）、`doc/plugins.md`、`doc/hooks.md`（若 hook 变更）与 `doc/changelog.md`。

## 3. P0–P4 路线图

- **P0（已完成 2026-12-24）**：生产 `fanke` 只读 `pg_dump` + 27 篇文章 JSON/HTML 快照基线备份（`27` 篇 / `23` 公开）。
- **P1（已提交 `006ef94`，2026-12-24）**：抽取 `useFankeEditorCore` 与 `CodeBlockDialog.vue`，落地 Plugin Contract v2（`defineNode` + v1 `registerNode` 兼容垫片），彻底移除核心中 `fanke-code` / `fanke-img` / `icp-overseas` 3 处硬编码泄漏。
- **P2（已提交 `f24ee16`，2026-12-24）**：彻底清除所有 Markdown 痕迹（移除 `goldmark`、`html2md.go`、`content_md` 及 `.md` 导出；确认无 `.md` 导入端点），新增迁移 `0018_drop_content_md.sql`（已在隔离库 `fanke_staging_p2` 验证零丢失并清理），修复站内链接误加 `rel="nofollow"`（`bluemonday.UGCPolicy().RequireNoFollowOnLinks(false)` + 仅外链附加 `rel="nofollow noopener"` 与 `target="_blank"`），新增 `scripts/check-no-markdown.sh` 并接入 `.github/workflows/release.yml`。
- **P3（已提交 `420c836`，2026-12-24）**：新增 `useEditorFloatingToolbar.ts`，自托管打包并启用 TinyMCE 8 `quickbars` 桌面选区浮动气泡工具栏（禁用 `quickbars_insert_toolbar` 与 `quickbars_image_toolbar`），注册动态插件节点与回落信封 `addContextToolbar`（Plugin Contract v2 新增可选 `contextActions`），并实现基于 `visualViewport` + `pointerdown.prevent` + selection bookmark 的移动端快捷格式栏。
- **P4（已完成 2026-12-24）**：全面迁移剩余插件（`friend-links` / `social-card` / `code-highlighter` / `image-viewer` / `icp-compliance`）至纯 `defineNode`，移除 `useEditorRegistry.ts` 中 v1 `registerNode` 垫片及 `RichTextEditor.vue` / `PostEditor.vue` 中旧 `wrapOverseas` 转发入口，补齐 `doc/plugins.md` `contextActions` 文档与上线前检查清单。

## 4. 生产部署前检查清单（Pre-Deploy Checklist）

1. 在部署窗口重新对生产 `FankePG` 执行只读 `pg_dump` 备份并校验 `pg_restore --list`（`0018_drop_content_md.sql` 删列不可逆，回滚依赖此备份）。
2. 确认生产环境已配置 `SITE_URL`（`render.SetSiteHost` 仅在启动时读取 `cfg.SiteURL` 一次，位于 `app.go:93`；若为空，站内绝对链接会被误判为外链并加 `nofollow`）。
3. 重新打包并更新现网 6 个涉及改动的插件 zip：`code-highlighter`（`1.1.0`）、`image-viewer`（`1.8`）、`icp-compliance`（`2.1.0`）、`friend-links`（`1.1.0`）、`social-card`（`1.2.0`）、`post-revisions`（`1.1.0`）；另若需 `.docx` 导出则同步更新 `wechat-mp-sync`（`2.1`）。
   - **重要：`icp-compliance` 手动升级路径**：该插件在 `.github/workflows/release.yml` 的 `EXCLUDED_PLUGINS` 中，不会随常规发布包自动覆盖。升级时须先在后台卸载旧版（**保留** `ext_data_icp_compliance` 数据表），再上传新版 zip 并重新初始化与启用；同时注意后端 `ensureExtensionJS` 不会覆盖磁盘上已存在的旧 `editor.js` / `app.js`，必须通过升级包替换或清理旧 `.js` 后触发重编。
   - **重要：手动替换插件文件必同步数据库**：若绕过后台上传直接覆盖磁盘上的插件目录，必须同步根据各插件 `info.json` 更新 `extensions_data` 表中的 `version`、`date`、`description` 与 `hooks`（即 `info.json` 的 `request` 数组），并实测调用新增 hook（否则后端 `InvokeHook` 会报错 `插件未声明该 hook`）。
4. 确认前端静态产物 `.output/public/tinymce/plugins/quickbars/` 随镜像/静态目录一同发布。
5. **停旧后端 → 启新后端**（禁止新旧并行滚动发布）：`db.Migrate()` 会在后端启动时自动执行 `0018_drop_content_md.sql`（`main.go:47`）；若旧后端仍在运行，查询 `content_md` 会报 500。启动新后端后发布新前端，并验证 `posts` 行数与搜索正常。
