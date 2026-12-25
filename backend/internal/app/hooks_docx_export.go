package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"fanke/backend/internal/netutil"
	"fanke/backend/internal/repo"
	"golang.org/x/image/webp"
	xhtml "golang.org/x/net/html"
)

const (
	docxMIME           = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	docxMaxImageBytes  = 10 << 20   // 10 MiB
	docxMaxImagePixels = 25_000_000 // ~5000x5000 cap against decompression bombs
	docxMaxImages      = 60         // per-document embedded image cap
	docxMaxWidthEMU    = 5300000    // ~5.8 in, fits standard A4 with 1 in margins
	docxMaxHeightEMU   = 7500000    // ~8.2 in, fits standard A4 page height
	docxExportTimeout  = 45 * time.Second
)

var (
	docxHexColorRe = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	docxUnsafeName = regexp.MustCompile(`[\\/:*?"<>|\r\n\t]+`)
)

func init() {
	RegisterHook(&Hook{
		Name:        "docx_export.generate",
		Description: "将文章纯 HTML 正文导出为标准 OOXML .docx 文件（base64 返回，供抖音创作者中心一键导入等场景使用）",
		Public:      false,
		Fn:          hookDocxExportGenerate,
	})
}

type docxExportReq struct {
	PostID      int64    `json:"post_id"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	ContentHTML string   `json:"content_html"`
	StripTags   []string `json:"strip_tags"`
}

type docxExportResp struct {
	Filename      string   `json:"filename"`
	MIME          string   `json:"mime"`
	ContentBase64 string   `json:"content_base64"`
	SizeBytes     int      `json:"size_bytes"`
	ImageCount    int      `json:"image_count"`
	Warnings      []string `json:"warnings,omitempty"`
}

type docxRel struct {
	ID       string
	Type     string
	Target   string
	External bool
}

type docxMedia struct {
	Name        string
	ContentType string
	Data        []byte
}

type docxRunStyle struct {
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	Code      bool
	Color     string
	Fill      string
	Href      string
}

type docxBuilder struct {
	body      strings.Builder
	rels      []docxRel
	media     []docxMedia
	mediaExts map[string]string
	nextRelID int
	nextImgID int
	warnings  []string
	fetchImg  func(ctx context.Context, src string) ([]byte, error)
	stripTags map[string]bool
	ctx       context.Context
}

func newDocxBuilder(ctx context.Context, stripTags []string, fetchImg func(context.Context, string) ([]byte, error)) *docxBuilder {
	st := map[string]bool{}
	for _, t := range stripTags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" {
			st[t] = true
		}
	}
	return &docxBuilder{
		mediaExts: map[string]string{},
		nextRelID: 2, // rId1 reserved for styles.xml
		nextImgID: 1,
		fetchImg:  fetchImg,
		stripTags: st,
		ctx:       ctx,
	}
}

func (b *docxBuilder) addRel(relType, target string, external bool) string {
	id := fmt.Sprintf("rId%d", b.nextRelID)
	b.nextRelID++
	b.rels = append(b.rels, docxRel{
		ID:       id,
		Type:     relType,
		Target:   target,
		External: external,
	})
	return id
}

// normalizeDocxImage sniffs actual image bytes via http.DetectContentType and enforces
// a strict allowlist (PNG/JPEG/GIF/WebP -> PNG). Never trusts URL suffixes or data: subtypes.
func normalizeDocxImage(data []byte) ([]byte, string, string, int, int, error) {
	if len(data) == 0 {
		return nil, "", "", 0, 0, errors.New("empty image data")
	}
	sniffed := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	switch sniffed {
	case "image/png", "image/jpeg", "image/gif":
		ext := "png"
		if sniffed == "image/jpeg" {
			ext = "jpg"
		} else if sniffed == "image/gif" {
			ext = "gif"
		}
		w, h := 800, 450
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
			if int64(cfg.Width)*int64(cfg.Height) > docxMaxImagePixels {
				return nil, "", "", 0, 0, errors.New("image pixel dimensions exceed limit")
			}
			w, h = cfg.Width, cfg.Height
		}
		return data, ext, sniffed, w, h, nil
	case "image/webp":
		cfg, err := webp.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return nil, "", "", 0, 0, errors.New("invalid webp image")
		}
		if int64(cfg.Width)*int64(cfg.Height) > docxMaxImagePixels {
			return nil, "", "", 0, 0, errors.New("webp pixel dimensions exceed limit")
		}
		img, err := webp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, "", "", 0, 0, fmt.Errorf("webp decode failed: %w", err)
		}
		var pngBuf bytes.Buffer
		if err := png.Encode(&pngBuf, img); err != nil {
			return nil, "", "", 0, 0, fmt.Errorf("webp to png encode failed: %w", err)
		}
		return pngBuf.Bytes(), "png", "image/png", cfg.Width, cfg.Height, nil
	default:
		return nil, "", "", 0, 0, fmt.Errorf("unsupported image content type: %s", sniffed)
	}
}

func (b *docxBuilder) addImage(data []byte) (relID string, cx, cy int64, err error) {
	normData, ext, contentType, w, h, err := normalizeDocxImage(data)
	if err != nil {
		return "", 0, 0, err
	}
	name := fmt.Sprintf("image%d.%s", b.nextImgID, ext)
	b.nextImgID++
	b.media = append(b.media, docxMedia{Name: name, ContentType: contentType, Data: normData})
	b.mediaExts[ext] = contentType
	relID = b.addRel("http://schemas.openxmlformats.org/officeDocument/2006/relationships/image", "media/"+name, false)

	const emuPerPx = 9525
	cx = int64(w) * emuPerPx
	cy = int64(h) * emuPerPx
	if cx > docxMaxWidthEMU && cx > 0 {
		scale := float64(docxMaxWidthEMU) / float64(cx)
		cx = docxMaxWidthEMU
		cy = int64(float64(cy) * scale)
	}
	if cy > docxMaxHeightEMU && cy > 0 {
		scale := float64(docxMaxHeightEMU) / float64(cy)
		cy = docxMaxHeightEMU
		cx = int64(float64(cx) * scale)
	}
	if cx < 19050 {
		cx = 19050
	}
	if cy < 19050 {
		cy = 19050
	}
	return relID, cx, cy, nil
}

func xmlEsc(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func normalizeDocxColor(raw string) string {
	raw = strings.TrimSpace(raw)
	if !docxHexColorRe.MatchString(raw) {
		return ""
	}
	h := strings.TrimPrefix(raw, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	return strings.ToUpper(h)
}

func parseInlineStyle(style string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(style, ";") {
		idx := strings.IndexByte(part, ':')
		if idx <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(part[:idx]))
		v := strings.TrimSpace(part[idx+1:])
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

func getAttr(n *xhtml.Node, key string) string {
	key = strings.ToLower(key)
	for _, a := range n.Attr {
		if strings.ToLower(a.Key) == key {
			return a.Val
		}
	}
	return ""
}

func alignFromNode(n *xhtml.Node) string {
	st := parseInlineStyle(getAttr(n, "style"))
	switch strings.ToLower(st["text-align"]) {
	case "center":
		return "center"
	case "right":
		return "right"
	case "justify":
		return "both"
	default:
		return ""
	}
}

func (b *docxBuilder) runPropsXML(st docxRunStyle) string {
	var p strings.Builder
	// ECMA-376 CT_RPr order: rFonts -> b -> i -> strike -> color -> sz -> szCs -> u -> shd
	safeLink := st.Href != "" && isSafeDocxHref(st.Href)
	if st.Code {
		p.WriteString(`<w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/>`)
	}
	if st.Bold {
		p.WriteString(`<w:b/>`)
	}
	if st.Italic {
		p.WriteString(`<w:i/>`)
	}
	if st.Strike {
		p.WriteString(`<w:strike/>`)
	}
	if safeLink && st.Color == "" {
		p.WriteString(`<w:color w:val="2563EB"/>`)
	} else if st.Color != "" {
		fmt.Fprintf(&p, `<w:color w:val="%s"/>`, st.Color)
	}
	if st.Code {
		p.WriteString(`<w:sz w:val="20"/><w:szCs w:val="20"/>`)
	}
	if st.Underline || safeLink {
		p.WriteString(`<w:u w:val="single"/>`)
	}
	if st.Fill != "" {
		fmt.Fprintf(&p, `<w:shd w:val="clear" w:color="auto" w:fill="%s"/>`, st.Fill)
	} else if st.Code {
		p.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="F3F4F6"/>`)
	}
	if p.Len() == 0 {
		return ""
	}
	return "<w:rPr>" + p.String() + "</w:rPr>"
}

func (b *docxBuilder) renderRunText(text string, st docxRunStyle) string {
	if text == "" {
		return ""
	}
	rPr := b.runPropsXML(st)
	var out strings.Builder
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	writeRun := func(seg string, addBreak bool) {
		if seg != "" {
			out.WriteString("<w:r>")
			out.WriteString(rPr)
			fmt.Fprintf(&out, `<w:t xml:space="preserve">%s</w:t>`, xmlEsc(seg))
			out.WriteString("</w:r>")
		}
		if addBreak {
			out.WriteString("<w:r><w:br/></w:r>")
		}
	}
	for i, line := range lines {
		writeRun(line, i < len(lines)-1)
	}
	if st.Href != "" && isSafeDocxHref(st.Href) {
		rid := b.addRel("http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink", st.Href, true)
		return fmt.Sprintf(`<w:hyperlink r:id="%s">%s</w:hyperlink>`, rid, out.String())
	}
	return out.String()
}

func isSafeDocxHref(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
		return true
	default:
		return false
	}
}

func (b *docxBuilder) writeParagraph(runsXML, styleID, align string) {
	b.body.WriteString("<w:p>")
	var pPr strings.Builder
	if styleID != "" {
		fmt.Fprintf(&pPr, `<w:pStyle w:val="%s"/>`, styleID)
	}
	if align != "" {
		fmt.Fprintf(&pPr, `<w:jc w:val="%s"/>`, align)
	}
	if pPr.Len() > 0 {
		b.body.WriteString("<w:pPr>")
		b.body.WriteString(pPr.String())
		b.body.WriteString("</w:pPr>")
	}
	b.body.WriteString(runsXML)
	b.body.WriteString("</w:p>")
}

func (b *docxBuilder) writeImageBlock(src, caption string) {
	src = strings.TrimSpace(src)
	if src == "" {
		if caption != "" {
			b.writeParagraph(b.renderRunText(caption, docxRunStyle{Italic: true, Color: "6B7280"}), "", "center")
		}
		return
	}
	if b.nextImgID > docxMaxImages {
		b.warnings = append(b.warnings, fmt.Sprintf("超过单篇最大嵌入图片数量上限(%d)，已跳过: %s", docxMaxImages, src))
		label := caption
		if label == "" {
			label = "[图片: " + src + "]"
		}
		b.writeParagraph(b.renderRunText(label, docxRunStyle{Italic: true, Color: "6B7280"}), "", "center")
		return
	}
	data, err := b.fetchImg(b.ctx, src)
	if err != nil || len(data) == 0 {
		b.warnings = append(b.warnings, fmt.Sprintf("图片未能嵌入（已保留说明文字）: %s", src))
		label := caption
		if label == "" {
			label = "[图片: " + src + "]"
		}
		b.writeParagraph(b.renderRunText(label, docxRunStyle{Italic: true, Color: "6B7280"}), "", "center")
		return
	}
	rid, cx, cy, err := b.addImage(data)
	if err != nil {
		b.warnings = append(b.warnings, fmt.Sprintf("图片格式不支持或已损坏（已保留说明文字）: %s (%v)", src, err))
		label := caption
		if label == "" {
			label = "[图片: " + src + "]"
		}
		b.writeParagraph(b.renderRunText(label, docxRunStyle{Italic: true, Color: "6B7280"}), "", "center")
		return
	}
	imgNum := b.nextImgID - 1
	drawing := fmt.Sprintf(
		`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">`+
			`<wp:extent cx="%d" cy="%d"/><wp:effectExtent l="0" t="0" r="0" b="0"/>`+
			`<wp:docPr id="%d" name="Picture %d"/>`+
			`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
			`<pic:pic><pic:nvPicPr><pic:cNvPr id="%d" name="Picture %d"/><pic:cNvPicPr/></pic:nvPicPr>`+
			`<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
			`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic>`+
			`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		cx, cy, imgNum, imgNum, imgNum, imgNum, rid, cx, cy,
	)
	b.writeParagraph(drawing, "", "center")
	if strings.TrimSpace(caption) != "" {
		b.writeParagraph(b.renderRunText(strings.TrimSpace(caption), docxRunStyle{Italic: true, Color: "6B7280"}), "", "center")
	}
}

func (b *docxBuilder) writeCodeBlock(code, lang string) {
	code = strings.TrimRight(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	if lang != "" {
		b.writeParagraph(b.renderRunText(lang, docxRunStyle{Bold: true, Color: "4B5563", Code: true, Fill: "E5E7EB"}), "CodeBlock", "")
	}
	b.writeParagraph(b.renderRunText(code, docxRunStyle{Code: true, Fill: "F3F4F6"}), "CodeBlock", "")
}

func nodeText(n *xhtml.Node) string {
	var buf strings.Builder
	var walk func(*xhtml.Node)
	walk = func(cur *xhtml.Node) {
		if cur.Type == xhtml.TextNode {
			buf.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return buf.String()
}

func (b *docxBuilder) collectInline(n *xhtml.Node, st docxRunStyle) string {
	var out strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case xhtml.TextNode:
			out.WriteString(b.renderRunText(c.Data, st))
		case xhtml.ElementNode:
			tag := strings.ToLower(c.Data)
			if b.stripTags[tag] || tag == "script" || tag == "style" {
				continue
			}
			if tag == "br" {
				out.WriteString("<w:r><w:br/></w:r>")
				continue
			}
			next := st
			inlineCSS := parseInlineStyle(getAttr(c, "style"))
			if col := normalizeDocxColor(inlineCSS["color"]); col != "" {
				next.Color = col
			}
			if bg := normalizeDocxColor(inlineCSS["background-color"]); bg != "" {
				next.Fill = bg
			}
			switch tag {
			case "strong", "b":
				next.Bold = true
			case "em", "i":
				next.Italic = true
			case "u":
				next.Underline = true
			case "s", "del", "strike":
				next.Strike = true
			case "code":
				next.Code = true
			case "a":
				if href := strings.TrimSpace(getAttr(c, "href")); href != "" {
					next.Href = href
				}
			case "img":
				// Handled cleanly as block-level image by caller where possible; inline fallback text.
				alt := getAttr(c, "alt")
				if alt != "" {
					out.WriteString(b.renderRunText(alt, next))
				}
				continue
			}
			out.WriteString(b.collectInline(c, next))
		}
	}
	return out.String()
}

func (b *docxBuilder) walkBlocks(n *xhtml.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.TextNode {
			txt := strings.TrimSpace(c.Data)
			if txt != "" {
				b.writeParagraph(b.renderRunText(txt, docxRunStyle{}), "", "")
			}
			continue
		}
		if c.Type != xhtml.ElementNode {
			continue
		}
		tag := strings.ToLower(c.Data)
		if b.stripTags[tag] || tag == "script" || tag == "style" {
			continue
		}
		switch tag {
		case "h1":
			b.writeParagraph(b.collectInline(c, docxRunStyle{Bold: true}), "Heading1", alignFromNode(c))
		case "h2":
			b.writeParagraph(b.collectInline(c, docxRunStyle{Bold: true}), "Heading2", alignFromNode(c))
		case "h3":
			b.writeParagraph(b.collectInline(c, docxRunStyle{Bold: true}), "Heading3", alignFromNode(c))
		case "h4", "h5", "h6":
			b.writeParagraph(b.collectInline(c, docxRunStyle{Bold: true}), "Heading4", alignFromNode(c))
		case "p":
			// Split out direct image elements so images render as real centered OOXML drawings.
			b.renderMixedParagraph(c, "")
		case "blockquote":
			b.renderQuote(c)
		case "pre":
			b.writeCodeBlock(nodeText(c), "")
		case "fanke-code":
			lang := strings.TrimSpace(getAttr(c, "lang"))
			b.writeCodeBlock(nodeText(c), lang)
		case "fanke-img":
			src := getAttr(c, "src")
			capTxt := strings.TrimSpace(getAttr(c, "des"))
			if capTxt == "" {
				capTxt = strings.TrimSpace(nodeText(c))
			}
			b.writeImageBlock(src, capTxt)
		case "img":
			b.writeImageBlock(getAttr(c, "src"), getAttr(c, "alt"))
		case "figure":
			var imgSrc, imgAlt, figCap string
			for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
				if ch.Type != xhtml.ElementNode {
					continue
				}
				switch strings.ToLower(ch.Data) {
				case "img":
					imgSrc = getAttr(ch, "src")
					imgAlt = getAttr(ch, "alt")
				case "figcaption":
					figCap = strings.TrimSpace(nodeText(ch))
				}
			}
			if figCap == "" {
				figCap = imgAlt
			}
			b.writeImageBlock(imgSrc, figCap)
		case "social-card":
			title := strings.TrimSpace(getAttr(c, "title"))
			desc := strings.TrimSpace(getAttr(c, "description"))
			link := strings.TrimSpace(getAttr(c, "url"))
			var runs strings.Builder
			if title != "" {
				runs.WriteString(b.renderRunText(title, docxRunStyle{Bold: true, Href: link}))
			} else if link != "" {
				runs.WriteString(b.renderRunText(link, docxRunStyle{Href: link}))
			}
			if desc != "" {
				runs.WriteString(b.renderRunText(" — "+desc, docxRunStyle{Color: "4B5563"}))
			}
			if runs.Len() > 0 {
				b.writeParagraph(runs.String(), "Quote", "")
			}
		case "fanke-friend-links":
			txt := strings.TrimSpace(nodeText(c))
			if txt == "" {
				continue
			}
			title := strings.TrimSpace(getAttr(c, "title"))
			if title == "" {
				title = "友情链接"
			}
			b.writeParagraph(b.renderRunText(title, docxRunStyle{Bold: true}), "Heading3", "")
			b.writeParagraph(b.renderRunText(txt, docxRunStyle{Color: "4B5563"}), "", "")
		case "ul":
			b.renderList(c, false, 0)
		case "ol":
			b.renderList(c, true, 0)
		case "table":
			b.renderTable(c)
		case "hr":
			b.writeParagraph(b.renderRunText("────────────────────", docxRunStyle{Color: "D1D5DB"}), "", "center")
		default:
			if hasBlockChild(c) {
				b.walkBlocks(c)
			} else {
				b.renderMixedParagraph(c, "")
			}
		}
	}
}

func hasBlockChild(n *xhtml.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xhtml.ElementNode {
			continue
		}
		switch strings.ToLower(c.Data) {
		case "p", "div", "section", "article", "h1", "h2", "h3", "h4", "h5", "h6",
			"ul", "ol", "li", "table", "blockquote", "pre", "figure",
			"fanke-code", "fanke-img", "social-card", "fanke-friend-links", "hr":
			return true
		}
	}
	return false
}

// findEmbeddedImage detects <img> / <fanke-img> wrapped inside inline tags like <a><img alt=""></a>.
func findEmbeddedImage(n *xhtml.Node) (src, caption string, ok bool) {
	if n == nil || n.Type != xhtml.ElementNode {
		return "", "", false
	}
	tag := strings.ToLower(n.Data)
	if tag == "img" {
		return getAttr(n, "src"), getAttr(n, "alt"), true
	}
	if tag == "fanke-img" {
		capTxt := strings.TrimSpace(getAttr(n, "des"))
		if capTxt == "" {
			capTxt = strings.TrimSpace(nodeText(n))
		}
		return getAttr(n, "src"), capTxt, true
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if s, capTxt, found := findEmbeddedImage(ch); found {
			return s, capTxt, true
		}
	}
	return "", "", false
}

func (b *docxBuilder) renderMixedParagraph(p *xhtml.Node, styleID string) {
	align := alignFromNode(p)
	var runs strings.Builder
	flush := func() {
		if runs.Len() > 0 {
			b.writeParagraph(runs.String(), styleID, align)
			runs.Reset()
		}
	}
	for c := p.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			tag := strings.ToLower(c.Data)
			if b.stripTags[tag] || tag == "script" || tag == "style" {
				continue
			}
			if tag == "img" {
				flush()
				b.writeImageBlock(getAttr(c, "src"), getAttr(c, "alt"))
				continue
			}
			if tag == "fanke-img" {
				flush()
				capTxt := strings.TrimSpace(getAttr(c, "des"))
				if capTxt == "" {
					capTxt = strings.TrimSpace(nodeText(c))
				}
				b.writeImageBlock(getAttr(c, "src"), capTxt)
				continue
			}
			// Handle linked/wrapped images like <a><img src="..." alt=""></a> cleanly.
			if imgSrc, imgCap, found := findEmbeddedImage(c); found {
				flush()
				b.writeImageBlock(imgSrc, imgCap)
				continue
			}
			if tag == "br" {
				runs.WriteString("<w:r><w:br/></w:r>")
				continue
			}
			// Wrap inline node inside a temporary pseudo-parent to reuse collectInline.
			tmp := &xhtml.Node{Type: xhtml.ElementNode, Data: "span"}
			clone := *c
			clone.PrevSibling = nil
			clone.NextSibling = nil
			tmp.FirstChild = &clone
			tmp.LastChild = &clone
			runs.WriteString(b.collectInline(tmp, docxRunStyle{}))
			continue
		}
		if c.Type == xhtml.TextNode {
			runs.WriteString(b.renderRunText(c.Data, docxRunStyle{}))
		}
	}
	flush()
}

func (b *docxBuilder) renderQuote(q *xhtml.Node) {
	hasChildBlock := false
	for c := q.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			switch strings.ToLower(c.Data) {
			case "p", "ul", "ol", "pre", "fanke-code", "blockquote", "figure", "fanke-img", "img":
				hasChildBlock = true
			}
		}
	}
	if !hasChildBlock {
		b.writeParagraph(b.collectInline(q, docxRunStyle{Color: "4B5563"}), "Quote", alignFromNode(q))
		return
	}
	var inlineBuf strings.Builder
	flushInline := func() {
		if inlineBuf.Len() > 0 {
			b.writeParagraph(inlineBuf.String(), "Quote", "")
			inlineBuf.Reset()
		}
	}
	for c := q.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.TextNode {
			if strings.TrimSpace(c.Data) != "" {
				inlineBuf.WriteString(b.renderRunText(c.Data, docxRunStyle{Color: "4B5563"}))
			}
			continue
		}
		if c.Type != xhtml.ElementNode {
			continue
		}
		tag := strings.ToLower(c.Data)
		if b.stripTags[tag] || tag == "script" || tag == "style" {
			continue
		}
		switch tag {
		case "p":
			flushInline()
			b.renderMixedParagraph(c, "Quote")
		case "ul":
			flushInline()
			b.renderList(c, false, 0)
		case "ol":
			flushInline()
			b.renderList(c, true, 0)
		case "pre":
			flushInline()
			b.writeCodeBlock(nodeText(c), "")
		case "fanke-code":
			flushInline()
			b.writeCodeBlock(nodeText(c), strings.TrimSpace(getAttr(c, "lang")))
		case "blockquote":
			flushInline()
			b.renderQuote(c)
		case "img":
			flushInline()
			b.writeImageBlock(getAttr(c, "src"), getAttr(c, "alt"))
		case "fanke-img":
			flushInline()
			capTxt := strings.TrimSpace(getAttr(c, "des"))
			if capTxt == "" {
				capTxt = strings.TrimSpace(nodeText(c))
			}
			b.writeImageBlock(getAttr(c, "src"), capTxt)
		case "br":
			inlineBuf.WriteString("<w:r><w:br/></w:r>")
		default:
			tmp := &xhtml.Node{Type: xhtml.ElementNode, Data: "span"}
			clone := *c
			clone.PrevSibling = nil
			clone.NextSibling = nil
			tmp.FirstChild = &clone
			tmp.LastChild = &clone
			inlineBuf.WriteString(b.collectInline(tmp, docxRunStyle{Color: "4B5563"}))
		}
	}
	flushInline()
}

func (b *docxBuilder) renderList(list *xhtml.Node, ordered bool, depth int) {
	idx := 1
	indent := strings.Repeat("  ", depth)
	for c := list.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xhtml.ElementNode || strings.ToLower(c.Data) != "li" {
			continue
		}
		prefix := indent + "• "
		if ordered {
			prefix = fmt.Sprintf("%s%d. ", indent, idx)
			idx++
		}
		var runs strings.Builder
		runs.WriteString(b.renderRunText(prefix, docxRunStyle{Bold: ordered}))
		for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type == xhtml.ElementNode {
				t := strings.ToLower(ch.Data)
				if t == "ul" || t == "ol" {
					if runs.Len() > 0 {
						b.writeParagraph(runs.String(), "", "")
						runs.Reset()
					}
					b.renderList(ch, t == "ol", depth+1)
					continue
				}
			}
			tmp := &xhtml.Node{Type: xhtml.ElementNode, Data: "span"}
			clone := *ch
			clone.PrevSibling = nil
			clone.NextSibling = nil
			tmp.FirstChild = &clone
			tmp.LastChild = &clone
			runs.WriteString(b.collectInline(tmp, docxRunStyle{}))
		}
		if runs.Len() > 0 {
			b.writeParagraph(runs.String(), "", "")
		}
	}
}

func (b *docxBuilder) renderTable(tbl *xhtml.Node) {
	var rows []*xhtml.Node
	var findRows func(*xhtml.Node)
	findRows = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != xhtml.ElementNode {
				continue
			}
			switch strings.ToLower(c.Data) {
			case "tr":
				rows = append(rows, c)
			case "thead", "tbody", "tfoot":
				findRows(c)
			}
		}
	}
	findRows(tbl)
	if len(rows) == 0 {
		return
	}
	var parsedRows [][]*xhtml.Node
	maxCols := 0
	for _, tr := range rows {
		var cells []*xhtml.Node
		for td := tr.FirstChild; td != nil; td = td.NextSibling {
			if td.Type != xhtml.ElementNode {
				continue
			}
			tag := strings.ToLower(td.Data)
			if tag == "td" || tag == "th" {
				cells = append(cells, td)
			}
		}
		if len(cells) == 0 {
			continue
		}
		if len(cells) > maxCols {
			maxCols = len(cells)
		}
		parsedRows = append(parsedRows, cells)
	}
	if len(parsedRows) == 0 || maxCols == 0 {
		return
	}
	b.body.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="D1D5DB"/>` +
		`<w:left w:val="single" w:sz="4" w:space="0" w:color="D1D5DB"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="D1D5DB"/>` +
		`<w:right w:val="single" w:sz="4" w:space="0" w:color="D1D5DB"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="D1D5DB"/>` +
		`<w:insideV w:val="single" w:sz="4" w:space="0" w:color="D1D5DB"/>` +
		`</w:tblBorders></w:tblPr><w:tblGrid>`)
	for i := 0; i < maxCols; i++ {
		b.body.WriteString(`<w:gridCol/>`)
	}
	b.body.WriteString(`</w:tblGrid>`)
	for _, cells := range parsedRows {
		b.body.WriteString("<w:tr>")
		for _, td := range cells {
			tag := strings.ToLower(td.Data)
			st := docxRunStyle{Bold: tag == "th"}
			shd := ""
			if tag == "th" {
				shd = `<w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="F3F4F6"/></w:tcPr>`
			}
			fmt.Fprintf(&b.body, `<w:tc>%s<w:p>%s</w:p></w:tc>`, shd, b.collectInline(td, st))
		}
		for i := len(cells); i < maxCols; i++ {
			b.body.WriteString(`<w:tc><w:p/></w:tc>`)
		}
		b.body.WriteString("</w:tr>")
	}
	b.body.WriteString("</w:tbl>")
}

func (b *docxBuilder) buildZip(title, summary, contentHTML string) ([]byte, error) {
	if strings.TrimSpace(title) != "" {
		b.writeParagraph(b.renderRunText(strings.TrimSpace(title), docxRunStyle{Bold: true}), "Heading1", "")
	}
	if strings.TrimSpace(summary) != "" {
		b.writeParagraph(b.renderRunText(strings.TrimSpace(summary), docxRunStyle{Italic: true, Color: "6B7280"}), "Quote", "")
	}
	doc, err := xhtml.Parse(strings.NewReader("<html><body>" + contentHTML + "</body></html>"))
	if err != nil {
		return nil, err
	}
	var bodyNode *xhtml.Node
	var findBody func(*xhtml.Node)
	findBody = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && strings.ToLower(n.Data) == "body" {
			bodyNode = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findBody(c)
			if bodyNode != nil {
				return
			}
		}
	}
	findBody(doc)
	if bodyNode != nil {
		b.walkBlocks(bodyNode)
	}
	if b.body.Len() == 0 {
		b.writeParagraph("", "", "")
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeFile := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte(content))
		return err
	}

	// 1. [Content_Types].xml
	var ctBuf strings.Builder
	ctBuf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	ctBuf.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	ctBuf.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	ctBuf.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	for ext, ct := range b.mediaExts {
		fmt.Fprintf(&ctBuf, `<Default Extension="%s" ContentType="%s"/>`, xmlEsc(ext), xmlEsc(ct))
	}
	ctBuf.WriteString(`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>`)
	ctBuf.WriteString(`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>`)
	ctBuf.WriteString(`</Types>`)
	if err := writeFile("[Content_Types].xml", ctBuf.String()); err != nil {
		return nil, err
	}

	// 2. _rels/.rels
	if err := writeFile("_rels/.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>`+
			`</Relationships>`); err != nil {
		return nil, err
	}

	// 3. word/_rels/document.xml.rels
	var relBuf strings.Builder
	relBuf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	relBuf.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	relBuf.WriteString(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	for _, r := range b.rels {
		mode := ""
		if r.External {
			mode = ` TargetMode="External"`
		}
		fmt.Fprintf(&relBuf, `<Relationship Id="%s" Type="%s" Target="%s"%s/>`,
			xmlEsc(r.ID), xmlEsc(r.Type), xmlEsc(r.Target), mode)
	}
	relBuf.WriteString(`</Relationships>`)
	if err := writeFile("word/_rels/document.xml.rels", relBuf.String()); err != nil {
		return nil, err
	}

	// 4. word/styles.xml
	const stylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Microsoft YaHei"/><w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="320" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:pPr><w:spacing w:before="280" w:after="140"/></w:pPr><w:rPr><w:b/><w:sz w:val="36"/><w:szCs w:val="36"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:pPr><w:spacing w:before="240" w:after="120"/></w:pPr><w:rPr><w:b/><w:sz w:val="30"/><w:szCs w:val="30"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/><w:pPr><w:spacing w:before="200" w:after="100"/></w:pPr><w:rPr><w:b/><w:sz w:val="26"/><w:szCs w:val="26"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Heading4"><w:name w:val="heading 4"/><w:pPr><w:spacing w:before="160" w:after="80"/></w:pPr><w:rPr><w:b/><w:sz w:val="23"/><w:szCs w:val="23"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Quote"><w:name w:val="Quote"/><w:pPr><w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="9CA3AF"/></w:pBdr><w:shd w:val="clear" w:color="auto" w:fill="F9FAFB"/><w:ind w:left="280"/></w:pPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="CodeBlock"><w:name w:val="CodeBlock"/><w:pPr><w:shd w:val="clear" w:color="auto" w:fill="F3F4F6"/><w:spacing w:before="120" w:after="120" w:line="260" w:lineRule="auto"/><w:ind w:left="140" w:right="140"/></w:pPr><w:rPr><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/><w:sz w:val="19"/><w:szCs w:val="19"/></w:rPr></w:style>` +
		`</w:styles>`
	if err := writeFile("word/styles.xml", stylesXML); err != nil {
		return nil, err
	}

	// 5. word/document.xml
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<w:body>` + b.body.String() +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>` +
		`</w:body></w:document>`
	if err := writeFile("word/document.xml", docXML); err != nil {
		return nil, err
	}

	// 6. word/media/*
	for _, m := range b.media {
		f, err := zw.Create("word/media/" + m.Name)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(m.Data); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func normDocxHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil {
			s = u.Hostname()
		}
	} else if u, err := url.Parse("https://" + s); err == nil && u.Hostname() != "" {
		s = u.Hostname()
	}
	return strings.ToLower(strings.TrimPrefix(s, "www."))
}

func makeDocxFetcher(a *App) func(context.Context, string) ([]byte, error) {
	// Reuse a single HTTP client with idle timeout to avoid leaking transport goroutines.
	client := &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			DialContext:     netutil.SafeDialContext(""),
			IdleConnTimeout: 15 * time.Second,
		},
	}
	var siteHost string
	var mediaDir, realMediaDir, mediaBasePath string
	if a != nil && a.Cfg != nil {
		siteHost = normDocxHost(a.Cfg.SiteURL)
		mediaDir = a.Cfg.MediaLocalDir
		if mediaDir != "" {
			if real, err := filepath.EvalSymlinks(mediaDir); err == nil {
				realMediaDir = filepath.Clean(real)
			}
		}
		if base := strings.TrimRight(strings.TrimSpace(a.Cfg.MediaBaseURL), "/"); base != "" {
			if bu, err := url.Parse(base); err == nil {
				mediaBasePath = strings.TrimRight(bu.Path, "/")
			}
		}
	}

	return func(ctx context.Context, src string) ([]byte, error) {
		src = strings.TrimSpace(src)
		if strings.HasPrefix(strings.ToLower(src), "data:") {
			comma := strings.IndexByte(src, ',')
			if comma <= 0 {
				return nil, errors.New("invalid data uri")
			}
			meta := strings.ToLower(src[:comma])
			if !strings.HasPrefix(meta, "data:image/") || !strings.Contains(meta, ";base64") {
				return nil, errors.New("unsupported data uri")
			}
			raw, err := base64.StdEncoding.DecodeString(src[comma+1:])
			if err != nil {
				return nil, err
			}
			if len(raw) > docxMaxImageBytes {
				return nil, errors.New("image too large")
			}
			return raw, nil
		}

		u, err := url.Parse(src)
		if err != nil {
			return nil, errors.New("invalid image url")
		}

		// Local media file under MediaLocalDir (also handles same-host SITE_URL URLs, query strings, and Chinese paths).
		if mediaDir != "" && realMediaDir != "" {
			urlPath := u.Path
			isLocalHost := u.Host == "" || (siteHost != "" && normDocxHost(u.Host) == siteHost)
			var rel string
			if isLocalHost {
				if mediaBasePath != "" && strings.HasPrefix(urlPath, mediaBasePath+"/") {
					rel = strings.TrimPrefix(urlPath, mediaBasePath+"/")
				} else if strings.HasPrefix(urlPath, "/uploads/") {
					rel = strings.TrimPrefix(urlPath, "/uploads/")
				}
			}
			if rel != "" {
				if unesc, err := url.PathUnescape(rel); err == nil {
					rel = unesc
				}
				clean := filepath.Clean(filepath.FromSlash(rel))
				if !strings.HasPrefix(clean, "..") && !filepath.IsAbs(clean) {
					full := filepath.Join(mediaDir, clean)
					if realFull, err := filepath.EvalSymlinks(full); err == nil {
						realFull = filepath.Clean(realFull)
						if strings.HasPrefix(realFull, realMediaDir+string(os.PathSeparator)) {
							if fi, err := os.Stat(realFull); err == nil && !fi.IsDir() && fi.Size() <= docxMaxImageBytes {
								if data, err := os.ReadFile(realFull); err == nil && len(data) <= docxMaxImageBytes {
									return data, nil
								}
							}
						}
					}
				}
			}
		}

		// Safe HTTP fetch for absolute http(s) URLs
		if u.Scheme != "http" && u.Scheme != "https" {
			return nil, errors.New("unsupported image source")
		}
		if _, err := netutil.ValidateURL(src, "", false); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "FankeCMS-DocxExport/1.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("image HTTP %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, docxMaxImageBytes+1))
		if err != nil || len(data) > docxMaxImageBytes {
			return nil, errors.New("image read failed or too large")
		}
		return data, nil
	}
}

func safeDocxFilename(title string) string {
	s := strings.TrimSpace(docxUnsafeName.ReplaceAllString(title, "-"))
	s = strings.Trim(s, " .-")
	if s == "" {
		s = "article"
	}
	if len([]rune(s)) > 80 {
		s = string([]rune(s)[:80])
	}
	return s + ".docx"
}

func hookDocxExportGenerate(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	var req docxExportReq
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("参数格式错误")
		}
	}
	title := req.Title
	summary := req.Summary
	contentHTML := req.ContentHTML
	if req.PostID > 0 && strings.TrimSpace(contentHTML) == "" && a != nil && a.DB != nil {
		meta, err := a.DB.PostByID(ctx, req.PostID)
		if err != nil {
			return nil, err
		}
		full, err := a.DB.PostBySlug(ctx, meta.Slug, false, false)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(title) == "" {
			title = full.Title
		}
		if strings.TrimSpace(summary) == "" {
			summary = full.Summary
		}
		contentHTML = full.ContentHTML
	}
	if strings.TrimSpace(contentHTML) == "" && strings.TrimSpace(title) == "" {
		return nil, errors.New("文章内容为空，无法导出 .docx")
	}
	stripTags := req.StripTags
	if len(stripTags) == 0 {
		stripTags = defaultWeChatStripTags
	}
	exportCtx, cancel := context.WithTimeout(ctx, docxExportTimeout)
	defer cancel()
	builder := newDocxBuilder(exportCtx, stripTags, makeDocxFetcher(a))
	raw, err := builder.buildZip(title, summary, contentHTML)
	if err != nil {
		return nil, fmt.Errorf("生成 .docx 失败: %w", err)
	}
	return docxExportResp{
		Filename:      safeDocxFilename(title),
		MIME:          docxMIME,
		ContentBase64: base64.StdEncoding.EncodeToString(raw),
		SizeBytes:     len(raw),
		ImageCount:    len(builder.media),
		Warnings:      builder.warnings,
	}, nil
}
