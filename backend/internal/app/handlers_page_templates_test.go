package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeCustomTemplateReqSanitizesPageAndBlock(t *testing.T) {
	pageTpl, err := normalizeCustomTemplateReq(createCustomTemplateReq{
		Name:        "我的活动页模板",
		Description: "用于活动",
		Scope:       "page",
		Doc: json.RawMessage(`{
			"version": 1,
			"blocks": [
				{"id": "b1", "type": "paragraph", "data": {"html": "<p onclick=\"bad()\">安全文本</p><script>evil()</script>"}},
				{"id": "b2", "type": "button", "data": {"items": [{"text": "点我", "href": "javascript:alert(1)"}]}}
			]
		}`),
	})
	if err != nil {
		t.Fatalf("unexpected page template error: %v", err)
	}
	if !strings.HasPrefix(pageTpl.ID, "tpl-") || pageTpl.Scope != "page" {
		t.Fatalf("unexpected template metadata: %+v", pageTpl)
	}
	docStr := string(pageTpl.Doc)
	if strings.Contains(docStr, "<script") || strings.Contains(docStr, "onclick=") || strings.Contains(docStr, "javascript:") {
		t.Fatalf("unsafe payload remained in page template: %s", docStr)
	}

	blockTpl, err := normalizeCustomTemplateReq(createCustomTemplateReq{
		Name:  "双栏卡片模块",
		Scope: "block",
		Block: json.RawMessage(`{
			"id": "cols1",
			"type": "columns",
			"data": {"columns": 2},
			"slots": [
				[{"id": "p1", "type": "paragraph", "data": {"html": "<p>左列</p><script>x()</script>"}}],
				[{"id": "l1", "type": "link", "data": {"items": [{"label": "跳", "href": "javascript:x()"}]}}]
			]
		}`),
	})
	if err != nil {
		t.Fatalf("unexpected block template error: %v", err)
	}
	blkStr := string(blockTpl.Block)
	if strings.Contains(blkStr, "<script") || strings.Contains(blkStr, "javascript:") || !strings.Contains(blkStr, "左列") {
		t.Fatalf("block template sanitization failed: %s", blkStr)
	}
}

func TestNormalizeCustomTemplateReqValidation(t *testing.T) {
	if _, err := normalizeCustomTemplateReq(createCustomTemplateReq{Name: "  ", Scope: "page", Doc: json.RawMessage(`{"blocks":[]}`)}); err == nil {
		t.Fatal("expected empty name error")
	}
	if _, err := normalizeCustomTemplateReq(createCustomTemplateReq{Name: "坏类型", Scope: "widget", Doc: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("expected invalid scope error")
	}
	if _, err := normalizeCustomTemplateReq(createCustomTemplateReq{Name: "空块", Scope: "block"}); err == nil {
		t.Fatal("expected empty block error")
	}
}
