package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"fanke/backend/internal/pluginrpc"
	"fanke/backend/internal/repo"
	"github.com/go-chi/chi/v5"
)

const (
	// 插件包可能内含编译好的 Go 子进程(如 s3-storage 约 9MB),故上限按二进制体积放宽;
	// 仍然限制文件数与解压总量,且符号链接/路径穿越一律拒绝。
	maxExtPackage = 30 << 20 // 上传包上限 30MB
	maxExtFile    = 12 << 20 // 单文件上限 12MB
	maxExtTotal   = 60 << 20 // 解压后总量上限 60MB
)

// extInfo 插件包 info.json 结构。request 字段声明所需 hook。
type extInfo struct {
	Name        string   `json:"name"`
	Slug        string   `json:"slug"` // 可选:显式指定 slug(中文名必须);缺省由 name 派生
	Author      string   `json:"author"`
	Version     string   `json:"version"`
	Date        string   `json:"date"`
	Request     []string `json:"request"`
	Description string   `json:"description"`
	URL         string   `json:"url"`
	UpdateURL   string   `json:"update_url"`
	Favico      string   `json:"favico"`
	// Fallback 声明本插件每个正文标签的回落模板(标签 → HTML),插件不在线时由核心按它渲染。
	Fallback map[string]string `json:"fallback"`
	// SanitizeTags 声明本插件在正文中使用的自定义 HTML 标签与安全属性白名单。
	SanitizeTags map[string]SanitizeTagDecl `json:"sanitize_tags"`
}

var extExplicitSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)

var extSlugRe = regexp.MustCompile(`[^a-z0-9-]+`)

// extSlug 由 name 派生安全 slug:小写、仅 a-z0-9-。
func extSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, " ", "-")
	s = extSlugRe.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "ext-" + strconv.FormatInt(time.Now().Unix(), 36)
	}
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}

// extDir 插件文件落盘目录(每个 slug 一个子目录)。
func (a *App) extDir(slug string) string {
	return filepath.Join(a.Cfg.ExtensionsDir, slug)
}

func (a *App) ensureExtRoot() error {
	return os.MkdirAll(a.Cfg.ExtensionsDir, 0o755)
}

// ---------- 上传/安装 ----------

type extFileEntry struct {
	Name string
	Data []byte
}

// readZip 读取 zip 包内全部文件(限大小/数量,防 zip 炸弹)。
func readZip(data []byte) ([]extFileEntry, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("zip 解析失败")
	}
	if len(zr.File) > 200 {
		return nil, errors.New("包内文件过多(>200)")
	}
	out := []extFileEntry{}
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("zip 内不允许符号链接")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > maxExtFile {
			return nil, fmt.Errorf("单文件过大: %s", f.Name)
		}
		total += int64(f.UncompressedSize64)
		if total > maxExtTotal {
			return nil, errors.New("解压后总体积超限")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, maxExtFile+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(b)) > maxExtFile {
			return nil, fmt.Errorf("单文件过大: %s", f.Name)
		}
		out = append(out, extFileEntry{Name: f.Name, Data: b})
	}
	return out, nil
}

// read7z 依赖系统 7z 二进制;不存在则报错引导改用 zip。
func read7z(data []byte) ([]extFileEntry, error) {
	bin, err := exec.LookPath("7z")
	if err != nil {
		if bin, err = exec.LookPath("7za"); err != nil {
			if bin, err = exec.LookPath("7zr"); err != nil {
				return nil, errors.New("服务器未安装 7z 工具,请改用 .zip 格式上传")
			}
		}
	}
	tmp, err := os.MkdirTemp("", "ext7z-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, "pkg.7z")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		return nil, err
	}
	dst := filepath.Join(tmp, "x")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "x", "-y", "-o"+dst, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("7z 解压失败: %s", strings.TrimSpace(string(out)))
	}
	out := []extFileEntry{}
	var total int64
	err = filepath.Walk(dst, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		// 7z 可以解出符号链接/设备文件:直接拒绝,避免把软链目标(如 /etc/passwd)当普通文件读进扩展目录。
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("7z 包内不允许符号链接")
		}
		if !info.Mode().IsRegular() {
			return errors.New("7z 包内含非普通文件")
		}
		if len(out) >= 200 {
			return errors.New("包内文件过多(>200)")
		}
		rel, _ := filepath.Rel(dst, p)
		if info.Size() > maxExtFile {
			return fmt.Errorf("单文件过大: %s", filepath.ToSlash(rel))
		}
		total += info.Size()
		if total > maxExtTotal {
			return errors.New("解压后总体积超限")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, extFileEntry{Name: filepath.ToSlash(rel), Data: b})
		return nil
	})
	return out, err
}

// safeJoin 防 zip-slip:拒绝 .. 与绝对路径,限制在 root 内。
func safeJoin(root, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(name, "/") || strings.Contains(name, "\x00") {
		return "", errors.New("非法路径")
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("非法路径")
	}
	full := filepath.Join(root, filepath.FromSlash(clean))
	rootAbs, _ := filepath.Abs(root)
	fullAbs, _ := filepath.Abs(full)
	if fullAbs != rootAbs && !strings.HasPrefix(fullAbs, rootAbs+string(os.PathSeparator)) {
		return "", errors.New("非法路径")
	}
	return full, nil
}

func (a *App) UploadExtension(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxExtPackage); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid multipart")
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		a.fail(w, http.StatusBadRequest, "file required")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxExtPackage+1))
	if err != nil || len(data) > maxExtPackage {
		a.fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("包体过大(>%dMB)", maxExtPackage>>20))
		return
	}
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	var files []extFileEntry
	switch ext {
	case ".zip":
		files, err = readZip(data)
	case ".7z":
		files, err = read7z(data)
	default:
		a.fail(w, http.StatusBadRequest, "仅支持 .zip 或 .7z")
		return
	}
	if err != nil {
		a.fail(w, http.StatusBadRequest, "解压失败: "+err.Error())
		return
	}

	// 拍平:兼容"包内多套一层目录"的情况——以包含 info.json 的最浅层为根。
	byName := map[string][]byte{}
	for _, fe := range files {
		byName[strings.ReplaceAll(fe.Name, "\\", "/")] = fe.Data
	}
	// TypeScript 支持:把包内 .ts 编译成同名 .js,并改写 index.html 的引用
	if err := compileExtensionSources(byName); err != nil {
		a.fail(w, http.StatusUnprocessableEntity, "TypeScript 编译失败: "+err.Error())
		return
	}
	root := ""
	for name := range byName {
		if path.Base(name) == "info.json" {
			dir := path.Dir(name)
			if dir == "." {
				dir = ""
			}
			if root == "" || len(dir) < len(root) {
				root = dir
			}
		}
	}
	infoRaw, ok := byName["info.json"]
	if !ok && root != "" {
		infoRaw, ok = byName[root+"/info.json"]
	}
	if !ok {
		a.fail(w, http.StatusBadRequest, "包内缺少 info.json")
		return
	}
	var info extInfo
	infoRaw = []byte(strings.TrimPrefix(string(infoRaw), "\xef\xbb\xbf")) // 容忍 UTF-8 BOM
	if err := json.Unmarshal(infoRaw, &info); err != nil {
		a.fail(w, http.StatusBadRequest, "info.json 不是合法 JSON")
		return
	}
	if strings.TrimSpace(info.Name) == "" || strings.TrimSpace(info.Author) == "" ||
		strings.TrimSpace(info.Version) == "" || strings.TrimSpace(info.Date) == "" {
		a.fail(w, http.StatusBadRequest, "info.json 缺少必填字段(name/author/version/date)")
		return
	}
	if info.Request == nil {
		info.Request = []string{}
	}
	// hook 校验:声明了不存在的 hook 即阻止安装
	if missing := ValidateHooks(info.Request); len(missing) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":         "插件声明的 hook 在当前后端不可用,已阻止安装",
			"missing_hooks": missing,
		})
		return
	}
	// 包内必须存在 index.html(详情页)与 init.js/init.ts(首次安装脚本,可为空文件)
	prefix := ""
	if root != "" {
		prefix = root + "/"
	}
	if _, ok := byName[prefix+"index.html"]; !ok {
		a.fail(w, http.StatusBadRequest, "包内缺少 index.html")
		return
	}
	hasInit := false
	for _, n := range []string{"init.js", "init.ts"} {
		if _, ok := byName[prefix+n]; ok {
			hasInit = true
			break
		}
	}
	if !hasInit {
		a.fail(w, http.StatusBadRequest, "包内缺少 init.js 或 init.ts")
		return
	}

	slug := extSlug(info.Name)
	if s := strings.TrimSpace(info.Slug); s != "" {
		if !extExplicitSlugRe.MatchString(s) {
			a.fail(w, http.StatusBadRequest, "info.json 的 slug 字段非法(仅允许 a-z0-9-,≤48 字符)")
			return
		}
		slug = s
	}
	if _, err := a.DB.ExtensionBySlug(r.Context(), slug); err == nil {
		a.fail(w, http.StatusConflict, "同名插件已存在,请先卸载旧版本")
		return
	}
	// 回落账本先校验后落库:模板非法或标签所有权冲突要在动文件系统之前拦掉。
	if err := validateTagFallbacks(r.Context(), a.DB, slug, info.Fallback); err != nil {
		a.fail(w, http.StatusBadRequest, "info.json 的 fallback 非法: "+err.Error())
		return
	}
	if err := validateSanitizeTags(r.Context(), a.DB, slug, info.SanitizeTags); err != nil {
		a.fail(w, http.StatusBadRequest, "info.json 的 sanitize_tags 非法: "+err.Error())
		return
	}

	if err := a.ensureExtRoot(); err != nil {
		a.failInternal(w, r, "prepare extensions dir", err)
		return
	}
	dir := a.extDir(slug)
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.failInternal(w, r, "create extension dir", err)
		return
	}
	for name, b := range byName {
		if prefix != "" {
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			name = strings.TrimPrefix(name, prefix)
		}
		dest, err := safeJoin(dir, name)
		if err != nil {
			continue // 丢弃可疑路径,不中断安装
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			continue
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(name, "server/bin/") && (strings.HasSuffix(name, "-server") || strings.HasSuffix(name, "-server.exe")) {
			mode = 0o755
		}
		if err := os.WriteFile(dest, b, mode); err != nil {
			a.failInternal(w, r, "write extension file", err)
			return
		}
	}
	if _, err := pluginrpc.LoadManifest(dir); err == nil {
		if err := pluginrpc.ValidateManifest(dir, slug, false); err != nil {
			_ = os.RemoveAll(dir)
			a.fail(w, http.StatusUnprocessableEntity, "server manifest invalid: "+err.Error())
			return
		}
	}

	id, err := a.DB.CreateExtension(r.Context(), repo.Extension{
		Slug: slug, Name: info.Name, Author: info.Author, Version: info.Version, Date: info.Date,
		Description: info.Description, URL: info.URL, UpdateURL: info.UpdateURL, Favico: info.Favico,
		Hooks: info.Request,
	})
	if err != nil {
		_ = os.RemoveAll(dir)
		a.failInternal(w, r, "create extension", err)
		return
	}
	if err := registerTagFallbacks(r.Context(), a.DB, slug, info.Version, info.Fallback); err != nil {
		_ = a.DB.DeleteExtension(r.Context(), id)
		_ = os.RemoveAll(dir)
		a.failInternal(w, r, "save tag fallbacks", err)
		return
	}
	if err := registerSanitizeTags(r.Context(), a.DB, slug, info.Version, info.SanitizeTags); err != nil {
		_ = a.DB.DeleteExtension(r.Context(), id)
		_ = os.RemoveAll(dir)
		a.failInternal(w, r, "save sanitize tags", err)
		return
	}
	a.applySanitizeTagsFromDB(r.Context())
	a.publicCache.clear()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "slug": slug, "initialized": false})
}

// ---------- 列表/详情 ----------

func (a *App) ListExtensions(w http.ResponseWriter, r *http.Request) {
	items, err := a.DB.ListExtensions(r.Context())
	if err != nil {
		a.failInternal(w, r, "list extensions", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "hooks": HookNames()})
}

func (a *App) GetExtension(w http.ResponseWriter, r *http.Request) {
	e, err := a.DB.ExtensionBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "插件不存在")
		return
	}
	if err != nil {
		a.failInternal(w, r, "get extension", err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (a *App) SetExtensionEnabled(w http.ResponseWriter, r *http.Request) {
	e, err := a.DB.ExtensionBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "插件不存在")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "bad payload")
		return
	}
	if err := a.setExtensionEnabled(r.Context(), e, req.Enabled); err != nil {
		var rejected rejectedError
		if errors.As(err, &rejected) {
			a.fail(w, http.StatusConflict, rejected.Error())
			return
		}
		a.failInternal(w, r, "set extension enabled", err)
		return
	}
	a.publicCache.clear()
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) MarkExtensionInitialized(w http.ResponseWriter, r *http.Request) {
	e, err := a.DB.ExtensionBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "插件不存在")
		return
	}
	if err := pluginrpc.ValidateManifest(a.extDir(e.Slug), e.Slug, false); err != nil {
		a.fail(w, http.StatusConflict, "插件服务端 manifest 无效: "+err.Error())
		return
	}
	if err := a.DB.SetExtensionInitialized(r.Context(), e.ID); err != nil {
		a.failInternal(w, r, "mark initialized", err)
		return
	}
	a.publicCache.clear()
	invalidateICPCache()
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) DeleteExtension(w http.ResponseWriter, r *http.Request) {
	e, err := a.DB.ExtensionBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "插件不存在")
		return
	}
	if err := a.uninstallExtension(r.Context(), e); err != nil {
		var rejected rejectedError
		if errors.As(err, &rejected) {
			a.fail(w, http.StatusConflict, rejected.Error())
			return
		}
		a.failInternal(w, r, "delete extension", err)
		return
	}
	a.publicCache.clear()
	w.WriteHeader(http.StatusNoContent)
}

// ---------- 检查更新 ----------

func (a *App) CheckExtensionUpdate(w http.ResponseWriter, r *http.Request) {
	e, err := a.DB.ExtensionBySlug(r.Context(), chi.URLParam(r, "slug"))
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "插件不存在")
		return
	}
	if e.UpdateURL == "" {
		a.fail(w, http.StatusBadRequest, "该插件未配置 update_url")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	// 配置了自定义更新渠道时,统一走全局清单(plugins.<slug>);否则用插件自己的 update_url。
	var data []byte
	if strings.TrimSpace(a.Cfg.UpdateManifestURL) != "" {
		m, err := a.fetchManifest(ctx)
		if err != nil {
			a.fail(w, http.StatusBadGateway, "检查更新失败: "+err.Error())
			return
		}
		entry, ok := m.Plugins[e.Slug]
		if !ok {
			a.fail(w, http.StatusNotFound, "更新清单中没有该插件")
			return
		}
		remote := repo.ExtUpdate{
			Version: entry.Version, DownloadURL: entry.DownloadURL, PageURL: entry.PageURL,
			Notes: entry.Notes, Date: entry.Date,
		}
		remote.HasUpdate = versionGreater(entry.Version, e.Version)
		writeJSON(w, http.StatusOK, remote)
		return
	}
	// 用探测客户端:update_url 来自插件元数据,必须拦内网/回环并校验重定向目标(防 SSRF)。
	data, err = fetchUpdateJSON(ctx, e.UpdateURL)
	if err != nil {
		a.fail(w, http.StatusBadGateway, "检查更新失败: "+err.Error())
		return
	}
	remote, err := decodeExtUpdate(e.Slug, data)
	if err != nil {
		a.fail(w, http.StatusBadGateway, err.Error())
		return
	}
	hasUpdate := versionGreater(remote.Version, e.Version)
	remote.HasUpdate = hasUpdate
	writeJSON(w, http.StatusOK, remote)
}

// decodeExtUpdate 兼容两种 update_url 响应格式:
//  1. 仓库共享清单 {"core": {...}, "plugins": {"<slug>": {...}}}(推荐,所有插件指向同一文件)
//  2. 旧扁平格式 {"version","download_url","date"}(单个插件独立托管)
func decodeExtUpdate(slug string, data []byte) (repo.ExtUpdate, error) {
	var m updateManifest
	if err := json.Unmarshal(data, &m); err == nil {
		if entry, ok := m.Plugins[slug]; ok {
			return repo.ExtUpdate{
				Version: entry.Version, DownloadURL: entry.DownloadURL,
				PageURL: entry.PageURL, Notes: entry.Notes, Date: entry.Date,
			}, nil
		}
		if m.Core.Version != "" || len(m.Plugins) > 0 {
			return repo.ExtUpdate{}, errors.New("更新清单中没有该插件")
		}
	}
	var flat struct {
		Version     string `json:"version"`
		DownloadURL string `json:"download_url"`
		PageURL     string `json:"page_url"`
		Notes       string `json:"notes"`
		Date        string `json:"date"`
	}
	if err := json.Unmarshal(data, &flat); err != nil || flat.Version == "" {
		return repo.ExtUpdate{}, errors.New("更新地址返回格式错误(期望 version 或 plugins 清单)")
	}
	return repo.ExtUpdate{
		Version: flat.Version, DownloadURL: flat.DownloadURL,
		PageURL: flat.PageURL, Notes: flat.Notes, Date: flat.Date,
	}, nil
}

// ---------- 插件静态资源(page/assets) ----------

// extBridgeScript 注入到插件 index.html 的桥接运行时:
//
//	Fanke.callHook(name, payload) → 由父页面代发鉴权请求并把结果回传;
//	Fanke.initDone() → 通知父页面 init.js 已执行完成;
//	Fanke.isInit → 当前是否处于首次安装初始化流程;
//	Fanke.slug → 插件 slug。
const extBridgeScript = `<script>(function(){
var target=(location.origin&&location.origin!=='null')?location.origin:'*';
let seq=0;const pending=new Map();
window.addEventListener('message',function(ev){
  if(ev.source!==parent)return;
  var d=ev.data;if(!d||d.type!=='fanke:hook:result')return;
  var p=pending.get(d.id);if(!p)return;pending.delete(d.id);
  if(d.ok)p.resolve(d.data);else p.reject(new Error(d.error||'hook 调用失败'));
});
function reportHeight(){
  if(!window.parent||window.parent===window)return;
  var h=Math.max(
    document.documentElement?document.documentElement.scrollHeight:0,
    document.body?document.body.scrollHeight:0
  );
  if(h>0)parent.postMessage({type:'fanke:resize',height:h},target);
}
window.addEventListener('DOMContentLoaded',reportHeight);
window.addEventListener('load',function(){
  reportHeight();
  if(typeof ResizeObserver!=='undefined'&&document.body){
    new ResizeObserver(reportHeight).observe(document.body);
  }
});
var q=new URLSearchParams(location.search);
var parts=location.pathname.split('/');
window.Fanke={
  slug:parts[parts.indexOf('ext')+1]||'',
  isInit:q.get('init')==='1',
  callHook:function(name,payload){return new Promise(function(resolve,reject){
    var id=++seq;pending.set(id,{resolve:resolve,reject:reject});
    parent.postMessage({type:'fanke:hook',id:id,hook:name,payload:payload},target);
  });},
  initDone:function(){parent.postMessage({type:'fanke:init-done'},target);},
  emit:function(type,detail){parent.postMessage({type:'fanke:emit',ev:type,detail:detail},target);}
};
})();</script>`

// injectBridge 把桥接脚本插到 <head> 之后;无 <head> 则前置。init=1 时追加 init.js。
func injectBridge(html []byte, isInit bool) []byte {
	s := string(html)
	// 幂等:以桥接脚本独有标记判断;不能查 "Fanke"(插件业务代码必然引用 Fanke.callHook)。
	if !strings.Contains(s, "fanke:hook:result") {
		if i := strings.Index(strings.ToLower(s), "<head>"); i >= 0 {
			s = s[:i+6] + extBridgeScript + s[i+6:]
		} else {
			s = extBridgeScript + s
		}
	}
	if isInit {
		lower := strings.ToLower(s)
		if i := strings.LastIndex(lower, "</body>"); i >= 0 {
			s = s[:i] + `<script src="assets/init.js"></script>` + s[i:]
		} else {
			s += `<script src="assets/init.js"></script>`
		}
	}
	return []byte(s)
}

// ServeExtensionPage 返回插件 index.html(公开访问;页面自身不敏感,敏感操作走 hook 桥)。
func (a *App) ServeExtensionPage(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !extExplicitSlugRe.MatchString(slug) {
		a.fail(w, http.StatusBadRequest, "非法插件标识")
		return
	}
	p := filepath.Join(a.extDir(slug), "index.html")
	data, err := os.ReadFile(p)
	if err != nil {
		a.fail(w, http.StatusNotFound, "插件页面不存在")
		return
	}
	data = injectBridge(data, r.URL.Query().Get("init") == "1")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// 允许同源 iframe 嵌入(覆盖全局 X-Frame-Options: DENY);CSP frame-ancestors 对现代浏览器生效。
	// 前端去除 allow-same-origin 后 iframe 为 opaque origin,'self' 不再匹配站点源,故追加显式 origin。
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	originSrc := "'self'"
	if origins := a.extensionPageOrigins(r); origins != "" {
		originSrc = "'self' " + origins
	}
	w.Header().Set("Content-Security-Policy", fmt.Sprintf(
		"default-src %s; script-src %s 'unsafe-inline'; style-src %s 'unsafe-inline'; img-src %s data: https: http:; connect-src %s; frame-ancestors 'self'",
		originSrc, originSrc, originSrc, originSrc, originSrc,
	))
	_, _ = w.Write(data)
}

// ServeExtensionAsset 提供包内其他静态文件(favico/css/js/图片等)。
func (a *App) ServeExtensionAsset(w http.ResponseWriter, r *http.Request) {
	a.serveExtensionFile(w, r, chi.URLParam(r, "*"))
}

// ServeExtensionRootFile 提供插件根目录下的单层文件。
// 插件 index.html 里写的是 ./app.js、./init.js 这类相对地址,页面地址是
// /ext/{slug}/page,不带斜杠时浏览器会把它们解析到 /ext/{slug}/ 下。
func (a *App) ServeExtensionRootFile(w http.ResponseWriter, r *http.Request) {
	a.serveExtensionFile(w, r, chi.URLParam(r, "file"))
}

func (a *App) serveExtensionFile(w http.ResponseWriter, r *http.Request, rest string) {
	slug := chi.URLParam(r, "slug")
	if !extExplicitSlugRe.MatchString(slug) {
		a.fail(w, http.StatusBadRequest, "非法插件标识")
		return
	}
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		a.fail(w, http.StatusNotFound, "资源不存在")
		return
	}
	p, err := safeJoin(a.extDir(slug), rest)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "非法路径")
		return
	}
	// 运行时兜底:只有 .ts 没有 .js 时现场编译(老插件升级后无需重装)
	if js, compiled := ensureExtensionJS(a.extDir(slug), rest); compiled {
		p = js
	}
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		a.fail(w, http.StatusNotFound, "资源不存在")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch strings.ToLower(filepath.Ext(p)) {
	case ".svg", ".html", ".htm":
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	// 插件更新后必须立刻生效:代码文件只允许带 Last-Modified 回源校验(no-cache → 304),
	// 否则浏览器会拿旧 editor.js 继续跑,后台看着已升级、编辑器行为却还是老版本。
	if isExtensionCodeFile(rest) {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	http.ServeFile(w, r, p)
}

func isExtensionCodeFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".js", ".mjs", ".cjs", ".ts", ".css", ".html", ".json", ".map":
		return true
	}
	return false
}

// ServeExtensionPageFile 让插件 index.html 里的相对 URL(init.js、style.css 等)可解析。
func (a *App) ServeExtensionPageFile(w http.ResponseWriter, r *http.Request) {
	a.ServeExtensionAsset(w, r)
}

// ---------- hook 调用 ----------

// InvokeExtensionHookAdmin 管理端调用(父页面 postMessage 桥转发到这里,带 Bearer)。
func (a *App) InvokeExtensionHookAdmin(w http.ResponseWriter, r *http.Request) {
	a.invokeExtensionHook(w, r, false)
}

// InvokeExtensionHookPublic 公开调用(仅 Public=true 的 hook,如 get_batch)。
func (a *App) InvokeExtensionHookPublic(w http.ResponseWriter, r *http.Request) {
	a.invokeExtensionHook(w, r, true)
}

func (a *App) invokeExtensionHook(w http.ResponseWriter, r *http.Request, isPublic bool) {
	slug := chi.URLParam(r, "slug")
	hookName := chi.URLParam(r, "hook")
	e, err := a.DB.ExtensionBySlug(r.Context(), slug)
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "插件不存在")
		return
	}
	// 启用状态只约束公开调用;管理端调用始终放行(详情页/初始化都依赖它)。
	if isPublic && !e.Enabled {
		a.fail(w, http.StatusConflict, "插件未启用")
		return
	}
	// 每个插件对每个 hook 的调用频率上限(按分钟计,管理端与公开通道共用同一个桶)
	if a.Limits != nil && a.Limits.Hook != nil && !a.Limits.Hook.allow(slug, hookName) {
		w.Header().Set("Retry-After", "60")
		a.fail(w, http.StatusTooManyRequests,
			fmt.Sprintf("hook 调用过于频繁: %s(每个插件上限 %d 次/分钟)", hookName, hookPerMinute(hookName)))
		return
	}
	var payload json.RawMessage
	if r.Body != nil {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if len(b) > 0 {
			payload = b
		}
	}
	if isPublic || hookName == "analytics.manage" || hookName == "icp.manage" {
		payload = a.injectAnalyticsHookContext(r, payload)
	}
	out, err := a.InvokeHook(r.Context(), e, hookName, payload, isPublic)
	if err != nil {
		a.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": out})
}

// ---------- 启用状态查询(前台用) ----------

// ListEnabledExtensions 公开:返回启用中的插件 slug 列表,以及声明了编辑器能力的插件。
// 编辑器能力必须在 info.json 的 request 中声明 editor.register,未声明的插件不会被后台编辑器加载。
// enabled 的口径是「启用 + 已初始化 + 文件完好」:文件损坏的插件对渲染端等同不在线,
// 前端据此自动走回落账本,而不是加载一个 404 的 editor.js 或等一个永远超时的 hook。
func (a *App) ListEnabledExtensions(w http.ResponseWriter, r *http.Request) {
	type publicFallback struct {
		Tag  string `json:"tag"`
		Slug string `json:"slug"`
		HTML string `json:"html"`
	}
	type publicExt struct {
		Enabled   []string         `json:"enabled"`
		Editors   []string         `json:"editors"`
		Styles    []string         `json:"styles"`
		Unhealthy []string         `json:"unhealthy"`
		Fallbacks []publicFallback `json:"fallbacks"`
	}
	out, err := cachedPublicJSON(r.Context(), &a.publicCache, cacheEnabledExtensions, func() (publicExt, error) {
		res := publicExt{Enabled: []string{}, Editors: []string{}, Styles: []string{}, Unhealthy: []string{}, Fallbacks: []publicFallback{}}
		items, err := a.DB.ListExtensions(r.Context())
		if err != nil {
			return res, err
		}
		for _, e := range items {
			if !e.Enabled || !e.Initialized {
				continue
			}
			if !a.extensionHealthy(e.Slug, e.Hooks) {
				res.Unhealthy = append(res.Unhealthy, e.Slug)
				continue
			}
			res.Enabled = append(res.Enabled, e.Slug)
			hasEditor, hasStyle := false, false
			for _, h := range e.Hooks {
				if h == EditorRegister && !hasEditor {
					res.Editors = append(res.Editors, e.Slug)
					hasEditor = true
				} else if h == SiteStyle && !hasStyle {
					res.Styles = append(res.Styles, e.Slug)
					hasStyle = true
				}
			}
		}
		ledger, err := loadTagFallbacks(r.Context(), a.DB)
		if err != nil {
			return res, err
		}
		for tag, rec := range ledger {
			res.Fallbacks = append(res.Fallbacks, publicFallback{Tag: tag, Slug: rec.Slug, HTML: rec.HTML})
		}
		sort.Strings(res.Enabled)
		sort.Strings(res.Editors)
		sort.Strings(res.Styles)
		sort.Strings(res.Unhealthy)
		sort.Slice(res.Fallbacks, func(i, j int) bool { return res.Fallbacks[i].Tag < res.Fallbacks[j].Tag })
		return res, nil
	})
	if err != nil {
		a.failInternal(w, r, "list extensions", err)
		return
	}
	writeJSONCached(w, r, http.StatusOK, out)
}
