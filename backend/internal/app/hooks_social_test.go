package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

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

func mustParseURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
