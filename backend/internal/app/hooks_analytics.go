package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"fanke/backend/internal/repo"
)

func init() {
	RegisterHook(&Hook{
		Name:        "analytics.track",
		Description: "记录脱敏后的访客浏览事件（支持爬虫过滤与窗口去重）",
		Public:      true,
		Fn:          hookAnalyticsTrack,
	})
	RegisterHook(&Hook{
		Name:        "analytics.report",
		Description: "查询访问统计概览、每日趋势、热门文章、来源域名与设备分布",
		Public:      false,
		Fn:          hookAnalyticsReport,
	})
	RegisterHook(&Hook{
		Name:        "analytics.manage",
		Description: "管理访问统计数据（留存统计、过期清理、单篇重置/校准与全表清空）",
		Public:      false,
		Fn:          hookAnalyticsManage,
	})
}

var lastAnalyticsPurgeUnix atomic.Int64

func stripHostPort(h string) string {
	s := strings.ToLower(strings.TrimSpace(h))
	if s == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		return host
	}
	return s
}

// hasAdminSession 判断当前请求是否具有有效的管理员登录态（兼容 Bearer 头与同域 httpOnly refresh_token Cookie，解决新开标签页 sessionStorage 隔离问题）。
func (a *App) hasAdminSession(r *http.Request) bool {
	u := currentUser(r)
	if u.ID > 0 && u.Role == "admin" {
		return true
	}
	if a == nil || a.Signer == nil {
		return false
	}
	ck, err := r.Cookie(refreshCookie)
	if err != nil || strings.TrimSpace(ck.Value) == "" {
		return false
	}
	claims, err := a.Signer.Parse(ck.Value)
	if err != nil || claims.Subject != "refresh" || claims.ID == "" || claims.Role != "admin" {
		return false
	}
	if a.DB == nil {
		return true
	}
	var ok int
	err = a.DB.QueryRow(r.Context(),
		`SELECT 1 FROM refresh_tokens rt JOIN users u ON u.id = rt.user_id
		 WHERE rt.jti = $1 AND rt.revoked = FALSE AND rt.expires_at > NOW() AND u.role = 'admin' LIMIT 1`,
		claims.ID,
	).Scan(&ok)
	return err == nil
}

// injectAnalyticsHookContext 剥离客户端可能伪造的内部上下文字段，注入服务端真实请求信息（含管理员 Cookie 识别）。
func (a *App) injectAnalyticsHookContext(r *http.Request, raw json.RawMessage) json.RawMessage {
	m := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			m = map[string]any{}
		}
	}
	m["_client_ip"] = clientIPFromRequest(r)
	m["_user_agent"] = strings.TrimSpace(r.Header.Get("User-Agent"))
	m["_host"] = stripHostPort(r.Host)
	m["_is_bot"] = isBotOrPrefetch(r)
	m["_is_admin"] = a.hasAdminSession(r)
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

// injectPublicHookContext 剥离客户端可能伪造的内部上下文字段，注入服务端真实请求信息。
func injectPublicHookContext(r *http.Request, raw json.RawMessage) json.RawMessage {
	var nilApp *App
	return nilApp.injectAnalyticsHookContext(r, raw)
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func extractReferrerHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ""
	}
	return truncateRunes(strings.ToLower(u.Hostname()), 128)
}

func detectDeviceType(ua string) string {
	u := strings.ToLower(ua)
	switch {
	case strings.Contains(u, "ipad") || strings.Contains(u, "tablet") || (strings.Contains(u, "android") && !strings.Contains(u, "mobile")):
		return "tablet"
	case strings.Contains(u, "mobile") || strings.Contains(u, "iphone") || strings.Contains(u, "windows phone"):
		return "mobile"
	default:
		return "desktop"
	}
}

type analyticsConfig struct {
	DedupMinutes    int      `json:"dedup_minutes"`
	IgnoreAdmin     bool     `json:"ignore_admin"`
	FilterBots      bool     `json:"filter_bots"`
	RecordIP        bool     `json:"record_ip"`
	RecordIPGeo     bool     `json:"record_ip_geo"`
	ExcludedIPs     []string `json:"excluded_ips"`
	ExcludedDomains []string `json:"excluded_domains"`
	ExcludedPaths   []string `json:"excluded_paths"`
	RetentionDays   int      `json:"retention_days"`
}

func loadAnalyticsConfig(ctx context.Context, a *App, ext *repo.Extension) analyticsConfig {
	cfg := analyticsConfig{
		DedupMinutes:  30,
		FilterBots:    true,
		RetentionDays: 90,
	}
	if a == nil || a.DB == nil || ext == nil {
		return cfg
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+storeTable(ext)+` WHERE k='config'`).Scan(&raw)
	if err != nil || len(raw) == 0 {
		return cfg
	}
	var parsed analyticsConfig
	parsed.DedupMinutes = 30
	parsed.FilterBots = true
	parsed.RetentionDays = 90
	if json.Unmarshal(raw, &parsed) == nil {
		if parsed.DedupMinutes >= 1 && parsed.DedupMinutes <= 1440 {
			cfg.DedupMinutes = parsed.DedupMinutes
		}
		cfg.IgnoreAdmin = parsed.IgnoreAdmin
		cfg.FilterBots = parsed.FilterBots
		cfg.RecordIP = parsed.RecordIP
		cfg.RecordIPGeo = parsed.RecordIPGeo
		cfg.ExcludedIPs = parsed.ExcludedIPs
		cfg.ExcludedDomains = parsed.ExcludedDomains
		cfg.ExcludedPaths = parsed.ExcludedPaths
		if parsed.RetentionDays == 0 || (parsed.RetentionDays >= 1 && parsed.RetentionDays <= 3650) {
			cfg.RetentionDays = parsed.RetentionDays
		}
	}
	return cfg
}

func normalizeClientIPForStore(rawIP string) string {
	cleanIP := strings.TrimSpace(rawIP)
	if host, _, err := net.SplitHostPort(cleanIP); err == nil {
		cleanIP = host
	}
	ip := net.ParseIP(cleanIP)
	if ip == nil {
		return ""
	}
	return truncateRunes(ip.String(), 64)
}

func resolveVisitorIPRegion(rawIP string) string {
	cleanIP := strings.TrimSpace(rawIP)
	if host, _, err := net.SplitHostPort(cleanIP); err == nil {
		cleanIP = host
	}
	ip := net.ParseIP(cleanIP)
	if ip == nil {
		return ""
	}
	if isLANOrLocalIP(ip) {
		return "局域网"
	}
	if isMainlandChinaIP(ip) {
		return "中国大陆"
	}
	return "海外"
}

func matchExcludedIP(clientIP string, rules []string) bool {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false
	}
	for _, raw := range rules {
		r := strings.TrimSpace(raw)
		if r == "" {
			continue
		}
		if strings.Contains(r, "/") {
			if _, ipNet, err := net.ParseCIDR(r); err == nil && ipNet.Contains(ip) {
				return true
			}
		} else if target := net.ParseIP(r); target != nil && target.Equal(ip) {
			return true
		}
	}
	return false
}

func matchExcludedDomain(host string, rules []string) bool {
	h := stripHostPort(host)
	if h == "" {
		return false
	}
	for _, raw := range rules {
		r := strings.ToLower(strings.TrimSpace(raw))
		if r == "" {
			continue
		}
		if strings.HasPrefix(r, "*.") {
			base := strings.TrimPrefix(r, "*.")
			if base != "" && (h == base || strings.HasSuffix(h, "."+base)) {
				return true
			}
		} else if strings.HasPrefix(r, ".") {
			base := strings.TrimPrefix(r, ".")
			if base != "" && (h == base || strings.HasSuffix(h, "."+base)) {
				return true
			}
		} else if h == r {
			return true
		}
	}
	return false
}

func matchExcludedPath(path string, rules []string) bool {
	p := strings.TrimSpace(path)
	if p == "" {
		return false
	}
	for _, raw := range rules {
		r := strings.TrimSpace(raw)
		if r != "" && strings.HasPrefix(p, r) {
			return true
		}
	}
	return false
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func hookAnalyticsTrack(ctx context.Context, a *App, ext *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		PostID      int64  `json:"post_id"`
		Slug        string `json:"slug"`
		Path        string `json:"path"`
		Title       string `json:"title"`
		Referrer    string `json:"referrer"`
		Phase       string `json:"phase"`
		VisitID     string `json:"visit_id"`
		DurationSec int    `json:"duration_sec"`
		ScrollPct   int    `json:"scroll_pct"`
		ClientIP    string `json:"_client_ip"`
		UserAgent   string `json:"_user_agent"`
		Host        string `json:"_host"`
		IsBot       bool   `json:"_is_bot"`
		IsAdmin     bool   `json:"_is_admin"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("请求参数格式错误")
		}
	}
	cfg := loadAnalyticsConfig(ctx, a, ext)
	if cfg.FilterBots && req.IsBot {
		return map[string]any{"recorded": false, "reason": "bot"}, nil
	}
	if cfg.IgnoreAdmin && req.IsAdmin {
		return map[string]any{"recorded": false, "reason": "admin"}, nil
	}

	utcDay := time.Now().UTC().Format("2006-01-02")
	sum := sha256.Sum256([]byte(req.ClientIP + "|" + req.UserAgent + "|" + utcDay))
	visitorHash := hex.EncodeToString(sum[:])

	phase := strings.TrimSpace(req.Phase)
	visitID := truncateRunes(req.VisitID, 64)
	dur := clampInt(req.DurationSec, 0, 86400)
	pct := clampInt(req.ScrollPct, 0, 100)

	if phase == "engage" {
		if visitID == "" {
			return nil, errors.New("visit_id required")
		}
		tag, err := a.DB.Exec(ctx,
			`UPDATE visit_events SET duration_sec = GREATEST(duration_sec, $1), scroll_pct = GREATEST(scroll_pct, $2) WHERE visitor_hash = $3 AND visit_id = $4`,
			dur, pct, visitorHash, visitID,
		)
		if err != nil {
			return nil, fmt.Errorf("更新留存进度失败: %w", err)
		}
		return map[string]any{"recorded": false, "updated": tag.RowsAffected() > 0}, nil
	}

	path := strings.TrimSpace(req.Path)
	if idx := strings.IndexAny(path, "?#"); idx >= 0 {
		path = path[:idx]
	}
	path = truncateRunes(path, 512)
	if path == "" {
		return nil, errors.New("path required")
	}
	if matchExcludedIP(req.ClientIP, cfg.ExcludedIPs) {
		return map[string]any{"recorded": false, "reason": "excluded_ip"}, nil
	}
	refHost := extractReferrerHost(req.Referrer)
	if matchExcludedDomain(req.Host, cfg.ExcludedDomains) || matchExcludedDomain(refHost, cfg.ExcludedDomains) {
		return map[string]any{"recorded": false, "reason": "excluded_domain"}, nil
	}
	if matchExcludedPath(path, cfg.ExcludedPaths) {
		return map[string]any{"recorded": false, "reason": "excluded_path"}, nil
	}

	var exists int
	err := a.DB.QueryRow(ctx,
		`SELECT 1 FROM visit_events WHERE visitor_hash=$1 AND path=$2 AND created_at >= NOW() - ($3::int * INTERVAL '1 minute') LIMIT 1`,
		visitorHash, path, cfg.DedupMinutes,
	).Scan(&exists)
	if err == nil {
		return map[string]any{"recorded": false, "reason": "dedup"}, nil
	}

	slug := truncateRunes(req.Slug, 200)
	if slug == "" && strings.HasPrefix(path, "/posts/") {
		slug = strings.Trim(strings.TrimPrefix(path, "/posts/"), "/")
	}
	if unesc, err := url.PathUnescape(slug); err == nil && unesc != "" {
		slug = truncateRunes(unesc, 200)
	}
	title := truncateRunes(req.Title, 300)
	postID := req.PostID
	// SPA 切换文章页时前端上报早于文章详情返回，document.title 往往还是上一页/首页标题，
	// 因此服务端按 post_id 或 slug 权威回查真实文章 ID 与标题。
	if postID > 0 {
		var dbSlug, dbTitle string
		if err := a.DB.QueryRow(ctx, `SELECT slug, title FROM posts WHERE id = $1 LIMIT 1`, postID).Scan(&dbSlug, &dbTitle); err == nil {
			if slug == "" {
				slug = truncateRunes(dbSlug, 200)
			}
			if strings.TrimSpace(dbTitle) != "" {
				title = truncateRunes(dbTitle, 300)
			}
		}
	} else if slug != "" {
		var dbID int64
		var dbTitle string
		if err := a.DB.QueryRow(ctx, `SELECT id, title FROM posts WHERE slug = $1 LIMIT 1`, slug).Scan(&dbID, &dbTitle); err == nil {
			postID = dbID
			if strings.TrimSpace(dbTitle) != "" {
				title = truncateRunes(dbTitle, 300)
			}
		}
	}
	device := detectDeviceType(req.UserAgent)
	clientIP := ""
	if cfg.RecordIP {
		clientIP = normalizeClientIPForStore(req.ClientIP)
	}
	ipRegion := ""
	if cfg.RecordIPGeo {
		ipRegion = resolveVisitorIPRegion(req.ClientIP)
	}

	if _, err := a.DB.Exec(ctx,
		`INSERT INTO visit_events(post_id, slug, path, title, visitor_hash, referrer_host, device_type, visit_id, duration_sec, scroll_pct, client_ip, ip_region) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		postID, slug, path, title, visitorHash, refHost, device, visitID, dur, pct, clientIP, ipRegion,
	); err != nil {
		return nil, fmt.Errorf("记录访问事件失败: %w", err)
	}

	if postID > 0 {
		_, _ = a.DB.Exec(ctx, `UPDATE posts SET views = views + 1 WHERE id = $1`, postID)
	} else if slug != "" {
		_, _ = a.DB.Exec(ctx, `UPDATE posts SET views = views + 1 WHERE slug = $1`, slug)
	}

	if cfg.RetentionDays > 0 && a.DB != nil {
		nowSec := time.Now().Unix()
		prevSec := lastAnalyticsPurgeUnix.Load()
		if nowSec-prevSec >= 3600 && lastAnalyticsPurgeUnix.CompareAndSwap(prevSec, nowSec) {
			keepDays := cfg.RetentionDays
			go func() {
				pCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_, _ = a.DB.Exec(pCtx, `DELETE FROM visit_events WHERE created_at < NOW() - ($1::int * INTERVAL '1 day')`, keepDays)
			}()
		}
	}
	return map[string]any{"recorded": true}, nil
}

func normalizeAnalyticsDays(days int) int {
	switch days {
	case 7, 14, 30, 90:
		return days
	default:
		return 14
	}
}

func hookAnalyticsReport(ctx context.Context, a *App, ext *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		Days   int    `json:"days"`
		PostID int64  `json:"post_id"`
		Slug   string `json:"slug"`
	}
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	days := normalizeAnalyticsDays(req.Days)
	filterSlug := strings.TrimSpace(req.Slug)
	cfg := loadAnalyticsConfig(ctx, a, ext)

	var totalPV, totalUV, todayPV, todayUV, yesterdayPV, yesterdayUV, periodPV, periodUV int64
	if err := a.DB.QueryRow(ctx, `SELECT
		COUNT(*),
		COUNT(DISTINCT visitor_hash),
		COUNT(*) FILTER (WHERE created_at >= DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'),
		COUNT(DISTINCT visitor_hash) FILTER (WHERE created_at >= DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'),
		COUNT(*) FILTER (
			WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - INTERVAL '1 day') AT TIME ZONE 'UTC'
			  AND created_at < DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
		),
		COUNT(DISTINCT visitor_hash) FILTER (
			WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - INTERVAL '1 day') AT TIME ZONE 'UTC'
			  AND created_at < DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
		),
		COUNT(*) FILTER (WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'),
		COUNT(DISTINCT visitor_hash) FILTER (WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC')
	FROM visit_events`, days).Scan(
		&totalPV, &totalUV, &todayPV, &todayUV, &yesterdayPV, &yesterdayUV, &periodPV, &periodUV,
	); err != nil {
		return nil, fmt.Errorf("查询统计概览失败: %w", err)
	}

	// 每日 PV/UV（连续日期补 0）
	type dailyPoint struct {
		Date string `json:"date"`
		PV   int64  `json:"pv"`
		UV   int64  `json:"uv"`
	}
	dailyMap := map[string]dailyPoint{}
	dRows, err := a.DB.Query(ctx, `SELECT
		TO_CHAR(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') AS d,
		COUNT(*),
		COUNT(DISTINCT visitor_hash)
	FROM visit_events
	WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'
	GROUP BY d ORDER BY d ASC`, days)
	if err != nil {
		return nil, err
	}
	for dRows.Next() {
		var pt dailyPoint
		if err := dRows.Scan(&pt.Date, &pt.PV, &pt.UV); err == nil {
			dailyMap[pt.Date] = pt
		}
	}
	dRows.Close()

	daily := make([]dailyPoint, 0, days)
	nowUTC := time.Now().UTC()
	startUTC := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	for i := 0; i < days; i++ {
		ds := startUTC.AddDate(0, 0, i).Format("2006-01-02")
		if pt, ok := dailyMap[ds]; ok {
			daily = append(daily, pt)
		} else {
			daily = append(daily, dailyPoint{Date: ds})
		}
	}

	// Top 15 热门文章
	type topPost struct {
		PostID int64  `json:"post_id"`
		Slug   string `json:"slug"`
		Title  string `json:"title"`
		PV     int64  `json:"pv"`
		UV     int64  `json:"uv"`
	}
	topPosts := []topPost{}
	pRows, err := a.DB.Query(ctx, `SELECT
		COALESCE(NULLIF(MAX(p.id), 0), MAX(v.post_id), 0) AS pid,
		v.slug,
		COALESCE(NULLIF(MAX(p.title), ''), NULLIF(MAX(v.title), ''), COALESCE(NULLIF(v.slug, ''), MAX(v.path))) AS t,
		COUNT(*) AS pv,
		COUNT(DISTINCT v.visitor_hash) AS uv
	FROM visit_events v
	LEFT JOIN posts p ON (v.post_id > 0 AND p.id = v.post_id) OR (v.post_id = 0 AND v.slug <> '' AND p.slug = v.slug)
	WHERE v.created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'
	  AND (v.post_id > 0 OR v.slug <> '' OR v.path LIKE '/posts/%')
	GROUP BY v.slug
	ORDER BY pv DESC, uv DESC
	LIMIT 15`, days)
	if err != nil {
		return nil, err
	}
	for pRows.Next() {
		var tp topPost
		if err := pRows.Scan(&tp.PostID, &tp.Slug, &tp.Title, &tp.PV, &tp.UV); err == nil {
			topPosts = append(topPosts, tp)
		}
	}
	pRows.Close()

	// Top 10 来源域名
	type refItem struct {
		Host string `json:"host"`
		PV   int64  `json:"pv"`
		UV   int64  `json:"uv"`
	}
	referrers := []refItem{}
	rRows, err := a.DB.Query(ctx, `SELECT
		CASE WHEN referrer_host = '' THEN '直接访问' ELSE referrer_host END AS h,
		COUNT(*) AS pv,
		COUNT(DISTINCT visitor_hash) AS uv
	FROM visit_events
	WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'
	GROUP BY h
	ORDER BY pv DESC
	LIMIT 10`, days)
	if err != nil {
		return nil, err
	}
	for rRows.Next() {
		var ri refItem
		if err := rRows.Scan(&ri.Host, &ri.PV, &ri.UV); err == nil {
			referrers = append(referrers, ri)
		}
	}
	rRows.Close()

	// 设备分布
	type deviceItem struct {
		Device string `json:"device"`
		PV     int64  `json:"pv"`
		UV     int64  `json:"uv"`
	}
	devices := []deviceItem{}
	devRows, err := a.DB.Query(ctx, `SELECT
		device_type,
		COUNT(*) AS pv,
		COUNT(DISTINCT visitor_hash) AS uv
	FROM visit_events
	WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'
	GROUP BY device_type
	ORDER BY pv DESC`, days)
	if err != nil {
		return nil, err
	}
	for devRows.Next() {
		var di deviceItem
		if err := devRows.Scan(&di.Device, &di.PV, &di.UV); err == nil {
			devices = append(devices, di)
		}
	}
	devRows.Close()

	// 停留时长与阅读深度分布（仅统计携带 visit_id 的会话样本，支持按 post_id / slug 过滤）
	var (
		sampledCount   int64
		avgDurationSec int64
		avgScrollPct   int64
		completedCount int64
		dur0_10        int64
		dur10_30       int64
		dur30_120      int64
		dur120_300     int64
		dur300Plus     int64
		scr0_25        int64
		scr25_50       int64
		scr50_75       int64
		scr75_100      int64
	)
	if err := a.DB.QueryRow(ctx, `SELECT
		COUNT(*),
		COALESCE(ROUND(AVG(duration_sec)), 0)::bigint,
		COALESCE(ROUND(AVG(scroll_pct)), 0)::bigint,
		COUNT(*) FILTER (WHERE scroll_pct >= 75),
		COUNT(*) FILTER (WHERE duration_sec < 10),
		COUNT(*) FILTER (WHERE duration_sec >= 10 AND duration_sec < 30),
		COUNT(*) FILTER (WHERE duration_sec >= 30 AND duration_sec < 120),
		COUNT(*) FILTER (WHERE duration_sec >= 120 AND duration_sec < 300),
		COUNT(*) FILTER (WHERE duration_sec >= 300),
		COUNT(*) FILTER (WHERE scroll_pct < 25),
		COUNT(*) FILTER (WHERE scroll_pct >= 25 AND scroll_pct < 50),
		COUNT(*) FILTER (WHERE scroll_pct >= 50 AND scroll_pct < 75),
		COUNT(*) FILTER (WHERE scroll_pct >= 75)
	FROM visit_events
	WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'
	  AND visit_id <> ''
	  AND (
		($2::bigint = 0 AND $3::text = '')
		OR ($2::bigint > 0 AND post_id = $2)
		OR ($3::text <> '' AND slug = $3)
	  )`, days, req.PostID, filterSlug).Scan(
		&sampledCount, &avgDurationSec, &avgScrollPct, &completedCount,
		&dur0_10, &dur10_30, &dur30_120, &dur120_300, &dur300Plus,
		&scr0_25, &scr25_50, &scr50_75, &scr75_100,
	); err != nil {
		return nil, err
	}

	type bucketItem struct {
		Label string  `json:"label"`
		Count int64   `json:"count"`
		Pct   float64 `json:"pct"`
	}
	makeBucket := func(label string, count int64) bucketItem {
		var pct float64
		if sampledCount > 0 {
			pct = float64(int64(float64(count)*1000/float64(sampledCount)+0.5)) / 10
		}
		return bucketItem{Label: label, Count: count, Pct: pct}
	}
	var completionRate float64
	if sampledCount > 0 {
		completionRate = float64(int64(float64(completedCount)*1000/float64(sampledCount)+0.5)) / 10
	}

	// IP 归属地分布（仅统计已记录归属地的事件）
	type regionItem struct {
		Region string `json:"region"`
		PV     int64  `json:"pv"`
		UV     int64  `json:"uv"`
	}
	regions := []regionItem{}
	if cfg.RecordIPGeo {
		regRows, err := a.DB.Query(ctx, `SELECT
			ip_region,
			COUNT(*) AS pv,
			COUNT(DISTINCT visitor_hash) AS uv
		FROM visit_events
		WHERE created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'
		  AND ip_region <> ''
		GROUP BY ip_region
		ORDER BY pv DESC
		LIMIT 20`, days)
		if err != nil {
			return nil, err
		}
		for regRows.Next() {
			var ri regionItem
			if err := regRows.Scan(&ri.Region, &ri.PV, &ri.UV); err == nil {
				regions = append(regions, ri)
			}
		}
		regRows.Close()
	}

	// 最近访问明细（仅在开启 IP 或归属地记录时返回）
	type recentVisit struct {
		ID           int64     `json:"id"`
		CreatedAt    time.Time `json:"created_at"`
		Title        string    `json:"title"`
		Slug         string    `json:"slug"`
		Path         string    `json:"path"`
		DeviceType   string    `json:"device_type"`
		ReferrerHost string    `json:"referrer_host"`
		ClientIP     string    `json:"client_ip,omitempty"`
		IPRegion     string    `json:"ip_region,omitempty"`
	}
	recentVisits := []recentVisit{}
	if cfg.RecordIP || cfg.RecordIPGeo {
		rvRows, err := a.DB.Query(ctx, `SELECT
			v.id,
			v.created_at,
			COALESCE(NULLIF(p.title, ''), NULLIF(v.title, ''), COALESCE(NULLIF(v.slug, ''), v.path)) AS t,
			v.slug,
			v.path,
			v.device_type,
			v.referrer_host,
			v.client_ip,
			v.ip_region
		FROM visit_events v
		LEFT JOIN posts p ON (v.post_id > 0 AND p.id = v.post_id) OR (v.post_id = 0 AND v.slug <> '' AND p.slug = v.slug)
		WHERE v.created_at >= (DATE_TRUNC('day', NOW() AT TIME ZONE 'UTC') - (($1 - 1) * INTERVAL '1 day')) AT TIME ZONE 'UTC'
		ORDER BY v.created_at DESC
		LIMIT 30`, days)
		if err != nil {
			return nil, err
		}
		for rvRows.Next() {
			var rv recentVisit
			var rawIP, rawRegion string
			if err := rvRows.Scan(&rv.ID, &rv.CreatedAt, &rv.Title, &rv.Slug, &rv.Path, &rv.DeviceType, &rv.ReferrerHost, &rawIP, &rawRegion); err == nil {
				if cfg.RecordIP {
					rv.ClientIP = rawIP
				}
				if cfg.RecordIPGeo {
					rv.IPRegion = rawRegion
				}
				recentVisits = append(recentVisits, rv)
			}
		}
		rvRows.Close()
	}

	return map[string]any{
		"days": days,
		"filter": map[string]any{
			"post_id": req.PostID,
			"slug":    filterSlug,
		},
		"features": map[string]bool{
			"record_ip":     cfg.RecordIP,
			"record_ip_geo": cfg.RecordIPGeo,
		},
		"overview": map[string]int64{
			"total_pv":     totalPV,
			"total_uv":     totalUV,
			"today_pv":     todayPV,
			"today_uv":     todayUV,
			"yesterday_pv": yesterdayPV,
			"yesterday_uv": yesterdayUV,
			"period_pv":    periodPV,
			"period_uv":    periodUV,
		},
		"engagement": map[string]any{
			"avg_duration_sec": avgDurationSec,
			"avg_scroll_pct":   avgScrollPct,
			"completion_rate":  completionRate,
			"sampled_count":    sampledCount,
		},
		"duration_buckets": []bucketItem{
			makeBucket("0-10s", dur0_10),
			makeBucket("10-30s", dur10_30),
			makeBucket("30s-2m", dur30_120),
			makeBucket("2-5m", dur120_300),
			makeBucket("5m+", dur300Plus),
		},
		"scroll_buckets": []bucketItem{
			makeBucket("0-25%", scr0_25),
			makeBucket("25-50%", scr25_50),
			makeBucket("50-75%", scr50_75),
			makeBucket("75-100%", scr75_100),
		},
		"daily":         daily,
		"top_posts":     topPosts,
		"referrers":     referrers,
		"devices":       devices,
		"regions":       regions,
		"recent_visits": recentVisits,
	}, nil
}

func hookAnalyticsManage(ctx context.Context, a *App, ext *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		Action    string `json:"action"`
		Days      *int   `json:"days"`
		PostID    int64  `json:"post_id"`
		Slug      string `json:"slug"`
		Path      string `json:"path"`
		SyncViews bool   `json:"sync_views"`
		ClientIP  string `json:"_client_ip"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("请求参数格式错误")
		}
	}
	switch strings.TrimSpace(req.Action) {
	case "stats":
		var totalEvents, distinctPosts int64
		var oldestAt, newestAt *time.Time
		if err := a.DB.QueryRow(ctx, `SELECT
			COUNT(*),
			COUNT(DISTINCT NULLIF(slug, '')),
			MIN(created_at),
			MAX(created_at)
		FROM visit_events`).Scan(&totalEvents, &distinctPosts, &oldestAt, &newestAt); err != nil {
			return nil, fmt.Errorf("查询留存统计失败: %w", err)
		}
		return map[string]any{
			"total_events":   totalEvents,
			"distinct_posts": distinctPosts,
			"oldest_at":      oldestAt,
			"newest_at":      newestAt,
			"current_ip":     req.ClientIP,
		}, nil

	case "purge_expired":
		days := 0
		if req.Days != nil {
			days = *req.Days
		} else {
			days = loadAnalyticsConfig(ctx, a, ext).RetentionDays
		}
		if days <= 0 {
			return nil, errors.New("留存天数须大于 0（0 表示永久保留）")
		}
		tag, err := a.DB.Exec(ctx, `DELETE FROM visit_events WHERE created_at < NOW() - ($1::int * INTERVAL '1 day')`, days)
		if err != nil {
			return nil, fmt.Errorf("清理过期记录失败: %w", err)
		}
		return map[string]any{"deleted": tag.RowsAffected()}, nil

	case "delete_post":
		slug := strings.TrimSpace(req.Slug)
		path := strings.TrimSpace(req.Path)
		var conds []string
		var args []any
		if req.PostID > 0 {
			args = append(args, req.PostID)
			conds = append(conds, fmt.Sprintf("post_id=$%d", len(args)))
		}
		if slug != "" {
			args = append(args, slug)
			conds = append(conds, fmt.Sprintf("slug=$%d", len(args)))
		}
		if path != "" {
			args = append(args, path)
			conds = append(conds, fmt.Sprintf("path=$%d", len(args)))
		}
		if len(conds) == 0 {
			return nil, errors.New("请提供 post_id、slug 或 path")
		}
		tag, err := a.DB.Exec(ctx, `DELETE FROM visit_events WHERE `+strings.Join(conds, " OR "), args...)
		if err != nil {
			return nil, fmt.Errorf("删除文章统计记录失败: %w", err)
		}
		if req.SyncViews {
			if req.PostID > 0 {
				if _, err := a.DB.Exec(ctx, `UPDATE posts SET views = 0 WHERE id = $1`, req.PostID); err != nil {
					return nil, fmt.Errorf("重置文章阅读量失败: %w", err)
				}
			} else if slug != "" {
				if _, err := a.DB.Exec(ctx, `UPDATE posts SET views = 0 WHERE slug = $1`, slug); err != nil {
					return nil, fmt.Errorf("重置文章阅读量失败: %w", err)
				}
			}
		}
		return map[string]any{"deleted": tag.RowsAffected()}, nil

	case "sync_post_views":
		postID := req.PostID
		slug := strings.TrimSpace(req.Slug)
		if postID <= 0 && slug == "" {
			return nil, errors.New("请提供 post_id 或 slug")
		}
		if postID > 0 {
			if err := a.DB.QueryRow(ctx, `SELECT slug FROM posts WHERE id=$1`, postID).Scan(&slug); err != nil {
				return nil, errors.New("文章不存在")
			}
		} else {
			if err := a.DB.QueryRow(ctx, `SELECT id FROM posts WHERE slug=$1`, slug).Scan(&postID); err != nil {
				return nil, errors.New("文章不存在")
			}
		}
		var views int64
		if err := a.DB.QueryRow(ctx,
			`SELECT COUNT(*) FROM visit_events WHERE post_id=$1 OR ($2 <> '' AND slug=$2)`,
			postID, slug,
		).Scan(&views); err != nil {
			return nil, fmt.Errorf("统计文章访问量失败: %w", err)
		}
		if _, err := a.DB.Exec(ctx, `UPDATE posts SET views = $1 WHERE id = $2`, views, postID); err != nil {
			return nil, fmt.Errorf("更新文章阅读量失败: %w", err)
		}
		return map[string]any{"post_id": postID, "views": views}, nil

	case "reset_all":
		tag, err := a.DB.Exec(ctx, `DELETE FROM visit_events`)
		if err != nil {
			return nil, fmt.Errorf("清空统计表失败: %w", err)
		}
		return map[string]any{"deleted": tag.RowsAffected()}, nil

	default:
		return nil, errors.New("不支持的 action")
	}
}
