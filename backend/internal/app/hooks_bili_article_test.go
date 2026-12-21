package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRenderBiliHTML(t *testing.T) {
	raw := `
<h2>测试标题</h2>
<p>正文中包含 <a href="https://example.com/ok">正常外链</a>、<a href="https://example.com/ok">重复外链</a> 和 <a href="https://masi.fan/blocked">被过滤静态站</a>。</p>
<fanke-code lang="go">fmt.Println("hi")</fanke-code>
<fanke-img src="/uploads/demo.webp" alt="演示图">图注一</fanke-img>
<img src="/uploads/demo2.webp" caption="属性图注二" />
<img src="/uploads/demo3.webp" title="标题图注三" />
<social-card platform="github" badge="GitHub" title="Fanke" description="自托管博客" url="https://github.com/iammsf/Fanke"></social-card>
<table>
  <thead><tr><th>项目</th><th>值</th></tr></thead>
  <tbody><tr><td><strong>语言</strong></td><td><code>Go</code></td></tr></tbody>
</table>
<icp-overseas><p>仅境外可见内容 <a href="https://secret.example.com">秘密</a></p></icp-overseas>
<p>前缀[icp-overseas]短代码隐藏[/icp-overseas]后缀</p>
<script>alert(1)</script>
`
	res := renderBiliHTML(
		context.Background(),
		raw,
		"简介 <icp-overseas>隐藏</icp-overseas>",
		"demo-post",
		"思，而不凡",
		"https://boke.masi.fan",
		"https://boke.masi.fan/posts/demo-post",
		"card",
		"dark",
		true,
		[]string{"icp-overseas"},
		false,
	)

	if len(res.DisallowedTags) != 0 {
		t.Fatalf("expected zero disallowed tags, got %v", res.DisallowedTags)
	}
	if res.ImageCount != 3 {
		t.Fatalf("expected 3 image placeholders, got %d", res.ImageCount)
	}
	if res.Images[0].Alt != "图注一" || res.Images[1].Alt != "属性图注二" || res.Images[2].Alt != "标题图注三" {
		t.Fatalf("unexpected image captions: %#v", res.Images)
	}
	if res.TableCount != 1 || res.TablesRenderedCard != 1 {
		t.Fatalf("expected 1 card-rendered table, got count=%d card=%d", res.TableCount, res.TablesRenderedCard)
	}
	if res.SkippedBlockedLinks != 1 {
		t.Fatalf("expected 1 skipped blocked link, got %d", res.SkippedBlockedLinks)
	}
	if res.CodeBlocks != 1 || res.SocialCards != 1 {
		t.Fatalf("expected 1 code block and 1 social card, got code=%d sc=%d", res.CodeBlocks, res.SocialCards)
	}
	if strings.Contains(res.Summary, "隐藏") {
		t.Fatalf("expected stripped summary, got %q", res.Summary)
	}
	for _, forbidden := range []string{"<table", "<script", "仅境外可见内容", "短代码隐藏", "https://masi.fan/blocked", "secret.example.com"} {
		if strings.Contains(res.HTML, forbidden) {
			t.Fatalf("expected %q removed from Bili HTML, got:\n%s", forbidden, res.HTML)
		}
	}
	for _, want := range []string{
		"__BILI_IMG_1__",
		"正常外链[1]",
		"重复外链[1]",
		"<h1>测试标题</h1>",
		"language-go",
		"Fanke",
		"自托管博客",
		"地址：https://github.com/iammsf/Fanke [2]",
		"<strong>项目</strong>：<strong>语言</strong>",
		"<h2>参考链接</h2>",
		"<li>[1] 正常外链：https://example.com/ok</li>",
		"<li>[2] Fanke：https://github.com/iammsf/Fanke</li>",
		"原文首发于 思，而不凡：https://boke.masi.fan/posts/demo-post",
	} {
		if !strings.Contains(res.HTML, want) {
			t.Fatalf("expected %q in Bili HTML, got:\n%s", want, res.HTML)
		}
	}
}

func TestMaskBiliConfigNeverLeaksCookies(t *testing.T) {
	cfg := defaultBiliArticleConfig()
	cfg.SessData = "super_secret_sessdata_value"
	cfg.BiliJct = "super_secret_csrf_value"
	cfg.Uname = "TestUser"
	cfg.Mid = 12345

	masked := maskBiliConfig(cfg)
	raw, _ := json.Marshal(masked)
	s := string(raw)
	if strings.Contains(s, "super_secret_sessdata_value") || strings.Contains(s, "super_secret_csrf_value") {
		t.Fatalf("masked config leaked credentials: %s", s)
	}
	if masked["logged_in"] != true || masked["has_credentials"] != true {
		t.Fatalf("expected logged_in=true, got %#v", masked)
	}

	cfg.AuthExpired = true
	expired := maskBiliConfig(cfg)
	if expired["logged_in"] != false || expired["auth_expired"] != true {
		t.Fatalf("expected auth_expired=true and logged_in=false, got %#v", expired)
	}
	if !isBiliAuthExpiredCode(-101) || !isBiliAuthExpiredCode(-111) || isBiliAuthExpiredCode(0) {
		t.Fatalf("unexpected isBiliAuthExpiredCode behavior")
	}
}

func TestEncodeQRDataURL(t *testing.T) {
	dataURL, err := encodeQRDataURL("https://passport.bilibili.com/h5-app/passport/login/scan?navhide=1", 240)
	if err != nil {
		t.Fatalf("encodeQRDataURL failed: %v", err)
	}
	if !strings.HasPrefix(dataURL, "data:image/png;base64,") || len(dataURL) < 200 {
		t.Fatalf("unexpected QR data URL prefix/length: %d", len(dataURL))
	}
}

func TestExtractBiliCookies(t *testing.T) {
	resp := &http.Response{Header: http.Header{}}
	resp.Header.Add("Set-Cookie", "SESSDATA=abc123; Path=/; HttpOnly")
	resp.Header.Add("Set-Cookie", "bili_jct=csrf456; Path=/")
	s, j := extractBiliCookies(resp, "")
	if s != "abc123" || j != "csrf456" {
		t.Fatalf("unexpected header cookies: %q %q", s, j)
	}

	empty := &http.Response{Header: http.Header{}}
	s2, j2 := extractBiliCookies(empty, "https://passport.biligame.com/x/passport-login/web/crossDomain?SESSDATA=q_sess&bili_jct=q_jct")
	if s2 != "q_sess" || j2 != "q_jct" {
		t.Fatalf("unexpected query cookies: %q %q", s2, j2)
	}
}
