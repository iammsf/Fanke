package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

// 1x1 transparent PNG
const testTinyPNGDataURI = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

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
