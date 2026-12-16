package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"fanke/backend/internal/repo"
	"github.com/go-chi/chi/v5"
)

const (
	webmasterStoreKey = "webmaster"
	indexNowEndpoint  = "https://api.indexnow.org/indexnow"
	indexNowMaxURLs   = 100
)

var (
	reGoogleFile   = regexp.MustCompile(`^google[a-fA-F0-9]{8,64}\.html$`)
	reGoogleMeta   = regexp.MustCompile(`^[a-zA-Z0-9._-]{8,128}$`)
	reBingCode     = regexp.MustCompile(`^[a-fA-F0-9]{16,64}$`)
	reIndexNowKey  = regexp.MustCompile(`^[a-zA-Z0-9-]{8,128}$`)
	reMetaContent  = regexp.MustCompile(`(?i)content\s*=\s*["']([^"']+)["']`)
	reBingXMLUser  = regexp.MustCompile(`(?i)<user>\s*([^<\s]+)\s*</user>`)
	reGoogleFileIn = regexp.MustCompile(`(?i)(google[a-f0-9]{8,64}\.html)`)
)

type webmasterConfig struct {
	GoogleMeta      string   `json:"google_meta"`
	GoogleFile      string   `json:"google_file"`
	BingCode        string   `json:"bing_code"`
	IndexNowKey     string   `json:"indexnow_key"`
	IndexNowAuto    bool     `json:"indexnow_auto"`
	ManagedFiles    []string `json:"managed_files,omitempty"`
	LastPushAt      string   `json:"last_push_at,omitempty"`
	LastPushStatus  string   `json:"last_push_status,omitempty"`
	LastPushCount   int      `json:"last_push_count,omitempty"`
	LastPushMessage string   `json:"last_push_message,omitempty"`
}

var indexNowHTTPClient = &http.Client{
	Timeout: 12 * time.Second,
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         safeProbeDial,
		TLSHandshakeTimeout: 6 * time.Second,
		DisableKeepAlives:   true,
	},
}

func init() {
	RegisterHook(&Hook{
		Name:        "webmaster.meta",
		Description: "读取站长验证公开 Meta 令牌（仅返回 Google / Bing 公开验证码）",
		Public:      true,
		Fn:          hookWebmasterMeta,
	})
	RegisterHook(&Hook{
		Name:        "webmaster.manage",
		Description: "管理站长验证文件（GSC / Bing / IndexNow）同步与 IndexNow 主动推送",
		Public:      false,
		Fn:          hookWebmasterManage,
	})
	for _, event := range []string{AfterPostCreated, AfterPostUpdated} {
		RegisterLifecycleHandler("seo-optimizer", event, handleWebmasterPostLifecycle)
	}
}

// normalizeGoogleMeta 支持直接粘贴验证码或整段 <meta name="google-site-verification" content="...">。
func normalizeGoogleMeta(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if m := reMetaContent.FindStringSubmatch(s); len(m) == 2 {
		s = strings.TrimSpace(m[1])
	}
	if !reGoogleMeta.MatchString(s) {
		return "", errors.New("Google Meta 验证码格式无效（仅允许 8-128 位字母、数字、点、下划线或连字符）")
	}
	return s, nil
}

// normalizeGoogleFile 支持粘贴 googleXXXX.html 或 "google-site-verification: googleXXXX.html"。
func normalizeGoogleFile(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if m := reGoogleFileIn.FindStringSubmatch(s); len(m) == 2 {
		s = m[1]
	}
	s = strings.ToLower(strings.TrimPrefix(s, "/"))
	if !reGoogleFile.MatchString(s) {
		return "", errors.New("Google 验证文件名格式无效（应为 google<16进制字符>.html）")
	}
	return s, nil
}

// normalizeBingCode 支持直接粘贴验证码、<meta name="msvalidate.01" content="..."> 或 BingSiteAuth.xml 内容。
func normalizeBingCode(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if m := reBingXMLUser.FindStringSubmatch(s); len(m) == 2 {
		s = strings.TrimSpace(m[1])
	} else if m := reMetaContent.FindStringSubmatch(s); len(m) == 2 {
		s = strings.TrimSpace(m[1])
	}
	s = strings.ToUpper(s)
	if !reBingCode.MatchString(s) {
		return "", errors.New("必应验证码格式无效（应为 16-64 位十六进制字符）")
	}
	return s, nil
}

// normalizeIndexNowKey 校验 IndexNow Key（8-128 位字母、数字、连字符，禁止 robots 等保留名）。
func normalizeIndexNowKey(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSuffix(s, ".txt")
	if strings.EqualFold(s, "robots") || strings.EqualFold(s, "humans") || strings.EqualFold(s, "ads") {
		return "", errors.New("IndexNow Key 不能使用保留文件名")
	}
	if !reIndexNowKey.MatchString(s) {
		return "", errors.New("IndexNow Key 格式无效（仅允许 8-128 位字母、数字或连字符）")
	}
	return s, nil
}

func isAllowedManagedWebmasterFile(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return false
	}
	if name == "BingSiteAuth.xml" {
		return true
	}
	if reGoogleFile.MatchString(name) {
		return true
	}
	if strings.HasSuffix(name, ".txt") {
		base := strings.TrimSuffix(name, ".txt")
		if !strings.EqualFold(base, "robots") && !strings.EqualFold(base, "humans") && !strings.EqualFold(base, "ads") && reIndexNowKey.MatchString(base) {
			return true
		}
	}
	return false
}

func desiredWebmasterFiles(cfg webmasterConfig) map[string]string {
	files := map[string]string{}
	if cfg.GoogleFile != "" && reGoogleFile.MatchString(cfg.GoogleFile) {
		files[cfg.GoogleFile] = "google-site-verification: " + cfg.GoogleFile + "\n"
	}
	if cfg.BingCode != "" && reBingCode.MatchString(cfg.BingCode) {
		files["BingSiteAuth.xml"] = "<?xml version=\"1.0\"?>\n<users>\n\t<user>" + cfg.BingCode + "</user>\n</users>\n"
	}
	if cfg.IndexNowKey != "" && reIndexNowKey.MatchString(cfg.IndexNowKey) {
		files[cfg.IndexNowKey+".txt"] = cfg.IndexNowKey
	}
	return files
}

func syncWebmasterFilesToDir(webRoot string, cfg *webmasterConfig) error {
	if webRoot == "" {
		return errors.New("WEB_ROOT 未定位")
	}
	st, err := os.Stat(webRoot)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("前端静态目录不可用: %s", webRoot)
	}
	desired := desiredWebmasterFiles(*cfg)
	// 先清理不再需要的旧托管文件
	for _, oldName := range cfg.ManagedFiles {
		if !isAllowedManagedWebmasterFile(oldName) {
			continue
		}
		if _, keep := desired[oldName]; keep {
			continue
		}
		_ = os.Remove(filepath.Join(webRoot, oldName))
	}
	// 写入当前需要的文件（原子写临时文件再 rename）
	nextManaged := make([]string, 0, len(desired))
	for name, content := range desired {
		if !isAllowedManagedWebmasterFile(name) {
			continue
		}
		target := filepath.Join(webRoot, name)
		tmp := target + ".tmp"
		if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		nextManaged = append(nextManaged, name)
	}
	cfg.ManagedFiles = nextManaged
	return nil
}

func loadWebmasterConfig(ctx context.Context, a *App, ext *repo.Extension) webmasterConfig {
	var cfg webmasterConfig
	if a == nil || a.DB == nil || ext == nil {
		return cfg
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+storeTable(ext)+` WHERE k=$1`, webmasterStoreKey).Scan(&raw)
	if err != nil || len(raw) == 0 {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	return cfg
}

func saveWebmasterConfig(ctx context.Context, a *App, ext *repo.Extension, cfg webmasterConfig) error {
	if a == nil || a.DB == nil || ext == nil {
		return errors.New("数据库未就绪")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx,
		`INSERT INTO `+storeTable(ext)+`(k, v) VALUES($1, $2::jsonb)
		 ON CONFLICT(k) DO UPDATE SET v = EXCLUDED.v, updated_at = NOW()`,
		webmasterStoreKey, string(raw),
	)
	return err
}

func (a *App) resolveWebRootSafe() (string, error) {
	if a == nil || a.Cfg == nil {
		return "", errors.New("配置未就绪")
	}
	_, webRoot, err := a.updateTargets()
	return webRoot, err
}

func (a *App) configuredSiteBaseURL() string {
	if a == nil || a.Cfg == nil {
		return ""
	}
	raw := strings.TrimSpace(a.Cfg.SiteURL)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host, "/")
}

// SyncWebmasterFiles 在启动或本体升级后恢复已启用插件的站长验证文件到 WEB_ROOT。
func (a *App) SyncWebmasterFiles(ctx context.Context) {
	if a == nil || a.DB == nil {
		return
	}
	webRoot, err := a.resolveWebRootSafe()
	if err != nil {
		return
	}
	exts, err := a.DB.ListExtensions(ctx)
	if err != nil {
		return
	}
	for i := range exts {
		ext := exts[i]
		if !ext.Enabled || !ext.Initialized || !declares(ext, "webmaster.manage") {
			continue
		}
		cfg := loadWebmasterConfig(ctx, a, &ext)
		if len(desiredWebmasterFiles(cfg)) == 0 && len(cfg.ManagedFiles) == 0 {
			continue
		}
		if err := syncWebmasterFilesToDir(webRoot, &cfg); err != nil {
			log.Printf("webmaster sync (%s): %v", ext.Slug, err)
			continue
		}
		_ = saveWebmasterConfig(ctx, a, &ext, cfg)
	}
}

func hookWebmasterMeta(ctx context.Context, a *App, ext *repo.Extension, _ json.RawMessage) (any, error) {
	cfg := loadWebmasterConfig(ctx, a, ext)
	return map[string]any{
		"google_verification": cfg.GoogleMeta,
		"bing_verification":   cfg.BingCode,
	}, nil
}

func randomHexKey(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%032x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func pushIndexNowURLs(ctx context.Context, siteBase, key string, urlList []string) (int, string, error) {
	u, err := url.Parse(siteBase)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return 0, "", errors.New("站点域名无效，请先在服务端配置 SITE_URL 或通过正式域名访问后台")
	}
	if len(urlList) == 0 {
		return 0, "", errors.New("没有可推送的公开页面 URL")
	}
	if len(urlList) > indexNowMaxURLs {
		urlList = urlList[:indexNowMaxURLs]
	}
	payload := map[string]any{
		"host":        u.Host,
		"key":         key,
		"keyLocation": strings.TrimRight(siteBase, "/") + "/" + key + ".txt",
		"urlList":     urlList,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, indexNowEndpoint, bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "fanke-webmaster/1.0")
	resp, err := indexNowHTTPClient.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("连接 IndexNow 失败: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	msg := strings.TrimSpace(string(respBody))
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted {
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d（已受理 %d 条链接）", resp.StatusCode, len(urlList))
		}
		return resp.StatusCode, msg, nil
	}
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}
	return resp.StatusCode, msg, fmt.Errorf("IndexNow 返回 HTTP %d: %s", resp.StatusCode, msg)
}

func hookWebmasterManage(ctx context.Context, a *App, ext *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		Action       string   `json:"action"`
		GoogleMeta   string   `json:"google_meta"`
		GoogleFile   string   `json:"google_file"`
		BingCode     string   `json:"bing_code"`
		IndexNowKey  string   `json:"indexnow_key"`
		IndexNowAuto *bool    `json:"indexnow_auto"`
		SiteURL      string   `json:"site_url"`
		URLs         []string `json:"urls"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("请求参数格式错误")
		}
	}

	resolveSiteBase := func() string {
		if b := a.configuredSiteBaseURL(); b != "" {
			return b
		}
		raw := strings.TrimSpace(req.SiteURL)
		if raw != "" {
			if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") && validHostHeader(u.Host) {
				return strings.TrimRight(u.Scheme+"://"+u.Host, "/")
			}
		}
		return ""
	}

	buildStatus := func(cfg webmasterConfig, syncErr error) map[string]any {
		siteBase := resolveSiteBase()
		webRoot, wrErr := a.resolveWebRootSafe()
		fileExists := func(name string) bool {
			if wrErr != nil || name == "" {
				return false
			}
			st, err := os.Stat(filepath.Join(webRoot, name))
			return err == nil && !st.IsDir()
		}
		errMsg := ""
		if syncErr != nil {
			errMsg = syncErr.Error()
		} else if wrErr != nil {
			errMsg = wrErr.Error()
		}
		return map[string]any{
			"config": map[string]any{
				"google_meta":       cfg.GoogleMeta,
				"google_file":       cfg.GoogleFile,
				"bing_code":         cfg.BingCode,
				"indexnow_key":      cfg.IndexNowKey,
				"indexnow_auto":     cfg.IndexNowAuto,
				"last_push_at":      cfg.LastPushAt,
				"last_push_status":  cfg.LastPushStatus,
				"last_push_count":   cfg.LastPushCount,
				"last_push_message": cfg.LastPushMessage,
			},
			"site_url":            siteBase,
			"site_url_configured": a.configuredSiteBaseURL() != "",
			"sitemap_url":         siteBase + "/sitemap.xml",
			"web_root_synced":     syncErr == nil && wrErr == nil,
			"web_root_error":      errMsg,
			"files": map[string]any{
				"google_file_ready":   cfg.GoogleFile != "" && fileExists(cfg.GoogleFile),
				"bing_file_ready":     cfg.BingCode != "" && fileExists("BingSiteAuth.xml"),
				"indexnow_file_ready": cfg.IndexNowKey != "" && fileExists(cfg.IndexNowKey+".txt"),
			},
		}
	}

	switch strings.TrimSpace(req.Action) {
	case "", "status":
		cfg := loadWebmasterConfig(ctx, a, ext)
		return buildStatus(cfg, nil), nil

	case "generate_indexnow_key":
		return map[string]any{"key": randomHexKey(16)}, nil

	case "save":
		oldCfg := loadWebmasterConfig(ctx, a, ext)
		gMeta, err := normalizeGoogleMeta(req.GoogleMeta)
		if err != nil {
			return nil, err
		}
		gFile, err := normalizeGoogleFile(req.GoogleFile)
		if err != nil {
			return nil, err
		}
		bCode, err := normalizeBingCode(req.BingCode)
		if err != nil {
			return nil, err
		}
		inKey, err := normalizeIndexNowKey(req.IndexNowKey)
		if err != nil {
			return nil, err
		}
		next := oldCfg
		next.GoogleMeta = gMeta
		next.GoogleFile = gFile
		next.BingCode = bCode
		next.IndexNowKey = inKey
		if req.IndexNowAuto != nil {
			next.IndexNowAuto = *req.IndexNowAuto
		}
		var syncErr error
		if webRoot, wrErr := a.resolveWebRootSafe(); wrErr == nil {
			syncErr = syncWebmasterFilesToDir(webRoot, &next)
		} else {
			syncErr = wrErr
		}
		if err := saveWebmasterConfig(ctx, a, ext, next); err != nil {
			return nil, fmt.Errorf("保存站长配置失败: %w", err)
		}
		return buildStatus(next, syncErr), nil

	case "push_indexnow":
		cfg := loadWebmasterConfig(ctx, a, ext)
		if cfg.IndexNowKey == "" {
			return nil, errors.New("请先生成或填写 IndexNow Key 并保存配置")
		}
		siteBase := resolveSiteBase()
		if siteBase == "" {
			return nil, errors.New("无法确定站点域名，请在环境变量配置 SITE_URL 或通过正式域名访问后台")
		}
		baseParsed, err := url.Parse(siteBase)
		if err != nil || baseParsed.Host == "" {
			return nil, errors.New("站点域名格式无效")
		}
		var urls []string
		if len(req.URLs) > 0 {
			for _, raw := range req.URLs {
				u, err := url.Parse(strings.TrimSpace(raw))
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, baseParsed.Host) {
					continue
				}
				urls = append(urls, u.String())
				if len(urls) >= indexNowMaxURLs {
					break
				}
			}
		} else {
			entries, err := a.DB.SitemapPosts(ctx)
			if err != nil {
				return nil, fmt.Errorf("读取已发布文章失败: %w", err)
			}
			urls = append(urls, siteBase+"/")
			for _, e := range entries {
				if len(urls) >= indexNowMaxURLs {
					break
				}
				if strings.TrimSpace(e.Slug) != "" {
					p := "/posts/" + e.Slug
					if e.Type == "page" {
						p = "/" + e.Slug
					}
					urls = append(urls, siteBase+p)
				}
			}
		}
		code, msg, pushErr := pushIndexNowURLs(ctx, siteBase, cfg.IndexNowKey, urls)
		cfg.LastPushAt = time.Now().UTC().Format(time.RFC3339)
		cfg.LastPushCount = len(urls)
		if pushErr != nil {
			cfg.LastPushStatus = "error"
			cfg.LastPushMessage = pushErr.Error()
			_ = saveWebmasterConfig(ctx, a, ext, cfg)
			return nil, pushErr
		}
		cfg.LastPushStatus = "ok"
		cfg.LastPushMessage = msg
		_ = saveWebmasterConfig(ctx, a, ext, cfg)
		return map[string]any{
			"ok":          true,
			"status_code": code,
			"pushed":      len(urls),
			"message":     msg,
			"pushed_at":   cfg.LastPushAt,
		}, nil

	default:
		return nil, errors.New("不支持的 action")
	}
}

func handleWebmasterPostLifecycle(ctx context.Context, ext repo.Extension, data *LifecycleData) error {
	if data == nil || data.Post == nil {
		return nil
	}
	if data.Post.Status != "published" || !data.Post.IsPublic || strings.TrimSpace(data.Post.Slug) == "" {
		return nil
	}
	a := appFromLifecycleContext(ctx)
	if a == nil || a.DB == nil {
		return nil
	}
	siteBase := a.configuredSiteBaseURL()
	if siteBase == "" {
		return nil
	}
	cfg := loadWebmasterConfig(ctx, a, &ext)
	if !cfg.IndexNowAuto || cfg.IndexNowKey == "" {
		return nil
	}
	postURL := siteBase + "/posts/" + strings.TrimSpace(data.Post.Slug)
	extCopy := ext
	go func() {
		pushCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, msg, err := pushIndexNowURLs(pushCtx, siteBase, cfg.IndexNowKey, []string{postURL})
		latest := loadWebmasterConfig(pushCtx, a, &extCopy)
		latest.LastPushAt = time.Now().UTC().Format(time.RFC3339)
		latest.LastPushCount = 1
		if err != nil {
			latest.LastPushStatus = "error"
			latest.LastPushMessage = err.Error()
			log.Printf("indexnow auto push (%s): %v", postURL, err)
		} else {
			latest.LastPushStatus = "ok"
			latest.LastPushMessage = msg
		}
		_ = saveWebmasterConfig(pushCtx, a, &extCopy, latest)
	}()
	return nil
}

func (a *App) findEnabledWebmasterConfig(ctx context.Context) (webmasterConfig, bool) {
	if a == nil || a.DB == nil {
		return webmasterConfig{}, false
	}
	exts, err := a.DB.ListExtensions(ctx)
	if err != nil {
		return webmasterConfig{}, false
	}
	for i := range exts {
		ext := exts[i]
		if !ext.Enabled || !ext.Initialized || !declares(ext, "webmaster.manage") {
			continue
		}
		return loadWebmasterConfig(ctx, a, &ext), true
	}
	return webmasterConfig{}, false
}

// ServeBingSiteAuth 作为 /BingSiteAuth.xml 的后端直出兜底（未直接命中 WEB_ROOT 静态文件时使用）。
func (a *App) ServeBingSiteAuth(w http.ResponseWriter, r *http.Request) {
	cfg, ok := a.findEnabledWebmasterConfig(r.Context())
	if !ok || cfg.BingCode == "" || !reBingCode.MatchString(cfg.BingCode) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte("<?xml version=\"1.0\"?>\n<users>\n\t<user>" + cfg.BingCode + "</user>\n</users>\n"))
}

// ServeWebmasterRootFile 作为 /google<hex>.html 与 /<indexnow-key>.txt 的后端直出兜底。
func (a *App) ServeWebmasterRootFile(w http.ResponseWriter, r *http.Request) {
	file := chi.URLParam(r, "file")
	if !a.tryServeWebmasterRootFile(w, r, file) {
		http.NotFound(w, r)
	}
}

func (a *App) tryServeWebmasterRootFile(w http.ResponseWriter, r *http.Request, file string) bool {
	if file == "" {
		return false
	}
	cfg, ok := a.findEnabledWebmasterConfig(r.Context())
	if !ok {
		return false
	}
	if cfg.GoogleFile != "" && strings.EqualFold(file, cfg.GoogleFile) && reGoogleFile.MatchString(cfg.GoogleFile) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte("google-site-verification: " + cfg.GoogleFile + "\n"))
		}
		return true
	}
	if cfg.IndexNowKey != "" && file == cfg.IndexNowKey+".txt" && reIndexNowKey.MatchString(cfg.IndexNowKey) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(cfg.IndexNowKey))
		}
		return true
	}
	return false
}
