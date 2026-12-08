package app

import (
	"encoding/json"
	"testing"
	"time"

	"fanke/backend/internal/repo"
)

func TestPostRefTime(t *testing.T) {
	created := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	published := time.Date(2026, 11, 20, 12, 30, 0, 0, time.UTC)

	pWithoutPub := &repo.Post{CreatedAt: created}
	if got := postRefTime(pWithoutPub); !got.Equal(created) {
		t.Fatalf("got %v, want %v", got, created)
	}

	pWithPub := &repo.Post{CreatedAt: created, PublishedAt: &published}
	if got := postRefTime(pWithPub); !got.Equal(published) {
		t.Fatalf("got %v, want %v", got, published)
	}
}

func TestResolveUpdateEditorState(t *testing.T) {
	oldBlocks := json.RawMessage(`{"version":1,"blocks":[{"id":"b1","type":"paragraph"}]}`)
	oldBuilder := &repo.Post{EditorMode: "builder", PageBlocks: oldBlocks}

	mode, blocks := resolveUpdateEditorState("", nil, oldBuilder)
	if mode != "builder" || string(blocks) != string(oldBlocks) {
		t.Fatalf("expected preserved builder state, got mode=%q blocks=%s", mode, string(blocks))
	}

	mode, blocks = resolveUpdateEditorState("richtext", nil, oldBuilder)
	if mode != "richtext" || blocks != nil {
		t.Fatalf("expected explicit switch to richtext, got mode=%q blocks=%s", mode, string(blocks))
	}

	newBlocks := json.RawMessage(`{"version":1,"blocks":[]}`)
	mode, blocks = resolveUpdateEditorState("builder", newBlocks, oldBuilder)
	if mode != "builder" || string(blocks) != string(newBlocks) {
		t.Fatalf("expected updated builder blocks, got mode=%q blocks=%s", mode, string(blocks))
	}
}
