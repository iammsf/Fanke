package repo

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAdjacentPostSQL(t *testing.T) {
	prevSQL := adjacentPostSQL(true, false)
	for _, want := range []string{
		"p.status = 'published'",
		"p.is_public = TRUE",
		"(COALESCE(p.published_at, p.created_at), p.id) < ($1, $2)",
		"ORDER BY COALESCE(p.published_at, p.created_at) DESC, p.id DESC",
		"LIMIT 1",
	} {
		if !strings.Contains(prevSQL, want) {
			t.Fatalf("prev SQL missing %q:\n%s", want, prevSQL)
		}
	}

	nextSQL := adjacentPostSQL(false, true)
	for _, want := range []string{
		"p.status = 'published'",
		"p.is_public = TRUE",
		"(COALESCE(p.published_at, p.created_at), p.id) > ($1, $2)",
		"JOIN terms t ON t.id = pt.term_id",
		"t.type = $3 AND t.slug = $4",
		"ORDER BY COALESCE(p.published_at, p.created_at) ASC, p.id ASC",
		"LIMIT 1",
	} {
		if !strings.Contains(nextSQL, want) {
			t.Fatalf("scoped next SQL missing %q:\n%s", want, nextSQL)
		}
	}
}

func TestPostNavItemJSON(t *testing.T) {
	item := PostNavItem{Slug: "hello-world", Title: "你好世界"}
	b, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	want := `{"slug":"hello-world","title":"你好世界"}`
	if string(b) != want {
		t.Fatalf("got %s, want %s", string(b), want)
	}
}
