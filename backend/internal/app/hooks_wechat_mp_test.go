package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderWeChatHTML(t *testing.T) {
	raw := `
<h2>测试小节</h2>
<p>这是一段包含 <a href="https://example.com/a">外链A</a> 和 <code>inline()</code> 的正文。</p>
<fanke-code lang="go" title="main.go">package main
func main() {
  println("hi")
}</fanke-code>
<fanke-img src="/uploads/demo.webp" alt="示意图">图注文字</fanke-img>
<fanke-img src="/uploads/demo2.webp" des="属性图注"></fanke-img>
<social-card platform="github" badge="GitHub" title="LinuxMirrors" subtitle="SuperManito/LinuxMirrors" description="国内一键换源脚本" url="https://github.com/SuperManito/LinuxMirrors"></social-card>
<fanke-social-card platform="GitHub" title="Fanke" desc="自托管博客" url="https://github.com/iammsf/Fanke"></fanke-social-card>
<icp-overseas><p>仅境外可见内容 <a href="https://secret.example.com">秘密链接</a></p><img src="/uploads/secret.png"/></icp-overseas>
<aside>侧边备注</aside>
<p>前缀[icp-overseas]短代码敏感词[/icp-overseas]后缀</p>
<script>alert(1)</script>
`
	res := renderWeChatHTML(raw, "clean", "思，而不凡", "https://boke.masi.fan/posts/test", true, []string{"<ICP-OVERSEAS>", "aside", "bad tag!"}, func(src string) (string, error) {
		if strings.Contains(src, "secret") {
			t.Fatalf("image inside stripped tag must not be uploaded: %s", src)
		}
		return "https://mmbiz.qpic.cn/mmbiz_jpg/mock/0", nil
	})
	if res.ImageCount != 2 {
		t.Fatalf("expected 2 images, got %d", res.ImageCount)
	}
	if res.LinkCount != 3 {
		t.Fatalf("expected 3 footnote links, got %d", res.LinkCount)
	}
	for _, forbidden := range []string{"<script", "仅境外可见内容", "secret.example.com", "侧边备注", "短代码敏感词"} {
		if strings.Contains(res.HTML, forbidden) {
			t.Fatalf("expected %q to be stripped from WeChat HTML", forbidden)
		}
	}
	for _, want := range []string{
		"https://mmbiz.qpic.cn/mmbiz_jpg/mock/0",
		"属性图注",
		"LinuxMirrors",
		"SuperManito/LinuxMirrors",
		"国内一键换源脚本",
		"https://github.com/SuperManito/LinuxMirrors",
		"Fanke",
		"自托管博客",
		"main.go",
		"&nbsp;&nbsp;println",
		"前缀后缀",
		"参考链接",
		"https://example.com/a",
		"本文首发于",
	} {
		if !strings.Contains(res.HTML, want) {
			t.Fatalf("expected %q in WeChat HTML, got:\n%s", want, res.HTML)
		}
	}
}

func TestWeChatStripTagsConfigSemantics(t *testing.T) {
	// 旧配置未包含 strip_tags 字段时，继承默认 icp-overseas
	legacy := defaultWeChatMPConfig()
	if err := json.Unmarshal([]byte(`{"theme":"tech"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if len(legacy.StripTags) != 1 || legacy.StripTags[0] != "icp-overseas" {
		t.Fatalf("expected legacy config to default to [icp-overseas], got %#v", legacy.StripTags)
	}

	// 用户显式清空并保存后，应保持为空切片 [] 而非回退默认值
	cleared := defaultWeChatMPConfig()
	if err := json.Unmarshal([]byte(`{"theme":"tech","strip_tags":[]}`), &cleared); err != nil {
		t.Fatal(err)
	}
	if len(cleared.StripTags) != 0 {
		t.Fatalf("expected explicitly cleared strip_tags to stay empty, got %#v", cleared.StripTags)
	}
	raw, _ := json.Marshal(cleared)
	if !strings.Contains(string(raw), `"strip_tags":[]`) {
		t.Fatalf("expected empty strip_tags serialized as [], got %s", string(raw))
	}

	// 摘要同步剥离
	got := stripWeChatTagsPlain("公开简介 <icp-overseas>敏感</icp-overseas> [aside]忽略[/aside]", []string{"icp-overseas", "aside"})
	if strings.Contains(got, "敏感") || strings.Contains(got, "忽略") || !strings.Contains(got, "公开简介") {
		t.Fatalf("unexpected stripped summary: %q", got)
	}
}

func TestTruncateRunes(t *testing.T) {
	got := wechatTruncateRunes("这是一段超过十个字的中文标题测试", 10)
	if len([]rune(got)) != 10 || !strings.HasSuffix(got, "…") {
		t.Fatalf("unexpected wechatTruncateRunes: %q", got)
	}
}

func TestRenderWeChatHTMLLists(t *testing.T) {
	raw := `
<ul>
<li><strong>短信自动转发与不丢消息</strong>：收到新短信后秒级推送到钉钉。</li>
<li>   </li>
<li><strong>来电实时提醒</strong>：响铃时推送通知。</li>
</ul>
<ol>
<li><strong>一台已 Root 的备用 Android 手机</strong>：我用的是 <code>Redmi K20 Pro</code>。</li>
<li><p><strong>常驻 Linux 服务</strong>：跑在 <code>127.0.0.1</code> 上。</p></li>
<li></li>
<li><strong>嵌套列表项</strong>：说明文字<ul>
<li>子项一</li>
</ul></li>
</ol>
`
	res := renderWeChatHTML(raw, "clean", "思，而不凡", "", false, nil, nil)
	out := res.HTML

	// ul/ol 标签之间不得残留换行空白文本节点（否则微信渲染出空圆点 / 空序号）
	for _, bad := range []string{
		"list-style-type:disc;\">\n",
		"list-style-type:decimal;\">\n",
		"</li>\n<li",
		"</li>\n</ul>",
		"</li>\n</ol>",
		"<li style=\"margin:4px 0;\"></li>",
		"<p style=\"margin:0;line-height:1.8;font-size:15px;color:#1f2937;\"><p ",
		"</strong>\n：",
	} {
		if strings.Contains(out, bad) {
			t.Fatalf("unexpected %q in WeChat list HTML:\n%s", bad, out)
		}
	}

	// ul 中 2 个有效项 + 嵌套 ul 中 1 个有效项 + ol 中 3 个有效项 = 共 6 个 <li>
	if got := strings.Count(out, "<li "); got != 6 {
		t.Fatalf("expected 6 non-empty <li> items, got %d in:\n%s", got, out)
	}

	// 加粗标题与冒号正文必须处于同一个 <p> 内联流
	for _, want := range []string{
		`短信自动转发与不丢消息</strong>：收到新短信后秒级推送到钉钉。</p></li>`,
		`来电实时提醒</strong>：响铃时推送通知。</p></li>`,
		`一台已 Root 的备用 Android 手机</strong>：我用的是 <code `,
		`常驻 Linux 服务</strong>：跑在 <code `,
		`嵌套列表项</strong>：说明文字</p><ul `,
		`子项一</p></li></ul></li>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in WeChat list HTML, got:\n%s", want, out)
		}
	}
}
