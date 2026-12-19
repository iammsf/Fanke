package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"fanke/backend/internal/media"
	"fanke/backend/internal/repo"
	"golang.org/x/net/html"
)

func init() {
	RegisterHook(&Hook{
		Name:        "link.unfurl",
		Description: "抓取外部链接公开资料用于生成信息卡",
		Public:      false,
		Fn:          hookLinkUnfurl,
	})
	RegisterHook(&Hook{
		Name:        "social_card.icons",
		Description: "读取信息卡自定义域名/关键词图标映射",
		Public:      true,
		Fn:          hookSocialCardIcons,
	})
}

var defaultSocialCustomIcons = map[string]string{
	"pixpin.com": "/uploads/2026/12/icon-pixpin.png",
}

func loadSocialCustomIcons(ctx context.Context, a *App) map[string]string {
	out := make(map[string]string, len(defaultSocialCustomIcons))
	for k, v := range defaultSocialCustomIcons {
		out[k] = v
	}
	if a == nil || a.DB == nil {
		return out
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM ext_data_social_card WHERE k='config'`).Scan(&raw)
	if err != nil || len(raw) == 0 {
		return out
	}
	var cfg struct {
		CustomIcons map[string]string `json:"custom_icons"`
	}
	if json.Unmarshal(raw, &cfg) != nil || len(cfg.CustomIcons) == 0 {
		return out
	}
	for k, v := range cfg.CustomIcons {
		key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(k, "*.")))
		val := strings.TrimSpace(v)
		if key == "" {
			continue
		}
		if val == "" {
			delete(out, key)
			continue
		}
		if strings.HasPrefix(val, "/") || strings.HasPrefix(val, "https://") || strings.HasPrefix(val, "http://") {
			out[key] = val
		}
	}
	return out
}

func matchSocialCustomIcon(rawURL, title, subtitle string, icons map[string]string) string {
	if len(icons) == 0 {
		return ""
	}
	var host string
	if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil && u.Hostname() != "" {
		host = strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	}
	if host != "" {
		if v, ok := icons[host]; ok && v != "" {
			return v
		}
		bestLen := 0
		bestVal := ""
		for k, v := range icons {
			if v == "" || !strings.Contains(k, ".") {
				continue
			}
			norm := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(k), "*."))
			if norm != "" && (host == norm || strings.HasSuffix(host, "."+norm)) && len(norm) > bestLen {
				bestLen = len(norm)
				bestVal = v
			}
		}
		if bestVal != "" {
			return bestVal
		}
	}
	hay := strings.ToLower(strings.TrimSpace(rawURL + " " + title + " " + subtitle))
	if hay != "" {
		for k, v := range icons {
			if v == "" || strings.Contains(k, ".") {
				continue
			}
			kw := strings.ToLower(strings.TrimSpace(k))
			if kw != "" && strings.Contains(hay, kw) {
				return v
			}
		}
	}
	return ""
}

func hookSocialCardIcons(ctx context.Context, a *App, _ *repo.Extension, _ json.RawMessage) (any, error) {
	return map[string]any{
		"custom_icons": loadSocialCustomIcons(ctx, a),
	}, nil
}

const (
	unfurlMaxBodyBytes   = 512 << 10
	unfurlMaxAvatarBytes = 2 << 20
	unfurlCacheTTL       = 15 * time.Minute
	unfurlCacheMaxSize   = 256
	unfurlDefaultUA      = "Mozilla/5.0 (compatible; Fanke-SocialCard/1.0)"
	unfurlBrowserUA      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	unfurlImageAccept    = "image/avif,image/webp,image/apng,image/*,*/*;q=0.8"
)

type unfurlResult struct {
	URL         string `json:"url"`
	Platform    string `json:"platform"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	Description string `json:"description"`
	Avatar      string `json:"avatar"`
	Badge       string `json:"badge"`
	Stat1       string `json:"stat1"`
	Stat2       string `json:"stat2"`
}

type unfurlCacheEntry struct {
	data      unfurlResult
	expiresAt time.Time
}

var (
	unfurlCacheMu sync.Mutex
	unfurlCache   = map[string]unfurlCacheEntry{}
)

func unfurlCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 4 {
		return errors.New("重定向次数过多")
	}
	return validExternalUnfurlURL(req.URL.String())
}

var unfurlHTTPClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         safeProbeDial,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	},
	CheckRedirect: unfurlCheckRedirect,
}

// unfurlBrowserHTTPClient 收敛 TLS 1.2 密码套件为现代 AEAD 列表并显式指定曲线顺序，
// 避开部分 CDN WAF（如 EdgeOne）对 Go 默认 crypto/tls 指纹的拦截，同时保留 TLS 1.3 与 SSRF 拨号校验。
var unfurlBrowserHTTPClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         safeProbeDial,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			CipherSuites: []uint16{
				tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
				tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
				tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
				tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
			},
			CurvePreferences: []tls.CurveID{
				tls.X25519,
				tls.CurveP256,
				tls.CurveP384,
			},
		},
	},
	CheckRedirect: unfurlCheckRedirect,
}

func validExternalUnfurlURL(raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return errors.New("url 不能为空")
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("仅支持 http/https 外部链接")
	}
	return validProbeURL(s)
}

func getUnfurlCache(key string) (unfurlResult, bool) {
	now := time.Now()
	unfurlCacheMu.Lock()
	defer unfurlCacheMu.Unlock()
	ent, ok := unfurlCache[key]
	if !ok {
		return unfurlResult{}, false
	}
	if now.After(ent.expiresAt) {
		delete(unfurlCache, key)
		return unfurlResult{}, false
	}
	return ent.data, true
}

func setUnfurlCache(key string, res unfurlResult) {
	now := time.Now()
	unfurlCacheMu.Lock()
	defer unfurlCacheMu.Unlock()
	if len(unfurlCache) >= unfurlCacheMaxSize {
		for k, v := range unfurlCache {
			if now.After(v.expiresAt) {
				delete(unfurlCache, k)
			}
		}
		for k := range unfurlCache {
			if len(unfurlCache) < unfurlCacheMaxSize {
				break
			}
			delete(unfurlCache, k)
		}
	}
	unfurlCache[key] = unfurlCacheEntry{
		data:      res,
		expiresAt: now.Add(unfurlCacheTTL),
	}
}

func hookLinkUnfurl(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, errors.New("请求参数格式错误")
	}
	target := strings.TrimSpace(req.URL)
	if err := validExternalUnfurlURL(target); err != nil {
		return nil, err
	}
	if cached, ok := getUnfurlCache(target); ok {
		return cached, nil
	}
	res, err := unfurlLinkWithClient(ctx, unfurlHTTPClient, "https://api.github.com", target)
	if err != nil {
		return nil, err
	}
	skipCache := false
	if a != nil && res.Avatar != "" {
		if ref, isHotlink := hotlinkAvatarReferer(res.Avatar); isHotlink {
			if validExternalUnfurlURL(res.Avatar) == nil {
				if mirrored, ok := a.mirrorUnfurlAvatar(ctx, unfurlBrowserHTTPClient, res.Platform, res.Avatar, ref); ok {
					res.Avatar = mirrored
				} else {
					skipCache = true
					// 酷安 EdgeOne 会拦截浏览器自带 Accept: image/* 且无本站 Referer 的直链请求，
					// 转存失败时清空头像 URL，让前端直接渲染酷安图标而非触发 567 请求。
					if res.Platform == "coolapk" {
						res.Avatar = ""
					}
				}
			}
		}
	}
	if res.Avatar == "" {
		if custom := matchSocialCustomIcon(target, res.Title, res.Subtitle, loadSocialCustomIcons(ctx, a)); custom != "" {
			res.Avatar = custom
		}
	}
	if !skipCache {
		setUnfurlCache(target, res)
	}
	return res, nil
}

func detectPlatformByHost(host string) (platform, badge string) {
	h := strings.ToLower(strings.TrimPrefix(host, "www."))
	switch {
	case h == "github.com":
		return "github", "GitHub"
	case h == "coolapk.com" || strings.HasSuffix(h, ".coolapk.com"):
		return "coolapk", "酷安"
	case h == "bilibili.com" || strings.HasSuffix(h, ".bilibili.com"):
		return "bilibili", "B站"
	case h == "weibo.com" || h == "weibo.cn" || strings.HasSuffix(h, ".weibo.com"):
		return "weibo", "微博"
	case h == "mp.weixin.qq.com":
		return "wechat", "公众号"
	case h == "x.com" || h == "twitter.com" || strings.HasSuffix(h, ".twitter.com"):
		return "x", "X"
	case h == "facebook.com" || h == "fb.com" || strings.HasSuffix(h, ".facebook.com"):
		return "facebook", "Facebook"
	default:
		return "web", "Web"
	}
}

func safeUnfurlImageURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "//") {
		s = "https:" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return s
}

func unfurlFetchBytes(ctx context.Context, client *http.Client, targetURL, accept string) ([]byte, int, error) {
	return unfurlFetchBytesWithUA(ctx, client, targetURL, accept, unfurlDefaultUA)
}

func unfurlFetchBytesWithUA(ctx context.Context, client *http.Client, targetURL, accept, ua string) ([]byte, int, error) {
	body, status, _, err := unfurlFetchWithHeaders(ctx, client, targetURL, accept, ua, "", unfurlMaxBodyBytes)
	return body, status, err
}

func unfurlFetchWithHeaders(ctx context.Context, client *http.Client, targetURL, accept, ua, referer string, maxBytes int64) ([]byte, int, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, false, err
	}
	if ua == "" {
		ua = unfurlDefaultUA
	}
	req.Header.Set("User-Agent", ua)
	if ua == unfurlBrowserUA {
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	} else {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, false, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	truncated := int64(len(body)) > maxBytes
	if truncated {
		body = body[:maxBytes]
	}
	return body, resp.StatusCode, truncated, err
}

func unfurlLinkWithClient(ctx context.Context, client *http.Client, githubAPIBase, targetURL string) (unfurlResult, error) {
	u, err := url.Parse(targetURL)
	if err != nil {
		return unfurlResult{}, err
	}
	platform, badge := detectPlatformByHost(u.Hostname())
	res := unfurlResult{
		URL:      targetURL,
		Platform: platform,
		Badge:    badge,
		Subtitle: u.Hostname(),
	}

	if platform == "github" {
		if gh, ok := tryUnfurlGitHub(ctx, client, githubAPIBase, u, res); ok {
			return gh, nil
		}
	}
	if platform == "coolapk" {
		if ca, ok := tryUnfurlCoolapk(ctx, client, u, res); ok {
			return ca, nil
		}
	}

	// 通用 HTML / OG 抓取（失败或被拦截时优雅回落为平台名 + handle）
	body, status, fetchErr := unfurlFetchBytes(ctx, client, targetURL, "")
	if fetchErr == nil && status >= 200 && status < 400 && len(body) > 0 {
		title, desc, ogImg := parseHTMLMeta(body)
		if title != "" {
			res.Title = title
		}
		if desc != "" {
			res.Description = desc
		}
		if ogImg != "" {
			res.Avatar = ogImg
		}
	}
	if res.Title == "" {
		seg := strings.Trim(u.Path, "/")
		if seg != "" {
			res.Title = fmt.Sprintf("%s · %s", badge, seg)
		} else {
			res.Title = u.Hostname()
		}
	}
	return res, nil
}

func tryUnfurlGitHub(ctx context.Context, client *http.Client, apiBase string, u *url.URL, base unfurlResult) (unfurlResult, bool) {
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	if len(parts) == 0 {
		return base, false
	}
	apiBase = strings.TrimRight(apiBase, "/")
	if len(parts) >= 2 {
		owner, repoName := parts[0], strings.TrimSuffix(parts[1], ".git")
		body, status, err := unfurlFetchBytes(ctx, client, fmt.Sprintf("%s/repos/%s/%s", apiBase, url.PathEscape(owner), url.PathEscape(repoName)), "application/vnd.github+json")
		if err != nil || status < 200 || status >= 300 {
			return base, false
		}
		var data struct {
			FullName    string `json:"full_name"`
			Name        string `json:"name"`
			Description string `json:"description"`
			Stars       int    `json:"stargazers_count"`
			Forks       int    `json:"forks_count"`
			Language    string `json:"language"`
			Owner       struct {
				AvatarURL string `json:"avatar_url"`
			} `json:"owner"`
		}
		if json.Unmarshal(body, &data) != nil || data.FullName == "" {
			return base, false
		}
		base.Title = data.Name
		if base.Title == "" {
			base.Title = data.FullName
		}
		base.Subtitle = data.FullName
		base.Description = strings.TrimSpace(data.Description)
		base.Avatar = safeUnfurlImageURL(data.Owner.AvatarURL)
		base.Stat1 = fmt.Sprintf("★ %d", data.Stars)
		if data.Language != "" {
			base.Stat2 = fmt.Sprintf("%s · %d Forks", data.Language, data.Forks)
		} else if data.Forks > 0 {
			base.Stat2 = fmt.Sprintf("%d Forks", data.Forks)
		}
		return base, true
	}

	user := parts[0]
	body, status, err := unfurlFetchBytes(ctx, client, fmt.Sprintf("%s/users/%s", apiBase, url.PathEscape(user)), "application/vnd.github+json")
	if err != nil || status < 200 || status >= 300 {
		return base, false
	}
	var data struct {
		Login       string `json:"login"`
		Name        string `json:"name"`
		AvatarURL   string `json:"avatar_url"`
		Bio         string `json:"bio"`
		Followers   int    `json:"followers"`
		PublicRepos int    `json:"public_repos"`
	}
	if json.Unmarshal(body, &data) != nil || data.Login == "" {
		return base, false
	}
	base.Title = strings.TrimSpace(data.Name)
	if base.Title == "" {
		base.Title = data.Login
	}
	base.Subtitle = "@" + data.Login
	base.Description = strings.TrimSpace(data.Bio)
	base.Avatar = safeUnfurlImageURL(data.AvatarURL)
	base.Stat1 = fmt.Sprintf("%d Followers", data.Followers)
	base.Stat2 = fmt.Sprintf("%d Repos", data.PublicRepos)
	return base, true
}

var (
	coolapkAvatarRe = regexp.MustCompile(`(?:https?:)?//avatar\.coolapk\.com/[^\s"'<>\\)]+`)
	coolapkNameRe   = regexp.MustCompile(`「([^」]+)」的主页`)
)

func extractCoolapkAvatar(htmlStr string) string {
	m := coolapkAvatarRe.FindString(htmlStr)
	if m == "" && strings.Contains(htmlStr, `\/`) {
		m = coolapkAvatarRe.FindString(strings.ReplaceAll(htmlStr, `\/`, `/`))
	}
	if m == "" {
		return ""
	}
	m = strings.TrimRight(html.UnescapeString(strings.TrimSpace(m)), ",.;")
	if strings.HasPrefix(strings.ToLower(m), "http://") {
		m = "https://" + m[len("http://"):]
	}
	return safeUnfurlImageURL(m)
}

func tryUnfurlCoolapk(ctx context.Context, client *http.Client, u *url.URL, base unfurlResult) (unfurlResult, bool) {
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	if len(parts) < 2 || parts[0] != "u" {
		return base, false
	}
	uid := parts[1]
	body, status, err := unfurlFetchBytes(ctx, client, u.String(), "")
	// 酷安 CDN/WAF 对非浏览器 UA 可能返回 403/567 或拦截页，遇阻时用桌面浏览器 UA 重试一次
	needRetry := err == nil && (status == http.StatusForbidden || status == 567 ||
		(status >= 200 && status < 400 && len(body) > 0 && extractCoolapkAvatar(string(body)) == "" && !coolapkNameRe.Match(body)))
	if needRetry {
		retryClient := client
		if client == unfurlHTTPClient {
			retryClient = unfurlBrowserHTTPClient
		}
		if b2, s2, e2 := unfurlFetchBytesWithUA(ctx, retryClient, u.String(), "", unfurlBrowserUA); e2 == nil && s2 >= 200 && s2 < 400 && len(b2) > 0 {
			body, status = b2, s2
		}
	}
	if err != nil || status < 200 || status >= 400 || len(body) == 0 {
		return base, false
	}
	htmlStr := string(body)
	title, desc, ogImg := parseHTMLMeta(body)
	if m := coolapkNameRe.FindStringSubmatch(htmlStr); len(m) > 1 {
		base.Title = strings.TrimSpace(html.UnescapeString(m[1]))
	} else if title != "" {
		base.Title = title
	} else {
		base.Title = "酷安用户 #" + uid
	}
	base.Subtitle = "酷安用户 #" + uid
	base.Description = desc
	if av := extractCoolapkAvatar(htmlStr); av != "" {
		base.Avatar = av
	} else {
		base.Avatar = ogImg
	}
	return base, true
}

// hotlinkAvatarReferer 返回强防盗链头像域名所需的源站 Referer。
func hotlinkAvatarReferer(rawURL string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", false
	}
	h := strings.ToLower(u.Hostname())
	switch {
	case h == "coolapk.com" || strings.HasSuffix(h, ".coolapk.com"):
		return "https://www.coolapk.com/", true
	case h == "hdslb.com" || strings.HasSuffix(h, ".hdslb.com"):
		return "https://www.bilibili.com/", true
	case h == "sinaimg.cn" || strings.HasSuffix(h, ".sinaimg.cn"):
		return "https://weibo.com/", true
	case h == "qpic.cn" || strings.HasSuffix(h, ".qpic.cn") || h == "qlogo.cn" || strings.HasSuffix(h, ".qlogo.cn"):
		return "https://mp.weixin.qq.com/", true
	default:
		return "", false
	}
}

func decodeAvatarBitmap(data []byte) (ext string, width, height int, ok bool) {
	cfg, imgFmt, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 {
		return "", 0, 0, false
	}
	switch imgFmt {
	case "jpeg":
		return ".jpg", cfg.Width, cfg.Height, true
	case "png":
		return ".png", cfg.Width, cfg.Height, true
	case "gif":
		return ".gif", cfg.Width, cfg.Height, true
	case "webp":
		return ".webp", cfg.Width, cfg.Height, true
	default:
		return "", 0, 0, false
	}
}

func (a *App) pickDefaultImageStorage(ctx context.Context, ext string) (media.Storage, media.S3Config, string) {
	if a.DB != nil && a.mediaPluginActive(ctx, "s3-storage") {
		if s, err := a.DB.S3Settings(ctx); err == nil {
			var chosen *media.S3Config
			for i := range s.Buckets {
				c := &s.Buckets[i]
				if c.ID == s.DefaultBucketID && c.Enabled && typeAllowed(ext, c.Allowed) {
					chosen = c
					break
				}
			}
			if chosen == nil {
				for i := range s.Buckets {
					c := &s.Buckets[i]
					if c.Enabled && typeAllowed(ext, c.Allowed) {
						chosen = c
						break
					}
				}
			}
			if chosen != nil && chosen.ID != "" {
				pref := "s3:" + chosen.ID
				if store, cfg, err := a.pickStorage(ctx, pref); err == nil && store != nil {
					return store, cfg, pref
				}
			}
		}
	}
	if a.Local != nil {
		return a.Local, media.S3Config{}, "local"
	}
	return nil, media.S3Config{}, ""
}

func (a *App) mirrorUnfurlAvatar(ctx context.Context, client *http.Client, platform, avatarURL, referer string) (string, bool) {
	data, status, truncated, err := unfurlFetchWithHeaders(ctx, client, avatarURL, unfurlImageAccept, unfurlBrowserUA, referer, unfurlMaxAvatarBytes)
	if err != nil || status < 200 || status >= 300 || truncated || len(data) == 0 {
		log.Printf("[social-card] mirror avatar fetch failed platform=%s status=%d truncated=%v bytes=%d err=%v", platform, status, truncated, len(data), err)
		return "", false
	}
	ext, w, h, ok := decodeAvatarBitmap(data)
	if !ok {
		log.Printf("[social-card] mirror avatar decode failed platform=%s bytes=%d", platform, len(data))
		return "", false
	}
	store, cfg, storageName := a.pickDefaultImageStorage(ctx, ext)
	if store == nil {
		return "", false
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	isLocal := store == a.Local && storageName == "local"
	if a.DB != nil {
		if dup, err := a.DB.MediaBySHA(ctx, sha); err == nil && dup != nil {
			if (isLocal && dup.Storage == "local") || (!isLocal && recordInBucket(dup.Storage, dup.URL, dup.Key, cfg)) {
				return dup.URL, true
			}
		}
	}
	var dir string
	if !isLocal {
		dir = strings.Trim(cfg.Prefix, "/")
		if dir != "" {
			dir += "/"
		}
		if cfg.FolderByType {
			dir += folderFor(ext)
		}
	} else {
		dir = time.Now().UTC().Format("2006/01") + "/"
	}
	key := dir + sha[:16] + ext
	obj, err := store.Save(ctx, key, bytes.NewReader(data), int64(len(data)), mimeForExt(ext))
	if err != nil {
		log.Printf("[social-card] mirror avatar save failed platform=%s err=%v", platform, err)
		return "", false
	}
	if a.DB != nil {
		p := strings.TrimSpace(strings.ToLower(platform))
		if p == "" {
			p = "web"
		}
		m := repo.Media{
			Filename: sanitizeName(fmt.Sprintf("%s-avatar-%s%s", p, sha[:8], ext)),
			Storage:  storageName,
			Key:      obj.Key,
			URL:      obj.URL,
			MIME:     obj.MIME,
			Size:     obj.Size,
			Width:    w,
			Height:   h,
			SHA256:   sha,
		}
		if _, err := a.DB.CreateMedia(ctx, m); err != nil {
			if dup, derr := a.DB.MediaBySHA(ctx, sha); derr == nil && dup != nil {
				return dup.URL, true
			}
			_ = store.Delete(ctx, obj.Key)
			log.Printf("[social-card] mirror avatar db insert failed platform=%s err=%v", platform, err)
			return "", false
		}
	}
	return obj.URL, true
}

func parseHTMLMeta(raw []byte) (title, desc, ogImage string) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return "", "", ""
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "title":
				if title == "" && n.FirstChild != nil && n.FirstChild.Type == html.TextNode {
					title = strings.TrimSpace(n.FirstChild.Data)
				}
			case "meta":
				var prop, name, content string
				for _, a := range n.Attr {
					switch strings.ToLower(a.Key) {
					case "property":
						prop = strings.ToLower(strings.TrimSpace(a.Val))
					case "name":
						name = strings.ToLower(strings.TrimSpace(a.Val))
					case "content":
						content = strings.TrimSpace(a.Val)
					}
				}
				if content != "" {
					switch {
					case prop == "og:title":
						title = content
					case prop == "og:description" || (name == "description" && desc == ""):
						desc = content
					case prop == "og:image" && ogImage == "":
						ogImage = safeUnfurlImageURL(content)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return title, desc, ogImage
}
