package app

import (
	"strings"
	"testing"
)

func TestExtractSearchSnippet(t *testing.T) {
	body := `<h2>前言</h2>
<p>这是一段用来测试搜索命中的较长引言内容，里面包含各种无关描述，确保前面的文字足够长。</p>
<h3>实测</h3>
<p>在 Debian 服务器上部署了自建 <strong>VPS</strong> 线路监测脚本，延迟稳定在 35ms 左右，体验非常好。</p>`

	got := extractSearchSnippet("这是不包含目标词的摘要", body, splitSearchTerms("vps"), false, false)
	if !strings.Contains(strings.ToLower(got), "vps") {
		t.Fatalf("expected snippet to contain matched body term, got %q", got)
	}
	if strings.Contains(got, "<strong>") || strings.Contains(got, "<h3>") {
		t.Fatalf("expected html tags stripped, got %q", got)
	}

	// 受限访客：不得从 <icp-overseas> 块提取片段
	overseasBody := `<p>公开段落</p><icp-overseas><p>境外专属 ShadowSocks 节点说明</p></icp-overseas>`
	gotCN := extractSearchSnippet("", overseasBody, splitSearchTerms("shadowsocks"), true, false)
	if strings.Contains(strings.ToLower(gotCN), "shadowsocks") {
		t.Fatalf("expected restricted visitor snippet to omit icp-overseas, got %q", gotCN)
	}
	gotUS := extractSearchSnippet("", overseasBody, splitSearchTerms("shadowsocks"), false, false)
	if !strings.Contains(strings.ToLower(gotUS), "shadowsocks") {
		t.Fatalf("expected overseas visitor snippet to include unwrapped block, got %q", gotUS)
	}

	// 密码保护文章：绝不提取任何片段
	if gotLocked := extractSearchSnippet("秘密", body, splitSearchTerms("vps"), false, true); gotLocked != "" {
		t.Fatalf("expected empty snippet for locked post, got %q", gotLocked)
	}
}

func TestExtractSearchSnippetPreservesTechnicalSymbols(t *testing.T) {
	body := `<p>请检查 <code>posts_content_html</code>、Python <code>__init__</code> 方法以及路径 <code>~/dir/config</code>。</p>`
	got := extractSearchSnippet("", body, splitSearchTerms("posts_content_html"), false, false)
	for _, want := range []string{"posts_content_html", "__init__", "~/dir/config"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected snippet to preserve %q, got %q", want, got)
		}
	}
}
