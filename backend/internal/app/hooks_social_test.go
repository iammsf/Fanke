package app

import (
	"bytes"
	"context"
	"crypto/tls"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"fanke/backend/internal/media"
	"fanke/backend/internal/render"
)

func TestValidExternalUnfurlURLBlocksSSRF(t *testing.T) {
	for _, bad := range []string{
		"",
		"/relative/path",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"http://127.0.0.1/admin",
		"http://localhost:8080/x",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.1/internal",
	} {
		if err := validExternalUnfurlURL(bad); err == nil {
			t.Fatalf("expected SSRF/invalid error for %q, got nil", bad)
		}
	}
	if err := validExternalUnfurlURL("https://github.com/iammsf/fanke"); err != nil {
		t.Fatalf("expected valid url, got err=%v", err)
	}
}

func TestUnfurlGitHubAndCoolapkAndOG(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/iammsf/fanke":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"full_name": "iammsf/fanke",
				"name": "fanke",
				"description": "Modern blog engine",
				"stargazers_count": 128,
				"forks_count": 15,
				"language": "Go",
				"owner": {"avatar_url": "https://avatars.githubusercontent.com/u/1?v=4"}
			}`))
		case "/u/12345":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><title>酷安</title></head><body><!-- 「酷友测试」的主页 --><img src="//avatar.coolapk.com/data/avatar/000/12/34/5.jpg"></body></html>`))
		case "/og":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head>
				<meta property="og:title" content="OpenGraph &amp; Title">
				<meta property="og:description" content="OG Desc">
				<meta property="og:image" content="https://example.com/pic.png">
			</head></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	ghURL := strings.Replace(srv.URL, "127.0.0.1", "github.com", 1)
	_ = ghURL

	// GitHub repo 解析
	res, err := unfurlLinkWithClient(ctx, srv.Client(), srv.URL, "https://github.com/iammsf/fanke")
	if err != nil {
		t.Fatalf("github unfurl err: %v", err)
	}
	if res.Platform != "github" || res.Subtitle != "iammsf/fanke" || res.Stat1 != "★ 128" || res.Stat2 != "Go · 15 Forks" {
		t.Fatalf("unexpected github result: %+v", res)
	}

	// Coolapk 解析
	reqCool, _ := http.NewRequest(http.MethodGet, srv.URL+"/u/12345", nil)
	_ = reqCool
	caRes, ok := tryUnfurlCoolapk(ctx, srv.Client(), mustParseURL(t, srv.URL+"/u/12345"), unfurlResult{Platform: "coolapk", Badge: "酷安"})
	if !ok || caRes.Title != "酷友测试" || caRes.Subtitle != "酷安用户 #12345" || caRes.Avatar != "https://avatar.coolapk.com/data/avatar/000/12/34/5.jpg" {
		t.Fatalf("unexpected coolapk result: ok=%v res=%+v", ok, caRes)
	}

	// 通用 OG 解析
	ogRes, err := unfurlLinkWithClient(ctx, srv.Client(), srv.URL, srv.URL+"/og")
	if err != nil {
		t.Fatalf("og unfurl err: %v", err)
	}
	if ogRes.Title != "OpenGraph & Title" || ogRes.Description != "OG Desc" || ogRes.Avatar != "https://example.com/pic.png" {
		t.Fatalf("unexpected og result: %+v", ogRes)
	}
}

func TestRenderSanitizeSocialCard(t *testing.T) {
	raw := `<p>前文</p><social-card platform="github" url="https://github.com/iammsf/fanke" title="Fanke" subtitle="iammsf/fanke" description="简介" avatar="https://example.com/a.png" badge="GitHub" stat1="★ 100" stat2="Go" onclick="alert(1)" style="color:red"></social-card><social-card url="javascript:alert(2)" avatar="data:text/html,xss" title="Bad"></social-card>`
	out := render.SanitizeHTML(raw)
	for _, want := range []string{`<social-card`, `platform="github"`, `url="https://github.com/iammsf/fanke"`, `description="简介"`, `stat1="★ 100"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q preserved in sanitized html:\n%s", want, out)
		}
	}
	for _, bad := range []string{`onclick`, `color:red`, `javascript:`, `data:text/html`} {
		if strings.Contains(out, bad) {
			t.Fatalf("expected %q stripped from sanitized html:\n%s", bad, out)
		}
	}
}

func TestUnfurlCoolapkRetryAndEscape(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		switch r.URL.Path {
		case "/u/56701":
			if strings.Contains(r.UserAgent(), "Fanke-SocialCard") {
				w.WriteHeader(567)
				_, _ = w.Write([]byte("blocked"))
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body><!-- 「A &amp; B」的主页 --><img src="http://avatar.coolapk.com/data/031/71/18/02_avatar_big.jpg?t=1&amp;v=2"></body></html>`))
		case "/u/56702":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body><!-- 「Escaped」的主页 --><script>var u="https:\/\/avatar.coolapk.com\/data\/000\/01\/02\/03.jpg";</script></body></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	res, ok := tryUnfurlCoolapk(context.Background(), srv.Client(), mustParseURL(t, srv.URL+"/u/56701"), unfurlResult{Platform: "coolapk", Badge: "酷安"})
	if !ok || hits != 2 {
		t.Fatalf("expected 567 retry success (hits=2), got ok=%v hits=%d res=%+v", ok, hits, res)
	}
	if res.Title != "A & B" || res.Avatar != "https://avatar.coolapk.com/data/031/71/18/02_avatar_big.jpg?t=1&v=2" {
		t.Fatalf("unexpected coolapk retry result: %+v", res)
	}

	res2, ok := tryUnfurlCoolapk(context.Background(), srv.Client(), mustParseURL(t, srv.URL+"/u/56702"), unfurlResult{Platform: "coolapk", Badge: "酷安"})
	if !ok || res2.Avatar != "https://avatar.coolapk.com/data/000/01/02/03.jpg" {
		t.Fatalf("unexpected coolapk json-escaped result: ok=%v res=%+v", ok, res2)
	}
}

func TestHotlinkAvatarRefererAndMirror(t *testing.T) {
	if ref, ok := hotlinkAvatarReferer("https://avatar.coolapk.com/data/031/71/18/02_avatar_big.jpg"); !ok || ref != "https://www.coolapk.com/" {
		t.Fatalf("unexpected coolapk referer: ok=%v ref=%q", ok, ref)
	}
	if ref, ok := hotlinkAvatarReferer("https://i0.hdslb.com/bfs/face/test.jpg"); !ok || ref != "https://www.bilibili.com/" {
		t.Fatalf("unexpected bilibili referer: ok=%v ref=%q", ok, ref)
	}
	if _, ok := hotlinkAvatarReferer("https://avatars.githubusercontent.com/u/1"); ok {
		t.Fatal("github avatar should not be treated as hotlink-protected")
	}

	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 0x11, G: 0xab, B: 0x60, A: 0xff})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	pngBytes := pngBuf.Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.png":
			if r.Header.Get("Referer") != "https://www.coolapk.com/" {
				w.WriteHeader(567)
				_, _ = w.Write([]byte("<html>blocked</html>"))
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/fake200.jpg":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>not an image</html>"))
		default:
			w.WriteHeader(567)
		}
	}))
	defer srv.Close()

	localStore, err := media.NewLocal(t.TempDir(), "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	app := &App{Local: localStore}
	got, ok := app.mirrorUnfurlAvatar(context.Background(), srv.Client(), "coolapk", srv.URL+"/ok.png", "https://www.coolapk.com/")
	if !ok || !strings.HasPrefix(got, "/uploads/") || !strings.HasSuffix(got, ".png") {
		t.Fatalf("expected mirrored local png url, got ok=%v url=%q", ok, got)
	}
	if _, ok := app.mirrorUnfurlAvatar(context.Background(), srv.Client(), "coolapk", srv.URL+"/ok.png", ""); ok {
		t.Fatal("expected mirror failure without coolapk referer")
	}
	if _, ok := app.mirrorUnfurlAvatar(context.Background(), srv.Client(), "coolapk", srv.URL+"/fake200.jpg", "https://www.coolapk.com/"); ok {
		t.Fatal("expected mirror rejection for non-image 200 payload")
	}

	tr, ok := unfurlBrowserHTTPClient.Transport.(*http.Transport)
	if !ok || tr.Proxy != nil || tr.DialContext == nil || tr.TLSClientConfig == nil {
		t.Fatal("unfurlBrowserHTTPClient missing expected hardened transport")
	}
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS12 || len(tr.TLSClientConfig.CipherSuites) == 0 || len(tr.TLSClientConfig.CurvePreferences) == 0 {
		t.Fatalf("unexpected unfurlBrowserHTTPClient TLS config: %+v", tr.TLSClientConfig)
	}
	badReq, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/admin", nil)
	if err := unfurlBrowserHTTPClient.CheckRedirect(badReq, nil); err == nil {
		t.Fatal("expected unfurlBrowserHTTPClient CheckRedirect to block loopback")
	}
}

func mustParseURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestMatchSocialCustomIcon(t *testing.T) {
	icons := map[string]string{
		"pixpin.com": "/uploads/2026/12/icon-pixpin.png",
		"sub.test":   "/uploads/sub.png",
		"mytool":     "/uploads/mytool.png",
	}
	if got := matchSocialCustomIcon("https://pixpin.com/zh-hans/", "PixPin", "", icons); got != "/uploads/2026/12/icon-pixpin.png" {
		t.Fatalf("exact domain match failed: %q", got)
	}
	if got := matchSocialCustomIcon("https://docs.pixpin.com/guide", "Docs", "", icons); got != "/uploads/2026/12/icon-pixpin.png" {
		t.Fatalf("subdomain match failed: %q", got)
	}
	if got := matchSocialCustomIcon("https://other.example/page", "MyTool App", "", icons); got != "/uploads/mytool.png" {
		t.Fatalf("keyword match failed: %q", got)
	}
	if got := matchSocialCustomIcon("https://unrelated.example/", "Other", "", icons); got != "" {
		t.Fatalf("expected empty for unmatched URL, got %q", got)
	}
	if defaultSocialCustomIcons["pixpin.com"] == "" {
		t.Fatal("expected default pixpin.com custom icon mapping")
	}
}
