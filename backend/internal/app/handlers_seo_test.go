package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fanke/backend/internal/config"
)

func TestRobotsTXT(t *testing.T) {
	a := &App{Cfg: &config.Config{SiteURL: "https://example.com/"}}
	req := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	rec := httptest.NewRecorder()
	a.RobotsTXT(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content-type=%q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
		t.Fatalf("cache-control=%q", cc)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Sitemap: https://example.com/sitemap.xml\n") {
		t.Fatalf("missing sitemap line in:\n%s", body)
	}
	if !strings.Contains(body, "Disallow: /api/v1/setup\nAllow: /api/v1/setup/status\n") {
		t.Fatalf("missing allow /api/v1/setup/status in:\n%s", body)
	}
	if !strings.Contains(body, "Disallow: /search\n") {
		t.Fatalf("missing disallow /search in:\n%s", body)
	}

	// 未配置 SITE_URL 时回落 Host 且禁止缓存，防止缓存投毒
	aNoSite := &App{Cfg: &config.Config{}}
	req2 := httptest.NewRequest(http.MethodGet, "https://blog.test/robots.txt", nil)
	req2.Header.Set("X-Forwarded-Proto", "https")
	rec2 := httptest.NewRecorder()
	aNoSite.RobotsTXT(rec2, req2)
	if rec2.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache-control without SITE_URL=%q, want no-store", rec2.Header().Get("Cache-Control"))
	}
	if !strings.Contains(rec2.Body.String(), "Sitemap: https://blog.test/sitemap.xml\n") {
		t.Fatalf("unexpected body:\n%s", rec2.Body.String())
	}
}

func TestSEOLegacySearchAndNotFound(t *testing.T) {
	webDir := t.TempDir()
	idx := `<!doctype html><html><head><title>Fanke</title></head><body><div id="__nuxt"></div></body></html>`
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte(idx), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{
		Cfg: &config.Config{
			SiteURL: "https://example.com",
			WebRoot: webDir,
		},
	}
	h := a.Router()

	// /?s=2026 -> 410 Gone + noindex
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?s=2026", nil))
	if rec.Code != http.StatusGone {
		t.Fatalf("/?s=2026 status=%d, want 410", rec.Code)
	}
	if rec.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("missing X-Robots-Tag: %q", rec.Header().Get("X-Robots-Tag"))
	}
	if !strings.Contains(rec.Body.String(), `name="robots" content="noindex, nofollow"`) {
		t.Fatalf("missing robots meta in body:\n%s", rec.Body.String())
	}

	// /?s= 空参数同样返回 410
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, httptest.NewRequest(http.MethodGet, "/?s=", nil))
	if recEmpty.Code != http.StatusGone {
		t.Fatalf("/?s= status=%d, want 410", recEmpty.Code)
	}

	// /archives/ -> 301 /archives
	recArch := httptest.NewRecorder()
	h.ServeHTTP(recArch, httptest.NewRequest(http.MethodGet, "/archives/", nil))
	if recArch.Code != http.StatusMovedPermanently || recArch.Header().Get("Location") != "https://example.com/archives" {
		t.Fatalf("/archives/ status=%d loc=%q", recArch.Code, recArch.Header().Get("Location"))
	}

	// 未知单段与多段路径 -> 404 + noindex
	for _, p := range []string{"/dump.sql", "/nonexistent/", "/foo/bar/baz", "/2025/missing-post/"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d, want 404", p, r.Code)
		}
		if r.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
			t.Fatalf("%s missing X-Robots-Tag: %q", p, r.Header().Get("X-Robots-Tag"))
		}
	}

	// HEAD /robots.txt 返回 200 且无 body
	recHead := httptest.NewRecorder()
	h.ServeHTTP(recHead, httptest.NewRequest(http.MethodHead, "/robots.txt", nil))
	if recHead.Code != http.StatusOK || recHead.Body.Len() != 0 {
		t.Fatalf("HEAD /robots.txt status=%d len=%d", recHead.Code, recHead.Body.Len())
	}
}
