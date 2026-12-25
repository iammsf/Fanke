package app

import (
	"strings"
	"testing"
	"time"

	"fanke/backend/internal/repo"
)

func TestRenderPostBackupHTMLEscapesCommentClose(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	p := repo.Post{
		ID:          42,
		Title:       "Title with --> inside",
		Slug:        "test-comment-escape",
		Type:        "post",
		Status:      "published",
		Summary:     "Summary --> test",
		ContentHTML: "<p>Body content</p>",
		CreatedAt:   now,
		UpdatedAt:   now,
		Terms: []repo.Term{
			{Type: "tag", Name: "tag-->1"},
		},
	}
	raw := string(renderPostBackupHTML(p))
	endIdx := strings.Index(raw, "-->\n\n")
	if endIdx < 0 {
		t.Fatalf("missing closing comment delimiter in backup output:\n%s", raw)
	}
	header := raw[len("<!--"):endIdx]
	if strings.Contains(header, "-->") || strings.Contains(header, "--") {
		t.Fatalf("comment header contains unescaped -- sequence:\n%s", header)
	}
	if !strings.Contains(header, `\u002d\u002d\u003e`) {
		t.Fatalf("expected escaped \\u002d\\u002d\\u003e in header:\n%s", header)
	}
}
