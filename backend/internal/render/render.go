// Package render 对文章 HTML 进行安全消毒（已永久移除 Markdown 渲染）并仅对外链施加 rel="nofollow noopener"。
package render

import (
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/microcosm-cc/bluemonday"
	html "golang.org/x/net/html"
)

var safeSocialURLRe = regexp.MustCompile(`^((?i)https?://[^\s"'<>]+|/([^/\\\s"'<>][^\s"'<>]*)?)$`)

// safeVideoIframeSrcRe 仅允许来自 B站 / YouTube 官方播放器域名的 HTTPS 嵌入地址。
var safeVideoIframeSrcRe = regexp.MustCompile(`^https://(player\.bilibili\.com|www\.youtube\.com|www\.youtube-nocookie\.com)/[^\s"'<>]*$`)

// customTagNameRe 要求插件声明的 HTML 标签必须包含连字符（Web Custom Element 规范），
// 禁止劫持 script/iframe/style/a/img 等标准 HTML 标签。
var customTagNameRe = regexp.MustCompile(`^[a-z][a-z0-9]*-[a-z0-9-]{0,46}$`)

// safeAttrNameRe 允许小写属性名（含连字符/下划线），并在 IsSafeCustomAttrName 中显式禁掉 on*/style 等高危属性。
var safeAttrNameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)

var forbiddenCustomAttrs = map[string]bool{
	"style":      true,
	"srcdoc":     true,
	"formaction": true,
	"xlink:href": true,
}

// CustomTagSpec 描述一个插件通过 info.json 声明放行的正文自定义 HTML 标签。
type CustomTagSpec struct {
	Tag          string   `json:"tag"`
	Attrs        []string `json:"attrs,omitempty"`
	URLAttrs     []string `json:"url_attrs,omitempty"`
	AllowNoAttrs *bool    `json:"allow_no_attrs,omitempty"` // 默认为 true，避免 bluemonday 剥离无属性自定义标签
}

// IsValidCustomTagName 校验自定义标签名（必须小写且含连字符，≤48 字符）。
func IsValidCustomTagName(tag string) bool {
	return customTagNameRe.MatchString(tag) && !strings.HasSuffix(tag, "-") && !strings.Contains(tag, "--")
}

// IsSafeCustomAttrName 校验自定义标签属性名（拒绝 on* 事件与 style/srcdoc 等高危属性）。
func IsSafeCustomAttrName(attr string) bool {
	if !safeAttrNameRe.MatchString(attr) {
		return false
	}
	if strings.HasPrefix(attr, "on") || forbiddenCustomAttrs[attr] {
		return false
	}
	return true
}

const imageBridgeTag = "fanke-image"
const fankeImgTag = "fanke-img"

// defaultBuiltinCustomTags 为内置官方插件提供启动前/单测兜底默认声明；
// 正常运行时会由 app.syncExtensionSanitizeTags 从各插件 info.json 与数据库账本动态刷新合并。
var defaultBuiltinCustomTags = []CustomTagSpec{
	{
		Tag:      "fanke-img",
		Attrs:    []string{"class", "alt", "title", "loading", "decoding", "width", "height", "srcset", "sizes", "data-orig", "des_pos", "des_sty", "des"},
		URLAttrs: []string{"src"},
	},
	{
		Tag:      "social-card",
		Attrs:    []string{"platform", "title", "subtitle", "description", "desc", "badge", "stat1", "stat2"},
		URLAttrs: []string{"url", "avatar"},
	},
	{
		Tag:   "fanke-friend-links",
		Attrs: []string{"group", "columns", "layout", "title", "show_status"},
	},
	{
		Tag:   "fanke-code",
		Attrs: []string{"class", "lang", "title", "theme", "highlight", "linenumbers", "startline", "wrap"},
	},
	{
		Tag: "icp-overseas",
	},
}

var activePolicy atomic.Pointer[bluemonday.Policy]
var activeSiteHost atomic.Value // string

func init() {
	activeSiteHost.Store("")
	activePolicy.Store(buildPolicy(nil))
}

// SetSiteHost 配置当前站点主机名（接受纯域名或完整 URL），用于区分站内链接与外部链接。
// 站内链接不会自动添加 rel="nofollow" 或强制新标签打开。
func SetSiteHost(raw string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		activeSiteHost.Store("")
		return
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Host != "" {
			s = u.Hostname()
		}
	} else if strings.HasPrefix(s, "//") {
		if u, err := url.Parse("https:" + s); err == nil && u.Host != "" {
			s = u.Hostname()
		}
	} else {
		if i := strings.IndexByte(s, '/'); i >= 0 {
			s = s[:i]
		}
		if u, err := url.Parse("https://" + s); err == nil && u.Hostname() != "" {
			s = u.Hostname()
		}
	}
	activeSiteHost.Store(strings.ToLower(strings.TrimPrefix(s, "www.")))
}

func currentSiteHost() string {
	v, _ := activeSiteHost.Load().(string)
	return v
}

// SetCustomTags 根据插件账本声明动态重建并原子切换 bluemonday 消毒策略，无需重启后端或改代码。
func SetCustomTags(specs []CustomTagSpec) {
	activePolicy.Store(buildPolicy(specs))
}

func buildPolicy(extra []CustomTagSpec) *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowElements("pre", "code", "table", "thead", "tbody", "tr", "th", "td", "figure", "figcaption", "del", "s", "sup", "sub", "hr", imageBridgeTag)
	p.AllowNoAttrs().OnElements(imageBridgeTag)
	p.AllowAttrs("class").OnElements("code", "pre", "span", "div", "table", "th", "td", "figure", "img", "a", "p", "h1", "h2", "h3", "h4", "h5", "h6")
	p.AllowAttrs("data-lang", "data-language", "data-title", "data-highlight", "data-theme").OnElements("pre", "code")
	p.AllowAttrs("id").OnElements("h1", "h2", "h3", "h4", "h5", "h6")
	p.AllowAttrs("src", "alt", "title", "loading", "decoding", "width", "height", "srcset", "sizes", "data-orig", "des_pos", "des_sty", "des").OnElements("img")
	p.AllowAttrs("style").OnElements("p", "div", "span", "h1", "h2", "h3", "h4", "h5", "h6", "img", "table", "th", "td", "figure", "figcaption", "video")
	p.AllowStyles("text-align").Globally()
	p.AllowStyles("color", "background-color", "font-weight", "font-style", "text-decoration", "width", "height").OnElements("p", "div", "span", "img", "table", "th", "td", "figure", "figcaption")
	p.AllowStyles("display").Matching(regexp.MustCompile(`^(block|inline-block)$`)).OnElements("video")
	p.AllowStyles("margin-left", "margin-right").Matching(regexp.MustCompile(`^(auto|0|0px)$`)).OnElements("video")
	p.AllowStyles("margin").Matching(regexp.MustCompile(`^(auto|(0|[0-9]+(\.[0-9]+)?(em|px|rem)?)\s+auto)$`)).OnElements("video")
	p.AllowAttrs("href", "title", "target", "rel").OnElements("a")
	p.AllowAttrs("start", "reversed").OnElements("ol")
	// 原生视频与来源白名单 iframe（核心策略放行，遵循不通过插件 sanitize_tags 劫持标准标签的不变量）
	p.AllowElements("video", "source", "iframe")
	p.AllowAttrs(
		"src", "poster",
		"data-src-landscape", "data-src-portrait", "data-src-square",
		"data-poster-landscape", "data-poster-portrait", "data-poster-square",
	).Matching(safeSocialURLRe).OnElements("video")
	p.AllowAttrs("controls", "preload", "playsinline", "muted", "loop", "width", "height", "class").OnElements("video")
	p.AllowAttrs("src").Matching(safeSocialURLRe).OnElements("source")
	p.AllowAttrs("type").OnElements("source")
	p.AllowAttrs("src").Matching(safeVideoIframeSrcRe).OnElements("iframe")
	p.AllowAttrs("width", "height", "title", "loading", "frameborder", "scrolling", "allowfullscreen", "referrerpolicy", "sandbox").OnElements("iframe")
	// 禁止 bluemonday 对所有 <a>（含站内链接）无差别添加 rel="nofollow"；
	// 改由 applyExternalLinkPolicy 仅对外链施加 rel="nofollow noopener" 与 target="_blank"。
	p.RequireNoFollowOnLinks(false)

	// 合并内置默认声明与插件账本动态声明（同名以插件账本为准）
	merged := make(map[string]CustomTagSpec, len(defaultBuiltinCustomTags)+len(extra))
	for _, spec := range defaultBuiltinCustomTags {
		merged[spec.Tag] = spec
	}
	for _, spec := range extra {
		tag := strings.ToLower(strings.TrimSpace(spec.Tag))
		if !IsValidCustomTagName(tag) {
			continue
		}
		spec.Tag = tag
		merged[tag] = spec
	}

	for tag, spec := range merged {
		p.AllowElements(tag)
		if spec.AllowNoAttrs == nil || *spec.AllowNoAttrs {
			p.AllowNoAttrs().OnElements(tag)
		}
		var safeAttrs []string
		for _, a := range spec.Attrs {
			a = strings.ToLower(strings.TrimSpace(a))
			if IsSafeCustomAttrName(a) {
				safeAttrs = append(safeAttrs, a)
			}
		}
		if len(safeAttrs) > 0 {
			p.AllowAttrs(safeAttrs...).OnElements(tag)
		}
		var safeURLAttrs []string
		for _, a := range spec.URLAttrs {
			a = strings.ToLower(strings.TrimSpace(a))
			if IsSafeCustomAttrName(a) {
				safeURLAttrs = append(safeURLAttrs, a)
			}
		}
		if len(safeURLAttrs) > 0 {
			p.AllowAttrs(safeURLAttrs...).Matching(safeSocialURLRe).OnElements(tag)
		}
	}
	return p
}

// SanitizeHTML 对正文 HTML 进行安全消毒（并仅对外链施加 rel="nofollow noopener" 与 target="_blank"）。
func SanitizeHTML(src string) string {
	return sanitize(src)
}

func sanitize(src string) string {
	bridged := bridgeImages(src)
	clean := restoreImages(activePolicy.Load().Sanitize(bridged))
	clean = applyExternalLinkPolicy(clean, currentSiteHost())
	return applyIframePolicy(clean)
}

// applyIframePolicy 清理 bluemonday 剥离 src 后残留的空 <iframe> 标签，
// 并对通过白名单校验的 B站/YouTube <iframe> 强制施加安全 sandbox、referrerpolicy 与懒加载。
func applyIframePolicy(src string) string {
	if !strings.Contains(strings.ToLower(src), "<iframe") {
		return src
	}
	t := html.NewTokenizer(strings.NewReader(src))
	var out strings.Builder
	dropDepth := 0
	for {
		typ := t.Next()
		if typ == html.ErrorToken {
			if dropDepth == 0 {
				out.Write(t.Raw())
			}
			break
		}
		if dropDepth > 0 {
			if typ == html.StartTagToken {
				name, _ := t.TagName()
				if strings.EqualFold(string(name), "iframe") {
					dropDepth++
				}
			} else if typ == html.EndTagToken {
				name, _ := t.TagName()
				if strings.EqualFold(string(name), "iframe") {
					dropDepth--
				}
			}
			continue
		}
		if typ != html.StartTagToken && typ != html.SelfClosingTagToken {
			out.Write(t.Raw())
			continue
		}
		tok := t.Token()
		if !strings.EqualFold(tok.Data, "iframe") {
			out.Write(t.Raw())
			continue
		}
		iframeSrc := ""
		sandboxIdx, refIdx, loadIdx := -1, -1, -1
		for i, a := range tok.Attr {
			switch strings.ToLower(a.Key) {
			case "src":
				iframeSrc = strings.TrimSpace(a.Val)
			case "sandbox":
				sandboxIdx = i
			case "referrerpolicy":
				refIdx = i
			case "loading":
				loadIdx = i
			}
		}
		if !safeVideoIframeSrcRe.MatchString(iframeSrc) {
			if typ == html.StartTagToken {
				dropDepth = 1
			}
			continue
		}
		const safeSandbox = "allow-scripts allow-same-origin allow-presentation"
		const safeReferrer = "strict-origin-when-cross-origin"
		if sandboxIdx >= 0 {
			tok.Attr[sandboxIdx].Val = safeSandbox
		} else {
			tok.Attr = append(tok.Attr, html.Attribute{Key: "sandbox", Val: safeSandbox})
		}
		if refIdx >= 0 {
			tok.Attr[refIdx].Val = safeReferrer
		} else {
			tok.Attr = append(tok.Attr, html.Attribute{Key: "referrerpolicy", Val: safeReferrer})
		}
		if loadIdx >= 0 {
			if strings.TrimSpace(tok.Attr[loadIdx].Val) == "" {
				tok.Attr[loadIdx].Val = "lazy"
			}
		} else {
			tok.Attr = append(tok.Attr, html.Attribute{Key: "loading", Val: "lazy"})
		}
		out.WriteString(tok.String())
	}
	return out.String()
}

func isExternalHref(href, siteHost string) bool {
	h := strings.TrimSpace(href)
	if h == "" || strings.HasPrefix(h, "#") || strings.HasPrefix(h, "?") {
		return false
	}
	if strings.HasPrefix(h, "/") && !strings.HasPrefix(h, "//") {
		return false
	}
	low := strings.ToLower(h)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") && !strings.HasPrefix(h, "//") {
		return false
	}
	parseTarget := h
	if strings.HasPrefix(h, "//") {
		parseTarget = "https:" + h
	}
	u, err := url.Parse(parseTarget)
	if err != nil || u.Host == "" {
		return false
	}
	if siteHost == "" {
		return true
	}
	targetHost := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	return targetHost != siteHost
}

func mergeRelTokens(existing string, required ...string) string {
	var tokens []string
	seen := map[string]bool{}
	for _, tok := range strings.Fields(existing) {
		low := strings.ToLower(tok)
		if !seen[low] {
			seen[low] = true
			tokens = append(tokens, low)
		}
	}
	for _, tok := range required {
		low := strings.ToLower(tok)
		if !seen[low] {
			seen[low] = true
			tokens = append(tokens, low)
		}
	}
	return strings.Join(tokens, " ")
}

func applyExternalLinkPolicy(src, siteHost string) string {
	if !strings.Contains(strings.ToLower(src), "<a") {
		return src
	}
	t := html.NewTokenizer(strings.NewReader(src))
	var out strings.Builder
	for {
		typ := t.Next()
		if typ == html.ErrorToken {
			out.Write(t.Raw())
			break
		}
		if typ != html.StartTagToken {
			out.Write(t.Raw())
			continue
		}
		tok := t.Token()
		if tok.Data != "a" {
			out.Write(t.Raw())
			continue
		}
		href := ""
		relIdx := -1
		targetIdx := -1
		for i, a := range tok.Attr {
			switch a.Key {
			case "href":
				href = a.Val
			case "rel":
				relIdx = i
			case "target":
				targetIdx = i
			}
		}
		if isExternalHref(href, siteHost) {
			if relIdx >= 0 {
				tok.Attr[relIdx].Val = mergeRelTokens(tok.Attr[relIdx].Val, "nofollow", "noopener")
			} else {
				tok.Attr = append(tok.Attr, html.Attribute{Key: "rel", Val: "nofollow noopener"})
			}
			if targetIdx < 0 {
				tok.Attr = append(tok.Attr, html.Attribute{Key: "target", Val: "_blank"})
			} else if tok.Attr[targetIdx].Val == "" {
				tok.Attr[targetIdx].Val = "_blank"
			}
			out.WriteString(tok.String())
			continue
		}
		out.Write(t.Raw())
	}
	return out.String()
}

// bridgeImages 使用分词器，避免将注释和 script/style 文本误判为标记。
// 仅转换精确的 img-开始、文本、img-结束序列。
func bridgeImages(src string) string {
	t := html.NewTokenizer(strings.NewReader(src))
	var out strings.Builder
	var img, des string
	for {
		typ := t.Next()
		if typ == html.ErrorToken {
			if img != "" {
				out.WriteString(img)
				out.WriteString(des)
			}
			out.WriteString(string(t.Raw()))
			break
		}
		raw := string(t.Raw())
		if img == "" {
			if typ == html.StartTagToken {
				name, _ := t.TagName()
				if strings.EqualFold(string(name), "img") {
					img = raw
					continue
				}
			}
			out.WriteString(raw)
			continue
		}
		if typ == html.StartTagToken {
			name, _ := t.TagName()
			if strings.EqualFold(string(name), "img") {
				out.WriteString(img)
				out.WriteString(des)
				img, des = raw, ""
				continue
			}
		}
		if des == "" && typ == html.TextToken {
			des = raw
			continue
		}
		if typ == html.EndTagToken {
			name, _ := t.TagName()
			if strings.EqualFold(string(name), "img") {
				out.WriteString("<" + imageBridgeTag + ">" + img + des + raw + "</" + imageBridgeTag + ">")
				img, des = "", ""
				continue
			}
		}
		out.WriteString(img)
		out.WriteString(des)
		img, des = "", ""
		out.WriteString(raw)
	}
	return out.String()
}

func restoreImages(src string) string {
	t := html.NewTokenizer(strings.NewReader(src))
	var out strings.Builder
	var inner strings.Builder
	inWrapper := false
	hasImage := false
	for {
		typ := t.Next()
		if typ == html.ErrorToken {
			if inWrapper {
				if hasImage {
					out.WriteString(inner.String())
					out.WriteString("</img>")
				}
			} else {
				out.WriteString(string(t.Raw()))
			}
			break
		}
		raw := string(t.Raw())
		if !inWrapper && typ == html.StartTagToken {
			name, _ := t.TagName()
			if strings.EqualFold(string(name), imageBridgeTag) {
				inWrapper, hasImage = true, false
				inner.Reset()
				continue
			}
		}
		if inWrapper {
			if typ == html.StartTagToken || typ == html.SelfClosingTagToken {
				name, _ := t.TagName()
				if strings.EqualFold(string(name), "img") {
					hasImage = true
				}
			}
			if typ == html.EndTagToken {
				name, _ := t.TagName()
				if strings.EqualFold(string(name), imageBridgeTag) {
					if hasImage {
						out.WriteString(inner.String())
						out.WriteString("</img>")
					}
					inWrapper = false
					continue
				}
			}
			inner.WriteString(raw)
			continue
		}
		out.WriteString(raw)
	}
	return out.String()
}
