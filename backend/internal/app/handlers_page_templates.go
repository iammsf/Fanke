package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

const (
	pageBuilderTemplatesSettingKey = "page_builder_templates"
	maxCustomPageTemplates         = 60
)

var pageTplMu sync.Mutex

type customPageTemplate struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Scope       string          `json:"scope"` // "page" | "block"
	Doc         json.RawMessage `json:"doc,omitempty"`
	Block       json.RawMessage `json:"block,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

type createCustomTemplateReq struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Scope       string          `json:"scope"`
	Doc         json.RawMessage `json:"doc"`
	Block       json.RawMessage `json:"block"`
}

func newTemplateID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "tpl-" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("tpl-%d", time.Now().UnixNano())
}

func sanitizeSingleBlockNode(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, fmt.Errorf("模块模板内容不能为空")
	}
	var node pageBlockItem
	if err := json.Unmarshal(raw, &node); err != nil {
		return nil, fmt.Errorf("模块模板 JSON 格式错误")
	}
	nodes := []pageBlockItem{node}
	totalCount := 0
	nodes, err := sanitizeBlockTree(nodes, 1, &totalCount)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("无效的模块模板")
	}
	encoded, err := json.Marshal(nodes[0])
	if err != nil {
		return nil, fmt.Errorf("序列化模块模板失败")
	}
	return json.RawMessage(encoded), nil
}

func normalizeCustomTemplateReq(req createCustomTemplateReq) (customPageTemplate, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return customPageTemplate{}, fmt.Errorf("模板名称不能为空")
	}
	if utf8.RuneCountInString(name) > 60 {
		return customPageTemplate{}, fmt.Errorf("模板名称最多 60 个字符")
	}
	desc := strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(desc) > 160 {
		desc = string([]rune(desc)[:160])
	}
	scope := strings.TrimSpace(req.Scope)
	if scope != "page" && scope != "block" {
		return customPageTemplate{}, fmt.Errorf("模板作用域只能为 page 或 block")
	}

	out := customPageTemplate{
		ID:          newTemplateID(),
		Name:        name,
		Description: desc,
		Scope:       scope,
		CreatedAt:   time.Now().UTC(),
	}

	if scope == "page" {
		cleaned, err := sanitizePageBlocks(req.Doc)
		if err != nil {
			return customPageTemplate{}, err
		}
		if len(cleaned) == 0 {
			return customPageTemplate{}, fmt.Errorf("整页模板内容不能为空")
		}
		out.Doc = cleaned
	} else {
		cleaned, err := sanitizeSingleBlockNode(req.Block)
		if err != nil {
			return customPageTemplate{}, err
		}
		out.Block = cleaned
	}
	return out, nil
}

func decodeCustomTemplates(raw []byte) []customPageTemplate {
	if len(raw) == 0 {
		return []customPageTemplate{}
	}
	var items []customPageTemplate
	if err := json.Unmarshal(raw, &items); err != nil || items == nil {
		return []customPageTemplate{}
	}
	return items
}

func (a *App) ListPageTemplates(w http.ResponseWriter, r *http.Request) {
	raw, err := a.DB.GetSetting(r.Context(), pageBuilderTemplatesSettingKey)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.fail(w, http.StatusInternalServerError, "读取自定义模板失败")
		return
	}
	items := decodeCustomTemplates(raw)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *App) CreatePageTemplate(w http.ResponseWriter, r *http.Request) {
	var req createCustomTemplateReq
	if err := decodeJSON(r, &req); err != nil {
		a.fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	tpl, err := normalizeCustomTemplateReq(req)
	if err != nil {
		a.fail(w, http.StatusBadRequest, err.Error())
		return
	}

	pageTplMu.Lock()
	defer pageTplMu.Unlock()

	raw, err := a.DB.GetSetting(r.Context(), pageBuilderTemplatesSettingKey)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.fail(w, http.StatusInternalServerError, "读取模板列表失败")
		return
	}
	items := decodeCustomTemplates(raw)
	if len(items) >= maxCustomPageTemplates {
		a.fail(w, http.StatusBadRequest, fmt.Sprintf("最多保存 %d 个自定义模板，请先删除旧模板", maxCustomPageTemplates))
		return
	}
	updated := append([]customPageTemplate{tpl}, items...)
	if err := a.DB.PutSetting(r.Context(), pageBuilderTemplatesSettingKey, updated); err != nil {
		a.fail(w, http.StatusInternalServerError, "保存自定义模板失败")
		return
	}
	writeJSON(w, http.StatusCreated, tpl)
}

func (a *App) DeletePageTemplate(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		a.fail(w, http.StatusBadRequest, "缺少模板 ID")
		return
	}

	pageTplMu.Lock()
	defer pageTplMu.Unlock()

	raw, err := a.DB.GetSetting(r.Context(), pageBuilderTemplatesSettingKey)
	if errors.Is(err, pgx.ErrNoRows) {
		a.fail(w, http.StatusNotFound, "自定义模板不存在")
		return
	}
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "读取自定义模板失败")
		return
	}
	items := decodeCustomTemplates(raw)
	kept := make([]customPageTemplate, 0, len(items))
	found := false
	for _, it := range items {
		if it.ID == id {
			found = true
			continue
		}
		kept = append(kept, it)
	}
	if !found {
		a.fail(w, http.StatusNotFound, "自定义模板不存在")
		return
	}
	if err := a.DB.PutSetting(r.Context(), pageBuilderTemplatesSettingKey, kept); err != nil {
		a.fail(w, http.StatusInternalServerError, "删除自定义模板失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
