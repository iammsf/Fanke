package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"fanke/backend/internal/repo"
)

// 轻量原生 Go 首屏 SEO 注入（零常驻 Node 进程）：
// 读取前端静态目录的 index.html（按 mtime 内存缓存），为首页、归档页和公开文章页注入
// 真实的 <title>、<meta description>、<link rel="canonical">、OpenGraph、JSON-LD
// 以及放入 <div id="__nuxt">...</div> 内的语义化正文/链接列表。
// 浏览器接管后 Vue/Nuxt 无缝挂载替换 #__nuxt；搜索引擎爬虫与社交分享卡片无需跑 JS 即可拿到完整内容。

var (
	seoIndexMu    sync.RWMutex
	seoIndexPath  string
	seoIndexMtime time.Time
	seoIndexHTML  string

	seoTitleRe = regexp.MustCompile(`(?is)<title>.*?</title>`)
	seoTagRe   = regexp.MustCompile(`<[^>]+>`)
	seoSpaceRe = regexp.MustCompile(`\s+`)
)

func (a *App) loadIndexHTML() (string, error) {
	webRoot, err := a.resolveWebRootSafe()
	if err != nil {
		return "", err
	}
	idxPath := filepath.Join(webRoot, "index.html")
	st, err := os.Stat(idxPath)
	if err != nil {
		return "", err
	}
	seoIndexMu.RLock()
	if seoIndexPath == idxPath && st.ModTime().Equal(seoIndexMtime) && seoIndexHTML != "" {
		cached := seoIndexHTML
		seoIndexMu.RUnlock()
		return cached, nil
	}
	seoIndexMu.RUnlock()

	raw, err := os.ReadFile(idxPath)
	if err != nil {
		return "", err
	}
	content := string(raw)
	seoIndexMu.Lock()
	seoIndexPath = idxPath
	seoIndexMtime = st.ModTime()
	seoIndexHTML = content
	seoIndexMu.Unlock()
	return content, nil
}

type seoSiteMeta struct {
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Author     string `json:"author"`
	ICPEnabled bool   `json:"icp_enabled"`
	ICPNumber  string `json:"icp_number"`
	PSBNumber  string `json:"psb_number"`
	PSBCode    string `json:"psb_code"`
}

func buildSEOFooter(site seoSiteMeta) string {
	if !site.ICPEnabled {
		return ""
	}
	icp := strings.TrimSpace(site.ICPNumber)
	psb := strings.TrimSpace(site.PSBNumber)
	if icp == "" && psb == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<footer style="margin-top:24px;font-size:13px;color:#666">`)
	if icp != "" {
		fmt.Fprintf(&b, `<a href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">%s</a>`, html.EscapeString(icp))
	}
	if psb != "" {
		if icp != "" {
			b.WriteString(` · `)
		}
		code := strings.TrimSpace(site.PSBCode)
		if code == "" {
			var digits strings.Builder
			for _, r := range psb {
				if r >= '0' && r <= '9' {
					digits.WriteRune(r)
				}
			}
			code = digits.String()
		}
		psbURL := "https://beian.mps.gov.cn/"
		if code != "" {
			psbURL = "https://beian.mps.gov.cn/#/query/webSearch?code=" + url.QueryEscape(code)
		}
		fmt.Fprintf(&b, `<a href="%s" target="_blank" rel="noopener noreferrer">%s</a>`, html.EscapeString(psbURL), html.EscapeString(psb))
	}
	b.WriteString(`</footer>`)
	return b.String()
}

func (a *App) loadSiteMeta(ctx context.Context) seoSiteMeta {
	meta := seoSiteMeta{Title: "Fanke"}
	if a.DB == nil {
		return meta
	}
	raw, err := a.DB.GetSetting(ctx, "site")
	if err != nil || len(raw) == 0 {
		return meta
	}
	_ = json.Unmarshal(raw, &meta)
	if strings.TrimSpace(meta.Title) == "" {
		meta.Title = "Fanke"
	}
	return meta
}

func (a *App) siteBaseURL(r *http.Request) string {
	if a.Cfg != nil {
		if base := strings.TrimRight(strings.TrimSpace(a.Cfg.SiteURL), "/"); base != "" {
			return base
		}
	}
	scheme := safeForwardedProto(r, "https")
	host := strings.TrimSpace(r.Host)
	if !validHostHeader(host) {
		return ""
	}
	return strings.TrimRight(scheme+"://"+host, "/")
}

func seoPlainExcerpt(rawHTML string, maxRunes int) string {
	plain := seoTagRe.ReplaceAllString(rawHTML, " ")
	plain = html.UnescapeString(plain)
	plain = strings.TrimSpace(seoSpaceRe.ReplaceAllString(plain, " "))
	runes := []rune(plain)
	if len(runes) > maxRunes {
		return strings.TrimSpace(string(runes[:maxRunes])) + "…"
	}
	return plain
}

func injectSEOIntoIndex(baseHTML, title, headExtra, bodyInner string) string {
	out := baseHTML
	if title != "" {
		titleTag := "<title>" + html.EscapeString(title) + "</title>"
		if seoTitleRe.MatchString(out) {
			out = seoTitleRe.ReplaceAllString(out, titleTag)
		} else {
			out = strings.Replace(out, "</head>", titleTag+"\n</head>", 1)
		}
	}
	if headExtra != "" {
		out = strings.Replace(out, "</head>", headExtra+"\n</head>", 1)
	}
	if bodyInner != "" {
		const target = `<div id="__nuxt"></div>`
		if strings.Contains(out, target) {
			out = strings.Replace(out, target, `<div id="__nuxt">`+bodyInner+`</div>`, 1)
		}
	}
	return out
}

func writeSEOHTML(w http.ResponseWriter, status int, doc string) {
	// 移除全局 API 中间件写入的严格 default-src 'none' CSP，避免拦截 Nuxt SPA 的 JS/CSS
	w.Header().Del("Content-Security-Policy")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if status >= http.StatusBadRequest {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(doc))
}

func (a *App) seoCanonicalPath(r *http.Request, path string) string {
	if base := a.siteBaseURL(r); base != "" {
		return base + path
	}
	return path
}

func (a *App) writeSEONotFound(w http.ResponseWriter, r *http.Request, status int) {
	w.Header().Del("Content-Security-Policy")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Cache-Control", "no-cache")
	idx, err := a.loadIndexHTML()
	if err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(http.StatusText(status) + "\n"))
		}
		return
	}
	title := "页面不存在"
	if a.DB != nil {
		site := a.loadSiteMeta(r.Context())
		if site.Title != "" {
			title = "页面不存在 · " + site.Title
		}
	}
	doc := injectSEOIntoIndex(idx, title, "\n<meta name=\"robots\" content=\"noindex, nofollow\">", "")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(doc))
	}
}

func buildSEOHead(title, desc, canonical, ogType, imageURL string, jsonLD map[string]any) string {
	var b strings.Builder
	if desc != "" {
		fmt.Fprintf(&b, "\n<meta name=\"description\" content=\"%s\">", html.EscapeString(desc))
	}
	if canonical != "" {
		fmt.Fprintf(&b, "\n<link rel=\"canonical\" href=\"%s\">", html.EscapeString(canonical))
		fmt.Fprintf(&b, "\n<meta property=\"og:url\" content=\"%s\">", html.EscapeString(canonical))
	}
	if ogType != "" {
		fmt.Fprintf(&b, "\n<meta property=\"og:type\" content=\"%s\">", html.EscapeString(ogType))
	}
	if title != "" {
		fmt.Fprintf(&b, "\n<meta property=\"og:title\" content=\"%s\">", html.EscapeString(title))
	}
	if desc != "" {
		fmt.Fprintf(&b, "\n<meta property=\"og:description\" content=\"%s\">", html.EscapeString(desc))
	}
	if imageURL != "" {
		fmt.Fprintf(&b, "\n<meta property=\"og:image\" content=\"%s\">", html.EscapeString(imageURL))
	}
	if jsonLD != nil {
		if raw, err := json.Marshal(jsonLD); err == nil {
			// 防止 </script> 闭合注入
			safe := strings.ReplaceAll(string(raw), "</", `<\/`)
			fmt.Fprintf(&b, "\n<script type=\"application/ld+json\">%s</script>", safe)
		}
	}
	return b.String()
}

// ServeSEOHome 输出带完整首屏语义列表与 Meta 的首页 HTML。
func (a *App) ServeSEOHome(w http.ResponseWriter, r *http.Request) {
	// 旧版 WordPress 搜索参数（/?s=2026 等）：直接返回 410 Gone 通知搜索引擎移除，避免重复收录首页
	if r.URL.Query().Has("s") {
		a.writeSEONotFound(w, r, http.StatusGone)
		return
	}
	idx, err := a.loadIndexHTML()
	if err != nil {
		http.Error(w, "index unavailable", http.StatusServiceUnavailable)
		return
	}
	if a.DB == nil {
		writeSEOHTML(w, http.StatusOK, idx)
		return
	}
	site := a.loadSiteMeta(r.Context())
	base := a.siteBaseURL(r)
	pageTitle := site.Title
	if strings.TrimSpace(site.Subtitle) != "" {
		pageTitle = site.Title + " — " + strings.TrimSpace(site.Subtitle)
	}
	desc := strings.TrimSpace(site.Subtitle)
	if desc == "" {
		desc = site.Title
	}
	canonical := ""
	if base != "" {
		canonical = base + "/"
	}

	pol := a.evalICPPolicy(r)
	items, _, _ := a.DB.ListPosts(r.Context(), repo.PostQuery{
		Status:       "published",
		PublicOnly:   true,
		ExcludePages: true,
		Page:         1,
		Per:          50,
		SortField:    "date",
	})

	var body strings.Builder
	body.WriteString(`<main class="seo-ssr" style="max-width:960px;margin:0 auto;padding:24px">`)
	fmt.Fprintf(&body, `<h1>%s</h1>`, html.EscapeString(site.Title))
	if strings.TrimSpace(site.Subtitle) != "" {
		fmt.Fprintf(&body, `<p>%s</p>`, html.EscapeString(site.Subtitle))
	}
	if len(items) > 0 {
		body.WriteString(`<section><ul>`)
		for i := range items {
			p := items[i]
			if pol.IsPostHidden(&p) {
				continue
			}
			href := "/posts/" + url.PathEscape(p.Slug)
			fmt.Fprintf(&body, `<li><article><h2><a href="%s">%s</a></h2>`, html.EscapeString(href), html.EscapeString(p.Title))
			if strings.TrimSpace(p.Summary) != "" && !p.HasPassword {
				fmt.Fprintf(&body, `<p>%s</p>`, html.EscapeString(processICPOverseasContent(p.Summary, pol.Restrict)))
			}
			body.WriteString(`</article></li>`)
		}
		body.WriteString(`</ul></section>`)
	}
	body.WriteString(`<nav><a href="/archives">文章归档</a></nav>`)
	body.WriteString(buildSEOFooter(site))
	body.WriteString(`</main>`)

	var ld map[string]any
	if canonical != "" {
		ld = map[string]any{
			"@context":    "https://schema.org",
			"@type":       "WebSite",
			"name":        site.Title,
			"description": desc,
			"url":         canonical,
		}
	}
	headExtra := buildSEOHead(pageTitle, desc, canonical, "website", "", ld)
	writeSEOHTML(w, http.StatusOK, injectSEOIntoIndex(idx, pageTitle, headExtra, body.String()))
}

// ServeSEOArchives 输出带完整公开文章目录链接的归档页 HTML。
func (a *App) ServeSEOArchives(w http.ResponseWriter, r *http.Request) {
	idx, err := a.loadIndexHTML()
	if err != nil {
		http.Error(w, "index unavailable", http.StatusServiceUnavailable)
		return
	}
	if a.DB == nil {
		writeSEOHTML(w, http.StatusOK, idx)
		return
	}
	site := a.loadSiteMeta(r.Context())
	base := a.siteBaseURL(r)
	pageTitle := "归档 · " + site.Title
	desc := site.Title + " 的全部公开文章归档"
	canonical := ""
	if base != "" {
		canonical = base + "/archives"
	}

	pol := a.evalICPPolicy(r)
	items, _ := a.listAllPosts(r.Context(), repo.PostQuery{
		Status:       "published",
		PublicOnly:   true,
		ExcludePages: true,
		SortField:    "date",
	})

	var body strings.Builder
	body.WriteString(`<main class="seo-ssr" style="max-width:960px;margin:0 auto;padding:24px">`)
	fmt.Fprintf(&body, `<h1>%s · 归档</h1><ul>`, html.EscapeString(site.Title))
	for i := range items {
		p := items[i]
		if pol.IsPostHidden(&p) {
			continue
		}
		href := "/posts/" + url.PathEscape(p.Slug)
		dateStr := p.CreatedAt.Format("2006-01-02")
		if p.PublishedAt != nil {
			dateStr = p.PublishedAt.Format("2006-01-02")
		}
		fmt.Fprintf(&body, `<li><time>%s</time> <a href="%s">%s</a></li>`,
			html.EscapeString(dateStr), html.EscapeString(href), html.EscapeString(p.Title))
	}
	body.WriteString(`</ul>`)
	body.WriteString(buildSEOFooter(site))
	body.WriteString(`</main>`)

	headExtra := buildSEOHead(pageTitle, desc, canonical, "website", "", nil)
	writeSEOHTML(w, http.StatusOK, injectSEOIntoIndex(idx, pageTitle, headExtra, body.String()))
}

// ServeSEOArchivesRedirect 将 /archives/ 规范 301 重定向到 /archives。
func (a *App) ServeSEOArchivesRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, a.seoCanonicalPath(r, "/archives"), http.StatusMovedPermanently)
}

// ServeSEOPost 输出带真实标题、描述、Canonical、BlogPosting JSON-LD 及完整语义正文的文章页 HTML。
func (a *App) ServeSEOPost(w http.ResponseWriter, r *http.Request) {
	idx, err := a.loadIndexHTML()
	if err != nil {
		a.writeSEONotFound(w, r, http.StatusServiceUnavailable)
		return
	}
	if a.DB == nil {
		writeSEOHTML(w, http.StatusOK, idx)
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("preview")) != "" {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		writeSEOHTML(w, http.StatusOK, idx)
		return
	}
	slug := routeSlug(r)
	p, err := a.DB.PostBySlug(r.Context(), slug, false, false)
	if errors.Is(err, repo.ErrNotFound) || err != nil || !p.IsPublic || p.Status != "published" {
		// 对不存在或未公开的文章返回真实 404 状态码，避免 Soft-404 污染索引
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	pol := a.evalICPPolicy(r)
	if pol.IsPostHidden(p) {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	encodedSlug := url.PathEscape(p.Slug)
	if p.Type == "page" {
		http.Redirect(w, r, a.seoCanonicalPath(r, "/"+encodedSlug), http.StatusMovedPermanently)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/") {
		http.Redirect(w, r, a.seoCanonicalPath(r, "/posts/"+encodedSlug), http.StatusMovedPermanently)
		return
	}
	applyICPOverseasFilter(p, pol.Restrict)
	a.writeSEOPostOrPage(w, r, idx, p, false)
}

// ServeSEORoot 处理根路径单段地址：站长验证文件兜底 → 独立页面 SEO 注入 → 旧文章固定链接 301 → 真实 404。
func (a *App) ServeSEORoot(w http.ResponseWriter, r *http.Request) {
	hasSlash := strings.HasSuffix(r.URL.Path, "/")
	slug := routeSlug(r)
	if !hasSlash && a.tryServeWebmasterRootFile(w, r, slug) {
		return
	}
	if a.DB == nil {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("preview")) != "" {
		if idx, err := a.loadIndexHTML(); err == nil {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			writeSEOHTML(w, http.StatusOK, idx)
			return
		}
	}
	if slug == "" {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	p, err := a.DB.PostBySlug(r.Context(), slug, false, false)
	if errors.Is(err, repo.ErrNotFound) || err != nil || !p.IsPublic || p.Status != "published" {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	pol := a.evalICPPolicy(r)
	if pol.IsPostHidden(p) {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	encodedSlug := url.PathEscape(p.Slug)
	if p.Type != "page" {
		// 兼容旧站 /<slug>/ 固定链接：永久 301 指向规范 /posts/<slug>
		http.Redirect(w, r, a.seoCanonicalPath(r, "/posts/"+encodedSlug), http.StatusMovedPermanently)
		return
	}
	if hasSlash {
		http.Redirect(w, r, a.seoCanonicalPath(r, "/"+encodedSlug), http.StatusMovedPermanently)
		return
	}
	idx, err := a.loadIndexHTML()
	if err != nil {
		a.writeSEONotFound(w, r, http.StatusServiceUnavailable)
		return
	}
	applyICPOverseasFilter(p, pol.Restrict)
	a.writeSEOPostOrPage(w, r, idx, p, true)
}

// ServeLegacyPostRedirect 兼容旧站 /YYYY/<slug>、/YYYY/MM/<slug>、/YYYY/MM/DD/<slug> 固定链接：
// 若命中已发布公开文章则 301 跳转至规范地址，否则返回真实 404。
func (a *App) ServeLegacyPostRedirect(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	slug := routeSlug(r)
	if slug == "" {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	p, err := a.DB.PostBySlug(r.Context(), slug, false, false)
	if errors.Is(err, repo.ErrNotFound) || err != nil || !p.IsPublic || p.Status != "published" {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	pol := a.evalICPPolicy(r)
	if pol.IsPostHidden(p) {
		a.writeSEONotFound(w, r, http.StatusNotFound)
		return
	}
	encodedSlug := url.PathEscape(p.Slug)
	target := "/posts/" + encodedSlug
	if p.Type == "page" {
		target = "/" + encodedSlug
	}
	http.Redirect(w, r, a.seoCanonicalPath(r, target), http.StatusMovedPermanently)
}

func (a *App) writeSEOPostOrPage(w http.ResponseWriter, r *http.Request, idx string, p *repo.Post, isPage bool) {
	site := a.loadSiteMeta(r.Context())
	base := a.siteBaseURL(r)
	pageTitle := p.Title + " · " + site.Title
	canonical := ""
	if base != "" {
		if isPage {
			canonical = base + "/" + url.PathEscape(p.Slug)
		} else {
			canonical = base + "/posts/" + url.PathEscape(p.Slug)
		}
	}

	desc := strings.TrimSpace(p.Summary)
	if p.HasPassword {
		desc = "该文章已设置访问密码"
	} else if desc == "" {
		desc = seoPlainExcerpt(p.ContentHTML, 160)
	}

	coverURL := strings.TrimSpace(p.CoverURL)
	if coverURL != "" && strings.HasPrefix(coverURL, "/") && base != "" {
		coverURL = base + coverURL
	}

	pubTime := p.CreatedAt
	if p.PublishedAt != nil {
		pubTime = *p.PublishedAt
	}
	authorName := strings.TrimSpace(p.AuthorName)
	if authorName == "" {
		authorName = strings.TrimSpace(site.Author)
	}
	if authorName == "" {
		authorName = site.Title
	}

	schemaType := "BlogPosting"
	ogType := "article"
	if isPage {
		schemaType = "WebPage"
		ogType = "website"
	}
	ld := map[string]any{
		"@context":      "https://schema.org",
		"@type":         schemaType,
		"headline":      p.Title,
		"description":   desc,
		"datePublished": pubTime.UTC().Format(time.RFC3339),
		"dateModified":  p.UpdatedAt.UTC().Format(time.RFC3339),
		"author": map[string]any{
			"@type": "Person",
			"name":  authorName,
		},
	}
	if canonical != "" {
		ld["mainEntityOfPage"] = canonical
	}
	if coverURL != "" {
		ld["image"] = coverURL
	}

	var body strings.Builder
	body.WriteString(`<article class="seo-ssr" style="max-width:860px;margin:0 auto;padding:24px">`)
	fmt.Fprintf(&body, `<header><h1>%s</h1><time datetime="%s">%s</time></header>`,
		html.EscapeString(p.Title),
		html.EscapeString(pubTime.UTC().Format(time.RFC3339)),
		html.EscapeString(pubTime.Format("2006-01-02")))
	if p.HasPassword {
		body.WriteString(`<p>该文章已设置访问密码，请输入密码后查看。</p>`)
	} else {
		body.WriteString(`<div class="prose">`)
		body.WriteString(p.ContentHTML)
		body.WriteString(`</div>`)
	}
	body.WriteString(`<nav><a href="/">返回首页</a> · <a href="/archives">文章归档</a></nav></article>`)

	headExtra := buildSEOHead(pageTitle, desc, canonical, ogType, coverURL, ld)
	doc := injectSEOIntoIndex(idx, pageTitle, headExtra, body.String())
	if r.Method == http.MethodHead {
		writeSEOHTML(w, http.StatusOK, "")
		return
	}
	writeSEOHTML(w, http.StatusOK, doc)
}
