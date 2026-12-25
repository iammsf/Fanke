package render

import (
	"strconv"
	"strings"
	"testing"
)

func TestSanitizePairedImagePlugin(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
		bad  []string
	}{
		{name: "paired", in: `<p><IMG src="/a.jpg" des_pos="bottom">说明 &amp; 文本</IMG></p>`, want: []string{`<img src="/a.jpg" des_pos="bottom">说明 &amp; 文本</img>`}},
		{name: "multiple and empty", in: `<img src="/a.jpg">一</img><img src="/b.jpg"></img>`, want: []string{`<img src="/a.jpg">一</img>`, `<img src="/b.jpg"></img>`}},
		{name: "consecutive images", in: `<img src="/a.jpg"><img src="/b.jpg">说明</img>`, want: []string{`<img src="/a.jpg">`, `<img src="/b.jpg">说明</img>`}},
		{name: "unsafe", in: `<img src="javascript:alert(1)" onerror="alert(1)">坏</img>`, bad: []string{"javascript:", "onerror", "坏</img>"}},
		{name: "self-closing image in wrapper", in: `<fanke-image><img src="/a.jpg" /></fanke-image>`, want: []string{`<img src="/a.jpg"/>`}},
		{name: "script text", in: `<script>var x = '<img src="/fake.jpg">假</img>'</script>`, bad: []string{`<img src="/fake.jpg">假</img>`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SanitizeHTML(tt.in)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Fatalf("SanitizeHTML() missing retained markup %q in %q", want, got)
				}
			}
			for _, bad := range tt.bad {
				if strings.Contains(strings.ToLower(got), strings.ToLower(bad)) {
					t.Fatalf("SanitizeHTML() retained unsafe content %q in %q", bad, got)
				}
			}
		})
	}
}

func TestLinkNoFollowPolicy(t *testing.T) {
	SetSiteHost("https://boke.masi.fan")
	t.Cleanup(func() { SetSiteHost("") })

	cases := []struct {
		name      string
		in        string
		wantRel   string
		forbidRel string
		wantBlank bool
	}{
		{
			name:      "relative path link",
			in:        `<a href="/posts/hello">站内相对</a>`,
			forbidRel: "nofollow",
		},
		{
			name:      "anchor link",
			in:        `<a href="#section-1">页内锚点</a>`,
			forbidRel: "nofollow",
		},
		{
			name:      "same-site absolute link",
			in:        `<a href="https://boke.masi.fan/archives">同站绝对</a>`,
			forbidRel: "nofollow",
		},
		{
			name:      "external link gets nofollow noopener and blank",
			in:        `<a href="https://example.com/page">外链</a>`,
			wantRel:   `rel="nofollow noopener"`,
			wantBlank: true,
		},
		{
			name:      "protocol-relative external link",
			in:        `<a href="//other.example.org/x">协议相对外链</a>`,
			wantRel:   `rel="nofollow noopener"`,
			wantBlank: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeHTML(tc.in)
			if tc.wantRel != "" && !strings.Contains(got, tc.wantRel) {
				t.Fatalf("expected %q in %q", tc.wantRel, got)
			}
			if tc.forbidRel != "" && strings.Contains(strings.ToLower(got), tc.forbidRel) {
				t.Fatalf("must not contain %q in %q", tc.forbidRel, got)
			}
			if tc.wantBlank && !strings.Contains(got, `target="_blank"`) {
				t.Fatalf("expected target=_blank in %q", got)
			}
			if !tc.wantBlank && strings.Contains(got, `target="_blank"`) {
				t.Fatalf("internal link must not force target=_blank in %q", got)
			}
		})
	}
}

func TestSanitizeHTML(t *testing.T) {
	src := `<p class="lead" style="text-align:center">段落</p><table><tr><td>单元格</td></tr></table><img src="/uploads/a.jpg" alt="图片" data-orig="original.jpg" des="说明" onerror="alert(1)"><script>alert(1)</script><a href="javascript:alert(1)">危险链接</a>`
	got := SanitizeHTML(src)

	for _, want := range []string{
		`<p class="lead" style="text-align: center">段落</p>`,
		`<table><tr><td>单元格</td></tr></table>`,
		`<img src="/uploads/a.jpg" alt="图片" data-orig="original.jpg" des="说明">`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("SanitizeHTML() missing retained markup %q in %q", want, got)
		}
	}
	for _, unwanted := range []string{"<script", "onerror", "javascript:", `href="` + "javascript:"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(unwanted)) {
			t.Fatalf("SanitizeHTML() retained unsafe content %q in %q", unwanted, got)
		}
	}
}

func TestSanitizeFankeCodeTag(t *testing.T) {
	src := `<fanke-code lang="go" title="main.go" theme="dracula" highlight="2,4-5" linenumbers="true" wrap="false" onclick="alert(1)" style="color:red">package main&#10;func main() {}</fanke-code>`
	got := SanitizeHTML(src)
	for _, want := range []string{
		`<fanke-code`,
		`lang="go"`,
		`title="main.go"`,
		`theme="dracula"`,
		`highlight="2,4-5"`,
		`linenumbers="true"`,
		`wrap="false"`,
		`package main`,
		`</fanke-code>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("SanitizeHTML() missing %q in %q", want, got)
		}
	}
	for _, bad := range []string{"onclick", "style="} {
		if strings.Contains(strings.ToLower(got), bad) {
			t.Fatalf("SanitizeHTML() retained unsafe %q in %q", bad, got)
		}
	}
}

func TestRewriteImagesPreservesPairedImages(t *testing.T) {
	cfg := ImgRewrite{
		Thumb: func(src string, width int) string {
			return src + "?w=" + strconv.Itoa(width)
		},
	}
	tests := []struct {
		name     string
		in       string
		want     []string
		closings int
	}{
		{
			name:     "paired with description attributes",
			in:       `<p><img src="/a.jpg" des_pos="bottom" des_sty="default">说明</img></p>`,
			want:     []string{`des_pos="bottom"`, `des_sty="default"`, `说明</img>`},
			closings: 1,
		},
		{
			name:     "paired without description attributes",
			in:       `<img src="/a.jpg">说明 &amp; 文本</img>`,
			want:     []string{`说明 &amp; 文本</img>`},
			closings: 1,
		},
		{
			name: "ordinary image",
			in:   `<img src="/a.jpg">普通图片`,
			want: []string{`普通图片`},
		},
		{
			name:     "ordinary and paired images",
			in:       `<img src="/ordinary.jpg"><img src="/a.jpg">说明</img>`,
			want:     []string{`src="/ordinary.jpg?w=740"`, `说明</img>`},
			closings: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RewriteImages(tt.in, cfg)
			for _, want := range append(tt.want, `src="/a.jpg?w=740"`, `srcset="/a.jpg?w=480 480w, /a.jpg?w=740 740w, /a.jpg?w=1080 1080w"`) {
				if !strings.Contains(got, want) {
					t.Fatalf("RewriteImages() missing markup %q in %q", want, got)
				}
			}
			if strings.Count(got, "</img>") != tt.closings || strings.Contains(got, imageBridgeTag) {
				t.Fatalf("RewriteImages() did not restore paired images correctly: %q", got)
			}
		})
	}
}

func TestRewriteImagesUnchangedReturnsSource(t *testing.T) {
	src := `<IMG src='/a.jpg'>说明</IMG>`
	for _, cfg := range []ImgRewrite{
		{},
		{Thumb: func(string, int) string { return "" }},
	} {
		if got := RewriteImages(src, cfg); got != src {
			t.Fatalf("RewriteImages() changed unsupported image: got %q, want %q", got, src)
		}
	}
}

func TestSanitizeFriendLinksTag(t *testing.T) {
	in := `<p>友链：</p><fanke-friend-links group="tech" columns="3" layout="grid" title="友情链接" show_status="true" onclick="alert(1)" style="color:red"></fanke-friend-links>`
	got := SanitizeHTML(in)
	for _, want := range []string{`<fanke-friend-links`, `group="tech"`, `columns="3"`, `layout="grid"`, `title="友情链接"`, `show_status="true"`, `</fanke-friend-links>`} {
		if !strings.Contains(got, want) {
			t.Fatalf("SanitizeHTML() missing %q in %q", want, got)
		}
	}
	for _, bad := range []string{`onclick`, `style=`} {
		if strings.Contains(strings.ToLower(got), bad) {
			t.Fatalf("SanitizeHTML() retained unsafe %q in %q", bad, got)
		}
	}
}

func TestSetSiteHostBareHostPort(t *testing.T) {
	prev := currentSiteHost()
	defer SetSiteHost(prev)

	SetSiteHost("boke.masi.fan:8443")
	if got := currentSiteHost(); got != "boke.masi.fan" {
		t.Fatalf("SetSiteHost(host:port) = %q, want %q", got, "boke.masi.fan")
	}
	SetSiteHost("www.example.com:3000/sub")
	if got := currentSiteHost(); got != "example.com" {
		t.Fatalf("SetSiteHost(www.host:port/path) = %q, want %q", got, "example.com")
	}
	SetSiteHost("[::1]:8080")
	if got := currentSiteHost(); got != "::1" {
		t.Fatalf("SetSiteHost([::1]:8080) = %q, want %q", got, "::1")
	}
}
