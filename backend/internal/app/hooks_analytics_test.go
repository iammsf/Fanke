package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsBotOrPrefetch(t *testing.T) {
	cases := []struct {
		name    string
		ua      string
		purpose string
		want    bool
	}{
		{"normal chrome", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/130.0.0.0", "", false},
		{"googlebot", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "", true},
		{"curl", "curl/8.5.0", "", true},
		{"lighthouse", "Mozilla/5.0 Chrome-Lighthouse", "", true},
		{"prefetch", "Mozilla/5.0 Chrome/130.0.0.0", "prefetch", true},
		{"empty ua", "", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/hello", nil)
			if c.ua != "" {
				req.Header.Set("User-Agent", c.ua)
			}
			if c.purpose != "" {
				req.Header.Set("Sec-Purpose", c.purpose)
			}
			if got := isBotOrPrefetch(req); got != c.want {
				t.Fatalf("isBotOrPrefetch = %v, want %v", got, c.want)
			}
		})
	}
}

func TestClampInt(t *testing.T) {
	if got := clampInt(-5, 0, 100); got != 0 {
		t.Fatalf("got %d, want 0", got)
	}
	if got := clampInt(250, 0, 100); got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
	if got := clampInt(42, 0, 100); got != 42 {
		t.Fatalf("got %d, want 42", got)
	}
}

func TestInjectPublicHookContextStripsSpoofedFields(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ext/visit-analytics/hook/analytics.track", nil)
	req.Header.Set("User-Agent", "curl/8.0")
	req.Header.Set("X-Real-IP", "203.0.113.9")

	spoofed := json.RawMessage(`{"path":"/posts/a","_is_bot":false,"_is_admin":true,"_client_ip":"1.1.1.1"}`)
	out := injectPublicHookContext(req, spoofed)
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["_is_bot"] != true {
		t.Fatalf("expected _is_bot=true, got %v", m["_is_bot"])
	}
	if m["_is_admin"] != false {
		t.Fatalf("expected _is_admin=false, got %v", m["_is_admin"])
	}
	if m["_client_ip"] != "203.0.113.9" {
		t.Fatalf("expected _client_ip=203.0.113.9, got %v", m["_client_ip"])
	}
}

func TestAnalyticsHelpers(t *testing.T) {
	if got := detectDeviceType("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile"); got != "mobile" {
		t.Fatalf("got %q, want mobile", got)
	}
	if got := detectDeviceType("Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X)"); got != "tablet" {
		t.Fatalf("got %q, want tablet", got)
	}
	if got := detectDeviceType("Mozilla/5.0 (Windows NT 10.0; Win64; x64)"); got != "desktop" {
		t.Fatalf("got %q, want desktop", got)
	}
	if got := extractReferrerHost("https://Google.com/search?q=fanke"); got != "google.com" {
		t.Fatalf("got %q, want google.com", got)
	}
	if got := extractReferrerHost("javascript:alert(1)"); got != "" {
		t.Fatalf("expected empty for javascript:, got %q", got)
	}
	if got := normalizeAnalyticsDays(15); got != 14 {
		t.Fatalf("expected default 14, got %d", got)
	}
	if got := normalizeAnalyticsDays(30); got != 30 {
		t.Fatalf("expected 30, got %d", got)
	}
}

func TestAnalyticsExclusionRules(t *testing.T) {
	// IP & CIDR
	ipRules := []string{"203.0.113.5", "192.168.0.0/16", "2001:db8::/32"}
	if !matchExcludedIP("203.0.113.5", ipRules) {
		t.Fatal("exact IP should match")
	}
	if !matchExcludedIP("192.168.1.1", ipRules) {
		t.Fatal("CIDR IPv4 should match")
	}
	if !matchExcludedIP("2001:db8::1", ipRules) {
		t.Fatal("CIDR IPv6 should match")
	}
	if matchExcludedIP("8.8.8.8", ipRules) {
		t.Fatal("unrelated IP should not match")
	}

	// Domain & wildcard
	domRules := []string{"spam.example", "*.internal.test", ".dev.local"}
	if !matchExcludedDomain("spam.example", domRules) {
		t.Fatal("exact domain should match")
	}
	if !matchExcludedDomain("sub.internal.test:8080", domRules) || !matchExcludedDomain("internal.test", domRules) {
		t.Fatal("wildcard domain should match sub and root")
	}
	if !matchExcludedDomain("a.dev.local", domRules) {
		t.Fatal("leading dot domain should match")
	}
	if matchExcludedDomain("notinternal.test", domRules) {
		t.Fatal("partial suffix must not match")
	}

	// Path prefix
	pathRules := []string{"/setup", "/preview"}
	if !matchExcludedPath("/setup/init", pathRules) || !matchExcludedPath("/preview?id=1", pathRules) {
		t.Fatal("path prefix should match")
	}
	if matchExcludedPath("/posts/setup-guide", pathRules) {
		t.Fatal("unrelated path should not match")
	}
}

func TestAnalyticsIPAndGeoHelpers(t *testing.T) {
	if got := normalizeClientIPForStore("203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("got %q, want 203.0.113.9", got)
	}
	if got := normalizeClientIPForStore("203.0.113.9:8443"); got != "203.0.113.9" {
		t.Fatalf("got %q, want 203.0.113.9", got)
	}
	if got := normalizeClientIPForStore("not-an-ip"); got != "" {
		t.Fatalf("expected empty for invalid IP, got %q", got)
	}
	if got := resolveVisitorIPRegion("192.168.1.10"); got != "局域网" {
		t.Fatalf("got %q, want 局域网", got)
	}
	if got := resolveVisitorIPRegion("127.0.0.1"); got != "局域网" {
		t.Fatalf("got %q, want 局域网", got)
	}
	if got := resolveVisitorIPRegion("114.114.114.114"); got != "中国大陆" {
		t.Fatalf("got %q, want 中国大陆", got)
	}
	if got := resolveVisitorIPRegion("8.8.8.8"); got != "海外" {
		t.Fatalf("got %q, want 海外", got)
	}
	if got := resolveVisitorIPRegion("invalid"); got != "" {
		t.Fatalf("expected empty for invalid IP, got %q", got)
	}
	// 默认关闭 IP 与归属地记录
	cfg := loadAnalyticsConfig(t.Context(), nil, nil)
	if cfg.RecordIP || cfg.RecordIPGeo {
		t.Fatalf("expected privacy-friendly defaults false, got record_ip=%v record_ip_geo=%v", cfg.RecordIP, cfg.RecordIPGeo)
	}
}
