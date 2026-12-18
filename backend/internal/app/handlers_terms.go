package app

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"fanke/backend/internal/repo"
)

func validTermName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= 60 && !strings.ContainsAny(name, "\r\n\t\x00")
}

func (a *App) ListTerms(w http.ResponseWriter, r *http.Request) {
	typ := r.URL.Query().Get("type")
	if typ != "" && typ != "category" && typ != "tag" {
		a.fail(w, http.StatusBadRequest, "type must be category or tag")
		return
	}
	items, err := a.DB.ListTerms(r.Context(), typ)
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// ListTermsPublic 返回前台可见术语：仅统计已发布、公开、非独立页面且未被合规策略隐藏的文章，过滤 0 篇空术语。
func (a *App) ListTermsPublic(w http.ResponseWriter, r *http.Request) {
	typ := r.URL.Query().Get("type")
	if typ != "" && typ != "category" && typ != "tag" {
		a.fail(w, http.StatusBadRequest, "type must be category or tag")
		return
	}
	pol := a.evalICPPolicy(r)
	cacheable := !pol.Active
	hiddenIDs := []int64{}
	if pol.HasHiddenRules() {
		posts, err := a.listAllPosts(r.Context(), repo.PostQuery{
			Status:       "published",
			PublicOnly:   true,
			ExcludePages: true,
			SortField:    "date",
		})
		if err != nil {
			a.failInternal(w, r, "list public terms", err)
			return
		}
		for i := range posts {
			if pol.IsPostHidden(&posts[i]) {
				hiddenIDs = append(hiddenIDs, posts[i].ID)
			}
		}
	}
	items, err := a.DB.ListPublicTerms(r.Context(), typ, hiddenIDs)
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "query failed")
		return
	}
	if cacheable {
		writeJSONCached(w, r, http.StatusOK, items)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type termReq struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	Type string `json:"type"`
}

func (a *App) CreateTerm(w http.ResponseWriter, r *http.Request) {
	var req termReq
	if err := decodeJSON(r, &req); err != nil || (req.Type != "category" && req.Type != "tag") {
		a.fail(w, http.StatusBadRequest, "name and type required")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Slug = strings.TrimSpace(req.Slug)
	if !validTermName(req.Name) {
		a.fail(w, http.StatusBadRequest, "名称须为 1-60 个有效字符")
		return
	}
	if req.Slug == "" {
		req.Slug = req.Name
	}
	if !validSlug(req.Slug) {
		a.fail(w, http.StatusBadRequest, "slug 含非法字符或超长")
		return
	}
	id, err := a.DB.CreateTerm(r.Context(), req.Name, req.Slug, req.Type)
	if err != nil {
		if isUnique(err) {
			a.fail(w, http.StatusConflict, "slug exists")
			return
		}
		a.fail(w, http.StatusInternalServerError, "create failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (a *App) UpdateTerm(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	var req termReq
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Slug = strings.TrimSpace(req.Slug)
	if !validTermName(req.Name) {
		a.fail(w, http.StatusBadRequest, "名称须为 1-60 个有效字符")
		return
	}
	if !validSlug(req.Slug) {
		a.fail(w, http.StatusBadRequest, "slug 含非法字符或超长")
		return
	}
	if err := a.DB.UpdateTerm(r.Context(), id, req.Name, req.Slug); err != nil {
		if isUnique(err) {
			a.fail(w, http.StatusConflict, "slug exists")
			return
		}
		a.fail(w, http.StatusInternalServerError, "update failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) DeleteTerm(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "bad id")
		return
	}
	if err := a.DB.DeleteTerm(r.Context(), id); err != nil {
		a.fail(w, http.StatusInternalServerError, "delete failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
