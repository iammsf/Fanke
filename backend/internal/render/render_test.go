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

func TestSanitizeVideoAndIframe(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
		bad  []string
	}{
		{
			name: "valid native video with source and poster",
			in:   `<video controls playsinline preload="metadata" src="/uploads/2026/12/demo.mp4" poster="/uploads/2026/12/poster.jpg" width="1280" height="720" onclick="alert(1)"><source src="/uploads/2026/12/demo.mp4" type="video/mp4"></video>`,
			want: []string{`<video`, `controls`, `playsinline`, `preload="metadata"`, `src="/uploads/2026/12/demo.mp4"`, `poster="/uploads/2026/12/poster.jpg"`, `<source src="/uploads/2026/12/demo.mp4" type="video/mp4">`, `</video>`},
			bad:  []string{`onclick`},
		},
		{
			name: "valid bilibili iframe gets hardened attrs",
			in:   `<iframe src="https://player.bilibili.com/player.html?bvid=BV1xx411c7mD&amp;high_quality=1" allowfullscreen="true" scrolling="no" frameborder="0"></iframe>`,
			want: []string{`<iframe`, `src="https://player.bilibili.com/player.html?bvid=BV1xx411c7mD&amp;high_quality=1"`, `sandbox="allow-scripts allow-same-origin allow-presentation"`, `referrerpolicy="strict-origin-when-cross-origin"`, `loading="lazy"`, `</iframe>`},
		},
		{
			name: "valid youtube and youtube-nocookie iframes",
			in:   `<iframe src="https://www.youtube.com/embed/dQw4w9WgXcQ"></iframe><iframe src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"></iframe>`,
			want: []string{`src="https://www.youtube.com/embed/dQw4w9WgXcQ"`, `src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"`, `sandbox="allow-scripts allow-same-origin allow-presentation"`},
		},
		{
			name: "unsafe video and source URLs stripped",
			in:   `<video controls src="javascript:alert(1)" poster="data:image/svg+xml;base64,PHN2Zz4="><source src="//evil.example/a.mp4" type="video/mp4"></video>`,
			bad:  []string{`javascript:`, `data:image`, `//evil.example`},
		},
		{
			name: "arbitrary origin iframe completely removed",
			in:   `<p>前文</p><iframe src="https://evil.example/embed" width="600" height="400">fallback</iframe><p>后文</p>`,
			want: []string{`<p>前文</p>`, `<p>后文</p>`},
			bad:  []string{`<iframe`, `</iframe>`, `evil.example`, `fallback`},
		},
		{
			name: "protocol-relative and http iframe removed",
			in:   `<iframe src="//player.bilibili.com/player.html?bvid=BV1"></iframe><iframe src="http://player.bilibili.com/player.html?bvid=BV2"></iframe>`,
			bad:  []string{`<iframe`, `</iframe>`, `BV1`, `BV2`},
		},
		{
			name: "adaptive video data-src and data-poster allowed when safe",
			in: `<video controls playsinline preload="none" src="/uploads/l.mp4" ` +
				`data-src-landscape="/uploads/l.mp4" data-src-portrait="/uploads/p.mp4" data-src-square="/uploads/s.mp4" ` +
				`data-poster-landscape="/uploads/l.jpg" data-poster-portrait="/uploads/p.jpg" data-poster-square="/uploads/s.jpg"></video>`,
			want: []string{
				`data-src-landscape="/uploads/l.mp4"`,
				`data-src-portrait="/uploads/p.mp4"`,
				`data-src-square="/uploads/s.mp4"`,
				`data-poster-landscape="/uploads/l.jpg"`,
				`data-poster-portrait="/uploads/p.jpg"`,
				`data-poster-square="/uploads/s.jpg"`,
				`preload="none"`,
			},
		},
		{
			name: "adaptive video strips unsafe javascript data and protocol-relative URLs",
			in: `<video controls playsinline preload="none" ` +
				`data-src-landscape="javascript:alert(1)" data-src-portrait="data:video/mp4;base64,AAAA" data-src-square="//evil.example/s.mp4" ` +
				`data-poster-landscape="javascript:alert(2)" data-poster-portrait="data:image/svg+xml;base64,PHN2Zz4=" data-poster-square="//evil.example/s.jpg"></video>`,
			bad: []string{`javascript:`, `data:video`, `data:image`, `//evil.example`},
		},
		{
			name: "video alignment styles preserved and unsafe CSS stripped",
			in: `<video controls playsinline preload="none" src="/uploads/v.mp4" ` +
				`style="display: block; margin-left: auto; margin-right: auto; position: fixed; background-image: url(javascript:alert(1))"></video>` +
				`<p style="text-align: center;"><video controls src="/uploads/v2.mp4"></video></p>`,
			want: []string{
				`display: block`,
				`margin-left: auto`,
				`margin-right: auto`,
				`text-align: center`,
			},
			bad: []string{`position`, `background-image`, `javascript:`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SanitizeHTML(tt.in)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Fatalf("SanitizeHTML() missing %q in %q", w, got)
				}
			}
			for _, b := range tt.bad {
				if strings.Contains(strings.ToLower(got), strings.ToLower(b)) {
					t.Fatalf("SanitizeHTML() retained unwanted %q in %q", b, got)
				}
			}
		})
	}
}
