package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"fanke/backend/internal/render"
	"fanke/backend/internal/repo"
)

// settingSanitizeTags 是核心的「正文消毒标签账本」：
// 插件在 info.json 中通过 sanitize_tags 声明自定义 HTML 标签及其安全属性，
// 安装/更新/启动时登记进账本并即时刷新 render 消毒策略，新增插件无需修改后端代码。
const settingSanitizeTags = "tag_sanitize_rules"

type SanitizeTagDecl struct {
	Attrs        []string `json:"attrs,omitempty"`
	URLAttrs     []string `json:"url_attrs,omitempty"`
	AllowNoAttrs *bool    `json:"allow_no_attrs,omitempty"`
}

type tagSanitizeRecord struct {
	Slug         string   `json:"slug"`
	Version      string   `json:"version"`
	Attrs        []string `json:"attrs,omitempty"`
	URLAttrs     []string `json:"url_attrs,omitempty"`
	AllowNoAttrs *bool    `json:"allow_no_attrs,omitempty"`
}

func loadSanitizeTags(ctx context.Context, db *repo.DB) (map[string]tagSanitizeRecord, error) {
	out := map[string]tagSanitizeRecord{}
	if db == nil {
		return out, nil
	}
	raw, err := db.GetSetting(ctx, settingSanitizeTags)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func normalizeSanitizeAttrs(in []string, field string) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > 32 {
		return nil, errors.New(field + " 过多(≤32)")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, a := range in {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" {
			continue
		}
		if !render.IsSafeCustomAttrName(a) {
			return nil, errors.New(field + " 包含非法或高危属性: " + a)
		}
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out, nil
}

func mergeSanitizeTags(m map[string]tagSanitizeRecord, slug, version string, decls map[string]SanitizeTagDecl) (map[string]tagSanitizeRecord, error) {
	out := make(map[string]tagSanitizeRecord, len(m)+len(decls))
	for tag, rec := range m {
		if rec.Slug != slug {
			out[tag] = rec
		}
	}
	if len(decls) > 16 {
		return nil, errors.New("单插件声明的 sanitize_tags 过多(≤16)")
	}
	for rawTag, decl := range decls {
		tag := strings.ToLower(strings.TrimSpace(rawTag))
		if !render.IsValidCustomTagName(tag) {
			return nil, errors.New("sanitize_tags 标签名非法(必须小写且含连字符, 如 my-tag): " + rawTag)
		}
		if rec, ok := out[tag]; ok && rec.Slug != slug {
			return nil, errors.New("标签 " + tag + " 已由插件 " + rec.Slug + " 登记,所有权唯一")
		}
		attrs, err := normalizeSanitizeAttrs(decl.Attrs, "attrs")
		if err != nil {
			return nil, errors.New("sanitize_tags[" + tag + "]: " + err.Error())
		}
		urlAttrs, err := normalizeSanitizeAttrs(decl.URLAttrs, "url_attrs")
		if err != nil {
			return nil, errors.New("sanitize_tags[" + tag + "]: " + err.Error())
		}
		out[tag] = tagSanitizeRecord{
			Slug:         slug,
			Version:      version,
			Attrs:        attrs,
			URLAttrs:     urlAttrs,
			AllowNoAttrs: decl.AllowNoAttrs,
		}
	}
	return out, nil
}

func validateSanitizeTags(ctx context.Context, db *repo.DB, slug string, decls map[string]SanitizeTagDecl) error {
	if len(decls) == 0 {
		return nil
	}
	m, err := loadSanitizeTags(ctx, db)
	if err != nil {
		return err
	}
	_, err = mergeSanitizeTags(m, slug, "", decls)
	return err
}

func registerSanitizeTags(ctx context.Context, db *repo.DB, slug, version string, decls map[string]SanitizeTagDecl) error {
	if db == nil {
		return nil
	}
	return db.MutateSettingLocked(ctx, settingSanitizeTags, func(raw json.RawMessage) (any, error) {
		m := map[string]tagSanitizeRecord{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, err
			}
		}
		return mergeSanitizeTags(m, slug, version, decls)
	})
}

func sanitizeRecordsToSpecs(m map[string]tagSanitizeRecord) []render.CustomTagSpec {
	specs := make([]render.CustomTagSpec, 0, len(m))
	for tag, rec := range m {
		specs = append(specs, render.CustomTagSpec{
			Tag:          tag,
			Attrs:        rec.Attrs,
			URLAttrs:     rec.URLAttrs,
			AllowNoAttrs: rec.AllowNoAttrs,
		})
	}
	return specs
}

func (a *App) applySanitizeTagsFromDB(ctx context.Context) {
	if a == nil || a.DB == nil {
		return
	}
	m, err := loadSanitizeTags(ctx, a.DB)
	if err != nil {
		log.Printf("加载插件消毒标签账本失败: %v", err)
		return
	}
	render.SetCustomTags(sanitizeRecordsToSpecs(m))
}

// syncExtensionSanitizeTags 启动时扫描磁盘已安装插件的 info.json，同步 sanitize_tags 至账本并刷新消毒策略。
func (a *App) syncExtensionSanitizeTags(ctx context.Context) {
	if a == nil || a.Cfg == nil || a.Cfg.ExtensionsDir == "" {
		return
	}
	entries, err := os.ReadDir(a.Cfg.ExtensionsDir)
	if err != nil {
		a.applySanitizeTagsFromDB(ctx)
		return
	}
	diskSpecs := map[string]tagSanitizeRecord{}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		slug := ent.Name()
		raw, err := os.ReadFile(filepath.Join(a.Cfg.ExtensionsDir, slug, "info.json"))
		if err != nil {
			continue
		}
		var info extInfo
		if json.Unmarshal(raw, &info) != nil || len(info.SanitizeTags) == 0 {
			continue
		}
		if a.DB != nil {
			if err := registerSanitizeTags(ctx, a.DB, slug, info.Version, info.SanitizeTags); err != nil {
				log.Printf("同步插件 %s 的 sanitize_tags 失败: %v", slug, err)
			}
		} else {
			merged, merr := mergeSanitizeTags(diskSpecs, slug, info.Version, info.SanitizeTags)
			if merr == nil {
				diskSpecs = merged
			}
		}
	}
	if a.DB != nil {
		a.applySanitizeTagsFromDB(ctx)
	} else if len(diskSpecs) > 0 {
		render.SetCustomTags(sanitizeRecordsToSpecs(diskSpecs))
	}
}
