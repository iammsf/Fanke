package render

import (
	"strings"
	"testing"
)

func TestSanitizePreservesICPOverseas(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   `<icp-overseas><p>第二段 ShadowSocks</p></icp-overseas>`,
			want: `<icp-overseas><p>第二段 ShadowSocks</p></icp-overseas>`,
		},
		{
			in:   `<p><icp-overseas>行内文本</icp-overseas></p>`,
			want: `<p><icp-overseas>行内文本</icp-overseas></p>`,
		},
		{
			in:   `<icp-overseas onclick="alert(1)"><h2>Xray</h2><p>说明</p></icp-overseas>`,
			want: `<icp-overseas><h2>Xray</h2><p>说明</p></icp-overseas>`,
		},
	}
	for _, tc := range cases {
		got := SanitizeHTML(tc.in)
		if got != tc.want {
			t.Fatalf("SanitizeHTML(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
		}
		if strings.Contains(got, "onclick") {
			t.Fatalf("unsafe attr leaked: %q", got)
		}
	}
}

func TestDynamicPluginCustomTags(t *testing.T) {
	defer SetCustomTags(nil)
	SetCustomTags([]CustomTagSpec{
		{
			Tag:      "my-callout",
			Attrs:    []string{"kind", "title", "onclick", "style"}, // onclick/style 必须被忽略
			URLAttrs: []string{"href"},
		},
	})
	in := `<my-callout kind="warn" title="提示" href="https://example.com" onclick="alert(1)" style="color:red"><p>正文</p></my-callout>`
	got := SanitizeHTML(in)
	want := `<my-callout kind="warn" title="提示" href="https://example.com"><p>正文</p></my-callout>`
	if got != want {
		t.Fatalf("dynamic tag sanitize mismatch\n got: %q\nwant: %q", got, want)
	}
	badURL := `<my-callout href="javascript:alert(1)">ok</my-callout>`
	if strings.Contains(SanitizeHTML(badURL), "javascript:") {
		t.Fatalf("javascript: URL leaked in custom tag")
	}
	// 无属性也能保留
	noAttr := `<my-callout><p>无属性</p></my-callout>`
	if got := SanitizeHTML(noAttr); got != noAttr {
		t.Fatalf("attribute-less dynamic tag stripped: %q", got)
	}
}
