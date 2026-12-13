package app

import (
	"strings"
	"testing"
)

func TestRenderWeChatHTML(t *testing.T) {
	raw := `
<h2>测试小节</h2>
<p>这是一段包含 <a href="https://example.com/a">外链A</a> 和 <code>inline()</code> 的正文。</p>
<fanke-code lang="go" title="main.go">package main
func main() {
  println("hi")
}</fanke-code>
<fanke-img src="/uploads/demo.webp" alt="示意图">图注文字</fanke-img>
<fanke-social-card platform="GitHub" title="Fanke" desc="自托管博客" url="https://github.com/iammsf/Fanke"></fanke-social-card>
<script>alert(1)</script>
`
	res := renderWeChatHTML(raw, "clean", "思，而不凡", "https://boke.masi.fan/posts/test", true, func(src string) (string, error) {
		return "https://mmbiz.qpic.cn/mmbiz_jpg/mock/0", nil
	})
	if res.ImageCount != 1 {
		t.Fatalf("expected 1 image, got %d", res.ImageCount)
	}
	if res.LinkCount != 2 {
		t.Fatalf("expected 2 footnote links, got %d", res.LinkCount)
	}
	if strings.Contains(res.HTML, "<script") {
		t.Fatalf("script tag must be stripped")
	}
	if !strings.Contains(res.HTML, "https://mmbiz.qpic.cn/mmbiz_jpg/mock/0") {
		t.Fatalf("expected uploaded WeChat image URL in output")
	}
	if !strings.Contains(res.HTML, "main.go") || !strings.Contains(res.HTML, "&nbsp;&nbsp;println") {
		t.Fatalf("expected fanke-code block rendered with preserved indentation")
	}
	if !strings.Contains(res.HTML, "参考链接") || !strings.Contains(res.HTML, "https://example.com/a") {
		t.Fatalf("expected footnote reference links section")
	}
	if !strings.Contains(res.HTML, "本文首发于") {
		t.Fatalf("expected source footer")
	}
}

func TestTruncateRunes(t *testing.T) {
	got := wechatTruncateRunes("这是一段超过十个字的中文标题测试", 10)
	if len([]rune(got)) != 10 || !strings.HasSuffix(got, "…") {
		t.Fatalf("unexpected wechatTruncateRunes: %q", got)
	}
}
