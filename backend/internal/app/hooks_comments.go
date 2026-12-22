package app

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"fanke/backend/internal/repo"
	"github.com/jackc/pgx/v5"
)

const (
	commentNotifierSlug      = "comment-notifier"
	commentNotifierTable     = "ext_data_comment_notifier"
	commentNotifierConfigKey = "config"
)

type commentNotifierConfig struct {
	SpamEnabled       bool     `json:"spam_enabled"`
	BlockedKeywords   []string `json:"blocked_keywords"`
	MaxLinks          int      `json:"max_links"`
	CooldownSeconds   int      `json:"cooldown_seconds"`
	SpamAction        string   `json:"spam_action"` // reject | pending
	NotifyEnabled     bool     `json:"notify_enabled"`
	NotifyOnPending   bool     `json:"notify_on_pending"`
	ReplyNotify       bool     `json:"reply_notify"`
	WebhookURL        string   `json:"webhook_url"`
	TelegramBotToken  string   `json:"telegram_bot_token"`
	TelegramChatID    string   `json:"telegram_chat_id"`
	FeishuWebhook     string   `json:"feishu_webhook"`
	BarkURL           string   `json:"bark_url"`
	SMTPHost          string   `json:"smtp_host"`
	SMTPPort          int      `json:"smtp_port"`
	SMTPUser          string   `json:"smtp_user"`
	SMTPPass          string   `json:"smtp_pass"`
	SMTPFrom          string   `json:"smtp_from"`
	SMTPTo            string   `json:"smtp_to"`
}

var (
	commentLinkRe       = regexp.MustCompile(`(?i)https?://`)
	commentCooldownMu   sync.Mutex
	commentCooldownSeen = map[string]time.Time{}
)

var notifierHTTPClient = &http.Client{
	Timeout: 8 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("重定向次数过多")
		}
		return validProbeURL(req.URL.String())
	},
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         safeProbeDial,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	},
}

func init() {
	RegisterHook(&Hook{
		Name:        "comment_notifier.manage",
		Description: "读写评论通知与反垃圾插件配置并查看投递状态",
		Public:      false,
		Fn:          hookCommentNotifierManage,
	})
	RegisterHook(&Hook{
		Name:        "comment_notifier.test",
		Description: "发送一条测试评论通知（校验 Webhook/Telegram/飞书/Bark/SMTP 配置）",
		Public:      false,
		Fn:          hookCommentNotifierTest,
	})
	RegisterLifecycleHandler(commentNotifierSlug, BeforeCommentCreate, handleBeforeCommentCreate)
	RegisterLifecycleHandler(commentNotifierSlug, AfterCommentCreated, handleAfterCommentCreated)
}

func defaultCommentNotifierConfig() commentNotifierConfig {
	return commentNotifierConfig{
		SpamEnabled:     true,
		BlockedKeywords: []string{},
		MaxLinks:        2,
		CooldownSeconds: 20,
		SpamAction:      "pending",
		NotifyEnabled:   true,
		NotifyOnPending: true,
		ReplyNotify:     false,
		SMTPPort:        465,
	}
}

func ensureCommentNotifierTable(ctx context.Context, a *App) error {
	_, err := a.DB.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+commentNotifierTable+` (
		id BIGSERIAL PRIMARY KEY,
		k TEXT NOT NULL UNIQUE,
		v JSONB NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	return err
}

func loadCommentNotifierConfig(ctx context.Context, a *App) (commentNotifierConfig, error) {
	cfg := defaultCommentNotifierConfig()
	if a == nil || a.DB == nil {
		return cfg, nil
	}
	if err := ensureCommentNotifierTable(ctx, a); err != nil {
		return cfg, err
	}
	var raw json.RawMessage
	err := a.DB.QueryRow(ctx, `SELECT v FROM `+commentNotifierTable+` WHERE k=$1`, commentNotifierConfigKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.SpamAction != "reject" && cfg.SpamAction != "pending" {
		cfg.SpamAction = "pending"
	}
	if cfg.SMTPPort <= 0 {
		cfg.SMTPPort = 465
	}
	return cfg, nil
}

func saveCommentNotifierConfig(ctx context.Context, a *App, cfg commentNotifierConfig) error {
	if err := ensureCommentNotifierTable(ctx, a); err != nil {
		return err
	}
	if cfg.SpamAction != "reject" && cfg.SpamAction != "pending" {
		cfg.SpamAction = "pending"
	}
	if cfg.MaxLinks < 0 {
		cfg.MaxLinks = 0
	}
	if cfg.CooldownSeconds < 0 {
		cfg.CooldownSeconds = 0
	}
	if cfg.SMTPPort <= 0 {
		cfg.SMTPPort = 465
	}
	cleanKW := make([]string, 0, len(cfg.BlockedKeywords))
	for _, kw := range cfg.BlockedKeywords {
		if t := strings.TrimSpace(kw); t != "" {
			cleanKW = append(cleanKW, t)
		}
	}
	cfg.BlockedKeywords = cleanKW
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `INSERT INTO `+commentNotifierTable+`(k,v,updated_at) VALUES($1,$2::jsonb,now())
		ON CONFLICT (k) DO UPDATE SET v=EXCLUDED.v, updated_at=now()`, commentNotifierConfigKey, string(raw))
	return err
}

func hookCommentNotifierManage(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	var req struct {
		Action string                 `json:"action"`
		Config *commentNotifierConfig `json:"config"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, errors.New("参数格式错误")
		}
	}
	switch strings.TrimSpace(req.Action) {
	case "", "get_config":
		cfg, err := loadCommentNotifierConfig(ctx, a)
		if err != nil {
			return nil, err
		}
		return map[string]any{"config": cfg}, nil
	case "save_config":
		if req.Config == nil {
			return nil, errors.New("config 不能为空")
		}
		for _, rawURL := range []string{req.Config.WebhookURL, req.Config.FeishuWebhook, req.Config.BarkURL} {
			if strings.TrimSpace(rawURL) != "" {
				if err := validProbeURL(strings.TrimSpace(rawURL)); err != nil {
					return nil, fmt.Errorf("通知 URL 非法: %w", err)
				}
			}
		}
		if err := saveCommentNotifierConfig(ctx, a, *req.Config); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "config": req.Config}, nil
	default:
		return nil, fmt.Errorf("未知操作: %s", req.Action)
	}
}

func hookCommentNotifierTest(ctx context.Context, a *App, _ *repo.Extension, payload json.RawMessage) (any, error) {
	cfg, err := loadCommentNotifierConfig(ctx, a)
	if err != nil {
		return nil, err
	}
	var req struct {
		Channel string `json:"channel"`
	}
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	msg := commentNoticeMessage{
		Event:       "test",
		PostTitle:   "测试文章：Fanke 评论通知通道验证",
		PostSlug:    "test-notification",
		AuthorName:  "Fanke 管理员",
		AuthorEmail: "test@example.com",
		Status:      "approved",
		ContentText: "这是一条来自「评论通知与反垃圾」插件的测试消息，用于验证通知通道是否畅通。",
		CreatedAt:   time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05"),
	}
	results := dispatchCommentNoticeChannels(ctx, a, cfg, msg, strings.TrimSpace(req.Channel))
	if len(results) == 0 {
		return nil, errors.New("未配置任何可用的通知渠道")
	}
	return map[string]any{"results": results}, nil
}

func checkCommentCooldown(ipHash string, cooldownSec int) bool {
	if cooldownSec <= 0 || ipHash == "" {
		return false
	}
	now := time.Now()
	commentCooldownMu.Lock()
	defer commentCooldownMu.Unlock()
	if len(commentCooldownSeen) > 4096 {
		for k, ts := range commentCooldownSeen {
			if now.Sub(ts) > 10*time.Minute {
				delete(commentCooldownSeen, k)
			}
		}
	}
	if last, ok := commentCooldownSeen[ipHash]; ok && now.Sub(last) < time.Duration(cooldownSec)*time.Second {
		return true
	}
	commentCooldownSeen[ipHash] = now
	return false
}

func handleBeforeCommentCreate(ctx context.Context, _ repo.Extension, data *LifecycleData) error {
	a := appFromLifecycleContext(ctx)
	if a == nil || data == nil || data.Comment == nil {
		return nil
	}
	cfg, err := loadCommentNotifierConfig(ctx, a)
	if err != nil {
		return nil
	}
	if !cfg.SpamEnabled {
		return nil
	}
	rawLower := strings.ToLower(data.CommentRawText + "\n" + data.Comment.AuthorName)
	reason := ""
	for _, kw := range cfg.BlockedKeywords {
		if kw == "" {
			continue
		}
		if strings.Contains(rawLower, strings.ToLower(kw)) {
			reason = "评论包含受限关键词"
			break
		}
	}
	if reason == "" && cfg.MaxLinks >= 0 {
		links := commentLinkRe.FindAllString(data.CommentRawText, -1)
		if len(links) > cfg.MaxLinks {
			reason = fmt.Sprintf("评论包含过多外链（上限 %d 个）", cfg.MaxLinks)
		}
	}
	if reason == "" && checkCommentCooldown(data.CommentIPHash, cfg.CooldownSeconds) {
		reason = fmt.Sprintf("发言过于频繁，请 %d 秒后再试", cfg.CooldownSeconds)
	}
	if reason != "" {
		if cfg.SpamAction == "reject" {
			return errors.New(reason)
		}
		data.Comment.Status = "pending"
	}
	return nil
}

func handleAfterCommentCreated(ctx context.Context, _ repo.Extension, data *LifecycleData) error {
	a := appFromLifecycleContext(ctx)
	if a == nil || data == nil || data.Comment == nil {
		return nil
	}
	cfg, err := loadCommentNotifierConfig(ctx, a)
	if err != nil {
		return err
	}
	c := data.Comment
	if !cfg.NotifyEnabled && !cfg.ReplyNotify {
		return nil
	}
	if c.Status == "pending" && !cfg.NotifyOnPending {
		return nil
	}
	postTitle, postSlug := "", ""
	if data.CommentPost != nil {
		postTitle = data.CommentPost.Title
		postSlug = data.CommentPost.Slug
	}
	msg := commentNoticeMessage{
		Event:       "comment.created",
		PostTitle:   postTitle,
		PostSlug:    postSlug,
		AuthorName:  c.AuthorName,
		AuthorEmail: c.AuthorEmail,
		Status:      c.Status,
		ContentText: strings.TrimSpace(data.CommentRawText),
		CreatedAt:   time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05"),
	}
	if cfg.NotifyEnabled {
		results := dispatchCommentNoticeChannels(ctx, a, cfg, msg, "")
		for ch, res := range results {
			if !strings.HasPrefix(res, "ok") {
				log.Printf("comment-notifier channel %s failed: %s", ch, res)
			}
		}
	}
	// 访客回复通知：仅当评论为 approved、存在父评论、父评论留有合法邮箱且不同于当前评论者时发送。
	if cfg.ReplyNotify && c.Status == "approved" && (c.ReplyToID != nil || c.ParentID != nil) && cfg.SMTPHost != "" && cfg.SMTPTo != "" {
		notifyTargetID := c.ParentID
		if c.ReplyToID != nil {
			notifyTargetID = c.ReplyToID
		}
		parent, err := a.DB.CommentByID(ctx, *notifyTargetID)
		if err == nil && parent != nil && parent.AuthorEmail != "" && !strings.EqualFold(parent.AuthorEmail, c.AuthorEmail) {
			if _, perr := mail.ParseAddress(parent.AuthorEmail); perr == nil {
				siteURL := ""
				if a.Cfg != nil {
					siteURL = strings.TrimRight(a.Cfg.SiteURL, "/")
				}
				postLink := siteURL + "/posts/" + url.PathEscape(postSlug)
				subject := fmt.Sprintf("你在《%s》的评论收到了新回复", postTitle)
				body := fmt.Sprintf("你好 %s：\n\n%s 回复了你在《%s》下的评论：\n\n%s\n\n查看详情：%s\n",
					parent.AuthorName, c.AuthorName, postTitle, msg.ContentText, postLink)
				if serr := sendSMTPMail(cfg, parent.AuthorEmail, subject, body); serr != nil {
					log.Printf("comment-notifier reply mail failed: %v", serr)
				}
			}
		}
	}
	return nil
}

type commentNoticeMessage struct {
	Event       string `json:"event"`
	PostTitle   string `json:"post_title"`
	PostSlug    string `json:"post_slug"`
	AuthorName  string `json:"author_name"`
	AuthorEmail string `json:"author_email,omitempty"`
	Status      string `json:"status"`
	ContentText string `json:"content"`
	CreatedAt   string `json:"created_at"`
}

func formatNoticeSummary(a *App, m commentNoticeMessage) string {
	link := "/posts/" + url.PathEscape(m.PostSlug)
	if a != nil && a.Cfg != nil && strings.TrimSpace(a.Cfg.SiteURL) != "" {
		link = strings.TrimRight(a.Cfg.SiteURL, "/") + link
	}
	statusText := "已通过"
	if m.Status == "pending" {
		statusText = "待审核"
	}
	return fmt.Sprintf("【新评论 · %s】\n文章：%s\n访客：%s\n时间：%s\n内容：%s\n链接：%s",
		statusText, m.PostTitle, m.AuthorName, m.CreatedAt, m.ContentText, link)
}

func dispatchCommentNoticeChannels(ctx context.Context, a *App, cfg commentNotifierConfig, msg commentNoticeMessage, only string) map[string]string {
	res := map[string]string{}
	text := formatNoticeSummary(a, msg)
	want := func(name string) bool { return only == "" || only == name }

	if want("webhook") && strings.TrimSpace(cfg.WebhookURL) != "" {
		if err := postJSONNotice(ctx, strings.TrimSpace(cfg.WebhookURL), map[string]any{
			"event":   msg.Event,
			"message": text,
			"comment": msg,
		}); err != nil {
			res["webhook"] = "error: " + err.Error()
		} else {
			res["webhook"] = "ok"
		}
	}
	if want("feishu") && strings.TrimSpace(cfg.FeishuWebhook) != "" {
		if err := postJSONNotice(ctx, strings.TrimSpace(cfg.FeishuWebhook), map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": text},
		}); err != nil {
			res["feishu"] = "error: " + err.Error()
		} else {
			res["feishu"] = "ok"
		}
	}
	if want("telegram") && strings.TrimSpace(cfg.TelegramBotToken) != "" && strings.TrimSpace(cfg.TelegramChatID) != "" {
		tgURL := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", strings.TrimSpace(cfg.TelegramBotToken))
		if err := postJSONNotice(ctx, tgURL, map[string]any{
			"chat_id": strings.TrimSpace(cfg.TelegramChatID),
			"text":    text,
		}); err != nil {
			res["telegram"] = "error: " + err.Error()
		} else {
			res["telegram"] = "ok"
		}
	}
	if want("bark") && strings.TrimSpace(cfg.BarkURL) != "" {
		barkBase := strings.TrimRight(strings.TrimSpace(cfg.BarkURL), "/")
		if err := postJSONNotice(ctx, barkBase, map[string]any{
			"title": "新评论：" + msg.PostTitle,
			"body":  msg.AuthorName + "：" + msg.ContentText,
		}); err != nil {
			res["bark"] = "error: " + err.Error()
		} else {
			res["bark"] = "ok"
		}
	}
	if want("smtp") && strings.TrimSpace(cfg.SMTPHost) != "" && strings.TrimSpace(cfg.SMTPTo) != "" {
		subj := fmt.Sprintf("[Fanke] 新评论：%s", msg.PostTitle)
		if err := sendSMTPMail(cfg, strings.TrimSpace(cfg.SMTPTo), subj, text); err != nil {
			res["smtp"] = "error: " + err.Error()
		} else {
			res["smtp"] = "ok"
		}
	}
	return res
}

func postJSONNotice(ctx context.Context, target string, body any) error {
	if err := validProbeURL(target); err != nil {
		return err
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := notifierHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func sendSMTPMail(cfg commentNotifierConfig, to, subject, body string) error {
	from := strings.TrimSpace(cfg.SMTPFrom)
	if from == "" {
		from = strings.TrimSpace(cfg.SMTPUser)
	}
	if from == "" {
		return errors.New("SMTP 发件人为空")
	}
	if strings.ContainsAny(from, "\r\n") || strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") {
		return errors.New("邮件头部包含非法换行符")
	}
	host := strings.TrimSpace(cfg.SMTPHost)
	addr := net.JoinHostPort(host, strconv.Itoa(cfg.SMTPPort))
	var auth smtp.Auth
	if cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", cfg.SMTPUser, cfg.SMTPPass, host)
	}
	encodedSubj := mime.QEncoding.Encode("UTF-8", subject)
	msg := strings.Join([]string{
		"From: " + from,
		"To: " + to,
		"Subject: " + encodedSubj,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		html.UnescapeString(body),
	}, "\r\n")

	if cfg.SMTPPort == 465 {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 8 * time.Second}, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return err
		}
		defer conn.Close()
		cl, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer cl.Close()
		if auth != nil {
			if err := cl.Auth(auth); err != nil {
				return err
			}
		}
		if err := cl.Mail(from); err != nil {
			return err
		}
		if err := cl.Rcpt(to); err != nil {
			return err
		}
		wc, err := cl.Data()
		if err != nil {
			return err
		}
		if _, err := wc.Write([]byte(msg)); err != nil {
			_ = wc.Close()
			return err
		}
		if err := wc.Close(); err != nil {
			return err
		}
		return cl.Quit()
	}
	return smtp.SendMail(addr, auth, from, []string{to}, []byte(msg))
}
