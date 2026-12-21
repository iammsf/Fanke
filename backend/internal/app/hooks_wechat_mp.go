package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"fanke/backend/internal/repo"
	"github.com/jackc/pgx/v5"
	"golang.org/x/image/webp"
	xhtml "golang.org/x/net/html"
)

const (
	wechatMPSlug            = "wechat-mp-sync"
	wechatMPTable           = "ext_data_wechat_mp_sync"
	wechatMPConfigKey       = "config"
	wechatMPSyncRecordsKey  = "sync_records"
	wechatMPMediaCacheKey   = "media_cache"
	wechatDefaultAPIBase    = "https://api.weixin.qq.com"
	wechatMaxImageBytes     = 10 << 20 // 10 MiB
	wechatMaxMediaCacheSize = 500
	wechatMaxStripTags      = 64
)

var (
	defaultWeChatStripTags = []string{"icp-overseas"}
	wechatStripTagNameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
)

type wechatMPConfig struct {
	AppID              string   `json:"app_id"`
	AppSecret          string   `json:"app_secret,omitempty"`
	APIBaseURL         string   `json:"api_base_url,omitempty"`
	HTTPProxy          string   `json:"http_proxy,omitempty"`
	DefaultAuthor      string   `json:"default_author,omitempty"`
	DefaultCoverURL    string   `json:"default_cover_url,omitempty"`
	Theme              string   `json:"theme,omitempty"` // clean | warm | tech
	AutoSyncOnPublish  bool     `json:"auto_sync_on_publish"`
	AppendSourceFooter bool     `json:"append_source_footer"`
	NeedOpenComment    bool     `json:"need_open_comment"`
	OnlyFansCanComment bool     `json:"only_fans_can_comment"`
	StripTags          []string `json:"strip_tags"`
}

type wechatSyncRecord struct {
	PostID     int64  `json:"post_id"`
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	MediaID    string `json:"media_id,omitempty"`
	SyncedAt   string `json:"synced_at,omitempty"`
	Status     string `json:"status"` // ok | error
	Error      string `json:"error,omitempty"`
	ImageCount int    `json:"image_count,omitempty"`
}

type wechatMediaCacheEntry struct {
	Value     string `json:"value"`
	UpdatedAt string `json:"updated_at"`
}

type wechatTokenEntry struct {
	Token     string
	ExpiresAt time.Time
}

var (
	wechatTokenMu    sync.Mutex
	wechatTokenCache = map[string]wechatTokenEntry{}
)

func init() {
	RegisterHook(&Hook{
		Name:        "wechat_mp.manage",
		Description: "读写微信公众号同步插件配置、测试凭据连通性并查看文章同步状态",
		Public:      false,
		Fn:          hookWeChatMPManage,
	})
	RegisterHook(&Hook{
		Name:        "wechat_mp.sync",
		Description: "生成微信公众号兼容排版预览并将文章同步推送至公众号草稿箱",
		Public:      false,
		Fn:          hookWeChatMPSync,
	})
	for _, event := range []string{AfterPostCreated, AfterPostUpdated} {
		RegisterLifecycleHandler(wechatMPSlug, event, handleWeChatMPPostLifecycle)
	}
}

func defaultWeChatMPConfig() wechatMPConfig {
	return wechatMPConfig{
		Theme:              "clean",
		AutoSyncOnPublish:  false,
		AppendSourceFooter: true,
		NeedOpenComment:    true,
		OnlyFansCanComment: false,
		StripTags:          append([]string(nil), defaultWeChatStripTags...),
	}
}

func normalizeWeChatStripTags(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		t := strings.TrimSpace(raw)
		t = strings.TrimPrefix(t, "</")
		t = strings.TrimPrefix(t, "<")
		t = strings.TrimSuffix(t, "/>")
		t = strings.TrimSuffix(t, ">")
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || strings.HasSuffix(t, "-") || !wechatStripTagNameRe.MatchString(t) {
			continue
		}
		if seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= wechatMaxStripTags {
			break
		}
	}
	return out
}

func stripWeChatTagsPlain(s string, stripTags []string) string {
	tags := normalizeWeChatStripTags(stripTags)
	if strings.TrimSpace(s) == "" || len(tags) == 0 {
		return s
	}
	out := s
	for _, tag := range tags {
		if !strings.Contains(strings.ToLower(out), tag) {
			continue
		}
		q := regexp.QuoteMeta(tag)
		out = regexp.MustCompile(`(?is)<`+q+`(?:\s[^>]*)?>.*?</`+q+`>`).ReplaceAllString(out, "")
		out = regexp.MustCompile(`(?is)<`+q+`(?:\s[^>]*)?/>`).ReplaceAllString(out, "")
		out = regexp.MustCompile(`(?is)\[`+q+`\].*?\[/`+q+`\]`).ReplaceAllString(out, "")
	}
	return strings.TrimSpace(out)
}

func ensureWeChatMPTable(ctx context.Context, a *App) error {
	_, err := a.DB.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+wechatMPTable+` (
		id BIGSERIAL PRIMARY KEY,
		k TEXT NOT NULL UNIQUE,
		v JSONB NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	return err
}

func loadWeChatMPConfig(ctx context.Context, a *App) (wechatMPConfig, error) {
	cfg := defaultWeChatMPConfig()
	if a == nil || a.DB == nil {
		return cfg, nil
	}
	if err := ensureWeChatMPTable(ctx, a); err != nil {
		return cfg, err
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+wechatMPTable+` WHERE k=$1`, wechatMPConfigKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.AppSecret != "" && a.DB.Box != nil {
		if plain, err := a.DB.Box.Open(cfg.AppSecret); err == nil {
			cfg.AppSecret = plain
		}
	}
	if cfg.HTTPProxy != "" && a.DB.Box != nil {
		if plain, err := a.DB.Box.Open(cfg.HTTPProxy); err == nil {
			cfg.HTTPProxy = plain
		}
	}
	if cfg.Theme != "clean" && cfg.Theme != "warm" && cfg.Theme != "tech" {
		cfg.Theme = "clean"
	}
	cfg.StripTags = normalizeWeChatStripTags(cfg.StripTags)
	return cfg, nil
}

func saveWeChatMPConfig(ctx context.Context, a *App, cfg wechatMPConfig) error {
	if err := ensureWeChatMPTable(ctx, a); err != nil {
		return err
	}
	stored := cfg
	stored.StripTags = normalizeWeChatStripTags(stored.StripTags)
	if stored.AppSecret != "" && a.DB.Box != nil {
		enc, err := a.DB.Box.Seal(stored.AppSecret)
		if err != nil {
			return err
		}
		stored.AppSecret = enc
	}
	if stored.HTTPProxy != "" && a.DB.Box != nil {
		enc, err := a.DB.Box.Seal(stored.HTTPProxy)
		if err != nil {
			return err
		}
		stored.HTTPProxy = enc
	}
	b, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO `+wechatMPTable+`(k,v,updated_at) VALUES($1,$2,now())
		ON CONFLICT(k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, wechatMPConfigKey, b)
	return err
}

func loadWeChatSyncRecords(ctx context.Context, a *App) map[string]wechatSyncRecord {
	out := map[string]wechatSyncRecord{}
	if a == nil || a.DB == nil {
		return out
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+wechatMPTable+` WHERE k=$1`, wechatMPSyncRecordsKey).Scan(&raw)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func saveWeChatSyncRecords(ctx context.Context, a *App, recs map[string]wechatSyncRecord) error {
	if err := ensureWeChatMPTable(ctx, a); err != nil {
		return err
	}
	b, err := json.Marshal(recs)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO `+wechatMPTable+`(k,v,updated_at) VALUES($1,$2,now())
		ON CONFLICT(k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, wechatMPSyncRecordsKey, b)
	return err
}

func loadWeChatMediaCache(ctx context.Context, a *App) map[string]wechatMediaCacheEntry {
	out := map[string]wechatMediaCacheEntry{}
	if a == nil || a.DB == nil {
		return out
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+wechatMPTable+` WHERE k=$1`, wechatMPMediaCacheKey).Scan(&raw)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func saveWeChatMediaCache(ctx context.Context, a *App, cache map[string]wechatMediaCacheEntry) error {
	if len(cache) > wechatMaxMediaCacheSize {
		for k := range cache {
			delete(cache, k)
			if len(cache) <= 400 {
				break
			}
		}
	}
	b, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO `+wechatMPTable+`(k,v,updated_at) VALUES($1,$2,now())
		ON CONFLICT(k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, wechatMPMediaCacheKey, b)
	return err
}

func maskWeChatConfig(cfg wechatMPConfig) map[string]any {
	proxyDisplay := ""
	if cfg.HTTPProxy != "" {
		if u, err := url.Parse(cfg.HTTPProxy); err == nil && u.User != nil {
			u.User = url.UserPassword("***", "***")
			proxyDisplay = u.String()
		} else {
			proxyDisplay = cfg.HTTPProxy
		}
	}
	return map[string]any{
		"app_id":                cfg.AppID,
		"has_app_secret":        cfg.AppSecret != "",
		"api_base_url":          cfg.APIBaseURL,
		"http_proxy":            proxyDisplay,
		"has_http_proxy":        cfg.HTTPProxy != "",
		"default_author":        cfg.DefaultAuthor,
		"default_cover_url":     cfg.DefaultCoverURL,
		"theme":                 cfg.Theme,
		"auto_sync_on_publish":  cfg.AutoSyncOnPublish,
		"append_source_footer":  cfg.AppendSourceFooter,
		"need_open_comment":     cfg.NeedOpenComment,
		"only_fans_can_comment": cfg.OnlyFansCanComment,
		"strip_tags":            normalizeWeChatStripTags(cfg.StripTags),
	}
}

func newWeChatHTTPClient(cfg wechatMPConfig, timeout time.Duration) (*http.Client, error) {
	tr := &http.Transport{
		TLSHandshakeTimeout: 8 * time.Second,
		DisableKeepAlives:   true,
	}
	if p := strings.TrimSpace(cfg.HTTPProxy); p != "" {
		u, err := url.Parse(p)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
			return nil, errors.New("HTTP 代理地址格式无效（支持 http:// / https:// / socks5://）")
		}
		tr.Proxy = http.ProxyURL(u)
	}
	return &http.Client{Timeout: timeout, Transport: tr}, nil
}

func wechatAPIBase(cfg wechatMPConfig) string {
	b := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if b == "" {
		return wechatDefaultAPIBase
	}
	return b
}

func getWeChatAccessToken(ctx context.Context, cfg wechatMPConfig, forceRefresh bool) (string, error) {
	appID := strings.TrimSpace(cfg.AppID)
	secret := strings.TrimSpace(cfg.AppSecret)
	if appID == "" || secret == "" {
		return "", errors.New("请先在插件设置页填写微信公众号 AppID 与 AppSecret")
	}
	cacheKey := appID + "|" + wechatAPIBase(cfg) + "|" + cfg.HTTPProxy
	if !forceRefresh {
		wechatTokenMu.Lock()
		ent, ok := wechatTokenCache[cacheKey]
		wechatTokenMu.Unlock()
		if ok && ent.Token != "" && time.Now().Add(5*time.Minute).Before(ent.ExpiresAt) {
			return ent.Token, nil
		}
	}

	client, err := newWeChatHTTPClient(cfg, 15*time.Second)
	if err != nil {
		return "", err
	}
	payload, _ := json.Marshal(map[string]any{
		"grant_type":    "client_credential",
		"appid":         appID,
		"secret":        secret,
		"force_refresh": false,
	})
	endpoint := wechatAPIBase(cfg) + "/cgi-bin/stable_token"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("连接微信接口失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var res struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", fmt.Errorf("微信接口返回异常 (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if res.ErrCode != 0 || res.AccessToken == "" {
		if res.ErrCode == 40164 {
			return "", fmt.Errorf("微信 IP 白名单拦截 (40164): %s — 请把该出口 IP 添加到公众号后台「开发 -> 基本配置 -> IP白名单」，或在插件配置中填写固定 IP 代理", res.ErrMsg)
		}
		return "", fmt.Errorf("获取微信 access_token 失败 (%d): %s", res.ErrCode, res.ErrMsg)
	}
	ttl := time.Duration(res.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 7200 * time.Second
	}
	wechatTokenMu.Lock()
	wechatTokenCache[cacheKey] = wechatTokenEntry{
		Token:     res.AccessToken,
		ExpiresAt: time.Now().Add(ttl),
	}
	wechatTokenMu.Unlock()
	return res.AccessToken, nil
}

// fetchAndNormalizeImage 读取本地或远程图片，并将 WebP 自动转码为微信支持的 JPEG 格式。
func (a *App) fetchAndNormalizeImage(ctx context.Context, rawURL string, maxBytes int) ([]byte, string, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return nil, "", errors.New("图片地址为空")
	}
	if strings.HasPrefix(u, "/img?") {
		if parsed, err := url.Parse(u); err == nil {
			if orig := strings.TrimSpace(parsed.Query().Get("src")); orig != "" {
				u = orig
			}
		}
	}

	var data []byte
	var name string
	if strings.HasPrefix(u, "/uploads/") {
		key := strings.TrimPrefix(u, "/uploads/")
		if idx := strings.IndexByte(key, '?'); idx >= 0 {
			key = key[:idx]
		}
		rc, err := a.Local.Open(ctx, key)
		if err != nil {
			return nil, "", fmt.Errorf("读取本地图片 %s 失败: %w", u, err)
		}
		defer rc.Close()
		data, err = io.ReadAll(io.LimitReader(rc, wechatMaxImageBytes+1))
		if err != nil {
			return nil, "", err
		}
		name = path.Base(key)
	} else {
		fetchURL := u
		if strings.HasPrefix(fetchURL, "/") {
			base := a.configuredSiteBaseURL()
			if base == "" {
				return nil, "", fmt.Errorf("相对路径图片 %s 无法解析（未配置 SITE_URL）", u)
			}
			fetchURL = base + fetchURL
		}
		if !strings.HasPrefix(fetchURL, "http://") && !strings.HasPrefix(fetchURL, "https://") {
			return nil, "", fmt.Errorf("不支持的图片协议: %s", u)
		}
		client := &http.Client{Timeout: 15 * time.Second}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fetchURL, nil)
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("User-Agent", "Fanke-WeChat-Sync/1.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", fmt.Errorf("下载图片失败: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, "", fmt.Errorf("下载图片返回 HTTP %d", resp.StatusCode)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, wechatMaxImageBytes+1))
		if err != nil {
			return nil, "", err
		}
		if parsed, err := url.Parse(fetchURL); err == nil {
			name = path.Base(parsed.Path)
		}
	}
	if len(data) == 0 {
		return nil, "", errors.New("图片内容为空")
	}
	if len(data) > wechatMaxImageBytes {
		return nil, "", errors.New("图片超过 10MB 限制")
	}

	ct := http.DetectContentType(data)
	isWebP := len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
	if isWebP || strings.Contains(ct, "webp") {
		img, err := webp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, "", fmt.Errorf("WebP 转码 JPEG 失败: %w", err)
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
			return nil, "", err
		}
		data = buf.Bytes()
		name = strings.TrimSuffix(name, path.Ext(name)) + ".jpg"
	} else if ct == "image/jpeg" || ct == "image/png" || ct == "image/gif" {
		if maxBytes > 0 && len(data) > maxBytes {
			img, _, err := image.Decode(bytes.NewReader(data))
			if err == nil {
				var buf bytes.Buffer
				if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err == nil {
					data = buf.Bytes()
					name = strings.TrimSuffix(name, path.Ext(name)) + ".jpg"
				}
			}
		}
	} else {
		return nil, "", fmt.Errorf("微信不支持的图片格式 (%s)", ct)
	}

	if name == "" || name == "." || name == "/" {
		name = "image.jpg"
	}
	if ext := strings.ToLower(path.Ext(name)); ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".gif" {
		name = name + ".jpg"
	}
	return data, name, nil
}

func uploadWeChatMultipart(ctx context.Context, cfg wechatMPConfig, endpoint, fieldName, filename string, data []byte) ([]byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(fieldName, filename)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	client, err := newWeChatHTTPClient(cfg, 30*time.Second)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func wechatHashKey(kind, src string) string {
	sum := sha256.Sum256([]byte(kind + "|" + src))
	return kind + ":" + hex.EncodeToString(sum[:12])
}

func (a *App) uploadWeChatCover(ctx context.Context, cfg wechatMPConfig, token, imgURL string, cache map[string]wechatMediaCacheEntry) (string, error) {
	ck := wechatHashKey("cover", imgURL)
	if ent, ok := cache[ck]; ok && ent.Value != "" {
		return ent.Value, nil
	}
	data, name, err := a.fetchAndNormalizeImage(ctx, imgURL, 2<<20)
	if err != nil {
		return "", err
	}
	endpoint := fmt.Sprintf("%s/cgi-bin/material/add_material?access_token=%s&type=image", wechatAPIBase(cfg), url.QueryEscape(token))
	raw, err := uploadWeChatMultipart(ctx, cfg, endpoint, "media", name, data)
	if err != nil {
		return "", err
	}
	var res struct {
		MediaID string `json:"media_id"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", fmt.Errorf("上传封面图返回异常: %s", string(raw))
	}
	if res.ErrCode != 0 || res.MediaID == "" {
		return "", fmt.Errorf("上传封面图失败 (%d): %s", res.ErrCode, res.ErrMsg)
	}
	cache[ck] = wechatMediaCacheEntry{Value: res.MediaID, UpdatedAt: time.Now().Format(time.RFC3339)}
	return res.MediaID, nil
}

func (a *App) uploadWeChatContentImage(ctx context.Context, cfg wechatMPConfig, token, imgURL string, cache map[string]wechatMediaCacheEntry) (string, error) {
	ck := wechatHashKey("img", imgURL)
	if ent, ok := cache[ck]; ok && ent.Value != "" {
		return ent.Value, nil
	}
	data, name, err := a.fetchAndNormalizeImage(ctx, imgURL, 5<<20)
	if err != nil {
		return "", err
	}
	endpoint := fmt.Sprintf("%s/cgi-bin/media/uploadimg?access_token=%s", wechatAPIBase(cfg), url.QueryEscape(token))
	raw, err := uploadWeChatMultipart(ctx, cfg, endpoint, "media", name, data)
	if err != nil {
		return "", err
	}
	var res struct {
		URL     string `json:"url"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", fmt.Errorf("上传正文图返回异常: %s", string(raw))
	}
	if res.ErrCode != 0 || res.URL == "" {
		return "", fmt.Errorf("上传正文图失败 (%d): %s", res.ErrCode, res.ErrMsg)
	}
	cache[ck] = wechatMediaCacheEntry{Value: res.URL, UpdatedAt: time.Now().Format(time.RFC3339)}
	return res.URL, nil
}

type wechatThemePalette struct {
	Accent     string
	AccentSoft string
	Text       string
	Muted      string
	Border     string
	QuoteBg    string
	CodeBg     string
	CodeText   string
}

func wechatPalette(name string) wechatThemePalette {
	switch name {
	case "warm":
		return wechatThemePalette{
			Accent: "#8b5a2b", AccentSoft: "#f7efe6", Text: "#2f241d", Muted: "#7a6a5f",
			Border: "#e8dccf", QuoteBg: "#faf5ef", CodeBg: "#2b211b", CodeText: "#f3e8dc",
		}
	case "tech":
		return wechatThemePalette{
			Accent: "#2563eb", AccentSoft: "#eff6ff", Text: "#1e293b", Muted: "#64748b",
			Border: "#dbeafe", QuoteBg: "#f8fafc", CodeBg: "#0f172a", CodeText: "#e2e8f0",
		}
	default:
		return wechatThemePalette{
			Accent: "#1f4e43", AccentSoft: "#eef6f3", Text: "#262a29", Muted: "#66706d",
			Border: "#dce5e1", QuoteBg: "#f5f8f7", CodeBg: "#1e293b", CodeText: "#e2e8f0",
		}
	}
}

type wechatRenderResult struct {
	HTML       string   `json:"html"`
	FirstImage string   `json:"first_image,omitempty"`
	ImageCount int      `json:"image_count"`
	LinkCount  int      `json:"link_count"`
	Warnings   []string `json:"warnings,omitempty"`
}

type wechatFootLink struct {
	Text string
	URL  string
}

func renderWeChatHTML(rawHTML, themeName, siteTitle, postURL string, appendFooter bool, stripTags []string, resolveImg func(src string) (string, error)) wechatRenderResult {
	pal := wechatPalette(themeName)
	res := wechatRenderResult{}
	if strings.TrimSpace(rawHTML) == "" {
		return res
	}
	normalizedStrip := normalizeWeChatStripTags(stripTags)
	stripSet := make(map[string]bool, len(normalizedStrip))
	for _, tag := range normalizedStrip {
		stripSet[tag] = true
		if strings.Contains(strings.ToLower(rawHTML), "["+tag+"]") {
			q := regexp.QuoteMeta(tag)
			rawHTML = regexp.MustCompile(`(?is)\[`+q+`\].*?\[/`+q+`\]`).ReplaceAllString(rawHTML, "")
		}
	}
	doc, err := xhtml.Parse(strings.NewReader("<!doctype html><html><body>" + rawHTML + "</body></html>"))
	if err != nil {
		res.HTML = rawHTML
		return res
	}

	var bodyNode *xhtml.Node
	var findBody func(*xhtml.Node)
	findBody = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && n.Data == "body" {
			bodyNode = n
			return
		}
		for c := n.FirstChild; c != nil && bodyNode == nil; c = c.NextSibling {
			findBody(c)
		}
	}
	findBody(doc)
	if bodyNode == nil {
		res.HTML = rawHTML
		return res
	}

	var links []wechatFootLink
	linkIndex := map[string]int{}
	addLink := func(href, text string) int {
		href = strings.TrimSpace(href)
		if idx, ok := linkIndex[href]; ok {
			return idx
		}
		idx := len(links) + 1
		linkIndex[href] = idx
		label := strings.TrimSpace(text)
		if label == "" {
			label = href
		}
		links = append(links, wechatFootLink{Text: label, URL: href})
		return idx
	}

	getAttr := func(n *xhtml.Node, key string) string {
		for _, a := range n.Attr {
			if strings.EqualFold(a.Key, key) {
				return a.Val
			}
		}
		return ""
	}

	var textContent func(*xhtml.Node) string
	textContent = func(n *xhtml.Node) string {
		if n.Type == xhtml.TextNode {
			return n.Data
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(textContent(c))
		}
		return b.String()
	}

	renderCodeBlock := func(out *strings.Builder, lang, title, code string) {
		code = strings.ReplaceAll(code, "\r\n", "\n")
		code = strings.Trim(code, "\n")
		header := strings.TrimSpace(title)
		if header == "" && strings.TrimSpace(lang) != "" {
			header = strings.ToUpper(strings.TrimSpace(lang))
		}
		out.WriteString(`<section style="margin:16px 0;border-radius:8px;overflow:hidden;background:` + pal.CodeBg + `;">`)
		if header != "" {
			out.WriteString(`<section style="padding:7px 14px;font-size:12px;color:#94a3b8;border-bottom:1px solid rgba(255,255,255,0.08);font-family:Menlo,Monaco,Consolas,monospace;">` + html.EscapeString(header) + `</section>`)
		}
		lines := strings.Split(code, "\n")
		var codeBuf strings.Builder
		for i, line := range lines {
			if i > 0 {
				codeBuf.WriteString("<br/>")
			}
			esc := html.EscapeString(line)
			esc = strings.ReplaceAll(esc, "\t", "&nbsp;&nbsp;&nbsp;&nbsp;")
			esc = strings.ReplaceAll(esc, "  ", "&nbsp;&nbsp;")
			if esc == "" {
				esc = "&nbsp;"
			}
			codeBuf.WriteString(esc)
		}
		out.WriteString(`<pre style="margin:0;padding:12px 14px;overflow-x:auto;font-family:Menlo,Monaco,Consolas,monospace;font-size:13px;line-height:1.65;color:` + pal.CodeText + `;white-space:pre;"><code>` + codeBuf.String() + `</code></pre></section>`)
	}

	renderImage := func(out *strings.Builder, src, alt, caption string) {
		src = strings.TrimSpace(src)
		if src == "" {
			return
		}
		if res.FirstImage == "" {
			res.FirstImage = src
		}
		finalSrc := src
		if resolveImg != nil {
			if uploaded, err := resolveImg(src); err == nil && uploaded != "" {
				finalSrc = uploaded
			} else if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("图片 %s 转存失败: %v", src, err))
				return
			}
		}
		res.ImageCount++
		out.WriteString(`<section style="margin:16px 0;text-align:center;">`)
		out.WriteString(`<img src="` + html.EscapeString(finalSrc) + `" alt="` + html.EscapeString(alt) + `" style="max-width:100%;height:auto;border-radius:6px;display:block;margin:0 auto;"/>`)
		cap := strings.TrimSpace(caption)
		if cap == "" {
			cap = strings.TrimSpace(alt)
		}
		if cap != "" {
			out.WriteString(`<p style="margin:6px 0 0;font-size:12px;color:` + pal.Muted + `;text-align:center;">` + html.EscapeString(cap) + `</p>`)
		}
		out.WriteString(`</section>`)
	}

	var walk func(*xhtml.Node, *strings.Builder)
	walk = func(n *xhtml.Node, out *strings.Builder) {
		switch n.Type {
		case xhtml.TextNode:
			out.WriteString(html.EscapeString(n.Data))
			return
		case xhtml.ElementNode:
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			return
		}

		tag := strings.ToLower(n.Data)
		if stripSet[tag] {
			return
		}
		switch tag {
		case "script", "style", "iframe", "object", "embed", "noscript":
			return
		case "fanke-code":
			renderCodeBlock(out, getAttr(n, "lang"), getAttr(n, "title"), textContent(n))
			return
		case "pre":
			codeText := textContent(n)
			lang := getAttr(n, "data-lang")
			title := getAttr(n, "data-title")
			if n.FirstChild != nil && n.FirstChild.Type == xhtml.ElementNode && strings.EqualFold(n.FirstChild.Data, "code") {
				if lang == "" {
					cls := getAttr(n.FirstChild, "class")
					for _, part := range strings.Fields(cls) {
						if strings.HasPrefix(part, "language-") {
							lang = strings.TrimPrefix(part, "language-")
						}
					}
				}
			}
			renderCodeBlock(out, lang, title, codeText)
			return
		case "fanke-img":
			capText := strings.TrimSpace(textContent(n))
			if capText == "" {
				capText = strings.TrimSpace(getAttr(n, "des"))
			}
			renderImage(out, getAttr(n, "src"), getAttr(n, "alt"), capText)
			return
		case "img":
			renderImage(out, getAttr(n, "src"), getAttr(n, "alt"), "")
			return
		case "social-card", "fanke-social-card":
			title := strings.TrimSpace(getAttr(n, "title"))
			subtitle := strings.TrimSpace(getAttr(n, "subtitle"))
			desc := strings.TrimSpace(getAttr(n, "description"))
			if desc == "" {
				desc = strings.TrimSpace(getAttr(n, "desc"))
			}
			bodyText := strings.TrimSpace(textContent(n))
			if title == "" {
				title = bodyText
			} else if desc == "" {
				desc = bodyText
			}
			cardURL := strings.TrimSpace(getAttr(n, "url"))
			badge := strings.TrimSpace(getAttr(n, "badge"))
			if badge == "" {
				badge = strings.TrimSpace(getAttr(n, "platform"))
			}
			out.WriteString(`<section style="margin:16px 0;padding:14px 16px;border:1px solid ` + pal.Border + `;border-left:4px solid ` + pal.Accent + `;border-radius:8px;background:` + pal.QuoteBg + `;">`)
			if badge != "" {
				out.WriteString(`<p style="margin:0 0 4px;font-size:12px;color:` + pal.Accent + `;font-weight:600;">` + html.EscapeString(badge) + `</p>`)
			}
			if title != "" {
				out.WriteString(`<p style="margin:0 0 4px;font-size:15px;font-weight:700;color:` + pal.Text + `;">` + html.EscapeString(title) + `</p>`)
			}
			if subtitle != "" {
				out.WriteString(`<p style="margin:0 0 6px;font-size:12px;color:` + pal.Muted + `;">` + html.EscapeString(subtitle) + `</p>`)
			}
			if desc != "" {
				out.WriteString(`<p style="margin:0 0 6px;font-size:13px;line-height:1.6;color:` + pal.Muted + `;">` + html.EscapeString(desc) + `</p>`)
			}
			if cardURL != "" {
				idx := addLink(cardURL, title)
				out.WriteString(`<p style="margin:0;font-size:12px;color:` + pal.Accent + `;word-break:break-all;">` + html.EscapeString(cardURL) + ` [` + strconv.Itoa(idx) + `]</p>`)
			}
			out.WriteString(`</section>`)
			return
		case "a":
			href := strings.TrimSpace(getAttr(n, "href"))
			inner := &strings.Builder{}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, inner)
			}
			if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
				idx := addLink(href, textContent(n))
				out.WriteString(`<span style="color:` + pal.Accent + `;border-bottom:1px dashed ` + pal.Accent + `;">` + inner.String() + `</span><sup style="color:` + pal.Accent + `;font-size:11px;">[` + strconv.Itoa(idx) + `]</sup>`)
			} else {
				out.WriteString(inner.String())
			}
			return
		case "h1":
			out.WriteString(`<h1 style="margin:24px 0 12px;font-size:20px;font-weight:700;line-height:1.4;color:` + pal.Text + `;border-bottom:2px solid ` + pal.Accent + `;padding-bottom:6px;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</h1>`)
			return
		case "h2":
			out.WriteString(`<h2 style="margin:22px 0 10px;font-size:18px;font-weight:700;line-height:1.45;color:` + pal.Text + `;padding-left:10px;border-left:4px solid ` + pal.Accent + `;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</h2>`)
			return
		case "h3", "h4":
			out.WriteString(`<h3 style="margin:18px 0 8px;font-size:16px;font-weight:700;line-height:1.5;color:` + pal.Accent + `;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</h3>`)
			return
		case "p":
			inner := &strings.Builder{}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, inner)
			}
			if strings.TrimSpace(inner.String()) == "" {
				return
			}
			out.WriteString(`<p style="margin:0 0 14px;font-size:15px;line-height:1.8;color:` + pal.Text + `;letter-spacing:0.02em;">` + inner.String() + `</p>`)
			return
		case "blockquote":
			out.WriteString(`<blockquote style="margin:16px 0;padding:12px 14px;border-left:4px solid ` + pal.Accent + `;background:` + pal.QuoteBg + `;border-radius:0 6px 6px 0;color:` + pal.Muted + `;font-size:14px;line-height:1.75;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</blockquote>`)
			return
		case "ul":
			out.WriteString(`<ul style="margin:10px 0 14px;padding-left:22px;font-size:15px;line-height:1.8;color:` + pal.Text + `;list-style-type:disc;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type != xhtml.ElementNode {
					continue
				}
				childTag := strings.ToLower(c.Data)
				if childTag == "li" || childTag == "ul" || childTag == "ol" {
					walk(c, out)
				}
			}
			out.WriteString(`</ul>`)
			return
		case "ol":
			out.WriteString(`<ol style="margin:10px 0 14px;padding-left:22px;font-size:15px;line-height:1.8;color:` + pal.Text + `;list-style-type:decimal;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type != xhtml.ElementNode {
					continue
				}
				childTag := strings.ToLower(c.Data)
				if childTag == "li" || childTag == "ul" || childTag == "ol" {
					walk(c, out)
				}
			}
			out.WriteString(`</ol>`)
			return
		case "li":
			// 微信公众平台编辑器会将 <li> 内的裸文本/行内标签拆成多个 block 导致加粗标题与冒号正文强制换行，
			// 因此统一把连续行内节点包在单个 <p style="margin:0;line-height:1.8;"> 中（对齐微信原生 DOM 结构），
			// 同时跳过空 <li> 与纯空白文本节点，避免产生多余的空圆点 / 空序号。
			var liBuf strings.Builder
			var inlineBuf strings.Builder
			flushInline := func() {
				s := strings.TrimSpace(inlineBuf.String())
				inlineBuf.Reset()
				if s == "" {
					return
				}
				liBuf.WriteString(`<p style="margin:0;line-height:1.8;font-size:15px;color:` + pal.Text + `;">` + s + `</p>`)
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == xhtml.ElementNode {
					ct := strings.ToLower(c.Data)
					switch ct {
					case "p":
						flushInline()
						for gc := c.FirstChild; gc != nil; gc = gc.NextSibling {
							walk(gc, &inlineBuf)
						}
						flushInline()
						continue
					case "ul", "ol", "blockquote", "pre", "fanke-code", "img", "fanke-img", "table", "social-card", "fanke-social-card":
						flushInline()
						walk(c, &liBuf)
						continue
					}
				}
				walk(c, &inlineBuf)
			}
			flushInline()
			if liBuf.Len() == 0 {
				return
			}
			out.WriteString(`<li style="margin:4px 0;">` + liBuf.String() + `</li>`)
			return
		case "code":
			out.WriteString(`<code style="padding:2px 5px;margin:0 2px;border-radius:4px;background:` + pal.AccentSoft + `;color:` + pal.Accent + `;font-family:Menlo,Monaco,Consolas,monospace;font-size:13px;">` + html.EscapeString(textContent(n)) + `</code>`)
			return
		case "strong", "b":
			out.WriteString(`<strong style="font-weight:700;color:` + pal.Text + `;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</strong>`)
			return
		case "em", "i":
			out.WriteString(`<em style="font-style:italic;color:` + pal.Muted + `;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</em>`)
			return
		case "hr":
			out.WriteString(`<hr style="border:none;border-top:1px solid ` + pal.Border + `;margin:20px 0;"/>`)
			return
		case "br":
			out.WriteString(`<br/>`)
			return
		case "table":
			out.WriteString(`<section style="margin:16px 0;overflow-x:auto;"><table style="width:100%;border-collapse:collapse;font-size:13px;line-height:1.6;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == xhtml.TextNode && strings.TrimSpace(c.Data) == "" {
					continue
				}
				walk(c, out)
			}
			out.WriteString(`</table></section>`)
			return
		case "thead", "tbody", "tr":
			out.WriteString(`<` + tag + `>`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == xhtml.TextNode && strings.TrimSpace(c.Data) == "" {
					continue
				}
				walk(c, out)
			}
			out.WriteString(`</` + tag + `>`)
			return
		case "th":
			out.WriteString(`<th style="border:1px solid ` + pal.Border + `;background:` + pal.AccentSoft + `;color:` + pal.Text + `;font-weight:700;padding:8px 10px;text-align:left;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</th>`)
			return
		case "td":
			out.WriteString(`<td style="border:1px solid ` + pal.Border + `;padding:8px 10px;color:` + pal.Text + `;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
			out.WriteString(`</td>`)
			return
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, out)
			}
		}
	}

	var out strings.Builder
	out.WriteString(`<section style="font-family:-apple-system,BlinkMacSystemFont,'PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif;font-size:15px;line-height:1.8;color:` + pal.Text + `;word-break:break-word;">`)
	for c := bodyNode.FirstChild; c != nil; c = c.NextSibling {
		walk(c, &out)
	}

	if len(links) > 0 {
		res.LinkCount = len(links)
		out.WriteString(`<section style="margin:24px 0 12px;padding:12px 14px;border-radius:8px;background:` + pal.QuoteBg + `;border:1px solid ` + pal.Border + `;">`)
		out.WriteString(`<p style="margin:0 0 8px;font-size:13px;font-weight:700;color:` + pal.Accent + `;">参考链接</p>`)
		for i, lk := range links {
			out.WriteString(fmt.Sprintf(`<p style="margin:0 0 4px;font-size:12px;line-height:1.6;color:%s;word-break:break-all;">[%d] %s：%s</p>`,
				pal.Muted, i+1, html.EscapeString(lk.Text), html.EscapeString(lk.URL)))
		}
		out.WriteString(`</section>`)
	}

	if appendFooter && (siteTitle != "" || postURL != "") {
		out.WriteString(`<section style="margin:24px 0 8px;padding:12px 14px;border-top:1px dashed ` + pal.Border + `;font-size:12px;line-height:1.7;color:` + pal.Muted + `;text-align:center;">`)
		if siteTitle != "" {
			out.WriteString(`本文首发于 <strong>` + html.EscapeString(siteTitle) + `</strong>`)
		}
		if postURL != "" {
			out.WriteString(`<br/>原文地址：` + html.EscapeString(postURL))
		}
		out.WriteString(`</section>`)
	}
	out.WriteString(`</section>`)
	res.HTML = out.String()
	return res
}

func wechatTruncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

// loadFullPostByID 获取包含正文 ContentHTML 与封面 CoverURL 的完整文章记录。
func (a *App) loadFullPostByID(ctx context.Context, postID int64) (*repo.Post, error) {
	base, err := a.DB.PostByID(ctx, postID)
	if err != nil {
		return nil, err
	}
	if full, err := a.DB.PostBySlug(ctx, base.Slug, false, false); err == nil && full != nil {
		return full, nil
	}
	return base, nil
}

func (a *App) syncPostToWeChatDraft(ctx context.Context, postID int64, forceNew bool, overrideTitle, overrideSummary, overrideHTML string) (wechatSyncRecord, []string, error) {
	cfg, err := loadWeChatMPConfig(ctx, a)
	if err != nil {
		return wechatSyncRecord{}, nil, err
	}
	p, err := a.loadFullPostByID(ctx, postID)
	if err != nil {
		return wechatSyncRecord{}, nil, fmt.Errorf("未找到文章 (ID=%d): %w", postID, err)
	}
	title := strings.TrimSpace(overrideTitle)
	if title == "" {
		title = p.Title
	}
	recordFail := func(err error, warns []string) (wechatSyncRecord, []string, error) {
		recs := loadWeChatSyncRecords(ctx, a)
		errRec := wechatSyncRecord{
			PostID:   p.ID,
			Slug:     p.Slug,
			Title:    title,
			SyncedAt: time.Now().Format(time.RFC3339),
			Status:   "error",
			Error:    err.Error(),
		}
		recs[strconv.FormatInt(p.ID, 10)] = errRec
		_ = saveWeChatSyncRecords(ctx, a, recs)
		return errRec, warns, err
	}
	summary := strings.TrimSpace(overrideSummary)
	if summary == "" {
		summary = p.Summary
	}
	contentHTML := overrideHTML
	if strings.TrimSpace(contentHTML) == "" {
		contentHTML = p.ContentHTML
	}

	token, err := getWeChatAccessToken(ctx, cfg, false)
	if err != nil {
		return recordFail(err, nil)
	}

	mediaCache := loadWeChatMediaCache(ctx, a)
	cacheDirty := false
	site := a.loadSiteMeta(ctx)
	base := a.configuredSiteBaseURL()
	postURL := ""
	if base != "" && p.Slug != "" {
		postURL = base + "/posts/" + url.PathEscape(p.Slug)
	}

	summary = stripWeChatTagsPlain(summary, cfg.StripTags)
	rendered := renderWeChatHTML(contentHTML, cfg.Theme, site.Title, postURL, cfg.AppendSourceFooter, cfg.StripTags, func(src string) (string, error) {
		ck := wechatHashKey("img", src)
		_, existed := mediaCache[ck]
		wxURL, upErr := a.uploadWeChatContentImage(ctx, cfg, token, src, mediaCache)
		if upErr == nil && !existed {
			cacheDirty = true
		}
		return wxURL, upErr
	})

	coverSrc := strings.TrimSpace(p.CoverURL)
	if coverSrc == "" {
		coverSrc = rendered.FirstImage
	}
	if coverSrc == "" {
		coverSrc = strings.TrimSpace(cfg.DefaultCoverURL)
	}
	if coverSrc == "" {
		return recordFail(errors.New("微信图文草稿必须有封面图：请为文章设置封面、在正文插入图片，或在插件设置页填写默认封面图 URL"), rendered.Warnings)
	}
	ckCover := wechatHashKey("cover", coverSrc)
	_, coverExisted := mediaCache[ckCover]
	thumbMediaID, err := a.uploadWeChatCover(ctx, cfg, token, coverSrc, mediaCache)
	if err != nil {
		return recordFail(fmt.Errorf("封面图上传微信素材库失败: %w", err), rendered.Warnings)
	}
	if !coverExisted {
		cacheDirty = true
	}
	if cacheDirty {
		_ = saveWeChatMediaCache(ctx, a, mediaCache)
	}

	author := strings.TrimSpace(cfg.DefaultAuthor)
	if author == "" {
		author = strings.TrimSpace(p.AuthorName)
	}
	if author == "" {
		author = site.Title
	}

	needComment := 0
	if cfg.NeedOpenComment {
		needComment = 1
	}
	onlyFans := 0
	if cfg.OnlyFansCanComment {
		onlyFans = 1
	}

	article := map[string]any{
		"article_type":          "news",
		"title":                 wechatTruncateRunes(title, 32),
		"author":                wechatTruncateRunes(author, 16),
		"digest":                wechatTruncateRunes(summary, 120),
		"content":               rendered.HTML,
		"content_source_url":    postURL,
		"thumb_media_id":        thumbMediaID,
		"need_open_comment":     needComment,
		"only_fans_can_comment": onlyFans,
	}

	recs := loadWeChatSyncRecords(ctx, a)
	recKey := strconv.FormatInt(p.ID, 10)
	prevRec := recs[recKey]
	client, err := newWeChatHTTPClient(cfg, 20*time.Second)
	if err != nil {
		return wechatSyncRecord{}, rendered.Warnings, err
	}

	var mediaID string
	updatedExisting := false
	if prevRec.MediaID != "" && !forceNew {
		updBody, _ := json.Marshal(map[string]any{
			"media_id": prevRec.MediaID,
			"index":    0,
			"articles": article,
		})
		ep := fmt.Sprintf("%s/cgi-bin/draft/update?access_token=%s", wechatAPIBase(cfg), url.QueryEscape(token))
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(updBody))
		req.Header.Set("Content-Type", "application/json")
		if resp, uerr := client.Do(req); uerr == nil {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			var r struct {
				ErrCode int    `json:"errcode"`
				ErrMsg  string `json:"errmsg"`
			}
			if json.Unmarshal(raw, &r) == nil && r.ErrCode == 0 {
				mediaID = prevRec.MediaID
				updatedExisting = true
			}
		}
	}

	if !updatedExisting {
		addBody, _ := json.Marshal(map[string]any{
			"articles": []any{article},
		})
		ep := fmt.Sprintf("%s/cgi-bin/draft/add?access_token=%s", wechatAPIBase(cfg), url.QueryEscape(token))
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(addBody))
		if err != nil {
			return wechatSyncRecord{}, rendered.Warnings, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return wechatSyncRecord{}, rendered.Warnings, fmt.Errorf("调用微信草稿箱接口失败: %w", err)
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		var r struct {
			MediaID string `json:"media_id"`
			ErrCode int    `json:"errcode"`
			ErrMsg  string `json:"errmsg"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return wechatSyncRecord{}, rendered.Warnings, fmt.Errorf("微信草稿箱返回异常: %s", string(raw))
		}
		if r.ErrCode != 0 || r.MediaID == "" {
			errRec := wechatSyncRecord{
				PostID:   p.ID,
				Slug:     p.Slug,
				Title:    title,
				SyncedAt: time.Now().Format(time.RFC3339),
				Status:   "error",
				Error:    fmt.Sprintf("(%d) %s", r.ErrCode, r.ErrMsg),
			}
			recs[recKey] = errRec
			_ = saveWeChatSyncRecords(ctx, a, recs)
			return errRec, rendered.Warnings, fmt.Errorf("推送草稿失败 (%d): %s", r.ErrCode, r.ErrMsg)
		}
		mediaID = r.MediaID
	}

	okRec := wechatSyncRecord{
		PostID:     p.ID,
		Slug:       p.Slug,
		Title:      title,
		MediaID:    mediaID,
		SyncedAt:   time.Now().Format(time.RFC3339),
		Status:     "ok",
		ImageCount: rendered.ImageCount,
	}
	recs[recKey] = okRec
	_ = saveWeChatSyncRecords(ctx, a, recs)
	return okRec, rendered.Warnings, nil
}

func hookWeChatMPManage(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	if a.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	var req struct {
		Action             string  `json:"action"`
		AppID              *string `json:"app_id"`
		AppSecret          *string `json:"app_secret"`
		ClearAppSecret     bool    `json:"clear_app_secret"`
		APIBaseURL         *string `json:"api_base_url"`
		HTTPProxy          *string `json:"http_proxy"`
		ClearHTTPProxy     bool    `json:"clear_http_proxy"`
		DefaultAuthor      *string `json:"default_author"`
		DefaultCoverURL    *string `json:"default_cover_url"`
		Theme              *string `json:"theme"`
		AutoSyncOnPublish  *bool   `json:"auto_sync_on_publish"`
		AppendSourceFooter *bool   `json:"append_source_footer"`
		NeedOpenComment    *bool     `json:"need_open_comment"`
		OnlyFansCanComment *bool     `json:"only_fans_can_comment"`
		StripTags          *[]string `json:"strip_tags"`
		Limit              int       `json:"limit"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("参数格式错误")
		}
	}
	if req.Action == "" {
		req.Action = "get"
	}

	switch req.Action {
	case "get":
		cfg, err := loadWeChatMPConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		recs := loadWeChatSyncRecords(ctx, a)
		regTags := make([]string, 0)
		if ledger, lerr := loadSanitizeTags(ctx, a.DB); lerr == nil {
			for tag := range ledger {
				regTags = append(regTags, tag)
			}
			sort.Strings(regTags)
		}
		return map[string]any{
			"config":             maskWeChatConfig(cfg),
			"records":            recs,
			"registered_tags":    regTags,
			"default_strip_tags": append([]string(nil), defaultWeChatStripTags...),
		}, nil

	case "save":
		cfg, err := loadWeChatMPConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		if req.AppID != nil {
			cfg.AppID = strings.TrimSpace(*req.AppID)
		}
		if req.ClearAppSecret {
			cfg.AppSecret = ""
		} else if req.AppSecret != nil && strings.TrimSpace(*req.AppSecret) != "" {
			cfg.AppSecret = strings.TrimSpace(*req.AppSecret)
		}
		if req.APIBaseURL != nil {
			v := strings.TrimRight(strings.TrimSpace(*req.APIBaseURL), "/")
			if v != "" && !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
				return nil, errors.New("API 反代地址必须以 http:// 或 https:// 开头")
			}
			cfg.APIBaseURL = v
		}
		if req.ClearHTTPProxy {
			cfg.HTTPProxy = ""
		} else if req.HTTPProxy != nil && strings.TrimSpace(*req.HTTPProxy) != "" && !strings.Contains(*req.HTTPProxy, "***") {
			v := strings.TrimSpace(*req.HTTPProxy)
			if _, perr := url.Parse(v); perr != nil {
				return nil, errors.New("代理地址格式无效")
			}
			cfg.HTTPProxy = v
		}
		if req.DefaultAuthor != nil {
			cfg.DefaultAuthor = strings.TrimSpace(*req.DefaultAuthor)
		}
		if req.DefaultCoverURL != nil {
			cfg.DefaultCoverURL = strings.TrimSpace(*req.DefaultCoverURL)
		}
		if req.Theme != nil {
			t := strings.TrimSpace(*req.Theme)
			if t == "clean" || t == "warm" || t == "tech" {
				cfg.Theme = t
			}
		}
		if req.AutoSyncOnPublish != nil {
			cfg.AutoSyncOnPublish = *req.AutoSyncOnPublish
		}
		if req.AppendSourceFooter != nil {
			cfg.AppendSourceFooter = *req.AppendSourceFooter
		}
		if req.NeedOpenComment != nil {
			cfg.NeedOpenComment = *req.NeedOpenComment
		}
		if req.OnlyFansCanComment != nil {
			cfg.OnlyFansCanComment = *req.OnlyFansCanComment
		}
		if req.StripTags != nil {
			cfg.StripTags = normalizeWeChatStripTags(*req.StripTags)
		}
		if err := saveWeChatMPConfig(ctx, a, cfg); err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":     true,
			"config": maskWeChatConfig(cfg),
		}, nil

	case "test":
		cfg, err := loadWeChatMPConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		if _, err := getWeChatAccessToken(ctx, cfg, true); err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":      true,
			"message": "连接微信公众平台成功，access_token 获取正常（IP 白名单已通过）",
		}, nil

	case "list_posts":
		limit := req.Limit
		if limit <= 0 || limit > 50 {
			limit = 20
		}
		posts, _, err := a.DB.ListPosts(ctx, repo.PostQuery{
			Status: "published",
			Type:   "standard",
			Page:   1,
			Per:    limit,
		})
		if err != nil {
			return nil, err
		}
		recs := loadWeChatSyncRecords(ctx, a)
		items := make([]map[string]any, 0, len(posts))
		for _, p := range posts {
			rec, has := recs[strconv.FormatInt(p.ID, 10)]
			item := map[string]any{
				"id":           p.ID,
				"slug":         p.Slug,
				"title":        p.Title,
				"cover_url":    p.CoverURL,
				"published_at": p.PublishedAt,
				"synced":       has && rec.Status == "ok" && rec.MediaID != "",
			}
			if has {
				item["sync"] = rec
			}
			items = append(items, item)
		}
		return map[string]any{"posts": items}, nil

	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}

func hookWeChatMPSync(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	if a.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	var req struct {
		Action   string `json:"action"`
		PostID   int64  `json:"post_id"`
		ForceNew bool   `json:"force_new"`
		Title    string `json:"title"`
		Summary  string `json:"summary"`
		Content  string `json:"content"`
		Theme    string `json:"theme"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, errors.New("参数格式错误")
	}
	if req.Action == "" {
		req.Action = "preview"
	}

	switch req.Action {
	case "preview":
		cfg, _ := loadWeChatMPConfig(ctx, a)
		theme := cfg.Theme
		if req.Theme == "clean" || req.Theme == "warm" || req.Theme == "tech" {
			theme = req.Theme
		}
		title := strings.TrimSpace(req.Title)
		summary := strings.TrimSpace(req.Summary)
		content := req.Content
		postURL := ""
		if req.PostID > 0 {
			if p, err := a.loadFullPostByID(ctx, req.PostID); err == nil {
				if title == "" {
					title = p.Title
				}
				if summary == "" {
					summary = p.Summary
				}
				if strings.TrimSpace(content) == "" {
					content = p.ContentHTML
				}
				if base := a.configuredSiteBaseURL(); base != "" && p.Slug != "" {
					postURL = base + "/posts/" + url.PathEscape(p.Slug)
				}
			}
		}
		summary = stripWeChatTagsPlain(summary, cfg.StripTags)
		site := a.loadSiteMeta(ctx)
		rendered := renderWeChatHTML(content, theme, site.Title, postURL, cfg.AppendSourceFooter, cfg.StripTags, nil)
		recs := loadWeChatSyncRecords(ctx, a)
		var existing *wechatSyncRecord
		if req.PostID > 0 {
			if r, ok := recs[strconv.FormatInt(req.PostID, 10)]; ok {
				cp := r
				existing = &cp
			}
		}
		return map[string]any{
			"title":       wechatTruncateRunes(title, 32),
			"digest":      wechatTruncateRunes(summary, 120),
			"html":        rendered.HTML,
			"image_count": rendered.ImageCount,
			"link_count":  rendered.LinkCount,
			"warnings":    rendered.Warnings,
			"sync":        existing,
		}, nil

	case "sync_post":
		if req.PostID <= 0 {
			return nil, errors.New("请先保存文章后再同步到微信公众号草稿箱")
		}
		rec, warnings, err := a.syncPostToWeChatDraft(ctx, req.PostID, req.ForceNew, req.Title, req.Summary, req.Content)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":       true,
			"record":   rec,
			"warnings": warnings,
		}, nil

	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}

func handleWeChatMPPostLifecycle(ctx context.Context, ext repo.Extension, data *LifecycleData) error {
	if data == nil || data.PostID <= 0 || data.Post == nil {
		return nil
	}
	if data.Post.Status != "published" || !data.Post.IsPublic {
		return nil
	}
	// 同时触发 B站图文自动草稿同步（若已启用且已扫码登录）
	_ = handleBiliArticlePostLifecycle(ctx, ext, data)

	a := appFromLifecycleContext(ctx)
	if a == nil || a.DB == nil {
		return nil
	}
	cfg, err := loadWeChatMPConfig(ctx, a)
	if err != nil || !cfg.AutoSyncOnPublish || cfg.AppID == "" || cfg.AppSecret == "" {
		return nil
	}
	recs := loadWeChatSyncRecords(ctx, a)
	if prev, ok := recs[strconv.FormatInt(data.PostID, 10)]; ok && prev.Status == "ok" && prev.MediaID != "" {
		return nil
	}
	postID := data.PostID
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if _, _, err := a.syncPostToWeChatDraft(bgCtx, postID, false, "", "", ""); err != nil {
			log.Printf("[wechat-mp-sync] 自动同步文章 #%d 失败: %v", postID, err)
		}
	}()
	return nil
}
