package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fanke/backend/internal/repo"
	"github.com/jackc/pgx/v5"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	xhtml "golang.org/x/net/html"
)

const (
	biliConfigKey       = "bili_config"
	biliSyncRecordsKey  = "bili_sync_records"
	biliMediaCacheKey   = "bili_media_cache"
	biliQRGenerateAPI   = "https://passport.bilibili.com/x/passport-login/web/qrcode/generate"
	biliQRPollAPI       = "https://passport.bilibili.com/x/passport-login/web/qrcode/poll"
	biliNavAPI          = "https://api.bilibili.com/x/web-interface/nav"
	biliUpcoverAPI      = "https://api.bilibili.com/x/article/creative/article/upcover"
	biliDraftAddUpdAPI  = "https://api.bilibili.com/x/article/creative/draft/addupdate"
	biliUserAgent       = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	biliMaxMediaCache   = 500
	biliDefaultCategory = 17 // 科技
)

var (
	biliBlockedLinkHosts = map[string]bool{
		"masi.fan":     true,
		"www.masi.fan": true,
	}
	biliAllowedOutputTags = map[string]bool{
		"h1": true, "h2": true, "p": true, "strong": true, "em": true, "span": true,
		"blockquote": true, "ul": true, "ol": true, "li": true, "pre": true, "code": true,
		"figure": true, "img": true, "figcaption": true, "hr": true, "br": true,
	}
	biliTagScanRe     = regexp.MustCompile(`<([a-zA-Z][a-zA-Z0-9_-]*)[\s>/]`)
	biliEmptyPRe      = regexp.MustCompile(`<p>\s*</p>\s*`)
	biliStandaloneImg = regexp.MustCompile(`<p>\s*(__BILI_IMG_\d+__)\s*</p>`)
	biliMultiNewline  = regexp.MustCompile(`\n{3,}`)
	biliAnyTagRe      = regexp.MustCompile(`<[^>]+>`)
	biliMultiSpaceRe  = regexp.MustCompile(`\s+`)
)

type biliCategoryOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

var biliCategories = []biliCategoryOption{
	{ID: 17, Name: "科技"},
	{ID: 15, Name: "动画"},
	{ID: 1, Name: "游戏"},
	{ID: 28, Name: "影视"},
	{ID: 29, Name: "生活"},
	{ID: 16, Name: "兴趣"},
	{ID: 41, Name: "轻小说"},
	{ID: 3, Name: "音乐"},
	{ID: 4, Name: "舞蹈"},
	{ID: 5, Name: "知识"},
}

type biliArticleConfig struct {
	SessData           string   `json:"sessdata,omitempty"`
	BiliJct            string   `json:"bili_jct,omitempty"`
	Uname              string   `json:"uname,omitempty"`
	Mid                int64    `json:"mid,omitempty"`
	Face               string   `json:"face,omitempty"`
	Category           int      `json:"category"`
	DefaultCoverURL    string   `json:"default_cover_url,omitempty"`
	TableMode          string   `json:"table_mode,omitempty"`  // card | png
	TableTheme         string   `json:"table_theme,omitempty"` // dark | light
	AppendSourceFooter bool     `json:"append_source_footer"`
	Original           bool     `json:"original"`
	AutoSyncOnPublish  bool     `json:"auto_sync_on_publish"`
	StripTags          []string `json:"strip_tags"`
	AuthExpired        bool     `json:"auth_expired,omitempty"`
	UpdatedAt          string   `json:"updated_at,omitempty"`
}

const biliAuthExpiredMsg = "B站登录已失效，请重新扫码登录"

func isBiliAuthExpiredCode(code int) bool {
	return code == -101 || code == -111
}

type biliAuthError struct {
	Code int
	Msg  string
}

func (e *biliAuthError) Error() string {
	return biliAuthExpiredMsg
}

func markBiliAuthExpired(ctx context.Context, a *App) {
	if a == nil || a.DB == nil {
		return
	}
	cfg, err := loadBiliArticleConfig(ctx, a)
	if err != nil {
		return
	}
	cfg.AuthExpired = true
	_ = saveBiliArticleConfig(ctx, a, cfg)
}

type biliSyncRecord struct {
	PostID          int64  `json:"post_id"`
	Slug            string `json:"slug"`
	Title           string `json:"title"`
	AID             int64  `json:"aid,omitempty"`
	SyncedAt        string `json:"synced_at,omitempty"`
	Status          string `json:"status"` // ok | error
	Error           string `json:"error,omitempty"`
	ImageCount      int    `json:"image_count,omitempty"`
	TableCount      int    `json:"table_count,omitempty"`
	UpdatedExisting bool   `json:"updated_existing,omitempty"`
}

type biliMediaCacheEntry struct {
	URL       string `json:"url"`
	W         int    `json:"w"`
	H         int    `json:"h"`
	Size      int    `json:"size"`
	UpdatedAt string `json:"updated_at"`
}

type biliImageRef struct {
	Index          int
	OriginalURL    string
	Alt            string
	LocalTablePath string
	W              int
	H              int
	Size           int
	Placeholder    string
}

type biliRenderResult struct {
	HTML                string         `json:"html"`
	Summary             string         `json:"summary"`
	Words               int            `json:"words"`
	FirstImage          string         `json:"first_image,omitempty"`
	Images              []biliImageRef `json:"-"`
	ImageCount          int            `json:"image_count"`
	TableCount          int            `json:"table_count"`
	TablesRenderedPNG   int            `json:"tables_rendered_png"`
	TablesRenderedCard  int            `json:"tables_rendered_card"`
	CodeBlocks          int            `json:"code_blocks"`
	SocialCards         int            `json:"social_cards"`
	LinkCount           int            `json:"link_count"`
	SkippedBlockedLinks int            `json:"skipped_blocked_links"`
	DisallowedTags      []string       `json:"disallowed_tags,omitempty"`
	Warnings            []string       `json:"warnings,omitempty"`
}

func init() {
	RegisterHook(&Hook{
		Name:        "bili_article.manage",
		Description: "管理 B站图文配置、官方 Web 扫码登录（86101/86090/86038/0）及多平台文章状态",
		Public:      false,
		Fn:          hookBiliArticleManage,
	})
	RegisterHook(&Hook{
		Name:        "bili_article.sync",
		Description: "生成 B站专栏兼容 HTML 预览、推送 B站草稿箱及多平台批量路由推送",
		Public:      false,
		Fn:          hookBiliArticleSync,
	})
}

func defaultBiliArticleConfig() biliArticleConfig {
	return biliArticleConfig{
		Category:           biliDefaultCategory,
		TableMode:          "card",
		TableTheme:         "dark",
		AppendSourceFooter: true,
		Original:           true,
		AutoSyncOnPublish:  false,
		StripTags:          append([]string(nil), defaultWeChatStripTags...),
	}
}

func loadBiliArticleConfig(ctx context.Context, a *App) (biliArticleConfig, error) {
	cfg := defaultBiliArticleConfig()
	if a == nil || a.DB == nil {
		return cfg, nil
	}
	if err := ensureWeChatMPTable(ctx, a); err != nil {
		return cfg, err
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+wechatMPTable+` WHERE k=$1`, biliConfigKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.SessData != "" && a.DB.Box != nil {
		if plain, err := a.DB.Box.Open(cfg.SessData); err == nil {
			cfg.SessData = plain
		}
	}
	if cfg.BiliJct != "" && a.DB.Box != nil {
		if plain, err := a.DB.Box.Open(cfg.BiliJct); err == nil {
			cfg.BiliJct = plain
		}
	}
	if cfg.Category <= 0 {
		cfg.Category = biliDefaultCategory
	}
	if cfg.TableMode != "card" && cfg.TableMode != "png" {
		cfg.TableMode = "card"
	}
	if cfg.TableTheme != "dark" && cfg.TableTheme != "light" {
		cfg.TableTheme = "dark"
	}
	cfg.StripTags = normalizeWeChatStripTags(cfg.StripTags)
	return cfg, nil
}

func saveBiliArticleConfig(ctx context.Context, a *App, cfg biliArticleConfig) error {
	if err := ensureWeChatMPTable(ctx, a); err != nil {
		return err
	}
	stored := cfg
	stored.StripTags = normalizeWeChatStripTags(stored.StripTags)
	stored.UpdatedAt = time.Now().Format(time.RFC3339)
	if stored.SessData != "" && a.DB.Box != nil {
		enc, err := a.DB.Box.Seal(stored.SessData)
		if err != nil {
			return err
		}
		stored.SessData = enc
	}
	if stored.BiliJct != "" && a.DB.Box != nil {
		enc, err := a.DB.Box.Seal(stored.BiliJct)
		if err != nil {
			return err
		}
		stored.BiliJct = enc
	}
	b, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO `+wechatMPTable+`(k,v,updated_at) VALUES($1,$2,now())
		ON CONFLICT(k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, biliConfigKey, b)
	return err
}

func loadBiliSyncRecords(ctx context.Context, a *App) map[string]biliSyncRecord {
	out := map[string]biliSyncRecord{}
	if a == nil || a.DB == nil {
		return out
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+wechatMPTable+` WHERE k=$1`, biliSyncRecordsKey).Scan(&raw)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func saveBiliSyncRecords(ctx context.Context, a *App, recs map[string]biliSyncRecord) error {
	if err := ensureWeChatMPTable(ctx, a); err != nil {
		return err
	}
	b, err := json.Marshal(recs)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO `+wechatMPTable+`(k,v,updated_at) VALUES($1,$2,now())
		ON CONFLICT(k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, biliSyncRecordsKey, b)
	return err
}

func loadBiliMediaCache(ctx context.Context, a *App) map[string]biliMediaCacheEntry {
	out := map[string]biliMediaCacheEntry{}
	if a == nil || a.DB == nil {
		return out
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+wechatMPTable+` WHERE k=$1`, biliMediaCacheKey).Scan(&raw)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func saveBiliMediaCache(ctx context.Context, a *App, cache map[string]biliMediaCacheEntry) error {
	if len(cache) > biliMaxMediaCache {
		for k := range cache {
			delete(cache, k)
			if len(cache) <= 400 {
				break
			}
		}
	}
	b, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO `+wechatMPTable+`(k,v,updated_at) VALUES($1,$2,now())
		ON CONFLICT(k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, biliMediaCacheKey, b)
	return err
}

// maskBiliConfig 严格脱敏：严禁将明文 SESSDATA 或 bili_jct 返回前端。
func maskBiliConfig(cfg biliArticleConfig) map[string]any {
	hasCreds := strings.TrimSpace(cfg.SessData) != "" && strings.TrimSpace(cfg.BiliJct) != ""
	return map[string]any{
		"has_credentials":      hasCreds,
		"logged_in":            hasCreds && !cfg.AuthExpired,
		"auth_expired":         cfg.AuthExpired,
		"uname":                cfg.Uname,
		"mid":                  cfg.Mid,
		"face":                 cfg.Face,
		"category":             cfg.Category,
		"default_cover_url":    cfg.DefaultCoverURL,
		"table_mode":           cfg.TableMode,
		"table_theme":          cfg.TableTheme,
		"append_source_footer": cfg.AppendSourceFooter,
		"original":             cfg.Original,
		"auto_sync_on_publish": cfg.AutoSyncOnPublish,
		"strip_tags":           normalizeWeChatStripTags(cfg.StripTags),
		"updated_at":           cfg.UpdatedAt,
	}
}

func encodeQRDataURL(content string, size int) (string, error) {
	if size <= 0 {
		size = 280
	}
	w := qrcode.NewQRCodeWriter()
	bm, err := w.Encode(content, gozxing.BarcodeFormat_QR_CODE, size, size, map[gozxing.EncodeHintType]any{
		gozxing.EncodeHintType_MARGIN: 2,
	})
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, bm); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func extractBiliCookies(resp *http.Response, dataURL string) (string, string) {
	var sessdata, jct string
	for _, c := range resp.Cookies() {
		if c.Name == "SESSDATA" && sessdata == "" {
			sessdata = strings.TrimSpace(c.Value)
		} else if c.Name == "bili_jct" && jct == "" {
			jct = strings.TrimSpace(c.Value)
		}
	}
	if sessdata == "" || jct == "" {
		for _, hdr := range resp.Header.Values("Set-Cookie") {
			for _, part := range strings.Split(hdr, ";") {
				kv := strings.TrimSpace(part)
				if strings.HasPrefix(kv, "SESSDATA=") && sessdata == "" {
					sessdata = strings.TrimSpace(strings.TrimPrefix(kv, "SESSDATA="))
				} else if strings.HasPrefix(kv, "bili_jct=") && jct == "" {
					jct = strings.TrimSpace(strings.TrimPrefix(kv, "bili_jct="))
				}
			}
		}
	}
	if (sessdata == "" || jct == "") && dataURL != "" {
		if parsed, err := url.Parse(dataURL); err == nil {
			q := parsed.Query()
			if sessdata == "" {
				sessdata = strings.TrimSpace(q.Get("SESSDATA"))
			}
			if jct == "" {
				jct = strings.TrimSpace(q.Get("bili_jct"))
			}
		}
	}
	return sessdata, jct
}

func biliHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

func biliCookieHeader(sessdata, jct string) string {
	return "SESSDATA=" + sessdata + "; bili_jct=" + jct
}

func fetchBiliUserInfo(ctx context.Context, sessdata, jct string) (uname string, mid int64, face string, loggedIn bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, biliNavAPI, nil)
	if err != nil {
		return "", 0, "", false, err
	}
	req.Header.Set("User-Agent", biliUserAgent)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("Cookie", biliCookieHeader(sessdata, jct))
	resp, err := biliHTTPClient(12*time.Second).Do(req)
	if err != nil {
		return "", 0, "", false, fmt.Errorf("连接 B站用户信息接口失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var res struct {
		Code int `json:"code"`
		Data struct {
			IsLogin bool   `json:"isLogin"`
			Uname   string `json:"uname"`
			Mid     int64  `json:"mid"`
			Face    string `json:"face"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", 0, "", false, fmt.Errorf("B站用户信息返回异常 (HTTP %d)", resp.StatusCode)
	}
	if res.Code == -101 || !res.Data.IsLogin {
		return "", 0, "", false, nil
	}
	if res.Code != 0 {
		return "", 0, "", false, fmt.Errorf("校验 B站登录态失败 (code=%d)", res.Code)
	}
	return res.Data.Uname, res.Data.Mid, res.Data.Face, true, nil
}

func biliIsBlockedLink(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return biliBlockedLinkHosts[strings.ToLower(u.Hostname())]
}

func biliResolveImageURL(raw, baseURL string) string {
	u := strings.TrimSpace(raw)
	if strings.HasPrefix(u, "/img?") {
		if parsed, err := url.Parse(u); err == nil {
			if orig := strings.TrimSpace(parsed.Query().Get("src")); orig != "" {
				u = orig
			}
		}
	}
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	if strings.HasPrefix(u, "/") && baseURL != "" {
		return strings.TrimRight(baseURL, "/") + u
	}
	return u
}

func biliTableToCardHTML(headers []string, rows [][]string) string {
	var out strings.Builder
	for _, r := range rows {
		var lines []string
		for i, cell := range r {
			txt := strings.TrimSpace(cell)
			if txt == "" {
				continue
			}
			label := fmt.Sprintf("列%d", i+1)
			if i < len(headers) {
				h := strings.TrimSpace(biliAnyTagRe.ReplaceAllString(headers[i], ""))
				if h != "" {
					label = h
				}
			}
			lines = append(lines, "<strong>"+html.EscapeString(label)+"</strong>："+txt)
		}
		if len(lines) > 0 {
			out.WriteString("<blockquote><p>" + strings.Join(lines, "<br/>") + "</p></blockquote>\n")
		}
	}
	return out.String()
}

func findHeadlessChrome() string {
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func renderBiliTablePNG(ctx context.Context, headers []string, rows [][]string, theme, title string) (string, int, int, int, bool) {
	chrome := findHeadlessChrome()
	if chrome == "" {
		return "", 0, 0, 0, false
	}
	outerBg, cardBg, headerBg, rowAlt, border, text, subtext, accent, codeBg, codeFg :=
		"#0f111a", "#181a26", "#212436", "#1d2030", "#2e334d", "#cdd6f4", "#a6adc8", "#89b4fa", "#292d42", "#a6e3a1"
	if theme == "light" {
		outerBg, cardBg, headerBg, rowAlt, border, text, subtext, accent, codeBg, codeFg =
			"#eff1f5", "#ffffff", "#e6e9ef", "#f5f7fa", "#ccd0da", "#4c4f69", "#6c6f85", "#1e66f5", "#e6e9ef", "#40a02b"
	}

	colCount := len(headers)
	for _, r := range rows {
		if len(r) > colCount {
			colCount = len(r)
		}
	}
	if colCount < 1 {
		colCount = 1
	}
	cardWidth := colCount * 220
	if cardWidth < 760 {
		cardWidth = 760
	}
	if cardWidth > 1160 {
		cardWidth = 1160
	}
	estH := 230 + len(rows)*56
	for _, r := range rows {
		maxLen := 0
		for _, c := range r {
			l := utf8.RuneCountInString(biliAnyTagRe.ReplaceAllString(c, ""))
			if l > maxLen {
				maxLen = l
			}
		}
		if maxLen > 28 {
			estH += (maxLen / 28) * 26
		}
	}

	var thBuf strings.Builder
	for _, h := range headers {
		thBuf.WriteString("<th>" + h + "</th>")
	}
	var trBuf strings.Builder
	for idx, r := range rows {
		cls := ""
		if idx%2 == 1 {
			cls = ` class="alt"`
		}
		trBuf.WriteString("<tr" + cls + ">")
		for i := 0; i < colCount; i++ {
			cell := ""
			if i < len(r) {
				cell = r[i]
			}
			trBuf.WriteString("<td>" + cell + "</td>")
		}
		trBuf.WriteString("</tr>")
	}
	theadBlock := ""
	if len(headers) > 0 {
		theadBlock = "<thead><tr>" + thBuf.String() + "</tr></thead>"
	}

	doc := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><style>
*{box-sizing:border-box;margin:0;padding:0}
body{background:%s;color:%s;font-family:"Noto Sans CJK SC","PingFang SC","Microsoft YaHei",sans-serif;padding:20px;display:inline-block;width:%dpx}
.card{background:%s;border:1px solid %s;border-radius:12px;overflow:hidden;width:100%%}
.bar{background:%s;padding:10px 16px;display:flex;align-items:center;border-bottom:1px solid %s}
.dots{display:flex;gap:7px;margin-right:12px}
.dot{width:11px;height:11px;border-radius:50%%}
.r{background:#f38ba8}.y{background:#f9e2af}.g{background:#a6e3a1}
.title{font-size:13px;color:%s;font-weight:500}
table{width:100%%;border-collapse:collapse;font-size:15px;line-height:1.55}
th{background:%s;color:%s;text-align:left;padding:12px 16px;font-weight:700;border-bottom:1px solid %s}
td{padding:11px 16px;border-bottom:1px solid %s;vertical-align:top;word-break:break-word}
tr:last-child td{border-bottom:none}
tr.alt td{background:%s}
code{font-family:ui-monospace,"DejaVu Sans Mono",monospace;font-size:13.5px;background:%s;color:%s;padding:2px 6px;border-radius:5px}
strong{font-weight:700}
</style></head><body><div class="card"><div class="bar"><div class="dots"><span class="dot r"></span><span class="dot y"></span><span class="dot g"></span></div><div class="title">%s</div></div><table>%s<tbody>%s</tbody></table></div></body></html>`,
		outerBg, text, cardWidth, cardBg, border, headerBg, border, subtext, headerBg, accent, border, border, rowAlt, codeBg, codeFg, html.EscapeString(title), theadBlock, trBuf.String())

	tmpDir, err := os.MkdirTemp("", "fanke-bili-tbl-*")
	if err != nil {
		return "", 0, 0, 0, false
	}
	htmlPath := filepath.Join(tmpDir, "table.html")
	pngPath := filepath.Join(tmpDir, "table.png")
	if err := os.WriteFile(htmlPath, []byte(doc), 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", 0, 0, 0, false
	}
	tCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(tCtx, chrome,
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--hide-scrollbars",
		fmt.Sprintf("--window-size=%d,%d", cardWidth+40, estH),
		"--force-device-scale-factor=2",
		"--screenshot="+pngPath,
		"file://"+htmlPath,
	)
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", 0, 0, 0, false
	}
	raw, err := os.ReadFile(pngPath)
	if err != nil || len(raw) == 0 {
		_ = os.RemoveAll(tmpDir)
		return "", 0, 0, 0, false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	w, h := 0, 0
	if err == nil {
		w, h = cfg.Width, cfg.Height
	}
	return pngPath, w, h, len(raw), true
}

func auditBiliHTMLTags(s string) []string {
	matches := biliTagScanRe.FindAllStringSubmatch(s, -1)
	badSet := map[string]bool{}
	for _, m := range matches {
		t := strings.ToLower(m[1])
		if !biliAllowedOutputTags[t] {
			badSet[t] = true
		}
	}
	out := make([]string, 0, len(badSet))
	for t := range badSet {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func biliCountWords(s string) int {
	plain := html.UnescapeString(biliAnyTagRe.ReplaceAllString(s, ""))
	return utf8.RuneCountInString(biliMultiSpaceRe.ReplaceAllString(plain, ""))
}

func biliBuildSummary(rawSummary, convertedHTML string, limit int) string {
	s := strings.TrimSpace(rawSummary)
	if s == "" {
		s = biliAnyTagRe.ReplaceAllString(convertedHTML, " ")
		s = html.UnescapeString(s)
	}
	s = strings.TrimSpace(biliMultiSpaceRe.ReplaceAllString(s, " "))
	if limit <= 0 || utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)
	return strings.TrimRight(string(r[:limit-1]), "，。；、,.;: ") + "…"
}

func renderBiliHTML(ctx context.Context, rawHTML, rawSummary, slug, siteTitle, baseURL, postURL, tableMode, tableTheme string, appendFooter bool, stripTags []string, allowPNG bool) biliRenderResult {
	res := biliRenderResult{}
	if strings.TrimSpace(rawHTML) == "" {
		return res
	}
	if tableMode != "png" {
		tableMode = "card"
	}
	if tableTheme != "light" {
		tableTheme = "dark"
	}
	normalizedStrip := normalizeWeChatStripTags(stripTags)
	stripSet := make(map[string]bool, len(normalizedStrip))
	for _, tag := range normalizedStrip {
		stripSet[tag] = true
		if strings.Contains(strings.ToLower(rawHTML), "["+tag+"]") {
			q := regexp.QuoteMeta(tag)
			rawHTML = regexp.MustCompile(`(?is)\[`+q+`\].*?\[/`+q+`\]`).ReplaceAllString(rawHTML, "")
		}
	}

	doc, err := xhtml.Parse(strings.NewReader("<!doctype html><html><body>" + rawHTML + "</body></html>"))
	if err != nil {
		res.HTML = rawHTML
		return res
	}

	var bodyNode *xhtml.Node
	var findBody func(*xhtml.Node)
	findBody = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && n.Data == "body" {
			bodyNode = n
			return
		}
		for c := n.FirstChild; c != nil && bodyNode == nil; c = c.NextSibling {
			findBody(c)
		}
	}
	findBody(doc)
	if bodyNode == nil {
		res.HTML = rawHTML
		return res
	}

	getAttr := func(n *xhtml.Node, key string) string {
		for _, a := range n.Attr {
			if strings.EqualFold(a.Key, key) {
				return a.Val
			}
		}
		return ""
	}
	var textContent func(*xhtml.Node) string
	textContent = func(n *xhtml.Node) string {
		if n.Type == xhtml.TextNode {
			return n.Data
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(textContent(c))
		}
		return b.String()
	}

	type footLink struct {
		Label string
		URL   string
	}
	var extLinks []footLink
	seenLinks := map[string]int{}
	registerLink := func(label, href string) int {
		href = strings.TrimSpace(href)
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") {
			return 0
		}
		if strings.HasPrefix(href, "/") && baseURL != "" {
			href = strings.TrimRight(baseURL, "/") + href
		}
		if biliIsBlockedLink(href) {
			res.SkippedBlockedLinks++
			return 0
		}
		if idx, ok := seenLinks[href]; ok {
			return idx
		}
		idx := len(extLinks) + 1
		seenLinks[href] = idx
		lbl := strings.TrimSpace(biliAnyTagRe.ReplaceAllString(label, ""))
		if lbl == "" {
			lbl = href
		}
		extLinks = append(extLinks, footLink{Label: lbl, URL: href})
		return idx
	}

	registerImage := func(origURL, alt, localTablePath string, w, h, sz int) string {
		idx := len(res.Images) + 1
		ph := fmt.Sprintf("__BILI_IMG_%d__", idx)
		if res.FirstImage == "" && localTablePath == "" {
			res.FirstImage = origURL
		}
		res.Images = append(res.Images, biliImageRef{
			Index:          idx,
			OriginalURL:    origURL,
			Alt:            strings.TrimSpace(alt),
			LocalTablePath: localTablePath,
			W:              w,
			H:              h,
			Size:           sz,
			Placeholder:    ph,
		})
		return ph
	}

	var renderTableCell func(*xhtml.Node, *strings.Builder)
	renderTableCell = func(n *xhtml.Node, b *strings.Builder) {
		switch n.Type {
		case xhtml.TextNode:
			b.WriteString(html.EscapeString(n.Data))
			return
		case xhtml.ElementNode:
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderTableCell(c, b)
			}
			return
		}
		t := strings.ToLower(n.Data)
		switch t {
		case "br":
			b.WriteString("<br/>")
		case "b", "strong":
			b.WriteString("<strong>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderTableCell(c, b)
			}
			b.WriteString("</strong>")
		case "i", "em":
			b.WriteString("<em>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderTableCell(c, b)
			}
			b.WriteString("</em>")
		case "code":
			b.WriteString("<code>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderTableCell(c, b)
			}
			b.WriteString("</code>")
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderTableCell(c, b)
			}
		}
	}

	var out strings.Builder
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		switch n.Type {
		case xhtml.TextNode:
			out.WriteString(html.EscapeString(n.Data))
			return
		case xhtml.ElementNode:
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			return
		}
		tag := strings.ToLower(n.Data)
		if stripSet[tag] {
			return
		}
		switch tag {
		case "script", "style", "iframe", "object", "embed", "noscript":
			return
		case "fanke-code":
			lang := strings.TrimSpace(getAttr(n, "lang"))
			code := strings.TrimSuffix(textContent(n), "\n")
			cls := ""
			if lang != "" {
				cls = ` class="language-` + html.EscapeString(strings.ToLower(lang)) + `"`
			}
			res.CodeBlocks++
			out.WriteString("<pre><code" + cls + ">" + html.EscapeString(code) + "</code></pre>\n")
			return
		case "pre":
			lang := strings.TrimSpace(getAttr(n, "data-lang"))
			if n.FirstChild != nil && n.FirstChild.Type == xhtml.ElementNode && strings.EqualFold(n.FirstChild.Data, "code") && lang == "" {
				for _, part := range strings.Fields(getAttr(n.FirstChild, "class")) {
					if strings.HasPrefix(part, "language-") {
						lang = strings.TrimPrefix(part, "language-")
					} else if strings.HasPrefix(part, "lang-") {
						lang = strings.TrimPrefix(part, "lang-")
					}
				}
			}
			code := strings.TrimSuffix(textContent(n), "\n")
			cls := ""
			if lang != "" {
				cls = ` class="language-` + html.EscapeString(strings.ToLower(lang)) + `"`
			}
			res.CodeBlocks++
			out.WriteString("<pre><code" + cls + ">" + html.EscapeString(code) + "</code></pre>\n")
			return
		case "fanke-img", "img":
			rawSrc := strings.TrimSpace(getAttr(n, "data-orig"))
			if rawSrc == "" {
				rawSrc = strings.TrimSpace(getAttr(n, "src"))
			}
			resolved := biliResolveImageURL(rawSrc, baseURL)
			if resolved == "" {
				return
			}
			alt := ""
			if tag == "fanke-img" {
				alt = strings.TrimSpace(textContent(n))
			}
			for _, k := range []string{"caption", "data-caption", "des", "alt", "title"} {
				if alt != "" {
					break
				}
				alt = strings.TrimSpace(getAttr(n, k))
			}
			w, _ := strconv.Atoi(getAttr(n, "width"))
			h, _ := strconv.Atoi(getAttr(n, "height"))
			out.WriteString(registerImage(resolved, alt, "", w, h, 0))
			return
		case "social-card", "fanke-social-card":
			res.SocialCards++
			title := strings.TrimSpace(getAttr(n, "title"))
			if title == "" {
				title = strings.TrimSpace(getAttr(n, "subtitle"))
			}
			if title == "" {
				title = "推荐卡片"
			}
			badge := strings.TrimSpace(getAttr(n, "badge"))
			if badge == "" {
				badge = strings.TrimSpace(getAttr(n, "platform"))
			}
			stat1 := strings.TrimSpace(getAttr(n, "stat1"))
			stat2 := strings.TrimSpace(getAttr(n, "stat2"))
			desc := strings.TrimSpace(getAttr(n, "description"))
			if desc == "" {
				desc = strings.TrimSpace(getAttr(n, "desc"))
			}
			if desc == "" {
				desc = strings.TrimSpace(textContent(n))
			}
			linkURL := strings.TrimSpace(getAttr(n, "url"))
			var metas []string
			for _, m := range []string{badge, stat1, stat2} {
				if m != "" {
					metas = append(metas, m)
				}
			}
			head := "<strong>" + html.EscapeString(title) + "</strong>"
			if len(metas) > 0 {
				head += "（" + html.EscapeString(strings.Join(metas, " · ")) + "）"
			}
			lines := []string{head}
			if desc != "" {
				lines = append(lines, html.EscapeString(desc))
			}
			if linkURL != "" && !biliIsBlockedLink(linkURL) {
				if idx := registerLink(title, linkURL); idx > 0 {
					lines = append(lines, fmt.Sprintf("地址：%s [%d]", html.EscapeString(linkURL), idx))
				} else {
					lines = append(lines, "地址："+html.EscapeString(linkURL))
				}
			} else if linkURL != "" {
				res.SkippedBlockedLinks++
			}
			out.WriteString("<blockquote><p>" + strings.Join(lines, "<br/>") + "</p></blockquote>\n")
			return
		case "table":
			res.TableCount++
			var headers []string
			var rows [][]string
			var collectRows func(*xhtml.Node, bool)
			collectRows = func(tn *xhtml.Node, inHead bool) {
				for c := tn.FirstChild; c != nil; c = c.NextSibling {
					if c.Type != xhtml.ElementNode {
						continue
					}
					ct := strings.ToLower(c.Data)
					switch ct {
					case "thead":
						collectRows(c, true)
					case "tbody", "tfoot":
						collectRows(c, false)
					case "tr":
						var row []string
						isHead := inHead
						for cell := c.FirstChild; cell != nil; cell = cell.NextSibling {
							if cell.Type != xhtml.ElementNode {
								continue
							}
							cellTag := strings.ToLower(cell.Data)
							if cellTag != "th" && cellTag != "td" {
								continue
							}
							if cellTag == "th" {
								isHead = true
							}
							var cb strings.Builder
							for cc := cell.FirstChild; cc != nil; cc = cc.NextSibling {
								renderTableCell(cc, &cb)
							}
							row = append(row, strings.TrimSpace(cb.String()))
						}
						if len(row) > 0 {
							if isHead && len(headers) == 0 {
								headers = row
							} else {
								rows = append(rows, row)
							}
						}
					}
				}
			}
			collectRows(n, false)
			if len(headers) == 0 && len(rows) == 0 {
				return
			}
			if tableMode == "png" && allowPNG {
				tblIdx := res.TableCount
				if pngPath, w, h, sz, ok := renderBiliTablePNG(ctx, headers, rows, tableTheme, fmt.Sprintf("Table %d · %s", tblIdx, slug)); ok {
					res.TablesRenderedPNG++
					ph := registerImage(fmt.Sprintf("local://table_%02d.png", tblIdx), fmt.Sprintf("表格 %d", tblIdx), pngPath, w, h, sz)
					out.WriteString(ph + "\n")
					return
				}
			}
			res.TablesRenderedCard++
			out.WriteString(biliTableToCardHTML(headers, rows))
			return
		case "a":
			href := strings.TrimSpace(getAttr(n, "href"))
			lbl := textContent(n)
			idx := registerLink(lbl, href)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			if idx > 0 {
				out.WriteString(fmt.Sprintf("[%d]", idx))
			}
			return
		case "h1", "h2":
			out.WriteString("<h1>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</h1>\n")
			return
		case "h3", "h4", "h5", "h6":
			out.WriteString("<h2>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</h2>\n")
			return
		case "p":
			out.WriteString("<p>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</p>\n")
			return
		case "strong", "b":
			out.WriteString("<strong>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</strong>")
			return
		case "em", "i":
			out.WriteString("<em>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</em>")
			return
		case "del", "s":
			out.WriteString(`<span style="text-decoration: line-through;">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</span>")
			return
		case "code":
			out.WriteString("<code>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</code>")
			return
		case "blockquote":
			out.WriteString("<blockquote>")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</blockquote>\n")
			return
		case "ul", "ol", "li":
			out.WriteString("<" + tag + ">")
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			out.WriteString("</" + tag + ">\n")
			return
		case "hr":
			out.WriteString("<hr/>")
			return
		case "br":
			out.WriteString("<br/>")
			return
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
	}

	for c := bodyNode.FirstChild; c != nil; c = c.NextSibling {
		walk(c)
	}

	body := out.String()
	body = biliEmptyPRe.ReplaceAllString(body, "")
	body = biliStandaloneImg.ReplaceAllString(body, "$1")
	body = strings.TrimSpace(biliMultiNewline.ReplaceAllString(body, "\n\n"))

	var footer strings.Builder
	if len(extLinks) > 0 {
		res.LinkCount = len(extLinks)
		footer.WriteString("<h2>参考链接</h2>\n<ul>\n")
		for i, lk := range extLinks {
			footer.WriteString(fmt.Sprintf("<li>[%d] %s：%s</li>\n", i+1, html.EscapeString(lk.Label), html.EscapeString(lk.URL)))
		}
		footer.WriteString("</ul>\n")
	}
	if appendFooter && (siteTitle != "" || postURL != "") {
		label := "博客"
		if siteTitle != "" {
			label = siteTitle
		}
		if postURL != "" {
			footer.WriteString("<blockquote><p>原文首发于 " + html.EscapeString(label) + "：" + html.EscapeString(postURL) + "</p></blockquote>\n")
		} else {
			footer.WriteString("<blockquote><p>原文首发于 " + html.EscapeString(label) + "</p></blockquote>\n")
		}
	}
	if footer.Len() > 0 {
		body = strings.TrimSpace(body) + "\n\n" + footer.String()
	}

	res.HTML = strings.TrimSpace(body)
	res.ImageCount = len(res.Images)
	res.Words = biliCountWords(res.HTML)
	res.Summary = biliBuildSummary(stripWeChatTagsPlain(rawSummary, stripTags), res.HTML, 100)
	res.DisallowedTags = auditBiliHTMLTags(res.HTML)
	return res
}

func (a *App) uploadBiliImageBytes(ctx context.Context, cfg biliArticleConfig, raw []byte, filename, cacheKey string, cache map[string]biliMediaCacheEntry) (biliMediaCacheEntry, bool, error) {
	if ent, ok := cache[cacheKey]; ok && ent.URL != "" {
		return ent, false, nil
	}
	w, h := 0, 0
	if ic, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
		w, h = ic.Width, ic.Height
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("csrf", cfg.BiliJct)
	fw, err := mw.CreateFormFile("binary", filename)
	if err != nil {
		return biliMediaCacheEntry{}, false, err
	}
	if _, err := fw.Write(raw); err != nil {
		return biliMediaCacheEntry{}, false, err
	}
	if err := mw.Close(); err != nil {
		return biliMediaCacheEntry{}, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, biliUpcoverAPI, &body)
	if err != nil {
		return biliMediaCacheEntry{}, false, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("User-Agent", biliUserAgent)
	req.Header.Set("Origin", "https://member.bilibili.com")
	req.Header.Set("Referer", "https://member.bilibili.com/york/read-editor")
	req.Header.Set("Cookie", biliCookieHeader(cfg.SessData, cfg.BiliJct))
	resp, err := biliHTTPClient(40*time.Second).Do(req)
	if err != nil {
		return biliMediaCacheEntry{}, false, fmt.Errorf("上传 B站图片失败: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &payload); err != nil {
		return biliMediaCacheEntry{}, false, fmt.Errorf("B站图床返回异常 (HTTP %d)", resp.StatusCode)
	}
	if payload.Code != 0 || payload.Data.URL == "" {
		if isBiliAuthExpiredCode(payload.Code) {
			return biliMediaCacheEntry{}, false, &biliAuthError{Code: payload.Code, Msg: payload.Message}
		}
		return biliMediaCacheEntry{}, false, fmt.Errorf("B站图床拒绝上传 (code=%d): %s", payload.Code, payload.Message)
	}
	biliURL := payload.Data.URL
	if strings.HasPrefix(biliURL, "http://") {
		biliURL = "https://" + strings.TrimPrefix(biliURL, "http://")
	}
	ent := biliMediaCacheEntry{
		URL:       biliURL,
		W:         w,
		H:         h,
		Size:      len(raw),
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	cache[cacheKey] = ent
	return ent, true, nil
}

func (a *App) syncPostToBiliDraft(ctx context.Context, postID int64, forceNew bool, overrideTitle, overrideSummary, overrideHTML string) (biliSyncRecord, []string, error) {
	cfg, err := loadBiliArticleConfig(ctx, a)
	if err != nil {
		return biliSyncRecord{}, nil, err
	}
	if strings.TrimSpace(cfg.SessData) == "" || strings.TrimSpace(cfg.BiliJct) == "" {
		return biliSyncRecord{}, nil, errors.New("请先在「B站图文」设置页扫码登录 B站账号")
	}
	p, err := a.loadFullPostByID(ctx, postID)
	if err != nil {
		return biliSyncRecord{}, nil, fmt.Errorf("未找到文章 (ID=%d): %w", postID, err)
	}
	title := strings.TrimSpace(overrideTitle)
	if title == "" {
		title = p.Title
	}
	recordFail := func(err error, warns []string) (biliSyncRecord, []string, error) {
		recs := loadBiliSyncRecords(ctx, a)
		prev := recs[strconv.FormatInt(p.ID, 10)]
		errRec := biliSyncRecord{
			PostID:   p.ID,
			Slug:     p.Slug,
			Title:    title,
			AID:      prev.AID,
			SyncedAt: time.Now().Format(time.RFC3339),
			Status:   "error",
			Error:    err.Error(),
		}
		recs[strconv.FormatInt(p.ID, 10)] = errRec
		_ = saveBiliSyncRecords(ctx, a, recs)
		return errRec, warns, err
	}

	summaryInput := strings.TrimSpace(overrideSummary)
	if summaryInput == "" {
		summaryInput = p.Summary
	}
	contentHTML := overrideHTML
	if strings.TrimSpace(contentHTML) == "" {
		contentHTML = p.ContentHTML
	}

	site := a.loadSiteMeta(ctx)
	base := a.configuredSiteBaseURL()
	postURL := ""
	if base != "" && p.Slug != "" {
		postURL = strings.TrimRight(base, "/") + "/posts/" + url.PathEscape(p.Slug)
	}

	rendered := renderBiliHTML(ctx, contentHTML, summaryInput, p.Slug, site.Title, base, postURL, cfg.TableMode, cfg.TableTheme, cfg.AppendSourceFooter, cfg.StripTags, true)
	defer func() {
		for _, ref := range rendered.Images {
			if ref.LocalTablePath != "" {
				_ = os.RemoveAll(filepath.Dir(ref.LocalTablePath))
			}
		}
	}()

	cache := loadBiliMediaCache(ctx, a)
	cacheDirty := false
	finalHTML := rendered.HTML
	uploadedCount := 0
	for _, ref := range rendered.Images {
		var raw []byte
		var name, ck string
		if ref.LocalTablePath != "" {
			raw, err = os.ReadFile(ref.LocalTablePath)
			if err != nil {
				rendered.Warnings = append(rendered.Warnings, fmt.Sprintf("表格图片读取失败: %v", err))
				continue
			}
			sum := sha256.Sum256(raw)
			ck = "sha256:" + hex.EncodeToString(sum[:])
			name = filepath.Base(ref.LocalTablePath)
		} else {
			raw, name, err = a.fetchAndNormalizeImage(ctx, ref.OriginalURL, wechatMaxImageBytes)
			if err != nil {
				rendered.Warnings = append(rendered.Warnings, fmt.Sprintf("图片 %s 拉取失败: %v", ref.OriginalURL, err))
				finalHTML = strings.ReplaceAll(finalHTML, ref.Placeholder, "")
				continue
			}
			ck = ref.OriginalURL
		}
		ent, dirty, uerr := a.uploadBiliImageBytes(ctx, cfg, raw, name, ck, cache)
		if uerr != nil {
			var authErr *biliAuthError
			if errors.As(uerr, &authErr) {
				markBiliAuthExpired(ctx, a)
				return recordFail(authErr, rendered.Warnings)
			}
			rendered.Warnings = append(rendered.Warnings, fmt.Sprintf("图片 %s 上传 B站失败: %v", ref.OriginalURL, uerr))
			finalHTML = strings.ReplaceAll(finalHTML, ref.Placeholder, "")
			continue
		}
		if dirty {
			cacheDirty = true
		}
		uploadedCount++
		caption := ""
		if ref.Alt != "" {
			caption = `<figcaption class="caption" contenteditable="false">` + html.EscapeString(ref.Alt) + `</figcaption>`
		}
		imgTag := fmt.Sprintf(`<figure class="img-box"><img src="%s" data-w="%d" data-h="%d" data-size="%d"/>%s</figure>`,
			html.EscapeString(ent.URL), ent.W, ent.H, ent.Size, caption)
		finalHTML = strings.ReplaceAll(finalHTML, ref.Placeholder, imgTag)
	}

	coverBiliURL := ""
	coverSrc := strings.TrimSpace(p.CoverURL)
	if coverSrc == "" {
		coverSrc = rendered.FirstImage
	}
	if coverSrc == "" {
		coverSrc = strings.TrimSpace(cfg.DefaultCoverURL)
	}
	if coverSrc != "" {
		resolvedCover := biliResolveImageURL(coverSrc, base)
		if raw, name, ferr := a.fetchAndNormalizeImage(ctx, resolvedCover, wechatMaxImageBytes); ferr == nil {
			if ent, dirty, uerr := a.uploadBiliImageBytes(ctx, cfg, raw, name, resolvedCover, cache); uerr == nil {
				coverBiliURL = ent.URL
				if dirty {
					cacheDirty = true
				}
			} else {
				var authErr *biliAuthError
				if errors.As(uerr, &authErr) {
					markBiliAuthExpired(ctx, a)
					return recordFail(authErr, rendered.Warnings)
				}
				rendered.Warnings = append(rendered.Warnings, fmt.Sprintf("封面图上传 B站失败: %v", uerr))
			}
		} else {
			rendered.Warnings = append(rendered.Warnings, fmt.Sprintf("封面图拉取失败: %v", ferr))
		}
	}
	if cacheDirty {
		_ = saveBiliMediaCache(ctx, a, cache)
	}

	var tags []string
	for _, t := range p.Terms {
		if n := strings.TrimSpace(t.Name); n != "" {
			tags = append(tags, n)
			if len(tags) >= 10 {
				break
			}
		}
	}

	recs := loadBiliSyncRecords(ctx, a)
	recKey := strconv.FormatInt(p.ID, 10)
	prev := recs[recKey]
	existingAID := prev.AID
	if forceNew {
		existingAID = 0
	}

	origFlag := "0"
	if cfg.Original {
		origFlag = "1"
	}
	form := url.Values{}
	form.Set("title", wechatTruncateRunes(title, 40))
	form.Set("banner_url", coverBiliURL)
	form.Set("content", finalHTML)
	form.Set("summary", rendered.Summary)
	form.Set("words", strconv.Itoa(biliCountWords(finalHTML)))
	form.Set("category", strconv.Itoa(cfg.Category))
	form.Set("list_id", "0")
	form.Set("tid", "4")
	form.Set("reprint", "0")
	form.Set("tags", strings.Join(tags, ","))
	form.Set("image_urls", coverBiliURL)
	form.Set("origin_image_urls", coverBiliURL)
	form.Set("dynamic_intro", wechatTruncateRunes(rendered.Summary, 100))
	form.Set("media_id", "0")
	form.Set("spoiler", "0")
	form.Set("original", origFlag)
	form.Set("csrf", cfg.BiliJct)
	if existingAID > 0 {
		form.Set("aid", strconv.FormatInt(existingAID, 10))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, biliDraftAddUpdAPI, strings.NewReader(form.Encode()))
	if err != nil {
		return recordFail(err, rendered.Warnings)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", biliUserAgent)
	req.Header.Set("Origin", "https://member.bilibili.com")
	req.Header.Set("Referer", "https://member.bilibili.com/york/read-editor")
	req.Header.Set("Cookie", biliCookieHeader(cfg.SessData, cfg.BiliJct))

	resp, err := biliHTTPClient(30*time.Second).Do(req)
	if err != nil {
		return recordFail(fmt.Errorf("调用 B站草稿箱接口失败: %w", err), rendered.Warnings)
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			AID int64 `json:"aid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawResp, &payload); err != nil {
		return recordFail(fmt.Errorf("B站草稿箱返回异常 (HTTP %d)", resp.StatusCode), rendered.Warnings)
	}
	if payload.Code != 0 || payload.Data.AID <= 0 {
		if isBiliAuthExpiredCode(payload.Code) {
			markBiliAuthExpired(ctx, a)
			return recordFail(&biliAuthError{Code: payload.Code, Msg: payload.Message}, rendered.Warnings)
		}
		return recordFail(fmt.Errorf("保存 B站草稿失败 (code=%d): %s", payload.Code, payload.Message), rendered.Warnings)
	}

	okRec := biliSyncRecord{
		PostID:          p.ID,
		Slug:            p.Slug,
		Title:           title,
		AID:             payload.Data.AID,
		SyncedAt:        time.Now().Format(time.RFC3339),
		Status:          "ok",
		ImageCount:      uploadedCount,
		TableCount:      rendered.TableCount,
		UpdatedExisting: existingAID > 0,
	}
	recs[recKey] = okRec
	_ = saveBiliSyncRecords(ctx, a, recs)
	return okRec, rendered.Warnings, nil
}

func hookBiliArticleManage(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	if a.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	var req struct {
		Action             string    `json:"action"`
		QRCodeKey          string    `json:"qrcode_key"`
		Category           *int      `json:"category"`
		DefaultCoverURL    *string   `json:"default_cover_url"`
		TableMode          *string   `json:"table_mode"`
		TableTheme         *string   `json:"table_theme"`
		AppendSourceFooter *bool     `json:"append_source_footer"`
		Original           *bool     `json:"original"`
		AutoSyncOnPublish  *bool     `json:"auto_sync_on_publish"`
		StripTags          *[]string `json:"strip_tags"`
		Limit              int       `json:"limit"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("参数格式错误")
		}
	}
	if req.Action == "" {
		req.Action = "get"
	}

	switch req.Action {
	case "get":
		cfg, err := loadBiliArticleConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		recs := loadBiliSyncRecords(ctx, a)
		regTags := make([]string, 0)
		if ledger, lerr := loadSanitizeTags(ctx, a.DB); lerr == nil {
			for tag := range ledger {
				regTags = append(regTags, tag)
			}
			sort.Strings(regTags)
		}
		return map[string]any{
			"config":             maskBiliConfig(cfg),
			"records":            recs,
			"categories":         biliCategories,
			"registered_tags":    regTags,
			"default_strip_tags": append([]string(nil), defaultWeChatStripTags...),
		}, nil

	case "save":
		cfg, err := loadBiliArticleConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		if req.Category != nil && *req.Category > 0 {
			cfg.Category = *req.Category
		}
		if req.DefaultCoverURL != nil {
			cfg.DefaultCoverURL = strings.TrimSpace(*req.DefaultCoverURL)
		}
		if req.TableMode != nil {
			m := strings.TrimSpace(*req.TableMode)
			if m == "card" || m == "png" {
				cfg.TableMode = m
			}
		}
		if req.TableTheme != nil {
			t := strings.TrimSpace(*req.TableTheme)
			if t == "dark" || t == "light" {
				cfg.TableTheme = t
			}
		}
		if req.AppendSourceFooter != nil {
			cfg.AppendSourceFooter = *req.AppendSourceFooter
		}
		if req.Original != nil {
			cfg.Original = *req.Original
		}
		if req.AutoSyncOnPublish != nil {
			cfg.AutoSyncOnPublish = *req.AutoSyncOnPublish
		}
		if req.StripTags != nil {
			cfg.StripTags = normalizeWeChatStripTags(*req.StripTags)
		}
		if err := saveBiliArticleConfig(ctx, a, cfg); err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":     true,
			"config": maskBiliConfig(cfg),
		}, nil

	case "qr_generate":
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, biliQRGenerateAPI, nil)
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("User-Agent", biliUserAgent)
		httpReq.Header.Set("Referer", "https://passport.bilibili.com/")
		resp, err := biliHTTPClient(15*time.Second).Do(httpReq)
		if err != nil {
			return nil, fmt.Errorf("请求 B站二维码失败: %w", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var g struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    struct {
				URL       string `json:"url"`
				QRCodeKey string `json:"qrcode_key"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &g); err != nil {
			return nil, fmt.Errorf("B站二维码接口返回异常 (HTTP %d)", resp.StatusCode)
		}
		if g.Code != 0 || g.Data.URL == "" || g.Data.QRCodeKey == "" {
			return nil, fmt.Errorf("获取 B站二维码失败 (code=%d): %s", g.Code, g.Message)
		}
		qrDataURL, err := encodeQRDataURL(g.Data.URL, 280)
		if err != nil {
			return nil, fmt.Errorf("生成二维码图片失败: %w", err)
		}
		return map[string]any{
			"ok":          true,
			"qrcode_key":  g.Data.QRCodeKey,
			"qr_data_url": qrDataURL,
			"expires_in":  180,
		}, nil

	case "qr_poll":
		key := strings.TrimSpace(req.QRCodeKey)
		if key == "" {
			return nil, errors.New("缺少 qrcode_key")
		}
		pollURL := biliQRPollAPI + "?qrcode_key=" + url.QueryEscape(key)
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("User-Agent", biliUserAgent)
		httpReq.Header.Set("Referer", "https://passport.bilibili.com/")
		resp, err := biliHTTPClient(15*time.Second).Do(httpReq)
		if err != nil {
			return nil, fmt.Errorf("轮询 B站扫码状态失败: %w", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var p struct {
			Code int `json:"code"`
			Data struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
				URL     string `json:"url"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("B站扫码轮询返回异常 (HTTP %d)", resp.StatusCode)
		}
		switch p.Data.Code {
		case 86101:
			return map[string]any{"code": 86101, "status": "waiting_scan", "message": "等待手机 B站 App 扫码"}, nil
		case 86090:
			return map[string]any{"code": 86090, "status": "scanned", "message": "已扫码，请在手机上点击确认登录"}, nil
		case 86038:
			return map[string]any{"code": 86038, "status": "expired", "message": "二维码已失效，请重新生成"}, nil
		case 0:
			sessdata, jct := extractBiliCookies(resp, p.Data.URL)
			if sessdata == "" || jct == "" {
				return nil, errors.New("登录成功但未提取到完整凭据，请重试扫码")
			}
			cfg, err := loadBiliArticleConfig(ctx, a)
			if err != nil {
				return nil, err
			}
			cfg.SessData = sessdata
			cfg.BiliJct = jct
			cfg.AuthExpired = false
			if uname, mid, face, ok, uerr := fetchBiliUserInfo(ctx, sessdata, jct); uerr == nil && ok {
				cfg.Uname = uname
				cfg.Mid = mid
				cfg.Face = face
			}
			if err := saveBiliArticleConfig(ctx, a, cfg); err != nil {
				return nil, err
			}
			return map[string]any{
				"ok":      true,
				"code":    0,
				"status":  "logged_in",
				"message": "B站扫码登录成功",
				"config":  maskBiliConfig(cfg),
			}, nil
		default:
			return map[string]any{"code": p.Data.Code, "status": "unknown", "message": p.Data.Message}, nil
		}

	case "check_auth":
		cfg, err := loadBiliArticleConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		if cfg.SessData == "" || cfg.BiliJct == "" {
			return map[string]any{"ok": false, "logged_in": false, "message": "尚未登录 B站账号"}, nil
		}
		uname, mid, face, loggedIn, err := fetchBiliUserInfo(ctx, cfg.SessData, cfg.BiliJct)
		if err != nil {
			return nil, err
		}
		if !loggedIn {
			cfg.AuthExpired = true
			_ = saveBiliArticleConfig(ctx, a, cfg)
			return map[string]any{
				"ok":           false,
				"logged_in":    false,
				"auth_expired": true,
				"message":      biliAuthExpiredMsg,
				"config":       maskBiliConfig(cfg),
			}, nil
		}
		cfg.AuthExpired = false
		cfg.Uname = uname
		cfg.Mid = mid
		cfg.Face = face
		_ = saveBiliArticleConfig(ctx, a, cfg)
		return map[string]any{
			"ok":        true,
			"logged_in": true,
			"message":   fmt.Sprintf("登录有效：%s (UID: %d)", uname, mid),
			"config":    maskBiliConfig(cfg),
		}, nil

	case "logout":
		cfg, err := loadBiliArticleConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		cfg.SessData = ""
		cfg.BiliJct = ""
		cfg.Uname = ""
		cfg.Mid = 0
		cfg.Face = ""
		cfg.AuthExpired = false
		if err := saveBiliArticleConfig(ctx, a, cfg); err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":      true,
			"message": "已退出 B站登录并清除本地凭据",
			"config":  maskBiliConfig(cfg),
		}, nil

	case "list_posts":
		limit := req.Limit
		if limit <= 0 || limit > 100 {
			limit = 50
		}
		posts, _, err := a.DB.ListPosts(ctx, repo.PostQuery{
			Status: "published",
			Type:   "standard",
			Page:   1,
			Per:    limit,
		})
		if err != nil {
			return nil, err
		}
		wxRecs := loadWeChatSyncRecords(ctx, a)
		biliRecs := loadBiliSyncRecords(ctx, a)
		items := make([]map[string]any, 0, len(posts))
		for _, p := range posts {
			key := strconv.FormatInt(p.ID, 10)
			wxRec, hasWx := wxRecs[key]
			biliRec, hasBili := biliRecs[key]
			item := map[string]any{
				"id":           p.ID,
				"slug":         p.Slug,
				"title":        p.Title,
				"cover_url":    p.CoverURL,
				"published_at": p.PublishedAt,
			}
			if hasWx {
				item["wechat_sync"] = wxRec
			}
			if hasBili {
				item["bili_sync"] = biliRec
			}
			items = append(items, item)
		}
		return map[string]any{"posts": items}, nil

	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}

func hookBiliArticleSync(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	if a.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	var req struct {
		Action     string `json:"action"`
		PostID     int64  `json:"post_id"`
		ForceNew   bool   `json:"force_new"`
		Title      string `json:"title"`
		Summary    string `json:"summary"`
		Content    string `json:"content"`
		TableMode  string `json:"table_mode"`
		TableTheme string `json:"table_theme"`
		Items      []struct {
			PostID    int64    `json:"post_id"`
			Platforms []string `json:"platforms"`
			ForceNew  bool     `json:"force_new"`
		} `json:"items"`
	}
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, errors.New("参数格式错误")
	}
	if req.Action == "" {
		req.Action = "preview"
	}

	switch req.Action {
	case "preview":
		cfg, _ := loadBiliArticleConfig(ctx, a)
		tblMode := cfg.TableMode
		if req.TableMode == "card" || req.TableMode == "png" {
			tblMode = req.TableMode
		}
		tblTheme := cfg.TableTheme
		if req.TableTheme == "dark" || req.TableTheme == "light" {
			tblTheme = req.TableTheme
		}
		title := strings.TrimSpace(req.Title)
		summary := strings.TrimSpace(req.Summary)
		content := req.Content
		slug := "preview"
		postURL := ""
		base := a.configuredSiteBaseURL()
		if req.PostID > 0 {
			if p, err := a.loadFullPostByID(ctx, req.PostID); err == nil {
				if title == "" {
					title = p.Title
				}
				if summary == "" {
					summary = p.Summary
				}
				if strings.TrimSpace(content) == "" {
					content = p.ContentHTML
				}
				slug = p.Slug
				if base != "" && p.Slug != "" {
					postURL = strings.TrimRight(base, "/") + "/posts/" + url.PathEscape(p.Slug)
				}
			}
		}
		site := a.loadSiteMeta(ctx)
		rendered := renderBiliHTML(ctx, content, summary, slug, site.Title, base, postURL, tblMode, tblTheme, cfg.AppendSourceFooter, cfg.StripTags, false)
		previewHTML := rendered.HTML
		for _, ref := range rendered.Images {
			capHTML := ""
			if ref.Alt != "" {
				capHTML = `<figcaption class="caption" contenteditable="false">` + html.EscapeString(ref.Alt) + `</figcaption>`
			}
			previewHTML = strings.ReplaceAll(previewHTML, ref.Placeholder,
				`<figure class="img-box"><img src="`+html.EscapeString(ref.OriginalURL)+`" style="max-width:100%;height:auto;border-radius:6px;"/>`+capHTML+`</figure>`)
		}
		recs := loadBiliSyncRecords(ctx, a)
		var existing *biliSyncRecord
		if req.PostID > 0 {
			if r, ok := recs[strconv.FormatInt(req.PostID, 10)]; ok {
				cp := r
				existing = &cp
			}
		}
		return map[string]any{
			"title":           wechatTruncateRunes(title, 40),
			"title_len":       utf8.RuneCountInString(title),
			"title_truncated": utf8.RuneCountInString(title) > 40,
			"summary":         rendered.Summary,
			"words":           rendered.Words,
			"html":            previewHTML,
			"image_count":     rendered.ImageCount,
			"table_count":     rendered.TableCount,
			"code_blocks":     rendered.CodeBlocks,
			"social_cards":    rendered.SocialCards,
			"link_count":      rendered.LinkCount,
			"disallowed_tags": rendered.DisallowedTags,
			"warnings":        rendered.Warnings,
			"sync":            existing,
		}, nil

	case "sync_post":
		if req.PostID <= 0 {
			return nil, errors.New("请先保存文章后再推送到 B站草稿箱")
		}
		rec, warnings, err := a.syncPostToBiliDraft(ctx, req.PostID, req.ForceNew, req.Title, req.Summary, req.Content)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":       true,
			"record":   rec,
			"warnings": warnings,
		}, nil

	case "batch_sync":
		if len(req.Items) == 0 {
			return nil, errors.New("请至少选择一篇文章与一个目标平台")
		}
		if len(req.Items) > 50 {
			return nil, errors.New("单次批量推送最多支持 50 篇文章")
		}
		results := make([]map[string]any, 0, len(req.Items))
		for _, item := range req.Items {
			if item.PostID <= 0 || len(item.Platforms) == 0 {
				continue
			}
			rowRes := map[string]any{
				"post_id": item.PostID,
			}
			if p, err := a.DB.PostByID(ctx, item.PostID); err == nil {
				rowRes["title"] = p.Title
				rowRes["slug"] = p.Slug
			}
			seen := map[string]bool{}
			for _, rawPlat := range item.Platforms {
				plat := strings.ToLower(strings.TrimSpace(rawPlat))
				if seen[plat] {
					continue
				}
				seen[plat] = true
				switch plat {
				case "wechat":
					rec, warns, err := a.syncPostToWeChatDraft(ctx, item.PostID, item.ForceNew, "", "", "")
					if err != nil {
						rowRes["wechat"] = map[string]any{"ok": false, "error": err.Error(), "warnings": warns}
					} else {
						rowRes["wechat"] = map[string]any{"ok": true, "media_id": rec.MediaID, "warnings": warns}
					}
				case "bili":
					rec, warns, err := a.syncPostToBiliDraft(ctx, item.PostID, item.ForceNew, "", "", "")
					if err != nil {
						rowRes["bili"] = map[string]any{"ok": false, "error": err.Error(), "aid": rec.AID, "warnings": warns}
					} else {
						rowRes["bili"] = map[string]any{"ok": true, "aid": rec.AID, "updated_existing": rec.UpdatedExisting, "warnings": warns}
					}
				}
			}
			results = append(results, rowRes)
		}
		return map[string]any{
			"ok":      true,
			"results": results,
		}, nil

	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}

func handleBiliArticlePostLifecycle(ctx context.Context, _ repo.Extension, data *LifecycleData) error {
	if data == nil || data.PostID <= 0 || data.Post == nil {
		return nil
	}
	if data.Post.Status != "published" || !data.Post.IsPublic {
		return nil
	}
	a := appFromLifecycleContext(ctx)
	if a == nil || a.DB == nil {
		return nil
	}
	cfg, err := loadBiliArticleConfig(ctx, a)
	if err != nil || !cfg.AutoSyncOnPublish || cfg.SessData == "" || cfg.BiliJct == "" {
		return nil
	}
	recs := loadBiliSyncRecords(ctx, a)
	if prev, ok := recs[strconv.FormatInt(data.PostID, 10)]; ok && prev.Status == "ok" && prev.AID > 0 {
		return nil
	}
	postID := data.PostID
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if _, _, err := a.syncPostToBiliDraft(bgCtx, postID, false, "", "", ""); err != nil {
			log.Printf("[bili-article-sync] 自动同步文章 #%d 失败: %v", postID, err)
		}
	}()
	return nil
}
