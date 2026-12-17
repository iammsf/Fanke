package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"fanke/backend/internal/repo"
)

const (
	icpExtSlug    = "icp-compliance"
	icpStoreTable = "icp_compliance"
	icpConfigKey  = "config"
)

func init() {
	RegisterHook(&Hook{
		Name:        "icp.policy",
		Description: "返回当前访客所属地区生效的备案合规前台策略（不暴露隐藏清单与白名单）",
		Public:      true,
		Fn:          hookICPPolicy,
	})
	RegisterHook(&Hook{
		Name:        "icp.manage",
		Description: "管理备案合规优化配置、测试 IP 地区判定与扫描已发布文章合规风险",
		Public:      false,
		Fn:          hookICPManage,
	})
	RegisterLifecycleHandler(icpExtSlug, BeforeCommentCreate, icpBeforeCommentCreate)
}

type icpConfig struct {
	Enabled                bool     `json:"enabled"`
	StrictMode             bool     `json:"strict_mode"`
	DisableCommentsCN      bool     `json:"disable_comments_cn"`
	HideExistingCommentsCN bool     `json:"hide_existing_comments_cn"`
	HideDonateCN           bool     `json:"hide_donate_cn"`
	DisableSearchCN        bool     `json:"disable_search_cn"`
	FilterSitemapCN        bool     `json:"filter_sitemap_cn"`
	HiddenPostIDs          []int64  `json:"hidden_post_ids"`
	HiddenCategories       []string `json:"hidden_categories"`
	HiddenTags             []string `json:"hidden_tags"`
	HiddenPostAction       string   `json:"hidden_post_action"` // "404" | "notice"
	HiddenNoticeText       string   `json:"hidden_notice_text"`
	CommentDisabledText    string   `json:"comment_disabled_text"`
	ExemptAdmin            bool     `json:"exempt_admin"`
	ExemptLAN              bool     `json:"exempt_lan"`
	WhitelistIPs           []string `json:"whitelist_ips"`
	ForceCNIPs             []string `json:"force_cn_ips"`
	CustomScanKeywords     []string `json:"custom_scan_keywords"`
}

func defaultICPConfig() icpConfig {
	return icpConfig{
		Enabled:                true,
		StrictMode:             false,
		DisableCommentsCN:      true,
		HideExistingCommentsCN: false,
		HideDonateCN:           true,
		DisableSearchCN:        false,
		FilterSitemapCN:        true,
		HiddenPostIDs:          []int64{},
		HiddenCategories:       []string{},
		HiddenTags:             []string{},
		HiddenPostAction:       "404",
		HiddenNoticeText:       "根据个人网站备案合规要求，当前内容暂不对中国大陆地区访客展示。",
		CommentDisabledText:    "根据个人网站备案合规要求，当前地区暂不开放评论功能。",
		ExemptAdmin:            true,
		ExemptLAN:              true,
		WhitelistIPs:           []string{},
		ForceCNIPs:             []string{},
		CustomScanKeywords:     []string{},
	}
}

func normalizeICPConfig(c icpConfig) icpConfig {
	def := defaultICPConfig()
	if c.HiddenPostIDs == nil {
		c.HiddenPostIDs = []int64{}
	}
	seenID := map[int64]bool{}
	ids := make([]int64, 0, len(c.HiddenPostIDs))
	for _, id := range c.HiddenPostIDs {
		if id > 0 && !seenID[id] {
			seenID[id] = true
			ids = append(ids, id)
		}
	}
	c.HiddenPostIDs = ids
	c.HiddenCategories = cleanStringSlice(c.HiddenCategories, 200)
	c.HiddenTags = cleanStringSlice(c.HiddenTags, 200)
	c.WhitelistIPs = cleanStringSlice(c.WhitelistIPs, 100)
	c.ForceCNIPs = cleanStringSlice(c.ForceCNIPs, 100)
	c.CustomScanKeywords = cleanStringSlice(c.CustomScanKeywords, 200)
	if c.HiddenPostAction != "notice" {
		c.HiddenPostAction = "404"
	}
	if strings.TrimSpace(c.HiddenNoticeText) == "" {
		c.HiddenNoticeText = def.HiddenNoticeText
	}
	if strings.TrimSpace(c.CommentDisabledText) == "" {
		c.CommentDisabledText = def.CommentDisabledText
	}
	return c
}

func cleanStringSlice(in []string, max int) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= max {
			break
		}
	}
	return out
}

// ---------- 离线中国大陆 IPv4 判定 ----------

func isMainlandChinaIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	n := binary.BigEndian.Uint32(v4)
	idx := sort.Search(len(cnIPv4Ranges), func(i int) bool {
		return cnIPv4Ranges[i][1] >= n
	})
	return idx < len(cnIPv4Ranges) && cnIPv4Ranges[idx][0] <= n && n <= cnIPv4Ranges[idx][1]
}

func isLANOrLocalIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

type ipClassifyResult struct {
	IP           string `json:"ip"`
	Region       string `json:"region"` // "cn" | "overseas" | "lan" | "unknown"
	IsCN         bool   `json:"is_cn"`
	Exempt       bool   `json:"exempt"`
	ExemptReason string `json:"exempt_reason"`
	Restrict     bool   `json:"restrict"`
}

func classifyVisitorIP(rawIP string, cfg icpConfig, isAdmin bool) ipClassifyResult {
	cleanIP := strings.TrimSpace(rawIP)
	if host, _, err := net.SplitHostPort(cleanIP); err == nil {
		cleanIP = host
	}
	res := ipClassifyResult{IP: cleanIP, Region: "unknown"}

	// 1. 管理员会话豁免（优先，确保站长登录后台后可正常巡检全站；但若命中强制测试 IP 则按测试规则走）
	if cleanIP != "" && matchExcludedIP(cleanIP, cfg.ForceCNIPs) {
		res.Region = "cn"
		res.IsCN = true
		res.Restrict = true
		res.ExemptReason = "force_cn"
		return res
	}
	if cfg.ExemptAdmin && isAdmin {
		res.Exempt = true
		res.ExemptReason = "admin"
	}
	if cleanIP != "" && matchExcludedIP(cleanIP, cfg.WhitelistIPs) {
		res.Exempt = true
		if res.ExemptReason == "" {
			res.ExemptReason = "whitelist"
		}
	}

	ip := net.ParseIP(cleanIP)
	if ip == nil {
		res.Region = "unknown"
	} else if isLANOrLocalIP(ip) {
		res.Region = "lan"
		if cfg.ExemptLAN && !res.Exempt {
			res.Exempt = true
			res.ExemptReason = "lan"
		}
	} else if isMainlandChinaIP(ip) {
		res.Region = "cn"
		res.IsCN = true
	} else {
		res.Region = "overseas"
		res.IsCN = false
	}

	if !res.Exempt {
		if cfg.StrictMode || res.IsCN {
			res.Restrict = true
		}
	}
	return res
}

// ---------- 配置短时内存缓存（避免每次列表/文章请求查库） ----------

type icpStateSnapshot struct {
	extEnabled bool
	cfg        icpConfig
	fetchedAt  time.Time
}

var icpCache struct {
	mu   sync.RWMutex
	snap icpStateSnapshot
}

func invalidateICPCache() {
	icpCache.mu.Lock()
	icpCache.snap = icpStateSnapshot{}
	icpCache.mu.Unlock()
}

func (a *App) ensureICPTable(ctx context.Context) error {
	t := storeTable(&repo.Extension{Slug: icpExtSlug})
	_, err := a.DB.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+t+` (
		id BIGSERIAL PRIMARY KEY,
		k TEXT NOT NULL UNIQUE,
		v JSONB NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	return err
}

func (a *App) readICPKV(ctx context.Context, key string) (json.RawMessage, error) {
	t := storeTable(&repo.Extension{Slug: icpExtSlug})
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+t+` WHERE k=$1`, key).Scan(&raw)
	return raw, err
}

func (a *App) writeICPKV(ctx context.Context, key string, val []byte) error {
	if err := a.ensureICPTable(ctx); err != nil {
		return err
	}
	t := storeTable(&repo.Extension{Slug: icpExtSlug})
	_, err := a.DB.Exec(ctx, `INSERT INTO `+t+`(k, v) VALUES($1,$2)
		ON CONFLICT (k) DO UPDATE SET v=$2, updated_at=now()`, key, val)
	return err
}

func (a *App) loadICPState(ctx context.Context) (bool, icpConfig) {
	if a == nil || a.DB == nil {
		return false, defaultICPConfig()
	}
	icpCache.mu.RLock()
	if !icpCache.snap.fetchedAt.IsZero() && time.Since(icpCache.snap.fetchedAt) < 5*time.Second {
		en, cfg := icpCache.snap.extEnabled, icpCache.snap.cfg
		icpCache.mu.RUnlock()
		return en, cfg
	}
	icpCache.mu.RUnlock()

	ext, err := a.DB.ExtensionBySlug(ctx, icpExtSlug)
	enabled := err == nil && ext != nil && ext.Enabled && ext.Initialized
	cfg := defaultICPConfig()
	if enabled {
		if raw, err := a.readICPKV(ctx, icpConfigKey); err == nil && len(raw) > 0 {
			var loaded icpConfig
			if json.Unmarshal(raw, &loaded) == nil {
				cfg = normalizeICPConfig(loaded)
			}
		}
	}

	icpCache.mu.Lock()
	icpCache.snap = icpStateSnapshot{extEnabled: enabled, cfg: cfg, fetchedAt: time.Now()}
	icpCache.mu.Unlock()
	return enabled, cfg
}

// ---------- 生效策略（供主站路由与公开 hook 统一调用） ----------

type icpEffectivePolicy struct {
	Active                 bool
	Region                 string
	IsCN                   bool
	Exempt                 bool
	ExemptReason           string
	Restrict               bool
	StrictMode             bool
	DisableComments        bool
	HideExistingComments   bool
	HideDonate             bool
	DisableSearch          bool
	FilterSitemap          bool
	HiddenPostAction       string
	HiddenNoticeText       string
	CommentDisabledText    string
	hiddenIDs              map[int64]bool
	hiddenCats             map[string]bool
	hiddenTags             map[string]bool
}

func (p icpEffectivePolicy) HasHiddenRules() bool {
	return p.Restrict && (len(p.hiddenIDs) > 0 || len(p.hiddenCats) > 0 || len(p.hiddenTags) > 0)
}

func (p icpEffectivePolicy) IsPostHidden(post *repo.Post) bool {
	if !p.Restrict || post == nil {
		return false
	}
	if p.hiddenIDs[post.ID] {
		return true
	}
	for _, t := range post.Terms {
		if t.Type == "category" && p.hiddenCats[t.Slug] {
			return true
		}
		if t.Type == "tag" && p.hiddenTags[t.Slug] {
			return true
		}
	}
	return false
}

func (p icpEffectivePolicy) IsPostIDHidden(id int64) bool {
	return p.Restrict && p.hiddenIDs[id]
}

// listAllPosts 按 repo.ListPosts 最大每页 100 条分批拉取全部匹配文章，避免 Per>100 被 repo 截断为 10。
func (a *App) listAllPosts(ctx context.Context, base repo.PostQuery) ([]repo.Post, error) {
	if a == nil || a.DB == nil {
		return nil, nil
	}
	const batchSize = 100
	const maxPages = 50
	q := base
	q.Per = batchSize
	var all []repo.Post
	for page := 1; page <= maxPages; page++ {
		q.Page = page
		batch, total, err := a.DB.ListPosts(ctx, q)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < batchSize || (total > 0 && len(all) >= total) {
			break
		}
	}
	return all, nil
}

// ---------- <icp-overseas> 仅境外可见标签处理 ----------

var (
	icpOverseasTagRe       = regexp.MustCompile(`(?is)<icp-overseas(?:\s[^>]*)?>(.*?)</icp-overseas>`)
	icpOverseasShortcodeRe = regexp.MustCompile(`(?is)\[icp-overseas\](.*?)\[/icp-overseas\]`)
	icpShortASCIIRe        = regexp.MustCompile(`^[a-z0-9_-]{1,4}$`)
)

func countICPOverseasBlocks(s string) int {
	if !strings.Contains(strings.ToLower(s), "icp-overseas") {
		return 0
	}
	return len(icpOverseasTagRe.FindAllStringIndex(s, -1)) + len(icpOverseasShortcodeRe.FindAllStringIndex(s, -1))
}

// processICPOverseasContent 处理 <icp-overseas>...</icp-overseas> 与 [icp-overseas]...[/icp-overseas]：
// strip=true（境内受限访客）整段移除；strip=false（境外/豁免访客）剥离外壳标签保留正文。
func processICPOverseasContent(s string, strip bool) string {
	if s == "" || !strings.Contains(strings.ToLower(s), "icp-overseas") {
		return s
	}
	repl := "$1"
	if strip {
		repl = ""
	}
	out := icpOverseasTagRe.ReplaceAllString(s, repl)
	out = icpOverseasShortcodeRe.ReplaceAllString(out, repl)
	return out
}

func walkICPOverseasJSONValue(v any, strip bool) any {
	switch x := v.(type) {
	case string:
		return processICPOverseasContent(x, strip)
	case []any:
		for i := range x {
			x[i] = walkICPOverseasJSONValue(x[i], strip)
		}
		return x
	case map[string]any:
		for k, val := range x {
			x[k] = walkICPOverseasJSONValue(val, strip)
		}
		return x
	default:
		return v
	}
}

func processICPOverseasJSON(raw json.RawMessage, strip bool) json.RawMessage {
	if len(raw) == 0 || !bytes.Contains(bytes.ToLower(raw), []byte("icp-overseas")) {
		return raw
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return raw
	}
	parsed = walkICPOverseasJSONValue(parsed, strip)
	out, err := json.Marshal(parsed)
	if err != nil {
		return raw
	}
	return out
}

func applyICPOverseasFilter(p *repo.Post, strip bool) {
	if p == nil {
		return
	}
	p.ContentHTML = processICPOverseasContent(p.ContentHTML, strip)
	p.ContentMD = processICPOverseasContent(p.ContentMD, strip)
	p.Summary = processICPOverseasContent(p.Summary, strip)
	p.PageBlocks = processICPOverseasJSON(p.PageBlocks, strip)
}

func (a *App) hiddenSlugSet(ctx context.Context, pol icpEffectivePolicy) map[string]bool {
	if !pol.HasHiddenRules() || a == nil || a.DB == nil {
		return nil
	}
	posts, err := a.listAllPosts(ctx, repo.PostQuery{
		Status:     "published",
		PublicOnly: true,
		SortField:  "date",
	})
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for i := range posts {
		if pol.IsPostHidden(&posts[i]) {
			out[posts[i].Slug] = true
		}
	}
	return out
}

func (a *App) evalICPPolicy(r *http.Request) icpEffectivePolicy {
	extEnabled, cfg := a.loadICPState(r.Context())
	if !extEnabled || !cfg.Enabled {
		return icpEffectivePolicy{}
	}
	return buildICPPolicy(cfg, clientIPFromRequest(r), a.hasAdminSession(r))
}

func buildICPPolicy(cfg icpConfig, clientIP string, isAdmin bool) icpEffectivePolicy {
	c := classifyVisitorIP(clientIP, cfg, isAdmin)
	p := icpEffectivePolicy{
		Active:               true,
		Region:               c.Region,
		IsCN:                 c.IsCN,
		Exempt:               c.Exempt,
		ExemptReason:         c.ExemptReason,
		Restrict:             c.Restrict,
		StrictMode:           cfg.StrictMode,
		DisableComments:      c.Restrict && cfg.DisableCommentsCN,
		HideExistingComments: c.Restrict && cfg.DisableCommentsCN && cfg.HideExistingCommentsCN,
		HideDonate:           c.Restrict && cfg.HideDonateCN,
		DisableSearch:        c.Restrict && cfg.DisableSearchCN,
		FilterSitemap:        c.Restrict && cfg.FilterSitemapCN,
		HiddenPostAction:     cfg.HiddenPostAction,
		HiddenNoticeText:     cfg.HiddenNoticeText,
		CommentDisabledText:  cfg.CommentDisabledText,
	}
	if c.Restrict {
		if len(cfg.HiddenPostIDs) > 0 {
			p.hiddenIDs = make(map[int64]bool, len(cfg.HiddenPostIDs))
			for _, id := range cfg.HiddenPostIDs {
				p.hiddenIDs[id] = true
			}
		}
		if len(cfg.HiddenCategories) > 0 {
			p.hiddenCats = make(map[string]bool, len(cfg.HiddenCategories))
			for _, slug := range cfg.HiddenCategories {
				p.hiddenCats[slug] = true
			}
		}
		if len(cfg.HiddenTags) > 0 {
			p.hiddenTags = make(map[string]bool, len(cfg.HiddenTags))
			for _, slug := range cfg.HiddenTags {
				p.hiddenTags[slug] = true
			}
		}
	}
	return p
}

// icpBeforeCommentCreate 拦截来自受限地区（境内 IP 或严查模式）的评论提交。
func icpBeforeCommentCreate(ctx context.Context, _ repo.Extension, data *LifecycleData) error {
	a := appFromLifecycleContext(ctx)
	if a == nil || data == nil {
		return nil
	}
	extEnabled, cfg := a.loadICPState(ctx)
	if !extEnabled || !cfg.Enabled || !cfg.DisableCommentsCN {
		return nil
	}
	c := classifyVisitorIP(data.CommentClientIP, cfg, false)
	if c.Restrict {
		return errors.New(cfg.CommentDisabledText)
	}
	return nil
}

// ---------- Hook: icp.policy (Public) ----------

func buildICPPolicyPayload(pol icpEffectivePolicy) map[string]any {
	out := map[string]any{
		"active":                 true,
		"region":                 pol.Region,
		"is_cn":                  pol.IsCN,
		"exempt":                 pol.Exempt,
		"strict_mode":            pol.StrictMode,
		"disable_comments":       pol.DisableComments,
		"hide_existing_comments": pol.HideExistingComments,
		"hide_donate":            pol.HideDonate,
		"disable_search":         pol.DisableSearch,
		"hidden_post_action":     pol.HiddenPostAction,
		"hidden_notice_text":     pol.HiddenNoticeText,
		"comment_disabled_text":  pol.CommentDisabledText,
	}
	// 仅在访客确实处于豁免状态时附带原因，避免向普通/强制测试访客暴露内部规则标识
	if pol.Exempt && pol.ExemptReason != "" {
		out["exempt_reason"] = pol.ExemptReason
	}
	return out
}

func hookICPPolicy(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	var in struct {
		ClientIP string `json:"_client_ip"`
		IsAdmin  bool   `json:"_is_admin"`
	}
	_ = json.Unmarshal(payload, &in)
	extEnabled, cfg := a.loadICPState(ctx)
	if !extEnabled || !cfg.Enabled {
		return map[string]any{"active": false}, nil
	}
	pol := buildICPPolicy(cfg, in.ClientIP, in.IsAdmin)
	return buildICPPolicyPayload(pol), nil
}

// ---------- Hook: icp.manage (Admin) ----------

type icpScanRule struct {
	Category string
	Level    string // "high" | "medium"
	Keywords []string
}

var defaultICPScanRules = []icpScanRule{
	{
		Category: "跨境网络/代理工具",
		Level:    "high",
		Keywords: []string{
			"翻墙", "科学上网", "梯子", "机场", "小飞机", "酸酸乳", "出去看看", "特殊服务",
			"xray", "v2ray", "trojan", "shadowsocks", "clash", "sing-box", "vless", "vmess",
			"hysteria", "wireguard", "fakedns", "gfw", "vpn", "ss", "ssr", "sstap", "netch",
			"代理节点", "代理软件", "分流规则",
		},
	},
	{
		Category: "版权/资源下载",
		Level:    "medium",
		Keywords: []string{"破解版", "激活码", "磁力链接", "bt下载", "种子下载", "盗版", "影视资源", "网盘资源"},
	},
	{
		Category: "经营性/交互社区特征",
		Level:    "medium",
		Keywords: []string{"代购", "接单", "付费群", "收费服务", "商业合作", "广告投放", "发卡", "返利"},
	},
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// findICPKeywordMatches 在小写文本中查找关键词出现位置。
// 对 <=4 字符的纯 ASCII 短词（如 ss / ssr / vpn / gfw）强制要求前后非 ASCII 字母数字边界，避免误报 class/https/css/pass。
func findICPKeywordMatches(lowerText, rawKeyword string) []int {
	kw := strings.ToLower(strings.TrimSpace(rawKeyword))
	if kw == "" || lowerText == "" {
		return nil
	}
	needBoundary := icpShortASCIIRe.MatchString(kw)
	var positions []int
	start := 0
	for {
		idx := strings.Index(lowerText[start:], kw)
		if idx < 0 {
			break
		}
		abs := start + idx
		ok := true
		if needBoundary {
			if abs > 0 && isASCIIAlphaNum(lowerText[abs-1]) {
				ok = false
			}
			end := abs + len(kw)
			if end < len(lowerText) && isASCIIAlphaNum(lowerText[end]) {
				ok = false
			}
		}
		if ok {
			positions = append(positions, abs)
		}
		start = abs + len(kw)
	}
	return positions
}

func extractICPSnippet(plain string, bytePos int, kwLen int) string {
	if plain == "" {
		return ""
	}
	// 按 rune 截取前后各 ~26 字上下文，保证不截断 UTF-8 字符
	if bytePos < 0 {
		bytePos = 0
	}
	if bytePos > len(plain) {
		bytePos = len(plain)
	}
	prefixRunes := []rune(plain[:bytePos])
	midEnd := bytePos + kwLen
	if midEnd > len(plain) {
		midEnd = len(plain)
	}
	matchStr := plain[bytePos:midEnd]
	suffixRunes := []rune(plain[midEnd:])

	const ctxRunes = 24
	pre := ""
	if len(prefixRunes) > ctxRunes {
		pre = "…" + string(prefixRunes[len(prefixRunes)-ctxRunes:])
	} else {
		pre = string(prefixRunes)
	}
	suf := ""
	if len(suffixRunes) > ctxRunes {
		suf = string(suffixRunes[:ctxRunes]) + "…"
	} else {
		suf = string(suffixRunes)
	}
	return strings.TrimSpace(seoSpaceRe.ReplaceAllString(pre+matchStr+suf, " "))
}

type icpContentHit struct {
	Field    string `json:"field"`              // "title" | "summary" | "content" | "block"
	BlockID  string `json:"block_id,omitempty"` // builder 模式下的模块 ID
	Keyword  string `json:"keyword"`
	Category string `json:"category"`
	Level    string `json:"level"`
	Snippet  string `json:"snippet"`
	Count    int    `json:"count"`
}

func buildICPScanRules(cfg icpConfig) []icpScanRule {
	rules := make([]icpScanRule, 0, len(defaultICPScanRules)+1)
	rules = append(rules, defaultICPScanRules...)
	if len(cfg.CustomScanKeywords) > 0 {
		rules = append(rules, icpScanRule{
			Category: "自定义关键词",
			Level:    "high",
			Keywords: cfg.CustomScanKeywords,
		})
	}
	return rules
}

func scanICPFieldText(field, blockID, rawHTMLOrText string, rules []icpScanRule) []icpContentHit {
	// 已被 <icp-overseas> 包裹的内容对境内不可见，不计入违规命中
	visible := processICPOverseasContent(rawHTMLOrText, true)
	plain := seoTagRe.ReplaceAllString(visible, " ")
	plain = html.UnescapeString(plain)
	plain = strings.TrimSpace(seoSpaceRe.ReplaceAllString(plain, " "))
	if plain == "" {
		return nil
	}
	lower := strings.ToLower(plain)
	var hits []icpContentHit
	seen := map[string]bool{}
	for _, rule := range rules {
		for _, kw := range rule.Keywords {
			k := strings.ToLower(strings.TrimSpace(kw))
			if k == "" || seen[k] {
				continue
			}
			pos := findICPKeywordMatches(lower, kw)
			if len(pos) == 0 {
				continue
			}
			seen[k] = true
			hits = append(hits, icpContentHit{
				Field:    field,
				BlockID:  blockID,
				Keyword:  kw,
				Category: rule.Category,
				Level:    rule.Level,
				Snippet:  extractICPSnippet(plain, pos[0], len(k)),
				Count:    len(pos),
			})
		}
	}
	return hits
}

func collectBuilderBlockTexts(raw json.RawMessage) ([]struct{ BlockID, Text string }, int) {
	if len(raw) == 0 {
		return nil, 0
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, 0
	}
	var out []struct{ BlockID, Text string }
	protected := 0
	var walk func(v any, curBlockID string)
	walk = func(v any, curBlockID string) {
		switch x := v.(type) {
		case map[string]any:
			bid := curBlockID
			if idStr, ok := x["id"].(string); ok && strings.TrimSpace(idStr) != "" {
				bid = strings.TrimSpace(idStr)
			}
			for k, val := range x {
				if k == "id" || k == "type" || k == "style" || k == "layout" || k == "url" || k == "src" || k == "href" || k == "avatar" {
					continue
				}
				walk(val, bid)
			}
		case []any:
			for _, item := range x {
				walk(item, curBlockID)
			}
		case string:
			s := strings.TrimSpace(x)
			if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") {
				return
			}
			protected += countICPOverseasBlocks(s)
			out = append(out, struct{ BlockID, Text string }{BlockID: curBlockID, Text: s})
		}
	}
	walk(root, "")
	return out, protected
}

func hookICPManage(ctx context.Context, a *App, ext *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		Action     string          `json:"action"`
		Config     *icpConfig      `json:"config"`
		TestIP     string          `json:"test_ip"`
		Title      string          `json:"title"`
		Summary    string          `json:"summary"`
		Content    string          `json:"content"`
		PageBlocks json.RawMessage `json:"page_blocks"`
		ClientIP   string          `json:"_client_ip"`
		IsAdmin    bool            `json:"_is_admin"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, fmt.Errorf("参数解析失败: %w", err)
		}
	}
	if err := a.ensureICPTable(ctx); err != nil {
		return nil, err
	}

	loadCfg := func() icpConfig {
		cfg := defaultICPConfig()
		if raw, err := a.readICPKV(ctx, icpConfigKey); err == nil && len(raw) > 0 {
			var loaded icpConfig
			if json.Unmarshal(raw, &loaded) == nil {
				cfg = normalizeICPConfig(loaded)
			}
		}
		return cfg
	}

	switch strings.TrimSpace(req.Action) {
	case "", "get":
		cfg := loadCfg()
		cur := classifyVisitorIP(req.ClientIP, cfg, req.IsAdmin)
		posts, err := a.listAllPosts(ctx, repo.PostQuery{
			Status:       "published",
			PublicOnly:   true,
			ExcludePages: false,
			SortField:    "date",
		})
		if err != nil {
			posts = []repo.Post{}
		}
		type postItem struct {
			ID          int64    `json:"id"`
			Slug        string   `json:"slug"`
			Title       string   `json:"title"`
			Type        string   `json:"type"`
			Categories  []string `json:"categories"`
			Tags        []string `json:"tags"`
			PublishedAt string   `json:"published_at"`
		}
		pList := make([]postItem, 0, len(posts))
		for _, p := range posts {
			cats, tags := []string{}, []string{}
			for _, t := range p.Terms {
				if t.Type == "category" {
					cats = append(cats, t.Slug)
				} else if t.Type == "tag" {
					tags = append(tags, t.Slug)
				}
			}
			ts := p.CreatedAt.Format("2006-01-02")
			if p.PublishedAt != nil {
				ts = p.PublishedAt.Format("2006-01-02")
			}
			pList = append(pList, postItem{
				ID: p.ID, Slug: p.Slug, Title: p.Title, Type: p.Type,
				Categories: cats, Tags: tags, PublishedAt: ts,
			})
		}
		cats, _ := a.DB.ListTerms(ctx, "category")
		tags, _ := a.DB.ListTerms(ctx, "tag")
		siteMeta := a.loadSiteMeta(ctx)

		return map[string]any{
			"config":           cfg,
			"current_visitor":  cur,
			"cn_range_count":   len(cnIPv4Ranges),
			"posts":            pList,
			"categories":       cats,
			"tags":             tags,
			"site_icp_enabled": siteMeta.ICPEnabled,
			"site_icp_number":  siteMeta.ICPNumber,
			"site_psb_number":  siteMeta.PSBNumber,
		}, nil

	case "save":
		if req.Config == nil {
			return nil, errors.New("缺少 config 参数")
		}
		cfg := normalizeICPConfig(*req.Config)
		b, err := json.Marshal(cfg)
		if err != nil {
			return nil, err
		}
		if err := a.writeICPKV(ctx, icpConfigKey, b); err != nil {
			return nil, err
		}
		invalidateICPCache()
		a.publicCache.clear()
		return map[string]any{"saved": true, "config": cfg}, nil

	case "test_ip":
		cfg := loadCfg()
		target := strings.TrimSpace(req.TestIP)
		if target == "" {
			target = req.ClientIP
		}
		if net.ParseIP(target) == nil {
			return nil, errors.New("请输入有效的 IPv4 或 IPv6 地址")
		}
		// 测试任意 IP 时按普通访客视角（isAdmin=false）评估
		res := classifyVisitorIP(target, cfg, false)
		return map[string]any{
			"result":            res,
			"disable_comments":  res.Restrict && cfg.DisableCommentsCN,
			"hide_donate":       res.Restrict && cfg.HideDonateCN,
			"disable_search":    res.Restrict && cfg.DisableSearchCN,
			"hidden_post_count": len(cfg.HiddenPostIDs),
		}, nil

	case "check_content":
		cfg := loadCfg()
		rules := buildICPScanRules(cfg)
		var hits []icpContentHit
		protected := countICPOverseasBlocks(req.Title) + countICPOverseasBlocks(req.Summary) + countICPOverseasBlocks(req.Content)
		hits = append(hits, scanICPFieldText("title", "", req.Title, rules)...)
		hits = append(hits, scanICPFieldText("summary", "", req.Summary, rules)...)
		hits = append(hits, scanICPFieldText("content", "", req.Content, rules)...)
		if len(req.PageBlocks) > 0 && string(bytes.TrimSpace(req.PageBlocks)) != "null" {
			blockTexts, bProt := collectBuilderBlockTexts(req.PageBlocks)
			protected += bProt
			for _, bt := range blockTexts {
				hits = append(hits, scanICPFieldText("block", bt.BlockID, bt.Text, rules)...)
			}
		}
		kwSet := map[string]bool{}
		matchedKeywords := make([]string, 0)
		for _, h := range hits {
			if !kwSet[h.Keyword] {
				kwSet[h.Keyword] = true
				matchedKeywords = append(matchedKeywords, h.Keyword)
			}
		}
		if hits == nil {
			hits = []icpContentHit{}
		}
		return map[string]any{
			"clean":            len(hits) == 0,
			"hits":             hits,
			"matched_keywords": matchedKeywords,
			"protected_blocks": protected,
		}, nil

	case "scan_posts":
		cfg := loadCfg()
		hiddenSet := map[int64]bool{}
		for _, id := range cfg.HiddenPostIDs {
			hiddenSet[id] = true
		}
		posts, err := a.listAllPosts(ctx, repo.PostQuery{
			Status:       "published",
			PublicOnly:   true,
			ExcludePages: false,
			SortField:    "date",
		})
		if err != nil {
			return nil, err
		}

		rules := buildICPScanRules(cfg)

		type scanHit struct {
			ID         int64    `json:"id"`
			Slug       string   `json:"slug"`
			Title      string   `json:"title"`
			Level      string   `json:"level"`
			Categories []string `json:"categories"`
			Keywords   []string `json:"keywords"`
			Hidden     bool     `json:"hidden"`
		}
		hits := []scanHit{}
		for _, p := range posts {
			full, err := a.DB.PostBySlug(ctx, p.Slug, false, false)
			bodyText := processICPOverseasContent(p.Summary, true)
			if err == nil && full != nil {
				visibleHTML := processICPOverseasContent(full.ContentHTML, true)
				plain := seoTagRe.ReplaceAllString(visibleHTML, " ")
				bodyText = p.Title + " " + processICPOverseasContent(p.Summary, true) + " " + html.UnescapeString(plain)
				if len(full.PageBlocks) > 0 {
					blockTexts, _ := collectBuilderBlockTexts(full.PageBlocks)
					for _, bt := range blockTexts {
						bodyText += " " + seoTagRe.ReplaceAllString(processICPOverseasContent(bt.Text, true), " ")
					}
				}
			} else {
				bodyText = p.Title + " " + bodyText
			}
			for _, t := range p.Terms {
				bodyText += " " + t.Name + " " + t.Slug
			}
			lower := strings.ToLower(bodyText)

			matchedCats := map[string]bool{}
			matchedKws := map[string]bool{}
			level := "medium"
			for _, rule := range rules {
				for _, kw := range rule.Keywords {
					if len(findICPKeywordMatches(lower, kw)) > 0 {
						matchedCats[rule.Category] = true
						matchedKws[kw] = true
						if rule.Level == "high" {
							level = "high"
						}
					}
				}
			}
			if len(matchedKws) == 0 {
				continue
			}
			catSlice := make([]string, 0, len(matchedCats))
			for c := range matchedCats {
				catSlice = append(catSlice, c)
			}
			sort.Strings(catSlice)
			kwSlice := make([]string, 0, len(matchedKws))
			for k := range matchedKws {
				kwSlice = append(kwSlice, k)
			}
			sort.Strings(kwSlice)
			hits = append(hits, scanHit{
				ID:         p.ID,
				Slug:       p.Slug,
				Title:      p.Title,
				Level:      level,
				Categories: catSlice,
				Keywords:   kwSlice,
				Hidden:     hiddenSet[p.ID],
			})
		}
		return map[string]any{
			"total_scanned": len(posts),
			"hits":          hits,
		}, nil

	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}
