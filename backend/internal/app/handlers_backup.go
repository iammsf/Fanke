package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"fanke/backend/internal/buildinfo"
	"fanke/backend/internal/repo"
)

// backupSafeSettingKeys 限定导出的非敏感站点配置键，严禁导出 S3/R2/AI 密钥或凭据。
var backupSafeSettingKeys = []string{
	"site",
	"theme",
	"theme_site",
	"theme_admin",
	"plugins",
	"nav",
	"footer",
	"comment_policy",
	"link_guard",
	"home_sort",
	"default_covers",
	"allow_fake_ip",
	"analytics_settings",
	"tag_fallbacks",
	"page_builder_templates",
}

var backupSlugCleanRe = regexp.MustCompile(`[^a-zA-Z0-9._\-\x{4e00}-\x{9fff}]+`)

func safeBackupFilename(slug string, id int64) string {
	s := strings.TrimSpace(slug)
	s = strings.ReplaceAll(s, "..", "-")
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, "\\", "-")
	s = backupSlugCleanRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, ".-")
	if s == "" {
		s = fmt.Sprintf("post-%d", id)
	}
	return s
}

func yamlQuote(s string) string {
	b, _ := json.Marshal(s)
	// Escape `--` so `-->` inside metadata can never prematurely close the `<!-- ... -->` HTML comment header.
	return strings.ReplaceAll(string(b), "--", `\u002d\u002d`)
}

func renderPostBackupHTML(p repo.Post) []byte {
	var b strings.Builder
	b.WriteString("<!--\n")
	fmt.Fprintf(&b, "id: %d\n", p.ID)
	fmt.Fprintf(&b, "title: %s\n", yamlQuote(p.Title))
	fmt.Fprintf(&b, "slug: %s\n", yamlQuote(p.Slug))
	fmt.Fprintf(&b, "type: %s\n", yamlQuote(p.Type))
	fmt.Fprintf(&b, "status: %s\n", yamlQuote(p.Status))
	fmt.Fprintf(&b, "is_public: %t\n", p.IsPublic)
	fmt.Fprintf(&b, "allow_comments: %t\n", p.AllowComments)
	fmt.Fprintf(&b, "has_password: %t\n", p.HasPassword)
	fmt.Fprintf(&b, "sticky: %d\n", p.Sticky)
	fmt.Fprintf(&b, "editor_mode: %s\n", yamlQuote(p.EditorMode))
	if p.AuthorName != "" {
		fmt.Fprintf(&b, "author: %s\n", yamlQuote(p.AuthorName))
	}
	if p.CoverURL != "" {
		fmt.Fprintf(&b, "cover_url: %s\n", yamlQuote(p.CoverURL))
	}
	if p.Summary != "" {
		fmt.Fprintf(&b, "summary: %s\n", yamlQuote(p.Summary))
	}
	if p.PublishedAt != nil {
		fmt.Fprintf(&b, "published_at: %s\n", yamlQuote(p.PublishedAt.UTC().Format(time.RFC3339)))
	}
	fmt.Fprintf(&b, "created_at: %s\n", yamlQuote(p.CreatedAt.UTC().Format(time.RFC3339)))
	fmt.Fprintf(&b, "updated_at: %s\n", yamlQuote(p.UpdatedAt.UTC().Format(time.RFC3339)))
	var cats, tags []string
	for _, t := range p.Terms {
		if t.Type == "category" {
			cats = append(cats, t.Name)
		} else if t.Type == "tag" {
			tags = append(tags, t.Name)
		}
	}
	if len(cats) > 0 {
		b.WriteString("categories:\n")
		for _, c := range cats {
			fmt.Fprintf(&b, "  - %s\n", yamlQuote(c))
		}
	}
	if len(tags) > 0 {
		b.WriteString("tags:\n")
		for _, tg := range tags {
			fmt.Fprintf(&b, "  - %s\n", yamlQuote(tg))
		}
	}
	b.WriteString("-->\n\n")
	body := p.ContentHTML
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// ExportBackup 导出全站内容备份（articles/pages HTML + 可视化积木 JSON + 非敏感站点配置 + 媒体索引）。
func (a *App) ExportBackup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	posts, err := a.DB.ExportAllPosts(ctx)
	if err != nil {
		a.failInternal(w, r, "export posts", err)
		return
	}
	terms, err := a.DB.ListTerms(ctx, "")
	if err != nil {
		a.failInternal(w, r, "export terms", err)
		return
	}
	allSettings, err := a.DB.AllSettings(ctx)
	if err != nil {
		a.failInternal(w, r, "export settings", err)
		return
	}
	safeSettings := map[string]json.RawMessage{}
	for _, k := range backupSafeSettingKeys {
		if v, ok := allSettings[k]; ok {
			safeSettings[k] = v
		}
	}
	var allMedia []repo.Media
	for offset := 0; ; offset += 200 {
		batch, _, err := a.DB.ListMedia(ctx, 200, offset)
		if err != nil {
			a.failInternal(w, r, "export media", err)
			return
		}
		allMedia = append(allMedia, batch...)
		if len(batch) < 200 {
			break
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeEntry := func(name string, data []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}

	usedNames := map[string]int{}
	for _, p := range posts {
		base := safeBackupFilename(p.Slug, p.ID)
		usedNames[base]++
		if usedNames[base] > 1 {
			base = fmt.Sprintf("%s-%d", base, p.ID)
		}
		if err := writeEntry("posts/"+base+".html", renderPostBackupHTML(p)); err != nil {
			_ = zw.Close()
			a.failInternal(w, r, "zip post", err)
			return
		}
		if p.EditorMode == "builder" && len(bytes.TrimSpace(p.PageBlocks)) > 0 && string(bytes.TrimSpace(p.PageBlocks)) != "null" {
			var pretty bytes.Buffer
			if json.Indent(&pretty, p.PageBlocks, "", "  ") == nil {
				_ = writeEntry("posts/"+base+".blocks.json", pretty.Bytes())
			} else {
				_ = writeEntry("posts/"+base+".blocks.json", p.PageBlocks)
			}
		}
	}

	manifest := map[string]any{
		"exported_at": time.Now().UTC().Format(time.RFC3339),
		"version":     buildinfo.Version,
		"counts": map[string]int{
			"posts": len(posts),
			"terms": len(terms),
			"media": len(allMedia),
		},
		"terms":    terms,
		"settings": safeSettings,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = zw.Close()
		a.failInternal(w, r, "marshal manifest", err)
		return
	}
	if err := writeEntry("manifest.json", manifestBytes); err != nil {
		_ = zw.Close()
		a.failInternal(w, r, "zip manifest", err)
		return
	}

	mediaBytes, err := json.MarshalIndent(map[string]any{"items": allMedia, "total": len(allMedia)}, "", "  ")
	if err != nil {
		_ = zw.Close()
		a.failInternal(w, r, "marshal media", err)
		return
	}
	if err := writeEntry("media.json", mediaBytes); err != nil {
		_ = zw.Close()
		a.failInternal(w, r, "zip media", err)
		return
	}

	if err := zw.Close(); err != nil {
		a.failInternal(w, r, "close zip", err)
		return
	}

	filename := fmt.Sprintf("fanke-backup-%s.zip", time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
