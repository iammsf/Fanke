package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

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
}

const (
	unfurlMaxBodyBytes = 512 << 10
	unfurlCacheTTL     = 15 * time.Minute
	unfurlCacheMaxSize = 256
	unfurlDefaultUA    = "Mozilla/5.0 (compatible; Fanke-SocialCard/1.0)"
	unfurlBrowserUA    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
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

var unfurlHTTPClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         safeProbeDial,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("重定向次数过多")
		}
		return validExternalUnfurlURL(req.URL.String())
	},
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

func hookLinkUnfurl(ctx context.Context, _ *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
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
	setUnfurlCache(target, res)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, err
	}
	if ua == "" {
		ua = unfurlDefaultUA
	}
	req.Header.Set("User-Agent", ua)
	if ua == unfurlBrowserUA {
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	} else {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, unfurlMaxBodyBytes))
	return body, resp.StatusCode, err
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
		if b2, s2, e2 := unfurlFetchBytesWithUA(ctx, client, u.String(), "", unfurlBrowserUA); e2 == nil && s2 >= 200 && s2 < 400 && len(b2) > 0 {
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
