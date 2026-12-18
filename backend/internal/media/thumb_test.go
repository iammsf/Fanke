package media

import "testing"

func TestThumbable(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://meiti.masi.fan/2026/a.jpg", true},
		{"https://meiti.masi.fan/2026/a.JPEG?v=1", true},
		{"/uploads/a.png", true},
		{"https://meiti.masi.fan/2026/a.webp", false},
		{"https://meiti.masi.fan/2026/a.webp?w=480", false},
		{"https://meiti.masi.fan/2026/a.gif", false},
		{"https://meiti.masi.fan/2026/a.svg", false},
		{"https://meiti.masi.fan/2026/a.bmp", false},
		{"data:image/png;base64,abc", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := Thumbable(tc.raw); got != tc.want {
			t.Errorf("Thumbable(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}
