package app

import (
	"net"
	"strings"
	"testing"

	"fanke/backend/internal/repo"
)

func TestIsMainlandChinaIPv4(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"223.5.5.5", true},       // 阿里公共 DNS（中国大陆）
		{"114.114.114.114", true}, // 114 DNS（中国大陆）
		{"119.29.29.29", true},    // 腾讯 DNSPod（中国大陆）
		{"8.8.8.8", false},        // Google DNS（美国）
		{"1.1.1.1", false},        // Cloudflare（海外）
		{"9.9.9.9", false},        // Quad9 DNS（海外）
		{"127.0.0.1", false},      // 本机回环
		{"192.168.1.1", false},    // 内网 IP
	}
	for _, tc := range cases {
		ip := net.ParseIP(tc.ip)
		if got := isMainlandChinaIPv4(ip); got != tc.want {
			t.Errorf("isMainlandChinaIPv4(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
}

func TestClassifyVisitorIPAndPolicy(t *testing.T) {
	cfg := defaultICPConfig()
	cfg.HiddenPostIDs = []int64{42}
	cfg.HiddenCategories = []string{"proxy"}
	cfg.HiddenTags = []string{"xray"}
	cfg.WhitelistIPs = []string{"223.5.5.5"}
	cfg.ForceCNIPs = []string{"8.8.8.8"}

	// 普通境内 IP 受限
	pCN := buildICPPolicy(cfg, "114.114.114.114", false)
	if !pCN.IsCN || !pCN.Restrict || !pCN.DisableComments || !pCN.HideDonate {
		t.Fatalf("expected CN visitor to be restricted, got %+v", pCN)
	}
	if !pCN.IsPostHidden(&repo.Post{ID: 42}) {
		t.Fatalf("expected post #42 hidden for CN visitor")
	}
	if !pCN.IsPostHidden(&repo.Post{ID: 99, Terms: []repo.Term{{Type: "tag", Slug: "xray"}}}) {
		t.Fatalf("expected tag=xray post hidden for CN visitor")
	}

	// 管理员豁免
	pAdmin := buildICPPolicy(cfg, "114.114.114.114", true)
	if !pAdmin.Exempt || pAdmin.Restrict || pAdmin.IsPostHidden(&repo.Post{ID: 42}) {
		t.Fatalf("expected admin to be exempted, got %+v", pAdmin)
	}

	// 白名单 IP 豁免
	pWL := buildICPPolicy(cfg, "223.5.5.5", false)
	if !pWL.Exempt || pWL.Restrict {
		t.Fatalf("expected whitelisted CN IP to be exempted, got %+v", pWL)
	}

	// 强制测试 IP（即使原本是海外 IP）
	pForce := buildICPPolicy(cfg, "8.8.8.8", true)
	if !pForce.Restrict {
		t.Fatalf("expected force_cn IP to be restricted, got %+v", pForce)
	}

	// 内网默认豁免
	pLAN := buildICPPolicy(cfg, "192.168.1.10", false)
	if pLAN.Region != "lan" || !pLAN.Exempt || pLAN.Restrict {
		t.Fatalf("expected LAN IP to be exempted, got %+v", pLAN)
	}

	// 海外普通 IP 不受限；开启严查模式后也受限
	pUS := buildICPPolicy(cfg, "1.1.1.1", false)
	if pUS.Restrict {
		t.Fatalf("expected overseas IP unrestricted in normal mode")
	}
	cfg.StrictMode = true
	pUSStrict := buildICPPolicy(cfg, "1.1.1.1", false)
	if !pUSStrict.Restrict {
		t.Fatalf("expected overseas IP restricted in strict mode")
	}
}

func TestBuildSEOFooter(t *testing.T) {
	if got := buildSEOFooter(seoSiteMeta{ICPEnabled: false, ICPNumber: "京ICP备12345678号"}); got != "" {
		t.Fatalf("expected empty footer when disabled, got %q", got)
	}
	got := buildSEOFooter(seoSiteMeta{
		ICPEnabled: true,
		ICPNumber:  "京ICP备2026000001号-1",
		PSBNumber:  "京公网安备11010502000001号",
	})
	if !strings.Contains(got, "https://beian.miit.gov.cn/") || !strings.Contains(got, "code=11010502000001") {
		t.Fatalf("unexpected SEO footer HTML: %s", got)
	}
}

func TestICPOverseasTagAndScan(t *testing.T) {
	sample := `<p>公开内容</p><icp-overseas><p>仅境外可见：SS 与 WireGuard 测试</p></icp-overseas><p>结尾</p>`
	// 境内访客：整段移除
	stripped := processICPOverseasContent(sample, true)
	if strings.Contains(stripped, "仅境外可见") || strings.Contains(stripped, "icp-overseas") {
		t.Fatalf("expected overseas block stripped for CN, got: %s", stripped)
	}
	if !strings.Contains(stripped, "公开内容") || !strings.Contains(stripped, "结尾") {
		t.Fatalf("expected public content preserved, got: %s", stripped)
	}

	// 境外访客：去除外壳标签保留正文
	unwrapped := processICPOverseasContent(sample, false)
	if strings.Contains(unwrapped, "icp-overseas") || !strings.Contains(unwrapped, "仅境外可见：SS 与 WireGuard 测试") {
		t.Fatalf("expected overseas block unwrapped for overseas, got: %s", unwrapped)
	}

	// 合规扫描应忽略已被 <icp-overseas> 包裹的内容
	rules := buildICPScanRules(defaultICPConfig())
	if hits := scanICPFieldText("content", "", sample, rules); len(hits) != 0 {
		t.Fatalf("expected 0 hits when sensitive text is wrapped in icp-overseas, got: %+v", hits)
	}

	// 短词边界匹配：ss 应命中 "接触SS"，但不应误报 class / https / css / pass
	benign := `<p class="test">https://example.com css pass rss process</p>`
	if hits := scanICPFieldText("content", "", benign, rules); len(hits) != 0 {
		t.Fatalf("unexpected false-positive hits on benign text: %+v", hits)
	}
	sensitive := `<p>大概2015年接触SS，搭建了VPN</p>`
	hits := scanICPFieldText("content", "", sensitive, rules)
	if len(hits) < 2 {
		t.Fatalf("expected hits for SS and VPN, got: %+v", hits)
	}

	// JSON page_blocks 过滤
	rawJSON := []byte(`{"blocks":[{"id":"b1","props":{"html":"<p>你好</p><icp-overseas>海外专属</icp-overseas>"}}]}`)
	cnJSON := string(processICPOverseasJSON(rawJSON, true))
	if strings.Contains(cnJSON, "海外专属") || strings.Contains(cnJSON, "icp-overseas") {
		t.Fatalf("expected page_blocks overseas content stripped for CN, got: %s", cnJSON)
	}
	usJSON := string(processICPOverseasJSON(rawJSON, false))
	if !strings.Contains(usJSON, "海外专属") || strings.Contains(usJSON, "icp-overseas") {
		t.Fatalf("expected page_blocks overseas content unwrapped for US, got: %s", usJSON)
	}
}

func TestBuildICPPolicyPayloadExemptReason(t *testing.T) {
	cfg := defaultICPConfig()
	cfg.WhitelistIPs = []string{"223.5.5.5"}
	cfg.ForceCNIPs = []string{"8.8.8.8"}

	cases := []struct {
		name       string
		ip         string
		isAdmin    bool
		wantExempt bool
		wantReason string
	}{
		{"admin_cn", "114.114.114.114", true, true, "admin"},
		{"admin_lan_priority", "192.168.1.10", true, true, "admin"},
		{"whitelist", "223.5.5.5", false, true, "whitelist"},
		{"lan", "192.168.1.10", false, true, "lan"},
		{"normal_cn", "114.114.114.114", false, false, ""},
		{"overseas", "1.1.1.1", false, false, ""},
		{"force_cn_no_leak", "8.8.8.8", true, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := buildICPPolicyPayload(buildICPPolicy(cfg, tc.ip, tc.isAdmin))
			if got, _ := out["exempt"].(bool); got != tc.wantExempt {
				t.Fatalf("exempt = %v, want %v", got, tc.wantExempt)
			}
			raw, exists := out["exempt_reason"]
			if tc.wantReason == "" {
				if exists {
					t.Fatalf("expected exempt_reason omitted, got %v", raw)
				}
				return
			}
			if !exists || raw != tc.wantReason {
				t.Fatalf("exempt_reason = %v (exists=%v), want %q", raw, exists, tc.wantReason)
			}
		})
	}
}
