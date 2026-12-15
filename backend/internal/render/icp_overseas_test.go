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
