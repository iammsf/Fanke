package app

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	snippetHTMLTagRe   = regexp.MustCompile(`<[^>]+>`)
	snippetFenceRe     = regexp.MustCompile("(?m)^\\s*```[^\\n]*$")
	snippetImgRe       = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	snippetLinkRe      = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	snippetHeadingRe   = regexp.MustCompile(`(?m)^\s*#{1,6}\s+`)
	snippetQuoteRe     = regexp.MustCompile(`(?m)^\s*>\s?`)
	snippetListRe      = regexp.MustCompile(`(?m)^\s*(?:[-*+]|\d+\.)\s+`)
	snippetInlineFmtRe = regexp.MustCompile("[*_~`]+")
	snippetSpaceRe     = regexp.MustCompile(`\s+`)
)

func splitSearchTerms(q string) []string {
	fields := strings.Fields(q)
	if len(fields) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		low := strings.ToLower(f)
		if _, ok := seen[low]; ok {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, f)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func cleanTextForSnippet(raw string, stripOverseas bool) string {
	if raw == "" {
		return ""
	}
	s := processICPOverseasContent(raw, stripOverseas)
	s = snippetFenceRe.ReplaceAllString(s, " ")
	s = snippetImgRe.ReplaceAllString(s, " $1 ")
	s = snippetLinkRe.ReplaceAllString(s, " $1 ")
	s = snippetHTMLTagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = snippetHeadingRe.ReplaceAllString(s, "")
	s = snippetQuoteRe.ReplaceAllString(s, "")
	s = snippetListRe.ReplaceAllString(s, "")
	s = snippetInlineFmtRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(snippetSpaceRe.ReplaceAllString(s, " "))
	return s
}

func firstMatchByteIndex(lowerText string, terms []string) int {
	best := -1
	for _, t := range terms {
		idx := strings.Index(lowerText, strings.ToLower(t))
		if idx >= 0 && (best < 0 || idx < best) {
			best = idx
		}
	}
	return best
}

func sliceRuneWindow(s string, matchByteIdx int, before, after int) string {
	runes := []rune(s)
	matchRune := utf8.RuneCountInString(s[:matchByteIdx])
	start := matchRune - before
	if start < 0 {
		start = 0
	}
	end := matchRune + after
	if end > len(runes) {
		end = len(runes)
	}
	out := strings.TrimSpace(string(runes[start:end]))
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}

func truncateSnippetRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

// extractSearchSnippet 为搜索结果生成纯文本上下文片段：
// 1) 密码保护文章绝不从正文提取片段；
// 2) 境内受限访客先剥离 <icp-overseas> 再匹配与截取；
// 3) 优先返回命中关键词的摘要或正文段落窗口。
func extractSearchSnippet(summary, contentHTML string, terms []string, stripOverseas, locked bool) string {
	if locked || len(terms) == 0 {
		return ""
	}
	cleanSummary := cleanTextForSnippet(summary, stripOverseas)
	if cleanSummary != "" {
		if idx := firstMatchByteIndex(strings.ToLower(cleanSummary), terms); idx >= 0 {
			if utf8.RuneCountInString(cleanSummary) <= 130 {
				return cleanSummary
			}
			return sliceRuneWindow(cleanSummary, idx, 42, 72)
		}
	}
	cleanBody := cleanTextForSnippet(contentHTML, stripOverseas)
	if cleanBody != "" {
		if idx := firstMatchByteIndex(strings.ToLower(cleanBody), terms); idx >= 0 {
			return sliceRuneWindow(cleanBody, idx, 42, 72)
		}
	}
	if cleanSummary != "" {
		return truncateSnippetRunes(cleanSummary, 130)
	}
	return truncateSnippetRunes(cleanBody, 110)
}
