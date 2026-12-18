package app

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/idna"

	"fanke/backend/internal/netutil"
)

// 公开配置白名单:前端渲染所需。
var publicSettings = []string{"site", "theme", "theme_site", "theme_admin", "plugins", "nav", "comment_policy", "link_guard"}

const (
	linkGuardSettingKey = "link_guard"
	linkGuardMaxRules   = 500
)

type linkGuardSettings struct {
	Enabled   bool     `json:"enabled"`
	Lenient   bool     `json:"lenient"`
	Whitelist []string `json:"whitelist"`
	Blacklist []string `json:"blacklist"`
}

func normalizeDomainRule(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 || s[i] == 0x7f {
			return ""
		}
	}
	wildcard := false
	if strings.HasPrefix(s, "*.") {
		wildcard = true
		s = s[2:]
		if strings.Contains(s, "://") || strings.HasPrefix(s, "//") {
			return ""
		}
	} else if strings.HasPrefix(s, "*") {
		return ""
	}
	candidate := s
	lower := strings.ToLower(candidate)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		if strings.HasPrefix(candidate, "//") {
			candidate = "https:" + candidate
		} else {
			candidate = "https://" + candidate
		}
	}
	u, err := url.Parse(candidate)
	if err != nil {
		return ""
	}
	host := strings.TrimRight(strings.ToLower(strings.TrimSpace(u.Hostname())), ".")
	if host == "" || len(host) > 253 {
		return ""
	}
	if strings.Contains(host, "*") || strings.Contains(host, "..") || strings.HasPrefix(host, ".") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		if wildcard {
			return ""
		}
		return ip.String()
	}
	ascii, err := idna.Lookup.ToASCII(host)
	if err != nil || ascii == "" || len(ascii) > 253 {
		return ""
	}
	if strings.Contains(ascii, "*") || strings.Contains(ascii, "..") || strings.HasPrefix(ascii, ".") {
		return ""
	}
	if wildcard {
		return "*." + ascii
	}
	return ascii
}

func normalizeDomainList(list []string) []string {
	out := make([]string, 0, min(len(list), linkGuardMaxRules))
	seen := make(map[string]struct{}, min(len(list), linkGuardMaxRules))
	for _, raw := range list {
		rule := normalizeDomainRule(raw)
		if rule == "" {
			continue
		}
		if _, dup := seen[rule]; dup {
			continue
		}
		seen[rule] = struct{}{}
		out = append(out, rule)
		if len(out) >= linkGuardMaxRules {
			break
		}
	}
	return out
}

func normalizeLinkGuard(in linkGuardSettings) linkGuardSettings {
	return linkGuardSettings{
		Enabled:   in.Enabled,
		Lenient:   in.Lenient,
		Whitelist: normalizeDomainList(in.Whitelist),
		Blacklist: normalizeDomainList(in.Blacklist),
	}
}

func (a *App) PublicSettings(w http.ResponseWriter, r *http.Request) {
	out, err := cachedPublicJSON(r.Context(), &a.publicCache, cachePublicSettings, func() (map[string]json.RawMessage, error) {
		all, err := a.DB.AllSettings(r.Context())
		if err != nil {
			return nil, err
		}
		out := map[string]json.RawMessage{}
		for _, k := range publicSettings {
			if v, ok := all[k]; ok {
				out[k] = v
			}
		}
		// 向 site 注入管理员昵称,供页脚 $admin 使用。
		if raw, ok := out["site"]; ok {
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, err
			}
			name, err := a.DB.AdminDisplayName(r.Context())
			if err != nil {
				return nil, err
			}
			if m != nil {
				m["admin_name"] = name
				b, err := json.Marshal(m)
				if err != nil {
					return nil, err
				}
				out["site"] = json.RawMessage(b)
			}
		}
		return out, nil
	})
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSONCached(w, r, http.StatusOK, out)
}

func (a *App) AllSettings(w http.ResponseWriter, r *http.Request) {
	all, err := a.DB.AllSettings(r.Context())
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "query failed")
		return
	}
	delete(all, "s3_buckets")
	delete(all, "s3_config")
	delete(all, "r2_config")
	if _, ok := all["allow_fake_ip"]; !ok {
		if netutil.AllowFakeIP() {
			all["allow_fake_ip"] = json.RawMessage(`true`)
		} else {
			all["allow_fake_ip"] = json.RawMessage(`false`)
		}
	}
	if _, ok := all[linkGuardSettingKey]; !ok {
		all[linkGuardSettingKey] = json.RawMessage(`{"enabled":false,"lenient":false,"whitelist":[],"blacklist":[]}`)
	}
	writeJSON(w, http.StatusOK, all)
}

// PutSetting 单个键更新,body 即该键的 JSON 值。
func (a *App) PutSetting(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		a.fail(w, http.StatusBadRequest, "key required")
		return
	}
	if key == "s3_config" || key == "r2_config" || key == "s3_buckets" {
		a.fail(w, http.StatusForbidden, "请使用管理员专用对象存储配置接口")
		return
	}
	if key == pageBuilderTemplatesSettingKey {
		a.fail(w, http.StatusForbidden, "请使用管理员专用页面模板接口")
		return
	}
	var v json.RawMessage
	if err := decodeJSON(r, &v); err != nil {
		a.fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	if key == "allow_fake_ip" {
		var enabled bool
		if err := json.Unmarshal(v, &enabled); err != nil {
			a.fail(w, http.StatusBadRequest, "allow_fake_ip must be boolean")
			return
		}
		if err := a.DB.PutSetting(r.Context(), key, v); err != nil {
			a.fail(w, http.StatusInternalServerError, "save failed")
			return
		}
		netutil.SetAllowFakeIP(enabled)
		a.publicCache.clear()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if key == linkGuardSettingKey {
		trimmed := bytes.TrimSpace(v)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			a.fail(w, http.StatusBadRequest, "link_guard must be a json object")
			return
		}
		var lg linkGuardSettings
		if err := json.Unmarshal(trimmed, &lg); err != nil {
			a.fail(w, http.StatusBadRequest, "invalid link_guard settings")
			return
		}
		if err := a.DB.PutSetting(r.Context(), key, normalizeLinkGuard(lg)); err != nil {
			a.fail(w, http.StatusInternalServerError, "save failed")
			return
		}
		a.publicCache.clear()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := a.DB.PutSetting(r.Context(), key, v); err != nil {
		a.fail(w, http.StatusInternalServerError, "save failed")
		return
	}
	a.publicCache.clear()
	w.WriteHeader(http.StatusNoContent)
}
