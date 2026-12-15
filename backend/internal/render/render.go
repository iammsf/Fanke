// Package render 将 Markdown 渲染为经消毒的 HTML(代码块保留 language-* class 供前端 Shiki 高亮)。
package render

import (
	"bytes"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
	html "golang.org/x/net/html"
)

var safeSocialURLRe = regexp.MustCompile(`^((?i)https?://[^\s"'<>]+|/([^/\\\s"'<>][^\s"'<>]*)?)$`)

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

func init() {
	activePolicy.Store(buildPolicy(nil))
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
	p.AllowAttrs("style").OnElements("p", "div", "span", "h1", "h2", "h3", "h4", "h5", "h6", "img", "table", "th", "td", "figure", "figcaption")
	p.AllowStyles("text-align").Globally()
	p.AllowStyles("color", "background-color", "font-weight", "font-style", "text-decoration", "width", "height").OnElements("p", "div", "span", "img", "table", "th", "td", "figure", "figcaption")
	p.AllowAttrs("href", "title", "target", "rel").OnElements("a")
	p.AllowAttrs("start", "reversed").OnElements("ol")
	p.AddTargetBlankToFullyQualifiedLinks(true)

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

var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Table, extension.Typographer, extension.Footnote),
	goldmark.WithRendererOptions(goldmarkhtml.WithUnsafe()),
)

// Markdown 渲染并消毒。
func Markdown(src string) (string, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "", err
	}
	return sanitize(buf.String()), nil
}

// HTML 仅消毒(用于导入的 Gutenberg 残留 HTML)。
func SanitizeHTML(src string) string {
	return sanitize(src)
}

func sanitize(src string) string {
	bridged := bridgeImages(src)
	return restoreImages(activePolicy.Load().Sanitize(bridged))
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
