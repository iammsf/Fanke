package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"fanke/backend/internal/render"
)

const (
	maxPageBlocks     = 80
	maxTotalTreeNodes = 160
	maxTreeDepth      = 4
)

var allowedPageBlockTypes = map[string]bool{
	"container": true,
	"columns":   true,
	"hero":      true,
	"heading":   true,
	"paragraph": true,
	"richtext":  true,
	"button":    true,
	"link":      true,
	"image":     true,
	"video":     true,
	"split":     true,
	"cards":     true,
	"faq":       true,
	"gallery":     true,
	"cta":         true,
	"spacer":      true,
	"plugin_node": true,
}

var (
	safeColorRe         = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|rgba?\([0-9.,%\s]+\)|transparent)$`)
	pluginNodeTagRe     = regexp.MustCompile(`^[a-z][a-z0-9]*-[a-z0-9-]+$`)
	pluginNodeAttrKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
	pluginNodeURLAttrs  = map[string]bool{
		"src": true, "href": true, "poster": true, "url": true, "avatar": true,
		"data-orig": true, "data-src": true, "data-lazy-src": true, "data-original": true,
	}
)

type pageLayoutTheme struct {
	MaxWidth string `json:"maxWidth,omitempty"`
	BgColor  string `json:"bgColor,omitempty"`
}

type pageBlockStyle struct {
	// 排版
	FontSize      *int    `json:"fontSize,omitempty"`
	FontWeight    string  `json:"fontWeight,omitempty"`
	LineHeight    float64 `json:"lineHeight,omitempty"`
	LetterSpacing *int    `json:"letterSpacing,omitempty"`
	Align         string  `json:"align,omitempty"`
	TextColor     string  `json:"textColor,omitempty"`

	// 尺寸与间距（兼容旧 paddingY，同时支持四向像素控制）
	MaxWidth      string `json:"maxWidth,omitempty"`
	PaddingY      string `json:"paddingY,omitempty"`
	PaddingTop    *int   `json:"paddingTop,omitempty"`
	PaddingBottom *int   `json:"paddingBottom,omitempty"`
	PaddingLeft   *int   `json:"paddingLeft,omitempty"`
	PaddingRight  *int   `json:"paddingRight,omitempty"`
	MarginTop     *int   `json:"marginTop,omitempty"`
	MarginBottom  *int   `json:"marginBottom,omitempty"`

	// 背景与边框（兼容旧 radius，同时支持完整边框与圆角像素）
	BgColor      string `json:"bgColor,omitempty"`
	BgImage      string `json:"bgImage,omitempty"`
	BgSize       string `json:"bgSize,omitempty"`
	BorderWidth  *int   `json:"borderWidth,omitempty"`
	BorderStyle  string `json:"borderStyle,omitempty"`
	BorderColor  string `json:"borderColor,omitempty"`
	Radius       string `json:"radius,omitempty"`
	BorderRadius *int   `json:"borderRadius,omitempty"`

	// 视觉效果
	Shadow  string `json:"shadow,omitempty"`
	Opacity *int   `json:"opacity,omitempty"`
}

type pageBlockItem struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Data     map[string]any  `json:"data"`
	Style    pageBlockStyle  `json:"style,omitempty"`
	Children []pageBlockItem `json:"children,omitempty"`
	Slots    [][]pageBlockItem `json:"slots,omitempty"`
}

type pageLayoutDoc struct {
	Version int             `json:"version"`
	Theme   pageLayoutTheme `json:"theme,omitempty"`
	Blocks  []pageBlockItem `json:"blocks"`
}

func sanitizeColor(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return ""
	}
	if safeColorRe.MatchString(s) {
		return s
	}
	return ""
}

func sanitizeEnum(v string, fallback string, allowed ...string) string {
	s := strings.TrimSpace(v)
	for _, opt := range allowed {
		if s == opt {
			return s
		}
	}
	return fallback
}

func clampIntPtr(p *int, minVal, maxVal int) *int {
	if p == nil {
		return nil
	}
	v := *p
	if v < minVal {
		v = minVal
	}
	if v > maxVal {
		v = maxVal
	}
	return &v
}

func sanitizeStyle(st *pageBlockStyle) {
	if st == nil {
		return
	}
	// 排版
	st.FontSize = clampIntPtr(st.FontSize, 12, 72)
	st.FontWeight = sanitizeEnum(st.FontWeight, "", "", "400", "500", "600", "700")
	if st.LineHeight < 0 || st.LineHeight > 3.5 {
		st.LineHeight = 0
	} else if st.LineHeight > 0 && st.LineHeight < 1.0 {
		st.LineHeight = 1.0
	}
	st.LetterSpacing = clampIntPtr(st.LetterSpacing, -2, 12)
	st.Align = sanitizeEnum(st.Align, "", "", "left", "center", "right", "justify")
	st.TextColor = sanitizeColor(st.TextColor)

	// 尺寸与间距
	st.MaxWidth = sanitizeEnum(st.MaxWidth, "", "", "100%", "1120px", "960px", "800px", "640px")
	st.PaddingY = sanitizeEnum(st.PaddingY, "md", "none", "sm", "md", "lg")
	st.PaddingTop = clampIntPtr(st.PaddingTop, 0, 160)
	st.PaddingBottom = clampIntPtr(st.PaddingBottom, 0, 160)
	st.PaddingLeft = clampIntPtr(st.PaddingLeft, 0, 160)
	st.PaddingRight = clampIntPtr(st.PaddingRight, 0, 160)
	st.MarginTop = clampIntPtr(st.MarginTop, 0, 160)
	st.MarginBottom = clampIntPtr(st.MarginBottom, 0, 160)

	// 背景与边框
	st.BgColor = sanitizeColor(st.BgColor)
	st.BgImage = sanitizePageBlockURL(st.BgImage)
	st.BgSize = sanitizeEnum(st.BgSize, "", "", "cover", "contain")
	st.BorderWidth = clampIntPtr(st.BorderWidth, 0, 12)
	st.BorderStyle = sanitizeEnum(st.BorderStyle, "", "", "none", "solid", "dashed", "dotted")
	st.BorderColor = sanitizeColor(st.BorderColor)
	st.Radius = sanitizeEnum(st.Radius, "md", "none", "sm", "md", "lg")
	st.BorderRadius = clampIntPtr(st.BorderRadius, 0, 64)

	// 效果
	st.Shadow = sanitizeEnum(st.Shadow, "", "", "none", "sm", "md", "lg")
	st.Opacity = clampIntPtr(st.Opacity, 10, 100)
}

func sanitizePageBlockURL(raw any) string {
	s, ok := raw.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return s
	}
	for _, prefix := range []string{"http://", "https://", "mailto:", "tel:"} {
		if strings.HasPrefix(lower, prefix) {
			return s
		}
	}
	return ""
}

func stringVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func sanitizeBlockData(blockType string, in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	out := cloneMap(in)
	switch blockType {
	case "hero":
		out["bgImage"] = sanitizePageBlockURL(in["bgImage"])
		out["ctaHref"] = sanitizePageBlockURL(in["ctaHref"])
		out["secondaryHref"] = sanitizePageBlockURL(in["secondaryHref"])
	case "paragraph", "richtext":
		out["html"] = render.SanitizeHTML(stringVal(in, "html"))
	case "button":
		if items, ok := in["items"].([]any); ok {
			cleaned := make([]any, 0, len(items))
			for _, rawItem := range items {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				cp := cloneMap(item)
				cp["href"] = sanitizePageBlockURL(item["href"])
				cp["bgColor"] = sanitizeColor(stringVal(item, "bgColor"))
				cp["textColor"] = sanitizeColor(stringVal(item, "textColor"))
				cleaned = append(cleaned, cp)
			}
			out["items"] = cleaned
		}
	case "link":
		if items, ok := in["items"].([]any); ok {
			cleaned := make([]any, 0, len(items))
			for _, rawItem := range items {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				cp := cloneMap(item)
				cp["href"] = sanitizePageBlockURL(item["href"])
				cleaned = append(cleaned, cp)
			}
			out["items"] = cleaned
		}
	case "image":
		out["src"] = sanitizePageBlockURL(in["src"])
		out["href"] = sanitizePageBlockURL(in["href"])
	case "video":
		out["src"] = sanitizePageBlockURL(in["src"])
		out["poster"] = sanitizePageBlockURL(in["poster"])
	case "split":
		out["image"] = sanitizePageBlockURL(in["image"])
		out["ctaHref"] = sanitizePageBlockURL(in["ctaHref"])
		out["html"] = render.SanitizeHTML(stringVal(in, "html"))
	case "columns":
		if items, ok := in["items"].([]any); ok {
			cleaned := make([]any, 0, len(items))
			for _, rawItem := range items {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				cp := cloneMap(item)
				cp["image"] = sanitizePageBlockURL(item["image"])
				cp["ctaHref"] = sanitizePageBlockURL(item["ctaHref"])
				cp["html"] = render.SanitizeHTML(stringVal(item, "html"))
				cp["bgColor"] = sanitizeColor(stringVal(item, "bgColor"))
				cleaned = append(cleaned, cp)
			}
			out["items"] = cleaned
		}
	case "cards":
		if items, ok := in["items"].([]any); ok {
			cleaned := make([]any, 0, len(items))
			for _, rawItem := range items {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				cp := cloneMap(item)
				cp["image"] = sanitizePageBlockURL(item["image"])
				cp["href"] = sanitizePageBlockURL(item["href"])
				cleaned = append(cleaned, cp)
			}
			out["items"] = cleaned
		}
	case "faq":
		if items, ok := in["items"].([]any); ok {
			cleaned := make([]any, 0, len(items))
			for _, rawItem := range items {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				cp := cloneMap(item)
				cp["answer"] = render.SanitizeHTML(stringVal(item, "answer"))
				cleaned = append(cleaned, cp)
			}
			out["items"] = cleaned
		}
	case "gallery":
		if items, ok := in["items"].([]any); ok {
			cleaned := make([]any, 0, len(items))
			for _, rawItem := range items {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				cp := cloneMap(item)
				cp["src"] = sanitizePageBlockURL(item["src"])
				cleaned = append(cleaned, cp)
			}
			out["items"] = cleaned
		}
	case "cta":
		out["ctaHref"] = sanitizePageBlockURL(in["ctaHref"])
	case "spacer":
		out["lineColor"] = sanitizeColor(stringVal(in, "lineColor"))
	case "plugin_node":
		return sanitizePluginNodeData(in)
	}
	return out
}

func stripControlRunes(s string, maxRunes int) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0x7f {
			continue
		}
		if count >= maxRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

func sanitizePluginNodeData(in map[string]any) map[string]any {
	tag := strings.ToLower(strings.TrimSpace(stringVal(in, "tag")))
	if len(tag) > 64 || !pluginNodeTagRe.MatchString(tag) {
		return map[string]any{}
	}
	attrs := map[string]string{}
	if rawAttrs, ok := in["attrs"].(map[string]any); ok {
		for rawK, rawV := range rawAttrs {
			if len(attrs) >= 32 {
				break
			}
			k := strings.ToLower(strings.TrimSpace(rawK))
			if !pluginNodeAttrKeyRe.MatchString(k) {
				continue
			}
			if strings.HasPrefix(k, "on") || k == "style" || k == "srcdoc" {
				continue
			}
			v := fmt.Sprintf("%v", rawV)
			if rawV == nil {
				v = ""
			}
			if pluginNodeURLAttrs[k] {
				v = sanitizePageBlockURL(v)
				if v == "" {
					continue
				}
			} else {
				v = stripControlRunes(v, 512)
			}
			attrs[k] = v
		}
	}
	caption := stripControlRunes(strings.TrimSpace(stringVal(in, "caption")), 1000)
	return map[string]any{
		"tag":     tag,
		"attrs":   attrs,
		"caption": caption,
	}
}

func sanitizeBlockTree(blocks []pageBlockItem, depth int, totalCount *int) ([]pageBlockItem, error) {
	if depth > maxTreeDepth {
		return nil, fmt.Errorf("页面区块嵌套深度不能超过 %d 层", maxTreeDepth)
	}
	kept := make([]pageBlockItem, 0, len(blocks))
	for i := range blocks {
		*totalCount += 1
		if *totalCount > maxTotalTreeNodes {
			return nil, fmt.Errorf("单个页面总节点数不能超过 %d 个", maxTotalTreeNodes)
		}
		b := blocks[i]
		b.Type = strings.TrimSpace(b.Type)
		if !allowedPageBlockTypes[b.Type] {
			return nil, fmt.Errorf("不支持的页面区块类型: %s", b.Type)
		}
		b.ID = strings.TrimSpace(b.ID)
		if b.ID == "" {
			b.ID = fmt.Sprintf("blk-%d-%d", depth, i+1)
		}
		sanitizeStyle(&b.Style)
		b.Data = sanitizeBlockData(b.Type, b.Data)
		if b.Type == "plugin_node" && stringVal(b.Data, "tag") == "" {
			continue
		}

		if b.Type == "container" {
			if b.Children == nil {
				b.Children = []pageBlockItem{}
			}
			var err error
			b.Children, err = sanitizeBlockTree(b.Children, depth+1, totalCount)
			if err != nil {
				return nil, err
			}
		} else {
			b.Children = nil
		}

		if b.Type == "columns" {
			if len(b.Slots) > 4 {
				b.Slots = b.Slots[:4]
			}
			for s := range b.Slots {
				if b.Slots[s] == nil {
					b.Slots[s] = []pageBlockItem{}
				}
				var err error
				b.Slots[s], err = sanitizeBlockTree(b.Slots[s], depth+1, totalCount)
				if err != nil {
					return nil, err
				}
			}
		} else {
			b.Slots = nil
		}
		kept = append(kept, b)
	}
	return kept, nil
}

// sanitizePageBlocks 校验并清洗可视化页面区块 JSON。
func sanitizePageBlocks(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var doc pageLayoutDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("页面区块 JSON 格式错误")
	}
	if len(doc.Blocks) > maxPageBlocks {
		return nil, fmt.Errorf("单个页面顶层最多支持 %d 个区块", maxPageBlocks)
	}
	if doc.Version <= 0 {
		doc.Version = 1
	}
	doc.Theme.BgColor = sanitizeColor(doc.Theme.BgColor)
	doc.Theme.MaxWidth = sanitizeEnum(doc.Theme.MaxWidth, "1120px", "880px", "1040px", "1120px", "1280px", "100%")
	if doc.Blocks == nil {
		doc.Blocks = []pageBlockItem{}
	}
	totalCount := 0
	var err error
	doc.Blocks, err = sanitizeBlockTree(doc.Blocks, 1, &totalCount)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("序列化页面区块失败")
	}
	return json.RawMessage(encoded), nil
}

func buildEditorMetaPatch(editorMode string, pageBlocks json.RawMessage) ([]byte, error) {
	patch := map[string]any{
		"editor_mode": editorMode,
	}
	if len(pageBlocks) > 0 && string(pageBlocks) != "null" {
		patch["page_blocks"] = json.RawMessage(pageBlocks)
	}
	return json.Marshal(patch)
}

func extractEditorMeta(metaBytes []byte) (string, json.RawMessage) {
	editorMode := "richtext"
	if len(metaBytes) == 0 {
		return editorMode, nil
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(metaBytes, &rawMap); err != nil {
		return editorMode, nil
	}
	if modeRaw, ok := rawMap["editor_mode"]; ok {
		var mode string
		if json.Unmarshal(modeRaw, &mode) == nil && (mode == "builder" || mode == "richtext") {
			editorMode = mode
		}
	}
	if pb, ok := rawMap["page_blocks"]; ok {
		trimmed := strings.TrimSpace(string(pb))
		if trimmed != "" && trimmed != "null" {
			return editorMode, pb
		}
	}
	return editorMode, nil
}
