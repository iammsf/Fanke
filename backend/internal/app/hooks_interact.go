package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"fanke/backend/internal/repo"
	"github.com/jackc/pgx/v5"
)

const (
	postInteractTable     = "ext_data_post_interact"
	postInteractConfigKey = "config"
	postInteractSeriesKey = "series"
)

type interactQR struct {
	Label     string `json:"label"`
	URL       string `json:"url"`
	QRURL     string `json:"qr_url,omitempty"`
	Platform  string `json:"platform,omitempty"`
	LaunchURL string `json:"launch_url,omitempty"`
}

type postInteractConfig struct {
	ReactionsEnabled bool         `json:"reactions_enabled"`
	ReactionTypes    []string     `json:"reaction_types"`
	TipEnabled       bool         `json:"tip_enabled"`
	TipTitle         string       `json:"tip_title"`
	TipDescription   string       `json:"tip_description"`
	TipQRCodes       []interactQR `json:"tip_qrcodes"`
	SeriesEnabled    bool         `json:"series_enabled"`
}

type interactSeries struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Slugs       []string `json:"slugs"`
}

type postReactionStore struct {
	Counts map[string]int      `json:"counts"`
	Voters map[string][]string `json:"voters"` // type -> []visitorHash
}

var allowedReactionTypes = map[string]bool{
	"like":       true,
	"insightful": true,
	"cheer":      true,
}

func init() {
	RegisterHook(&Hook{
		Name:        "interact.state",
		Description: "读取文章互动状态（点赞/表态、打赏配置与专题系列上下文）",
		Public:      true,
		Fn:          hookInteractState,
	})
	RegisterHook(&Hook{
		Name:        "interact.react",
		Description: "切换当前访客对文章的情感表态（按访客指纹去重）",
		Public:      true,
		Fn:          hookInteractReact,
	})
	RegisterHook(&Hook{
		Name:        "interact.manage",
		Description: "管理文章互动配置、打赏码与专题系列列表",
		Public:      false,
		Fn:          hookInteractManage,
	})
}

func ensurePostInteractTable(ctx context.Context, a *App) error {
	_, err := a.DB.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+postInteractTable+` (
		id BIGSERIAL PRIMARY KEY,
		k TEXT NOT NULL UNIQUE,
		v JSONB NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	return err
}

func defaultPostInteractConfig() postInteractConfig {
	return postInteractConfig{
		ReactionsEnabled: true,
		ReactionTypes:    []string{"like", "insightful", "cheer"},
		TipEnabled:       true,
		TipTitle:         "喜欢这篇文章？请作者喝杯咖啡",
		TipDescription:   "你的赞赏与分享是我持续输出的最大动力",
		TipQRCodes:       []interactQR{},
		SeriesEnabled:    true,
	}
}

func loadInteractConfig(ctx context.Context, a *App) (postInteractConfig, error) {
	cfg := defaultPostInteractConfig()
	if err := ensurePostInteractTable(ctx, a); err != nil {
		return cfg, err
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+postInteractTable+` WHERE k=$1`, postInteractConfigKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal(raw, &cfg)
	if len(cfg.ReactionTypes) == 0 {
		cfg.ReactionTypes = []string{"like", "insightful", "cheer"}
	}
	// 对历史上仅存了图片 URL 的赞赏码按需惰性回填解析结果与调起协议，并持久化避免重复下载解码。
	updated := false
	for i, qr := range cfg.TipQRCodes {
		if strings.TrimSpace(qr.URL) != "" && strings.TrimSpace(qr.QRURL) == "" && strings.TrimSpace(qr.LaunchURL) == "" {
			resolved := a.resolveInteractQR(ctx, qr, false)
			if resolved.QRURL != "" || resolved.LaunchURL != "" || resolved.Platform != qr.Platform {
				cfg.TipQRCodes[i] = resolved
				updated = true
			}
		}
	}
	if updated {
		if b, err := json.Marshal(cfg); err == nil {
			_, _ = a.DB.Exec(ctx, `INSERT INTO `+postInteractTable+`(k,v,updated_at) VALUES($1,$2::jsonb,now())
				ON CONFLICT (k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, postInteractConfigKey, string(b))
		}
	}
	return cfg, nil
}

func loadInteractSeriesList(ctx context.Context, a *App) ([]interactSeries, error) {
	if err := ensurePostInteractTable(ctx, a); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+postInteractTable+` WHERE k=$1`, postInteractSeriesKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return []interactSeries{}, nil
	}
	if err != nil {
		return nil, err
	}
	var list []interactSeries
	if json.Unmarshal(raw, &list) != nil || list == nil {
		return []interactSeries{}, nil
	}
	return list, nil
}

func loadPostReactions(ctx context.Context, a *App, postID int64) (postReactionStore, error) {
	st := postReactionStore{Counts: map[string]int{}, Voters: map[string][]string{}}
	if err := ensurePostInteractTable(ctx, a); err != nil {
		return st, err
	}
	key := fmt.Sprintf("react:%d", postID)
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+postInteractTable+` WHERE k=$1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	_ = json.Unmarshal(raw, &st)
	if st.Counts == nil {
		st.Counts = map[string]int{}
	}
	if st.Voters == nil {
		st.Voters = map[string][]string{}
	}
	return st, nil
}

func interactVisitorHash(ip, ua string, postID int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("interact:%s|%s|%d", strings.TrimSpace(ip), strings.TrimSpace(ua), postID)))
	return hex.EncodeToString(sum[:12])
}

func publicReactionSummary(st postReactionStore, vHash string) (map[string]int, []string) {
	counts := map[string]int{}
	mine := []string{}
	for k, n := range st.Counts {
		counts[k] = n
	}
	for k, voters := range st.Voters {
		if counts[k] < len(voters) {
			counts[k] = len(voters)
		}
		for _, h := range voters {
			if h == vHash {
				mine = append(mine, k)
				break
			}
		}
	}
	return counts, mine
}

func resolveSeriesContext(ctx context.Context, a *App, slug string, seriesList []interactSeries) any {
	if slug == "" {
		return nil
	}
	for _, s := range seriesList {
		foundIdx := -1
		for i, sl := range s.Slugs {
			if sl == slug {
				foundIdx = i
				break
			}
		}
		if foundIdx < 0 {
			continue
		}
		type seriesPost struct {
			Slug    string `json:"slug"`
			Title   string `json:"title"`
			Current bool   `json:"current"`
		}
		items := make([]seriesPost, 0, len(s.Slugs))
		for _, sl := range s.Slugs {
			title := sl
			if p, err := a.DB.PostBySlug(ctx, sl, true, true); err == nil && p != nil {
				title = p.Title
				items = append(items, seriesPost{
					Slug:    sl,
					Title:   title,
					Current: sl == slug,
				})
			}
		}
		return map[string]any{
			"id":          s.ID,
			"name":        s.Name,
			"description": s.Description,
			"items":       items,
		}
	}
	return nil
}

func hookInteractState(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		PostID int64  `json:"post_id"`
		Slug   string `json:"slug"`
		IP     string `json:"_client_ip"`
		UA     string `json:"_user_agent"`
	}
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	if req.PostID <= 0 && strings.TrimSpace(req.Slug) == "" {
		return nil, errors.New("post_id 或 slug 不能为空")
	}
	cfg, err := loadInteractConfig(ctx, a)
	if err != nil {
		return nil, err
	}
	if req.PostID <= 0 && req.Slug != "" {
		if p, err := a.DB.PostBySlug(ctx, strings.TrimSpace(req.Slug), true, true); err == nil && p != nil {
			req.PostID = p.ID
		}
	}
	st, err := loadPostReactions(ctx, a, req.PostID)
	if err != nil {
		return nil, err
	}
	vHash := interactVisitorHash(req.IP, req.UA, req.PostID)
	counts, mine := publicReactionSummary(st, vHash)

	var seriesCtx any
	if cfg.SeriesEnabled {
		if list, err := loadInteractSeriesList(ctx, a); err == nil {
			seriesCtx = resolveSeriesContext(ctx, a, strings.TrimSpace(req.Slug), list)
		}
	}
	return map[string]any{
		"reactions":    counts,
		"my_reactions": mine,
		"series":       seriesCtx,
		"config":       cfg,
	}, nil
}

func hookInteractReact(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		PostID int64  `json:"post_id"`
		Type   string `json:"type"`
		IP     string `json:"_client_ip"`
		UA     string `json:"_user_agent"`
	}
	if err := json.Unmarshal(payload, &req); err != nil || req.PostID <= 0 {
		return nil, errors.New("post_id 无效")
	}
	typ := strings.TrimSpace(req.Type)
	if !allowedReactionTypes[typ] {
		return nil, errors.New("不支持的表态类型")
	}
	cfg, err := loadInteractConfig(ctx, a)
	if err != nil {
		return nil, err
	}
	if !cfg.ReactionsEnabled {
		return nil, errors.New("文章表态功能已关闭")
	}
	st, err := loadPostReactions(ctx, a, req.PostID)
	if err != nil {
		return nil, err
	}
	vHash := interactVisitorHash(req.IP, req.UA, req.PostID)
	voters := st.Voters[typ]
	reacted := false
	nextVoters := make([]string, 0, len(voters)+1)
	removed := false
	for _, h := range voters {
		if h == vHash {
			removed = true
			continue
		}
		nextVoters = append(nextVoters, h)
	}
	if !removed {
		nextVoters = append(nextVoters, vHash)
		reacted = true
	}
	st.Voters[typ] = nextVoters
	st.Counts[typ] = len(nextVoters)
	key := fmt.Sprintf("react:%d", req.PostID)
	raw, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO `+postInteractTable+`(k,v,updated_at) VALUES($1,$2::jsonb,now())
		ON CONFLICT (k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, key, string(raw)); err != nil {
		return nil, err
	}
	counts, mine := publicReactionSummary(st, vHash)
	return map[string]any{
		"reacted":      reacted,
		"reactions":    counts,
		"my_reactions": mine,
	}, nil
}

func hookInteractManage(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	if err := ensurePostInteractTable(ctx, a); err != nil {
		return nil, err
	}
	var req struct {
		Action string              `json:"action"`
		Config *postInteractConfig `json:"config"`
		Series []interactSeries    `json:"series"`
		URL    string              `json:"url"`
		Label  string              `json:"label"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("参数格式错误")
		}
	}
	switch strings.TrimSpace(req.Action) {
	case "", "get_all":
		cfg, err := loadInteractConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		series, err := loadInteractSeriesList(ctx, a)
		if err != nil {
			return nil, err
		}
		return map[string]any{"config": cfg, "series": series}, nil
	case "decode_qr":
		imgURL := strings.TrimSpace(req.URL)
		if !isAllowedTipImageURL(imgURL) {
			return nil, errors.New("二维码图片地址无效")
		}
		rawBytes, err := a.fetchQRImageBytes(ctx, imgURL)
		if err != nil {
			return nil, err
		}
		decoded, err := decodeQRCodeBytes(rawBytes)
		if err != nil {
			return nil, err
		}
		platform, launchURL := mapQRToLaunchURL(decoded, req.Label)
		return map[string]any{
			"qr_url":     decoded,
			"platform":   platform,
			"launch_url": launchURL,
		}, nil
	case "save_config":
		if req.Config == nil {
			return nil, errors.New("config 不能为空")
		}
		oldCfg, _ := loadInteractConfig(ctx, a)
		oldByURL := map[string]interactQR{}
		for _, oq := range oldCfg.TipQRCodes {
			if strings.TrimSpace(oq.URL) != "" {
				oldByURL[strings.TrimSpace(oq.URL)] = oq
			}
		}
		cfg := *req.Config
		filteredQR := make([]interactQR, 0, len(cfg.TipQRCodes))
		for _, qr := range cfg.TipQRCodes {
			u := strings.TrimSpace(qr.URL)
			if !isAllowedTipImageURL(u) {
				continue
			}
			qr.URL = u
			prev, hadPrev := oldByURL[u]
			force := !hadPrev || (strings.TrimSpace(qr.QRURL) == "" && strings.TrimSpace(prev.QRURL) == "")
			if hadPrev && strings.TrimSpace(qr.QRURL) == "" {
				qr.QRURL = prev.QRURL
			}
			filteredQR = append(filteredQR, a.resolveInteractQR(ctx, qr, force))
		}
		cfg.TipQRCodes = filteredQR
		raw, err := json.Marshal(cfg)
		if err != nil {
			return nil, err
		}
		_, err = a.DB.Exec(ctx, `INSERT INTO `+postInteractTable+`(k,v,updated_at) VALUES($1,$2::jsonb,now())
			ON CONFLICT (k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, postInteractConfigKey, string(raw))
		return map[string]any{"ok": err == nil, "config": cfg}, err
	case "save_series":
		list := req.Series
		if list == nil {
			list = []interactSeries{}
		}
		for i := range list {
			list[i].Name = strings.TrimSpace(list[i].Name)
			list[i].Description = strings.TrimSpace(list[i].Description)
			clean := make([]string, 0, len(list[i].Slugs))
			for _, sl := range list[i].Slugs {
				if t := strings.TrimSpace(sl); t != "" {
					clean = append(clean, t)
				}
			}
			list[i].Slugs = clean
			if list[i].ID == "" {
				list[i].ID = fmt.Sprintf("series-%d", i+1)
			}
		}
		raw, err := json.Marshal(list)
		if err != nil {
			return nil, err
		}
		_, err = a.DB.Exec(ctx, `INSERT INTO `+postInteractTable+`(k,v,updated_at) VALUES($1,$2::jsonb,now())
			ON CONFLICT (k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, postInteractSeriesKey, string(raw))
		return map[string]any{"ok": err == nil, "series": list}, err
	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}
