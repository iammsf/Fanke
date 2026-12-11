package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fanke/backend/internal/repo"
	"github.com/jackc/pgx/v5"
)

const (
	postRevisionsSlug      = "post-revisions"
	postRevisionsTable     = "ext_data_post_revisions"
	postRevisionsConfigKey = "config"
)

type postRevisionConfig struct {
	MaxRevisions int `json:"max_revisions"`
}

type postRevisionRecord struct {
	RevID       string          `json:"rev_id"`
	PostID      int64           `json:"post_id"`
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary"`
	ContentMD   string          `json:"content_md"`
	ContentHTML string          `json:"content_html"`
	EditorMode  string          `json:"editor_mode"`
	PageBlocks  json.RawMessage `json:"page_blocks,omitempty"`
	SavedAt     string          `json:"saved_at"`
	Note        string          `json:"note,omitempty"`
}

func init() {
	RegisterHook(&Hook{
		Name:        "revisions.manage",
		Description: "查询、对比与回滚文章历史版本快照",
		Public:      false,
		Fn:          hookRevisionsManage,
	})
	RegisterLifecycleHandler(postRevisionsSlug, BeforePostUpdate, handlePostRevisionCapture)
}

func ensurePostRevisionsTable(ctx context.Context, a *App) error {
	_, err := a.DB.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+postRevisionsTable+` (
		id BIGSERIAL PRIMARY KEY,
		k TEXT NOT NULL UNIQUE,
		v JSONB NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	return err
}

func loadPostRevisionConfig(ctx context.Context, a *App) (postRevisionConfig, error) {
	cfg := postRevisionConfig{MaxRevisions: 20}
	if err := ensurePostRevisionsTable(ctx, a); err != nil {
		return cfg, err
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+postRevisionsTable+` WHERE k=$1`, postRevisionsConfigKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.MaxRevisions < 5 {
		cfg.MaxRevisions = 5
	}
	if cfg.MaxRevisions > 100 {
		cfg.MaxRevisions = 100
	}
	return cfg, nil
}

func revisionPrefix(postID int64) string {
	return fmt.Sprintf("rev:%d:", postID)
}

func handlePostRevisionCapture(ctx context.Context, _ repo.Extension, data *LifecycleData) error {
	a := appFromLifecycleContext(ctx)
	if a == nil || a.DB == nil || data == nil || data.OldPost == nil || data.Post == nil {
		return nil
	}
	old := data.OldPost
	cur := data.Post
	if old.Title == cur.Title &&
		old.Summary == cur.Summary &&
		old.ContentMD == cur.ContentMD &&
		old.ContentHTML == data.ContentHTML &&
		old.EditorMode == cur.EditorMode &&
		bytes.Equal(bytes.TrimSpace(old.PageBlocks), bytes.TrimSpace(cur.PageBlocks)) {
		return nil
	}
	cfg, err := loadPostRevisionConfig(ctx, a)
	if err != nil {
		return nil
	}
	return savePostRevisionSnapshot(ctx, a, old, "保存前自动备份", cfg.MaxRevisions)
}

func savePostRevisionSnapshot(ctx context.Context, a *App, p *repo.Post, note string, maxRev int) error {
	if p == nil || p.ID <= 0 {
		return nil
	}
	if err := ensurePostRevisionsTable(ctx, a); err != nil {
		return err
	}
	now := time.Now().UTC()
	revID := strconv.FormatInt(now.UnixNano(), 10)
	key := revisionPrefix(p.ID) + revID
	rec := postRevisionRecord{
		RevID:       revID,
		PostID:      p.ID,
		Slug:        p.Slug,
		Title:       p.Title,
		Summary:     p.Summary,
		ContentMD:   p.ContentMD,
		ContentHTML: p.ContentHTML,
		EditorMode:  p.EditorMode,
		PageBlocks:  p.PageBlocks,
		SavedAt:     now.Format(time.RFC3339),
		Note:        note,
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO `+postRevisionsTable+`(k,v,updated_at) VALUES($1,$2::jsonb,now())
		ON CONFLICT (k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, key, string(raw)); err != nil {
		return err
	}
	if maxRev > 0 {
		_, _ = a.DB.Exec(ctx, `DELETE FROM `+postRevisionsTable+`
			WHERE k LIKE $1 AND id NOT IN (
				SELECT id FROM `+postRevisionsTable+` WHERE k LIKE $1 ORDER BY created_at DESC, id DESC LIMIT $2
			)`, revisionPrefix(p.ID)+"%", maxRev)
	}
	return nil
}

func hookRevisionsManage(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	if err := ensurePostRevisionsTable(ctx, a); err != nil {
		return nil, err
	}
	var req struct {
		Action string              `json:"action"`
		PostID int64               `json:"post_id"`
		RevID  string              `json:"rev_id"`
		Config *postRevisionConfig `json:"config"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("参数格式错误")
		}
	}
	switch strings.TrimSpace(req.Action) {
	case "get_config":
		cfg, err := loadPostRevisionConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		return map[string]any{"config": cfg}, nil
	case "save_config":
		if req.Config == nil {
			return nil, errors.New("config 不能为空")
		}
		cfg := *req.Config
		if cfg.MaxRevisions < 5 {
			cfg.MaxRevisions = 5
		}
		if cfg.MaxRevisions > 100 {
			cfg.MaxRevisions = 100
		}
		raw, _ := json.Marshal(cfg)
		if _, err := a.DB.Exec(ctx, `INSERT INTO `+postRevisionsTable+`(k,v,updated_at) VALUES($1,$2::jsonb,now())
			ON CONFLICT (k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, postRevisionsConfigKey, string(raw)); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "config": cfg}, nil
	case "list":
		var rows pgx.Rows
		var err error
		if req.PostID > 0 {
			rows, err = a.DB.Query(ctx, `SELECT v FROM `+postRevisionsTable+` WHERE k LIKE $1 ORDER BY created_at DESC, id DESC LIMIT 100`, revisionPrefix(req.PostID)+"%")
		} else {
			rows, err = a.DB.Query(ctx, `SELECT v FROM `+postRevisionsTable+` WHERE k LIKE 'rev:%' ORDER BY created_at DESC, id DESC LIMIT 100`)
		}
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		items := []postRevisionRecord{}
		for rows.Next() {
			var raw json.RawMessage
			if err := rows.Scan(&raw); err != nil {
				return nil, err
			}
			var rec postRevisionRecord
			if json.Unmarshal(raw, &rec) == nil {
				items = append(items, rec)
			}
		}
		return map[string]any{"items": items}, rows.Err()
	case "restore":
		if req.PostID <= 0 || strings.TrimSpace(req.RevID) == "" {
			return nil, errors.New("post_id 和 rev_id 不能为空")
		}
		key := revisionPrefix(req.PostID) + strings.TrimSpace(req.RevID)
		var raw json.RawMessage
		err := a.DB.QueryRow(ctx, `SELECT v FROM `+postRevisionsTable+` WHERE k=$1`, key).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("历史版本不存在")
		}
		if err != nil {
			return nil, err
		}
		var rec postRevisionRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		curMeta, err := a.DB.PostByID(ctx, req.PostID)
		if err != nil {
			return nil, err
		}
		curFull, err := a.DB.PostBySlug(ctx, curMeta.Slug, false, false)
		if err != nil {
			return nil, err
		}
		cfg, _ := loadPostRevisionConfig(ctx, a)
		_ = savePostRevisionSnapshot(ctx, a, curFull, "回滚前自动备份", cfg.MaxRevisions)

		var cats, tags []repo.TermRef
		for _, t := range curFull.Terms {
			if t.Type == "category" {
				cats = append(cats, repo.TermRef{Name: t.Name, Slug: t.Slug})
			} else if t.Type == "tag" {
				tags = append(tags, repo.TermRef{Name: t.Name, Slug: t.Slug})
			}
		}
		in := repo.PostInput{
			Slug:               curFull.Slug,
			Title:              rec.Title,
			Summary:            rec.Summary,
			ContentMD:          rec.ContentMD,
			ContentHTML:        rec.ContentHTML,
			Status:             curFull.Status,
			Type:               curFull.Type,
			EditorMode:         rec.EditorMode,
			PageBlocks:         rec.PageBlocks,
			AuthorID:           curFull.AuthorID,
			CoverMediaID:       curFull.CoverMediaID,
			AllowComments:      curFull.AllowComments,
			IsPublic:           curFull.IsPublic,
			AccessPasswordHash: curFull.AccessPasswordHash,
			PublishedAt:        curFull.PublishedAt,
			Categories:         cats,
			Tags:               tags,
		}
		if err := a.DB.UpdatePost(ctx, req.PostID, in); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "restored": rec}, nil
	case "delete":
		if req.PostID <= 0 || strings.TrimSpace(req.RevID) == "" {
			return nil, errors.New("post_id 和 rev_id 不能为空")
		}
		_, err := a.DB.Exec(ctx, `DELETE FROM `+postRevisionsTable+` WHERE k=$1`, revisionPrefix(req.PostID)+strings.TrimSpace(req.RevID))
		return map[string]any{"ok": err == nil}, err
	case "clear":
		if req.PostID <= 0 {
			return nil, errors.New("post_id 不能为空")
		}
		_, err := a.DB.Exec(ctx, `DELETE FROM `+postRevisionsTable+` WHERE k LIKE $1`, revisionPrefix(req.PostID)+"%")
		return map[string]any{"ok": err == nil}, err
	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}
