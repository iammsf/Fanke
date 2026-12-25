package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fanke/backend/internal/auth"
	"fanke/backend/internal/config"
	"fanke/backend/internal/repo"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestNormPostTypeSupportsPage(t *testing.T) {
	cases := map[string]string{
		"":         "standard",
		"standard": "standard",
		"moment":   "moment",
		"page":     "page",
		"unknown":  "standard",
	}
	for in, want := range cases {
		if got := normPostType(in); got != want {
			t.Fatalf("normPostType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolvePostPasswordAndVerify(t *testing.T) {
	p1 := "FankeSecret!123"
	hash, err := resolvePostPasswordHash(&p1, false, "")
	if err != nil || hash == "" {
		t.Fatalf("resolvePostPasswordHash failed: %v, %q", err, hash)
	}
	ok, err := auth.VerifyPassword(p1, hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword failed: ok=%v err=%v", ok, err)
	}
	// 留空保留旧密码
	empty := "   "
	kept, err := resolvePostPasswordHash(&empty, false, hash)
	if err != nil || kept != hash {
		t.Fatalf("expected existing hash preserved, got %q", kept)
	}
	// ClearPassword 清空
	cleared, err := resolvePostPasswordHash(nil, true, hash)
	if err != nil || cleared != "" {
		t.Fatalf("expected empty hash after clear, got %q", cleared)
	}
}

func TestScopedPreviewAndUnlockTokens(t *testing.T) {
	signer := auth.NewSigner("test-secret-key-32bytes-minimum-1234", time.Minute, time.Hour)
	a := &App{Signer: signer, Cfg: &config.Config{InsecureCookie: true}}

	prevTok, _, err := signer.IssueScoped(previewSubject, 42, "", time.Hour)
	if err != nil {
		t.Fatalf("IssueScoped preview: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/demo?preview="+prevTok, nil)
	if !a.hasValidPreviewToken(req, 42) {
		t.Fatal("expected valid preview token for post 42")
	}
	if a.hasValidPreviewToken(req, 99) {
		t.Fatal("preview token for post 42 must not validate post 99")
	}

	unlockTok, _, err := signer.IssueScoped(postUnlockSubject, 42, "42", time.Hour)
	if err != nil {
		t.Fatalf("IssueScoped unlock: %v", err)
	}
	ureq := httptest.NewRequest(http.MethodGet, "/api/v1/posts/demo", nil)
	ureq.AddCookie(&http.Cookie{Name: unlockCookiePrefix + "42", Value: unlockTok})
	if !a.hasValidUnlockToken(ureq, 42) {
		t.Fatal("expected valid unlock cookie for post 42")
	}
	if a.hasValidUnlockToken(ureq, 43) {
		t.Fatal("unlock cookie for post 42 must not validate post 43")
	}
}

func TestSafeBackupFilenameAndHTML(t *testing.T) {
	if got := safeBackupFilename("../evil/path?x=1", 7); strings.Contains(got, "..") || strings.Contains(got, "/") {
		t.Fatalf("unsafe filename produced: %q", got)
	}
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	htmlDoc := string(renderPostBackupHTML(repo.Post{
		ID:          1,
		Title:       "测试：独立页面",
		Slug:        "about",
		Type:        "page",
		Status:      "published",
		IsPublic:    true,
		HasPassword: true,
		ContentHTML: "<h1>关于</h1>\n<p>你好</p>",
		PublishedAt: &now,
		CreatedAt:   now,
		UpdatedAt:   now,
		Terms:       []repo.Term{{Name: "随笔", Type: "category"}},
	}))
	for _, want := range []string{`title: "测试：独立页面"`, `type: "page"`, `has_password: true`, `<h1>关于</h1>`} {
		if !strings.Contains(htmlDoc, want) {
			t.Fatalf("backup html missing %q:\n%s", want, htmlDoc)
		}
	}
}

func TestInteractReactionsSummary(t *testing.T) {
	h1 := interactVisitorHash("1.2.3.4", "UA1", 10)
	h2 := interactVisitorHash("5.6.7.8", "UA2", 10)
	if h1 == h2 || len(h1) == 0 {
		t.Fatalf("unexpected hashes: %q vs %q", h1, h2)
	}
	st := postReactionStore{
		Counts: map[string]int{"like": 2, "cheer": 1},
		Voters: map[string][]string{"like": {h1, h2}, "cheer": {h2}},
	}
	counts, mine := publicReactionSummary(st, h1)
	if counts["like"] != 2 || counts["cheer"] != 1 {
		t.Fatalf("unexpected counts: %+v", counts)
	}
	if len(mine) != 1 || mine[0] != "like" {
		t.Fatalf("unexpected my_reactions for h1: %+v", mine)
	}
}

func TestValidateNewHooksRegistered(t *testing.T) {
	missing := ValidateHooks([]string{
		"comment_notifier.manage",
		"comment_notifier.test",
		"revisions.manage",
		"interact.state",
		"interact.react",
		"interact.manage",
		"beforeCommentCreate",
		"afterCommentCreated",
		"http.check_url",
	})
	if len(missing) != 0 {
		t.Fatalf("expected all new hooks registered, missing: %v", missing)
	}
}

func TestBeforeCommentCreateStatusPropagation(t *testing.T) {
	c := &repo.Comment{AuthorName: "tester", Content: "<p>hello</p>", Status: "approved"}
	data := &LifecycleData{PostID: 1, Comment: c, CommentRawText: "hello"}
	slug := "test-comment-hook-prop"
	RegisterLifecycleHandler(slug, BeforeCommentCreate, func(_ context.Context, _ repo.Extension, d *LifecycleData) error {
		d.Comment.Status = "pending"
		return nil
	})
	defer func() {
		lifecycleRegistry.Lock()
		delete(lifecycleRegistry.handlers, slug)
		lifecycleRegistry.Unlock()
	}()
	dispatcher := lifecycleDispatcher{
		list: func(context.Context) ([]repo.Extension, error) {
			return []repo.Extension{{Slug: slug, Enabled: true, Initialized: true, Hooks: []string{BeforeCommentCreate}}}, nil
		},
		handlers: map[string]map[string]LifecycleHandler{
			slug: {BeforeCommentCreate: lifecycleRegistry.handlers[slug][BeforeCommentCreate]},
		},
	}
	if err := dispatcher.dispatch(context.Background(), BeforeCommentCreate, data); err != nil {
		t.Fatalf("dispatch err: %v", err)
	}
	if data.Comment.Status != "pending" {
		t.Fatalf("expected status propagated to pending, got %q", data.Comment.Status)
	}
}

func TestQRCodeDecodeAndLaunchMapping(t *testing.T) {
	w := qrcode.NewQRCodeWriter()
	bm, err := w.Encode("https://qr.alipay.com/fkx12345abc", gozxing.BarcodeFormat_QR_CODE, 240, 240, nil)
	if err != nil {
		t.Fatalf("encode qr: %v", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, bm); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	got, err := decodeQRCodeBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("decodeQRCodeBytes failed: %v", err)
	}
	if got != "https://qr.alipay.com/fkx12345abc" {
		t.Fatalf("decoded %q, want alipay qr url", got)
	}
	plat, launch := mapQRToLaunchURL(got, "支付宝")
	if plat != "alipay" || !strings.HasPrefix(launch, "alipays://platformapi/startapp?saId=10000007&qrcode=") {
		t.Fatalf("unexpected alipay mapping: plat=%q launch=%q", plat, launch)
	}
	wPlat, wLaunch := mapQRToLaunchURL("wxp://f2f0abc123", "微信")
	if wPlat != "wechat" || wLaunch != "weixin://scanqrcode" {
		t.Fatalf("unexpected wechat mapping: plat=%q launch=%q", wPlat, wLaunch)
	}
	if isSafeLaunchURL("javascript:alert(1)") || !isSafeLaunchURL("alipays://platformapi/startapp?saId=10000007") || !isSafeLaunchURL("weixin://scanqrcode") {
		t.Fatal("launch url safety check failed")
	}
}

var _ = json.RawMessage{}
