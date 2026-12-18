package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestNormalizeDomainRule(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"*", ""},
		{"*.", ""},
		{"*.*", ""},
		{".", ""},
		{"..", ""},
		{".example.com", ""},
		{"foo*bar.com", ""},
		{"a..b.com", ""},
		{"*.1.2.3.4", ""},
		{"github.com", "github.com"},
		{"  GitHub.COM. ", "github.com"},
		{"https://Docs.GitHub.com:443/en/pages?a=1#b", "docs.github.com"},
		{"//sub.example.com/path", "sub.example.com"},
		{"*.GitHub.io/foo", "*.github.io"},
		{"*.example.com.", "*.example.com"},
		{"user:pass@evil.example/phish", "evil.example"},
		{"1.2.3.4:8080", "1.2.3.4"},
		{"[2001:db8::1]:8443", "2001:db8::1"},
		{"例子.中国", "xn--fsqu00a.xn--fiqs8s"},
		{"*.例子.中国", "*.xn--fsqu00a.xn--fiqs8s"},
		{"bad\nhost.com", ""},
		{"has space.com", ""},
	}
	for _, tc := range cases {
		if got := normalizeDomainRule(tc.in); got != tc.want {
			t.Errorf("normalizeDomainRule(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeLinkGuard(t *testing.T) {
	empty := normalizeLinkGuard(linkGuardSettings{})
	b, err := json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"enabled":false,"lenient":false,"whitelist":[],"blacklist":[]}` {
		t.Fatalf("unexpected empty json: %s", b)
	}

	got := normalizeLinkGuard(linkGuardSettings{
		Enabled:   true,
		Lenient:   true,
		Whitelist: []string{"https://GitHub.com/x", "github.com", "*.github.io", "  ", "*"},
		Blacklist: []string{"Evil.Example", "evil.example/path", "*.bad.example"},
	})
	wantW := []string{"github.com", "*.github.io"}
	wantB := []string{"evil.example", "*.bad.example"}
	if !slices.Equal(got.Whitelist, wantW) {
		t.Fatalf("whitelist = %v, want %v", got.Whitelist, wantW)
	}
	if !slices.Equal(got.Blacklist, wantB) {
		t.Fatalf("blacklist = %v, want %v", got.Blacklist, wantB)
	}

	many := make([]string, 0, linkGuardMaxRules+50)
	for i := range linkGuardMaxRules + 50 {
		many = append(many, fmt.Sprintf("d%d.example.com", i))
	}
	capped := normalizeLinkGuard(linkGuardSettings{Whitelist: many})
	if len(capped.Whitelist) != linkGuardMaxRules {
		t.Fatalf("expected cap %d, got %d", linkGuardMaxRules, len(capped.Whitelist))
	}
}

func TestPutSettingLinkGuardRejectsInvalidPayload(t *testing.T) {
	a := &App{}
	for _, body := range []string{`null`, `[]`, `"abc"`, `123`, `{bad`, `{"enabled":"yes"}`, `{"whitelist":"github.com"}`} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/admin/settings?key=link_guard", strings.NewReader(body))
		a.PutSetting(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body=%s: status=%d, want 400 (resp=%s)", body, w.Code, w.Body.String())
		}
	}
}
