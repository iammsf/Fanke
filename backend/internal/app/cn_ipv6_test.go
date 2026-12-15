package app

import "testing"

func TestClassifyVisitorIPv6(t *testing.T) {
	cfg := defaultICPConfig()
	cases := []struct {
		ip       string
		wantCN   bool
		wantReg  string
	}{
		{"240e:3b0:1234::1", true, "cn"},        // 中国电信
		{"2408:8278:184:4920::4000", true, "cn"}, // 中国联通
		{"2409:8a00:1234::1", true, "cn"},        // 中国移动
		{"240a:4001::1", true, "cn"},             // 中国广电
		{"2408:4000::1", true, "cn"},             // 阿里云北京
		{"240b:4001::1", false, "overseas"},      // 阿里云香港/新加坡
		{"2606:4700:4700::1111", false, "overseas"}, // Cloudflare
		{"2001:4860:4860::8888", false, "overseas"}, // Google
		{"fda5:e9ad:3643::4000", false, "lan"},      // 内网 ULA
	}
	for _, tc := range cases {
		res := classifyVisitorIP(tc.ip, cfg, false)
		if res.IsCN != tc.wantCN || res.Region != tc.wantReg {
			t.Fatalf("classifyVisitorIP(%q) = (isCN=%v, region=%q), want (isCN=%v, region=%q)",
				tc.ip, res.IsCN, res.Region, tc.wantCN, tc.wantReg)
		}
	}
}

func TestMergeSanitizeTags(t *testing.T) {
	base := map[string]tagSanitizeRecord{}
	m, err := mergeSanitizeTags(base, "my-plugin", "1.0", map[string]SanitizeTagDecl{
		"my-card": {Attrs: []string{"title"}, URLAttrs: []string{"href"}},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if _, ok := m["my-card"]; !ok {
		t.Fatal("my-card not registered")
	}
	// 拒绝标准标签名（无连字符）
	if _, err := mergeSanitizeTags(m, "bad", "1.0", map[string]SanitizeTagDecl{"script": {}}); err == nil {
		t.Fatal("expected error for standard tag")
	}
	// 拒绝高危属性
	if _, err := mergeSanitizeTags(m, "bad", "1.0", map[string]SanitizeTagDecl{"bad-tag": {Attrs: []string{"onclick"}}}); err == nil {
		t.Fatal("expected error for onclick attr")
	}
	// 拒绝跨插件抢占标签
	if _, err := mergeSanitizeTags(m, "other", "1.0", map[string]SanitizeTagDecl{"my-card": {}}); err == nil {
		t.Fatal("expected ownership conflict error")
	}
}
