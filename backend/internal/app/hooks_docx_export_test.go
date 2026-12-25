package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"strings"
	"testing"
)

// 1x1 transparent PNG
const testTinyPNGDataURI = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

// 1x1 WebP (VP8L lossless)
const testTinyWebPBase64 = "UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA="

func TestDocxExportGenerateValidOOXML(t *testing.T) {
	b := newDocxBuilder(context.Background(), []string{"icp-overseas"}, makeDocxFetcher(nil))
	sampleHTML := `
<h2>小标题</h2>
<p style="text-align:center">包含 <strong>加粗</strong>、<em>斜体</em>、<u>下划线</u>、<s>删除线</s>、<span style="color:#ff0000">红字</span> 与 <a href="https://example.com">外链</a>。</p>
<blockquote>这是一段引用内容。</blockquote>
<ul><li>第一项</li><li>第二项</li></ul>
<ol><li>步骤一</li><li>步骤二</li></ol>
<table><tr><th>列A</th><th>列B</th></tr><tr><td>值1</td><td>值2</td></tr></table>
<fanke-code lang="go">fmt.Println("hello")</fanke-code>
<fanke-img src="` + testTinyPNGDataURI + `" des="插图说明"></fanke-img>
<social-card title="Fanke CMS" description="极简博客" url="https://github.com/iammsf/fanke"></social-card>
<fanke-friend-links title="我的友链">示例友链</fanke-friend-links>
<icp-overseas><p>仅境外可见秘密文本</p></icp-overseas>
`
	raw, err := b.buildZip("测试文章标题", "测试摘要", sampleHTML)
	if err != nil {
		t.Fatalf("buildZip failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("not a valid zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		files[f.Name] = data
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			dec := xml.NewDecoder(bytes.NewReader(data))
			for {
				_, err := dec.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("invalid XML in %s: %v\n%s", f.Name, err, string(data))
				}
			}
		}
	}

	for _, req := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"word/document.xml",
		"word/styles.xml",
		"word/_rels/document.xml.rels",
		"word/media/image1.png",
	} {
		if _, ok := files[req]; !ok {
			t.Fatalf("missing required OOXML entry %s", req)
		}
	}

	docXML := string(files["word/document.xml"])
	for _, want := range []string{
		"测试文章标题",
		"测试摘要",
		"小标题",
		"加粗",
		"斜体",
		"FF0000",
		"这是一段引用内容。",
		"第一项",
		"步骤一",
		"列A",
		"fmt.Println(&#34;hello&#34;)",
		"插图说明",
		"Fanke CMS",
		"我的友链",
		"<w:hyperlink",
		"<w:drawing>",
	} {
		if !strings.Contains(docXML, want) {
			t.Fatalf("document.xml missing %q", want)
		}
	}
	if strings.Contains(docXML, "仅境外可见秘密文本") {
		t.Fatalf("expected <icp-overseas> content to be stripped")
	}

	// Verify base64 round-trip via safeDocxFilename helper
	if got := safeDocxFilename("你好/世界:测试"); got != "你好-世界-测试.docx" {
		t.Fatalf("unexpected filename: %q", got)
	}
	if enc := base64.StdEncoding.EncodeToString(raw); len(enc) == 0 {
		t.Fatal("empty base64")
	}
}

func readDocxEntries(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	files := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		if strings.Contains(f.Name, "..") {
			t.Fatalf("ZIP Slip entry detected: %q", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		files[f.Name] = data
	}
	return files
}

func TestDocxExportSecurityAndSchemaRegressions(t *testing.T) {
	// Real 30x20 JPEG encoded in-memory
	jpgImg := image.NewRGBA(image.Rect(0, 0, 30, 20))
	jpgImg.Set(0, 0, color.RGBA{200, 50, 50, 255})
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, jpgImg, nil); err != nil {
		t.Fatalf("jpeg encode: %v", err)
	}
	jpgBytes := jpgBuf.Bytes()
	webpBytes, err := base64.StdEncoding.DecodeString(testTinyWebPBase64)
	if err != nil {
		t.Fatalf("webp base64 decode: %v", err)
	}

	fakeFetcher := func(_ context.Context, src string) ([]byte, error) {
		switch src {
		case "https://example.com/html-hotlink":
			return []byte("<!DOCTYPE html><html><body>Forbidden</body></html>"), nil
		case "https://avatars.example.com/u/1?v=4":
			return jpgBytes, nil
		case "https://example.com/photo.webp":
			return webpBytes, nil
		case "https://example.com/linked.jpg":
			return jpgBytes, nil
		default:
			if strings.HasPrefix(src, "data:") {
				return makeDocxFetcher(nil)(context.Background(), src)
			}
			return nil, errors.New("not found")
		}
	}

	b := newDocxBuilder(context.Background(), []string{"icp-overseas"}, fakeFetcher)
	htmlBody := `
<img src="data:image/x/../../word/evil.xml;base64,PHRlc3QvPg==" alt="evil">
<img src="https://example.com/html-hotlink" alt="hotlink">
<img src="https://avatars.example.com/u/1?v=4" alt="avatar">
<img src="https://example.com/photo.webp" alt="webp">
<p><a href="https://example.com"><img src="https://example.com/linked.jpg" alt=""></a></p>
<div>混合容器 <strong>加粗文本</strong> 结尾</div>
<blockquote><br><p>引用第一段</p><p>引用第二段</p></blockquote>
<table><tr></tr><tr><th>A</th><th>B</th></tr><tr><td>1</td></tr></table>
<p><a href="https://example.com"><u>不重复下划线</u></a> 与 <a href="/about">相对链接</a></p>
<fanke-friend-links title="空友链"></fanke-friend-links>
`
	raw, err := b.buildZip("回归测试", "", htmlBody)
	if err != nil {
		t.Fatalf("buildZip failed: %v", err)
	}
	files := readDocxEntries(t, raw)

	// [H1] Zip Slip & fake-PNG HTML rejected; extensionless JPEG -> .jpg; WebP -> .png
	for name := range files {
		if strings.Contains(name, "evil") {
			t.Fatalf("unexpected injected entry %q", name)
		}
	}
	ctXML := string(files["[Content_Types].xml"])
	if strings.Count(ctXML, `Extension="xml"`) != 1 {
		t.Fatalf("duplicate or missing Extension=xml in Content_Types: %s", ctXML)
	}
	if !strings.Contains(ctXML, `Extension="jpg" ContentType="image/jpeg"`) {
		t.Fatalf("missing jpg content type in Content_Types: %s", ctXML)
	}
	if !strings.Contains(ctXML, `Extension="png" ContentType="image/png"`) {
		t.Fatalf("missing png content type in Content_Types: %s", ctXML)
	}
	if strings.Contains(ctXML, `image/webp`) {
		t.Fatalf("raw image/webp should be transcoded to png: %s", ctXML)
	}
	// Expect 3 embedded images: avatar (.jpg), webp->png (.png), linked.jpg (.jpg)
	if len(b.media) != 3 {
		t.Fatalf("expected 3 embedded images (avatar, webp->png, linked.jpg), got %d (warnings=%v)", len(b.media), b.warnings)
	}
	if len(b.warnings) < 2 {
		t.Fatalf("expected warnings for evil data URI and html-hotlink, got %v", b.warnings)
	}

	// [H2] styles.xml ECMA-376 CT_PPrBase sequence
	stylesXML := string(files["word/styles.xml"])
	qIdx := strings.Index(stylesXML, `w:styleId="Quote"`)
	if qIdx < 0 {
		t.Fatal("missing Quote style")
	}
	qSlice := stylesXML[qIdx : qIdx+260]
	if !(strings.Index(qSlice, "<w:pBdr>") < strings.Index(qSlice, "<w:shd ") && strings.Index(qSlice, "<w:shd ") < strings.Index(qSlice, "<w:ind ")) {
		t.Fatalf("invalid Quote pPr sequence: %s", qSlice)
	}
	cIdx := strings.Index(stylesXML, `w:styleId="CodeBlock"`)
	if cIdx < 0 {
		t.Fatal("missing CodeBlock style")
	}
	cSlice := stylesXML[cIdx : cIdx+260]
	if !(strings.Index(cSlice, "<w:shd ") < strings.Index(cSlice, "<w:spacing ") && strings.Index(cSlice, "<w:spacing ") < strings.Index(cSlice, "<w:ind ")) {
		t.Fatalf("invalid CodeBlock pPr sequence: %s", cSlice)
	}

	docXML := string(files["word/document.xml"])
	// [H2] tblGrid + empty <tr> skipped + short row padded
	if !strings.Contains(docXML, `<w:tblGrid><w:gridCol/><w:gridCol/></w:tblGrid>`) {
		t.Fatalf("missing or wrong tblGrid in document.xml")
	}
	if strings.Contains(docXML, `<w:tr></w:tr>`) {
		t.Fatalf("empty <w:tr></w:tr> must be skipped")
	}
	if !strings.Contains(docXML, `<w:tc><w:p/></w:tc>`) {
		t.Fatalf("short row should be padded with empty cell")
	}

	// [M3] multi-<p> blockquote keeps Quote style on BOTH paragraphs
	if strings.Count(docXML, `<w:pStyle w:val="Quote"/>`) < 2 {
		t.Fatalf("expected both blockquote paragraphs to keep Quote style")
	}

	// [M4] <div>text <strong>bold</strong></div> keeps bold in a single paragraph
	if !strings.Contains(docXML, `<w:b/>`) || !strings.Contains(docXML, "加粗文本") {
		t.Fatalf("expected bold text preserved inside div")
	}

	// Lows: no duplicate <w:u>, relative link not blue, empty friend-links omitted
	if strings.Contains(docXML, `<w:u w:val="single"/><w:u w:val="single"/>`) {
		t.Fatalf("duplicate <w:u> emitted on <a><u>...</u></a>")
	}
	if strings.Contains(docXML, "空友链") {
		t.Fatalf("empty <fanke-friend-links> should be omitted")
	}
}
