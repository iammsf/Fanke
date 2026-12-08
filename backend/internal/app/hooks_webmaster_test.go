package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeWebmasterInputs(t *testing.T) {
	// Google Meta 支持直接粘贴整段 <meta> 标签
	gm, err := normalizeGoogleMeta(`<meta name="google-site-verification" content="AbCd_1234-xyz.99" />`)
	if err != nil || gm != "AbCd_1234-xyz.99" {
		t.Fatalf("normalizeGoogleMeta failed: got %q, err=%v", gm, err)
	}
	if _, err := normalizeGoogleMeta("bad<script>"); err == nil {
		t.Fatal("expected invalid google meta to fail")
	}

	// Google File 支持粘贴内容或文件名
	gf, err := normalizeGoogleFile("google-site-verification: Google1234ABCD5678.html")
	if err != nil || gf != "google1234abcd5678.html" {
		t.Fatalf("normalizeGoogleFile failed: got %q, err=%v", gf, err)
	}
	if _, err := normalizeGoogleFile("../index.html"); err == nil {
		t.Fatal("expected traversal google file to fail")
	}

	// Bing Code 支持粘贴 XML、meta 标签或纯验证码
	bc1, err := normalizeBingCode(`<?xml version="1.0"?><users><user>abcdef0123456789abcdef0123456789</user></users>`)
	if err != nil || bc1 != "ABCDEF0123456789ABCDEF0123456789" {
		t.Fatalf("normalizeBingCode XML failed: got %q, err=%v", bc1, err)
	}
	bc2, err := normalizeBingCode(`<meta name="msvalidate.01" content="0123456789abcdef0123456789abcdef" />`)
	if err != nil || bc2 != "0123456789ABCDEF0123456789ABCDEF" {
		t.Fatalf("normalizeBingCode meta failed: got %q, err=%v", bc2, err)
	}
	if _, err := normalizeBingCode("not-hex-xyz"); err == nil {
		t.Fatal("expected invalid bing code to fail")
	}

	// IndexNow Key 拒绝保留名
	if _, err := normalizeIndexNowKey("robots.txt"); err == nil {
		t.Fatal("expected robots.txt to be rejected")
	}
	ik, err := normalizeIndexNowKey("/abcdef1234567890.txt")
	if err != nil || ik != "abcdef1234567890" {
		t.Fatalf("normalizeIndexNowKey failed: got %q, err=%v", ik, err)
	}
}

func TestSyncWebmasterFilesToDir(t *testing.T) {
	dir := t.TempDir()
	// 预先放 index.html 与 robots.txt，确保绝不被误删或修改
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>ok</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "robots.txt"), []byte("User-agent: *\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := webmasterConfig{
		GoogleFile:  "google11223344aabbccdd.html",
		BingCode:    "0123456789ABCDEF0123456789ABCDEF",
		IndexNowKey: "aabbccdd11223344",
	}
	if err := syncWebmasterFilesToDir(dir, &cfg); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	gBytes, err := os.ReadFile(filepath.Join(dir, "google11223344aabbccdd.html"))
	if err != nil || !strings.Contains(string(gBytes), "google-site-verification: google11223344aabbccdd.html") {
		t.Fatalf("google file mismatch: %q, err=%v", string(gBytes), err)
	}
	bBytes, err := os.ReadFile(filepath.Join(dir, "BingSiteAuth.xml"))
	if err != nil || !strings.Contains(string(bBytes), "<user>0123456789ABCDEF0123456789ABCDEF</user>") {
		t.Fatalf("bing file mismatch: %q, err=%v", string(bBytes), err)
	}
	iBytes, err := os.ReadFile(filepath.Join(dir, "aabbccdd11223344.txt"))
	if err != nil || string(iBytes) != "aabbccdd11223344" {
		t.Fatalf("indexnow file mismatch: %q, err=%v", string(iBytes), err)
	}

	// 清空 Google 文件与更换 IndexNow Key，旧文件应被自动清理，而 index.html 与 robots.txt 完好
	cfg.GoogleFile = ""
	cfg.IndexNowKey = "ffeeddcc99887766"
	if err := syncWebmasterFilesToDir(dir, &cfg); err != nil {
		t.Fatalf("resync failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "google11223344aabbccdd.html")); !os.IsNotExist(err) {
		t.Fatal("old google file should be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "aabbccdd11223344.txt")); !os.IsNotExist(err) {
		t.Fatal("old indexnow file should be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "ffeeddcc99887766.txt")); err != nil {
		t.Fatalf("new indexnow file should exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		t.Fatal("index.html must never be touched")
	}
	if _, err := os.Stat(filepath.Join(dir, "robots.txt")); err != nil {
		t.Fatal("robots.txt must never be touched")
	}
}
