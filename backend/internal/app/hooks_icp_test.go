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
		{"136.121.27.227", false}, // 海外 IP
		{"127.0.0.1", false},      // 本机回环
		{"192.168.4.1", false},    // 内网 IP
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
	pLAN := buildICPPolicy(cfg, "192.168.4.10", false)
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
