package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"fanke/backend/internal/auth"
	"fanke/backend/internal/render"
	"fanke/backend/internal/repo"
)

// routeSlug 还原 URL 编码的 slug，统一解码后匹配库内 UTF-8 原文。
func routeSlug(r *http.Request) string {
	s := chi.URLParam(r, "slug")
	if d, err := url.PathUnescape(s); err == nil {
		return d
	}
	return s
}

// visiblePost 未公开文章的可见性:已公开,或请求携带有效登录凭证且具备该文章的编辑权限(管理员或作者本人)。
// 不能信任 X-Fanke-Internal 之类的自定义头——任何 HTTP 客户端都能伪造。
func visiblePost(r *http.Request, p *repo.Post) bool {
	if p.IsPublic {
		return true
	}
	u := currentUser(r)
	return u.ID != 0 && canEditPost(u, p.AuthorID)
}

func (a *App) defaultCovers(ctx context.Context) map[string]string {
	def, _ := cachedPublicJSON(ctx, &a.publicCache, cacheDefaultCovers, func() (map[string]string, error) {
		return a.loadDefaultCovers(ctx)
	})
	return def
}

func (a *App) loadDefaultCovers(ctx context.Context) (map[string]string, error) {
	raw, err := a.DB.GetSetting(ctx, "default_covers")
	if err != nil {
		return nil, err
	}
	var def map[string]string
	err = json.Unmarshal(raw, &def)
	return def, err
}

func coverOrDefault(p *repo.Post, def map[string]string) {
	if p.CoverURL != "" || len(def) == 0 {
		return
	}
	if u := def[p.Type]; u != "" {
		p.CoverURL = u
	} else if u := def["standard"]; u != "" {
		p.CoverURL = u
	}
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(v)
}

// slug 字符校验：支持中英文、数字、常见标点与 emoji，仍禁止 ".." 防路径穿越。
var slugRe = regexp.MustCompile(`^[a-zA-Z0-9%_\-.~\x{4e00}-\x{9fff}\x{3000}-\x{303f}\x{ff01}-\x{ff65}\x{2600}-\x{27bf}\x{1f300}-\x{1faff}]+$`)

func validSlug(s string) bool {
	return s != "" && len(s) <= 200 && slugRe.MatchString(s) && !strings.Contains(s, "..")
}

type postReq struct {
	Slug           string          `json:"slug"`
	Title          string          `json:"title"`
	Summary        string          `json:"summary"`
	ContentMD      string          `json:"content_md"`
	ContentHTML    string          `json:"content_html"`
	Status         string          `json:"status"`
	Type           string          `json:"type"`
	EditorMode     string          `json:"editor_mode"`
	PageBlocks     json.RawMessage `json:"page_blocks"`
	CoverMediaID   *int64          `json:"cover_media_id"`
	AllowComments  *bool           `json:"allow_comments"`
	IsPublic       *bool           `json:"is_public"`
	AccessPassword *string         `json:"access_password"`
	ClearPassword  bool            `json:"clear_password"`
	PublishedAt    *string         `json:"published_at"`
	Categories     []repo.TermRef  `json:"categories"`
	Tags           []repo.TermRef  `json:"tags"`
}

func normPostType(t string) string {
	switch strings.TrimSpace(t) {
	case "moment":
		return "moment"
	case "page":
		return "page"
	default:
		return "standard"
	}
}

func resolvePostPasswordHash(reqPass *string, clear bool, existing string) (string, error) {
	if clear {
		return "", nil
	}
	if reqPass != nil {
		p := strings.TrimSpace(*reqPass)
		if p != "" {
			if len(p) > auth.MaxPasswordBytes {
				return "", fmt.Errorf("访问密码长度不能超过 %d 字节", auth.MaxPasswordBytes)
			}
			return auth.HashPassword(p)
		}
	}
	return existing, nil
}

func (a *App) ListPostsPublic(w http.ResponseWriter, r *http.Request) {
	q := parsePostQuery(r, "published")
	switch strings.TrimSpace(r.URL.Query().Get("type")) {
	case "standard", "moment", "page":
		q.Type = strings.TrimSpace(r.URL.Query().Get("type"))
	default:
		q.ExcludePages = true
	}
	type homeSort struct {
		Field string `json:"field"`
		Order string `json:"order"`
	}
	hs, _ := cachedPublicJSON(r.Context(), &a.publicCache, cacheHomeSort, func() (homeSort, error) {
		var value homeSort
		raw, err := a.DB.GetSetting(r.Context(), "home_sort")
		if err != nil {
			return value, err
		}
		err = json.Unmarshal(raw, &value)
		return value, err
	})
	switch hs.Field {
	case "words", "type":
		q.SortField = hs.Field
	default:
		q.SortField = "date"
	}
	if hs.Order == "asc" {
		q.SortOrder = "asc"
	}
	a.renderPostList(w, r, q, true)
}

func (a *App) ListPostsAdmin(w http.ResponseWriter, r *http.Request) {
	q := parsePostQuery(r, r.URL.Query().Get("status"))
	q.PublicOnly = false
	switch t := strings.TrimSpace(r.URL.Query().Get("type")); t {
	case "standard", "moment", "page":
		q.Type = t
	}
	if u := currentUser(r); u.Role != "admin" {
		q.AuthorID = u.ID
	}
	a.renderPostList(w, r, q, false)
}

func parsePostQuery(r *http.Request, status string) repo.PostQuery {
	u := r.URL.Query()
	page, _ := strconv.Atoi(u.Get("page"))
	per, _ := strconv.Atoi(u.Get("per"))
	return repo.PostQuery{Status: status, PublicOnly: true, Tag: u.Get("tag"), Category: u.Get("category"), Q: u.Get("q"), Page: page, Per: per}
}

func (a *App) renderPostList(w http.ResponseWriter, r *http.Request, q repo.PostQuery, cacheable bool) {
	var pol icpEffectivePolicy
	if q.PublicOnly {
		pol = a.evalICPPolicy(r)
		if pol.Active {
			cacheable = false
		}
	}
	var (
		items []repo.Post
		total int
		err   error
	)
	if q.PublicOnly && pol.HasHiddenRules() {
		origPage, origPer := q.Page, q.Per
		if origPage <= 0 {
			origPage = 1
		}
		if origPer <= 0 {
			origPer = 10
		}
		allQ := q
		rawItems, qErr := a.listAllPosts(r.Context(), allQ)
		if qErr != nil {
			a.failInternal(w, r, "list posts", qErr)
			return
		}
		filtered := make([]repo.Post, 0, len(rawItems))
		for i := range rawItems {
			if pol.IsPostHidden(&rawItems[i]) {
				continue
			}
			filtered = append(filtered, rawItems[i])
		}
		total = len(filtered)
		start := (origPage - 1) * origPer
		if start > total {
			start = total
		}
		end := start + origPer
		if end > total {
			end = total
		}
		items = filtered[start:end]
	} else {
		items, total, err = a.DB.ListPosts(r.Context(), q)
		if err != nil {
			a.failInternal(w, r, "list posts", err)
			return
		}
	}
	searchTerms := splitSearchTerms(q.Q)
	for i := range items {
		if q.PublicOnly {
			if items[i].HasPassword {
				items[i].Summary = ""
				items[i].MatchSnippet = ""
				items[i].Locked = true
			} else {
				items[i].Summary = processICPOverseasContent(items[i].Summary, pol.Restrict)
				if len(searchTerms) > 0 {
					items[i].MatchSnippet = extractSearchSnippet(items[i].Summary, items[i].ContentMD, searchTerms, pol.Restrict, false)
				}
			}
		} else if len(searchTerms) > 0 {
			items[i].MatchSnippet = extractSearchSnippet(items[i].Summary, items[i].ContentMD, searchTerms, false, false)
		}
		items[i].ContentMD = ""
		items[i].ContentHTML = ""
	}
	if q.PublicOnly {
		def := a.defaultCovers(r.Context())
		for i := range items {
			coverOrDefault(&items[i], def)
		}
	}
	payload := map[string]any{"items": items, "total": total, "page": q.Page, "per": q.Per}
	if cacheable {
		writeJSONCached(w, r, http.StatusOK, payload)
		return
	}
	// 管理端文章列表含私密草稿且按角色隔离,禁止覆盖为 public 缓存。
	writeJSON(w, http.StatusOK, payload)
}

const (
	previewSubject      = "post_preview"
	postUnlockSubject   = "post_unlock"
	unlockCookiePrefix  = "fanke_unlock_"
	postUnlockHeader    = "X-Post-Unlock"
)

func (a *App) hasValidPreviewToken(r *http.Request, postID int64) bool {
	if a == nil || a.Signer == nil || r == nil || postID <= 0 {
		return false
	}
	tok := strings.TrimSpace(r.URL.Query().Get("preview"))
	if tok == "" {
		return false
	}
	claims, err := a.Signer.Parse(tok)
	if err != nil {
		return false
	}
	return claims.Subject == previewSubject && claims.UserID == postID
}

func (a *App) hasValidUnlockToken(r *http.Request, postID int64) bool {
	if a == nil || a.Signer == nil || r == nil || postID <= 0 {
		return false
	}
	candidates := []string{strings.TrimSpace(r.Header.Get(postUnlockHeader))}
	if ck, err := r.Cookie(unlockCookiePrefix + strconv.FormatInt(postID, 10)); err == nil {
		candidates = append(candidates, strings.TrimSpace(ck.Value))
	}
	for _, tok := range candidates {
		if tok == "" {
			continue
		}
		claims, err := a.Signer.Parse(tok)
		if err == nil && claims.Subject == postUnlockSubject && claims.UserID == postID {
			return true
		}
	}
	return false
}

func (a *App) GetPost(w http.ResponseWriter, r *http.Request) {
	slug := routeSlug(r)
	p, err := a.DB.PostBySlug(r.Context(), slug, false, false)
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "post not found")
		return
	}
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "internal error")
		return
	}
	previewValid := a.hasValidPreviewToken(r, p.ID)
	editorVisible := visiblePost(r, p) && (p.IsPublic && p.Status == "published" || currentUser(r).ID != 0)
	if (!p.IsPublic || p.Status != "published") && !editorVisible && !previewValid {
		a.fail(w, http.StatusNotFound, "post not found")
		return
	}
	pol := a.evalICPPolicy(r)
	if !previewValid && pol.IsPostHidden(p) {
		if pol.HiddenPostAction == "notice" {
			writeJSON(w, http.StatusUnavailableForLegalReasons, map[string]any{
				"error": pol.HiddenNoticeText,
				"code":  "icp_hidden",
			})
			return
		}
		a.fail(w, http.StatusNotFound, "post not found")
		return
	}
	canReadAuthor := currentUser(r).ID != 0 && canEditPost(currentUser(r), p.AuthorID)
	unlocked := !p.HasPassword || canReadAuthor || previewValid || a.hasValidUnlockToken(r, p.ID)
	if p.HasPassword && !unlocked {
		p.Locked = true
		p.Summary = ""
		p.ContentMD = ""
		p.ContentHTML = ""
		p.PageBlocks = nil
	} else {
		coverOrDefault(p, a.defaultCovers(r.Context()))
		a.enrichPostImages(r.Context(), p)
		applyICPOverseasFilter(p, !previewValid && pol.Restrict)
	}
	n, _ := a.DB.CommentCountForPost(r.Context(), p.ID)
	out := map[string]any{"post": p, "comments": n}
	if previewValid {
		out["preview"] = true
	}
	if p.IsPublic && p.Status == "published" && !previewValid && !p.HasPassword {
		if p.Type != "page" {
			var termType, termSlug string
			if cat := strings.TrimSpace(r.URL.Query().Get("category")); cat != "" {
				termType, termSlug = "category", cat
			} else if tag := strings.TrimSpace(r.URL.Query().Get("tag")); tag != "" {
				termType, termSlug = "tag", tag
			}
			prev, next, err := a.DB.AdjacentPublicPosts(r.Context(), p.ID, postRefTime(p), termType, termSlug)
			if err != nil {
				log.Printf("adjacent posts lookup failed: %v", err)
			} else {
				hiddenSlugs := a.hiddenSlugSet(r.Context(), pol)
				if prev != nil && !hiddenSlugs[prev.Slug] {
					out["prev"] = prev
				}
				if next != nil && !hiddenSlugs[next.Slug] {
					out["next"] = next
				}
			}
		}
		if pol.Active {
			writeJSON(w, http.StatusOK, out)
			return
		}
		writeJSONCached(w, r, http.StatusOK, out)
		return
	}
	if p.IsPublic && p.Status == "published" && !previewValid && !p.Locked && p.Type != "page" {
		var termType, termSlug string
		if cat := strings.TrimSpace(r.URL.Query().Get("category")); cat != "" {
			termType, termSlug = "category", cat
		} else if tag := strings.TrimSpace(r.URL.Query().Get("tag")); tag != "" {
			termType, termSlug = "tag", tag
		}
		prev, next, err := a.DB.AdjacentPublicPosts(r.Context(), p.ID, postRefTime(p), termType, termSlug)
		if err == nil {
			out["prev"] = prev
			out["next"] = next
		}
	}
	// 草稿预览与密码保护文章禁止进入公共缓存。
	writeJSON(w, http.StatusOK, out)
}

func postRefTime(p *repo.Post) time.Time {
	if p.PublishedAt != nil {
		return *p.PublishedAt
	}
	return p.CreatedAt
}

// resolveUpdateEditorState 在旧版详细表单未回传 editor_mode 与 page_blocks 时保留原值，避免静默清空可视化排版。
func resolveUpdateEditorState(reqMode string, reqBlocks json.RawMessage, old *repo.Post) (string, json.RawMessage) {
	if strings.TrimSpace(reqMode) == "" && len(bytes.TrimSpace(reqBlocks)) == 0 && old != nil {
		mode := old.EditorMode
		if mode != "builder" {
			mode = "richtext"
		}
		return mode, old.PageBlocks
	}
	if reqMode == "builder" {
		return "builder", reqBlocks
	}
	return "richtext", reqBlocks
}

var botUASubstrings = []string{
	"bot", "spider", "crawler", "curl", "wget", "python", "headless",
	"lighthouse", "slurp", "bingpreview", "bytespider", "semrush",
	"ahrefs", "petalbot", "yandex", "scrapy", "httpclient", "go-http-client",
}

func clientIPFromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func isBotOrPrefetch(r *http.Request) bool {
	if r == nil {
		return true
	}
	for _, hdr := range []string{"Purpose", "Sec-Purpose"} {
		v := strings.ToLower(strings.TrimSpace(r.Header.Get(hdr)))
		if strings.Contains(v, "prefetch") || strings.Contains(v, "prerender") {
			return true
		}
	}
	ua := strings.ToLower(strings.TrimSpace(r.Header.Get("User-Agent")))
	if ua == "" {
		return true
	}
	for _, sub := range botUASubstrings {
		if strings.Contains(ua, sub) {
			return true
		}
	}
	return false
}

// enrichPostImages 只在读取接口改写 HTML，不落库。
func (a *App) enrichPostImages(ctx context.Context, p *repo.Post) {
	if p == nil || p.ContentHTML == "" || a.DB == nil {
		return
	}
	srcs := render.ImageSrcs(p.ContentHTML)
	if len(srcs) == 0 {
		return
	}
	dims, err := a.DB.MediaDimsByURLs(ctx, srcs)
	if err != nil {
		log.Printf("enrich images: dims lookup failed: %v", err)
	}
	p.ContentHTML = render.RewriteImages(p.ContentHTML, render.ImgRewrite{
		Thumb: func(src string, w int) string { return a.thumbFor(ctx, src, w) },
		Size: func(src string) (int, int) {
			if d, ok := dims[src]; ok {
				return d[0], d[1]
			}
			return 0, 0
		},
		Widths: ThumbWidths,
	})
}

func (a *App) GetPostAdmin(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	p, ok := a.requireOwnPost(w, r, id)
	if !ok {
		return
	}
	full, err := a.DB.PostBySlug(r.Context(), p.Slug, false, false)
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func (a *App) CreatePost(w http.ResponseWriter, r *http.Request) {
	var req postReq
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Title == "" {
		a.fail(w, http.StatusBadRequest, "标题不能为空")
		return
	}
	if !validSlug(req.Slug) {
		log.Printf("post save: invalid slug %q (len=%d)", req.Slug, len(req.Slug))
		bad := ""
		for _, c := range req.Slug {
			if !slugRe.MatchString(string(c)) {
				bad = fmt.Sprintf("U+%04X", c)
				break
			}
		}
		if bad == "" {
			bad = "(空或超长或含 ..)"
		}
		a.fail(w, http.StatusBadRequest, "slug 含非法字符 "+bad)
		return
	}
	if req.Status != "draft" && req.Status != "published" {
		req.Status = "draft"
	}
	editorMode, rawBlocks := resolveUpdateEditorState(req.EditorMode, req.PageBlocks, nil)
	cleanedBlocks, err := sanitizePageBlocks(rawBlocks)
	if err != nil {
		a.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	htmlOut, contentMD := req.ContentHTML, req.ContentMD
	if strings.TrimSpace(htmlOut) == "" {
		var err error
		htmlOut, err = renderPostMarkdown(contentMD)
		if err != nil {
			a.fail(w, http.StatusInternalServerError, "render failed")
			return
		}
	} else {
		contentMD = ""
	}
	pwdHash, err := resolvePostPasswordHash(req.AccessPassword, req.ClearPassword, "")
	if err != nil {
		a.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	in := repo.PostInput{
		Slug: req.Slug, Title: req.Title, Summary: req.Summary,
		ContentMD: contentMD, ContentHTML: htmlOut, Status: req.Status, Type: normPostType(req.Type),
		EditorMode: editorMode, PageBlocks: cleanedBlocks,
		AuthorID: currentUser(r).ID, CoverMediaID: req.CoverMediaID,
		AllowComments:      req.AllowComments == nil || *req.AllowComments,
		IsPublic:           req.IsPublic == nil || *req.IsPublic,
		AccessPasswordHash: pwdHash,
		Categories:         req.Categories, Tags: req.Tags,
	}
	if req.PublishedAt != nil {
		if t, err := parseTime(*req.PublishedAt); err == nil {
			in.PublishedAt = &t
		}
	}
	if req.Status == "published" && in.PublishedAt == nil {
		now := nowUTC()
		in.PublishedAt = &now
	}
	if err := preparePostSave(r.Context(), BeforePostCreate, 0, &in, nil, a.dispatchLifecycle); err != nil {
		a.fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	id, err := a.DB.CreatePost(r.Context(), in)
	if err != nil {
		if isUnique(err) {
			a.fail(w, http.StatusConflict, "slug exists")
			return
		}
		a.fail(w, http.StatusInternalServerError, "create failed")
		return
	}
	_ = a.dispatchLifecycle(r.Context(), AfterPostCreated, &LifecycleData{PostID: id, Post: &in, ContentHTML: in.ContentHTML})
	p, _ := a.DB.PostByID(r.Context(), id)
	writeJSON(w, http.StatusCreated, p)
}

func (a *App) UpdatePost(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	old, ok := a.requireOwnPost(w, r, id)
	if !ok {
		return
	}
	oldFull, err := a.DB.PostBySlug(r.Context(), old.Slug, false, false)
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "internal error")
		return
	}
	var req postReq
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Title == "" {
		a.fail(w, http.StatusBadRequest, "标题不能为空")
		return
	}
	if !validSlug(req.Slug) {
		log.Printf("post save: invalid slug %q (len=%d)", req.Slug, len(req.Slug))
		bad := ""
		for _, c := range req.Slug {
			if !slugRe.MatchString(string(c)) {
				bad = fmt.Sprintf("U+%04X", c)
				break
			}
		}
		if bad == "" {
			bad = "(空或超长或含 ..)"
		}
		a.fail(w, http.StatusBadRequest, "slug 含非法字符 "+bad)
		return
	}
	if req.Status != "draft" && req.Status != "published" {
		req.Status = old.Status
	}
	editorMode, rawBlocks := resolveUpdateEditorState(req.EditorMode, req.PageBlocks, oldFull)
	cleanedBlocks, err := sanitizePageBlocks(rawBlocks)
	if err != nil {
		a.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	htmlOut, contentMD := req.ContentHTML, req.ContentMD
	if editorMode == "builder" && strings.TrimSpace(htmlOut) == "" && strings.TrimSpace(contentMD) == "" {
		htmlOut = oldFull.ContentHTML
		contentMD = oldFull.ContentMD
	} else if strings.TrimSpace(htmlOut) == "" {
		var err error
		htmlOut, err = renderPostMarkdown(contentMD)
		if err != nil {
			a.fail(w, http.StatusInternalServerError, "render failed")
			return
		}
	} else {
		// HTML 编辑器不会回传旧 Markdown，保留历史正文。
		contentMD = oldFull.ContentMD
	}
	pwdHash, err := resolvePostPasswordHash(req.AccessPassword, req.ClearPassword, oldFull.AccessPasswordHash)
	if err != nil {
		a.fail(w, http.StatusBadRequest, err.Error())
		return
	}
	in := repo.PostInput{
		Slug: req.Slug, Title: req.Title, Summary: req.Summary,
		ContentMD: contentMD, ContentHTML: htmlOut, Status: req.Status, Type: normPostType(req.Type),
		EditorMode: editorMode, PageBlocks: cleanedBlocks,
		AuthorID: old.AuthorID, CoverMediaID: req.CoverMediaID,
		AllowComments:      req.AllowComments == nil || *req.AllowComments,
		IsPublic:           req.IsPublic == nil || *req.IsPublic,
		AccessPasswordHash: pwdHash,
		Categories:         req.Categories, Tags: req.Tags,
	}
	if req.PublishedAt != nil {
		if t, err := parseTime(*req.PublishedAt); err == nil {
			in.PublishedAt = &t
		}
	}
	if req.Status == "published" && in.PublishedAt == nil {
		now := nowUTC()
		in.PublishedAt = &now
	}
	if err := preparePostSave(r.Context(), BeforePostUpdate, id, &in, oldFull, a.dispatchLifecycle); err != nil {
		a.fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := a.DB.UpdatePost(r.Context(), id, in); err != nil {
		if isUnique(err) {
			a.fail(w, http.StatusConflict, "slug exists")
			return
		}
		a.fail(w, http.StatusInternalServerError, "update failed")
		return
	}
	_ = a.dispatchLifecycle(r.Context(), AfterPostUpdated, &LifecycleData{PostID: id, Post: &in, OldPost: oldFull, ContentHTML: in.ContentHTML})
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) DeletePost(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	if _, ok := a.requireOwnPost(w, r, id); !ok {
		return
	}
	if err := a.deletePostWithHooks(r.Context(), id); err != nil {
		var rejected rejectedError
		switch {
		case errors.Is(err, repo.ErrNotFound):
			a.fail(w, http.StatusNotFound, "not found")
		case errors.As(err, &rejected):
			a.fail(w, http.StatusUnprocessableEntity, rejected.Error())
		default:
			a.fail(w, http.StatusInternalServerError, "delete failed")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetPostPublic 列表页快捷切换公开性:仅更新 is_public，不触发正文保存生命周期。
func (a *App) SetPostPublic(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	if _, ok := a.requireOwnPost(w, r, id); !ok {
		return
	}
	var req struct {
		IsPublic bool `json:"is_public"`
	}
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := a.DB.SetPostPublic(r.Context(), id, req.IsPublic); err != nil {
		a.fail(w, http.StatusInternalServerError, "update failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) PublishPost(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	if _, ok := a.requireOwnPost(w, r, id); !ok {
		return
	}
	if err := a.DB.PublishPost(r.Context(), id); err != nil {
		a.fail(w, http.StatusInternalServerError, "publish failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) SetPostSticky(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	if _, ok := a.requireOwnPost(w, r, id); !ok {
		return
	}
	var req struct {
		Sticky bool `json:"sticky"`
	}
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := a.DB.SetPostSticky(r.Context(), id, req.Sticky); err != nil {
		a.fail(w, http.StatusInternalServerError, "update failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) ListStickyPosts(w http.ResponseWriter, r *http.Request) {
	var scope int64
	if u := currentUser(r); u.Role != "admin" {
		scope = u.ID
	}
	items, err := a.DB.ListStickyPosts(r.Context(), scope)
	if err != nil {
		a.failInternal(w, r, "list sticky", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *App) SetStickyOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(req.IDs) > 500 {
		a.fail(w, http.StatusBadRequest, "too many")
		return
	}
	if err := a.DB.SetStickyOrder(r.Context(), req.IDs); err != nil {
		a.fail(w, http.StatusInternalServerError, "save failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CreatePostPreviewLink 生成带有效期的临时草稿/私密文章预览链接。
func (a *App) CreatePostPreviewLink(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	p, ok := a.requireOwnPost(w, r, id)
	if !ok {
		return
	}
	var req struct {
		TTLHours int `json:"ttl_hours"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}
	if req.TTLHours <= 0 {
		req.TTLHours = 24
	}
	if req.TTLHours > 168 {
		req.TTLHours = 168
	}
	if a.Signer == nil {
		a.fail(w, http.StatusServiceUnavailable, "token signer unavailable")
		return
	}
	tok, exp, err := a.Signer.IssueScoped(previewSubject, p.ID, "", time.Duration(req.TTLHours)*time.Hour)
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "issue preview token failed")
		return
	}
	prefix := "/posts/"
	if p.Type == "page" {
		prefix = "/"
	}
	path := prefix + url.PathEscape(p.Slug) + "?preview=" + url.QueryEscape(tok)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      tok,
		"expires_at": exp,
		"path":       path,
	})
}

// UnlockPost 校验文章访问密码并签发受限作用域的 HttpOnly 解锁 Cookie。
func (a *App) UnlockPost(w http.ResponseWriter, r *http.Request) {
	slug := routeSlug(r)
	p, err := a.DB.PostBySlug(r.Context(), slug, true, true)
	if errors.Is(err, repo.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "post not found")
		return
	}
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !p.HasPassword {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	ok, err := auth.VerifyPassword(strings.TrimSpace(req.Password), p.AccessPasswordHash)
	if err != nil || !ok {
		a.fail(w, http.StatusForbidden, "访问密码错误")
		return
	}
	if a.Signer == nil {
		a.fail(w, http.StatusServiceUnavailable, "token signer unavailable")
		return
	}
	ttl := 7 * 24 * time.Hour
	tok, exp, err := a.Signer.IssueScoped(postUnlockSubject, p.ID, strconv.FormatInt(p.ID, 10), ttl)
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "issue unlock token failed")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     unlockCookiePrefix + strconv.FormatInt(p.ID, 10),
		Value:    tok,
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   !a.Cfg.InsecureCookie,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": tok, "expires_at": exp})
}

// GetArchives 返回按年、月分组的时间轴归档数据（不含独立页面 type='page'）。
func (a *App) GetArchives(w http.ResponseWriter, r *http.Request) {
	items, err := a.DB.ListArchivePosts(r.Context())
	if err != nil {
		a.failInternal(w, r, "list archives", err)
		return
	}
	type monthGroup struct {
		Month int                `json:"month"`
		Count int                `json:"count"`
		Items []repo.ArchiveItem `json:"items"`
	}
	type yearGroup struct {
		Year   int          `json:"year"`
		Count  int          `json:"count"`
		Months []monthGroup `json:"months"`
	}
	var years []yearGroup
	for _, it := range items {
		t := it.CreatedAt
		if it.PublishedAt != nil {
			t = *it.PublishedAt
		}
		t = t.In(time.FixedZone("CST", 8*3600))
		y, m := t.Year(), int(t.Month())
		if len(years) == 0 || years[len(years)-1].Year != y {
			years = append(years, yearGroup{Year: y})
		}
		yg := &years[len(years)-1]
		yg.Count++
		if len(yg.Months) == 0 || yg.Months[len(yg.Months)-1].Month != m {
			yg.Months = append(yg.Months, monthGroup{Month: m})
		}
		mg := &yg.Months[len(yg.Months)-1]
		mg.Count++
		mg.Items = append(mg.Items, it)
	}
	if years == nil {
		years = []yearGroup{}
	}
	writeJSONCached(w, r, http.StatusOK, map[string]any{
		"total": len(items),
		"years": years,
	})
}
