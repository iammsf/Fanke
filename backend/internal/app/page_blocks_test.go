package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizePageBlocksCleansHTMLAndURLs(t *testing.T) {
	raw := json.RawMessage(`{
		"version": 1,
		"theme": {"maxWidth": "1120px", "bgColor": "#faf7f2"},
		"blocks": [
			{
				"id": "b1",
				"type": "hero",
				"data": {
					"title": "标题",
					"bgImage": "/api/v1/uploads/1.jpg",
					"ctaHref": "javascript:alert(1)",
					"secondaryHref": "https://chan.cpmember.cn/shop"
				}
			},
			{
				"id": "b2",
				"type": "paragraph",
				"style": {
					"fontSize": 20,
					"fontWeight": "600",
					"lineHeight": 1.8,
					"paddingTop": 32,
					"borderWidth": 2,
					"borderStyle": "solid",
					"borderColor": "#c89d54",
					"borderRadius": 12,
					"bgImage": "javascript:evil()",
					"shadow": "md",
					"opacity": 95
				},
				"data": {
					"html": "<p onclick=\"alert(1)\">正文段落</p><script>window.__xss=1</script>"
				}
			},
			{
				"id": "b3",
				"type": "button",
				"data": {
					"items": [
						{"text": "立即加入", "href": "/shop", "bgColor": "#c89d54", "textColor": "#111111"},
						{"text": "非法按钮", "href": "javascript:alert(2)", "bgColor": "expression(1)"}
					]
				}
			},
			{
				"id": "b4",
				"type": "columns",
				"data": {
					"columns": 2,
					"items": [
						{"title": "左栏", "html": "<p>左栏文本</p><script>bad()</script>", "image": "/media/images/a.jpg", "ctaHref": "https://chan.cpmember.cn", "bgColor": "#ffffff"}
					]
				}
			},
			{
				"id": "b5",
				"type": "video",
				"data": {"src": "/media/videos/intro.mp4", "poster": "javascript:bad()"}
			},
			{
				"id": "b6",
				"type": "link",
				"data": {"items": [{"label": "首页", "href": "/home"}]}
			}
		]
	}`)
	cleaned, err := sanitizePageBlocks(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := string(cleaned)
	if strings.Contains(strings.ToLower(text), "<script") || strings.Contains(strings.ToLower(text), "onclick=") || strings.Contains(strings.ToLower(text), "expression(") {
		t.Fatalf("unsafe html/css remained in page blocks: %s", text)
	}
	if strings.Contains(strings.ToLower(text), "javascript:") {
		t.Fatalf("javascript url was not stripped: %s", text)
	}
	for _, want := range []string{`/api/v1/uploads/1.jpg`, `"fontSize":20`, `"paddingTop":32`, `"borderRadius":12`, `"borderStyle":"solid"`, `左栏文本`, `/media/videos/intro.mp4`, `/home`} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %s in cleaned blocks: %s", want, text)
		}
	}
}

func TestSanitizePageBlocksRejectsUnknownBlockType(t *testing.T) {
	raw := json.RawMessage(`{"version":1,"blocks":[{"id":"x","type":"elementor_script","data":{}}]}`)
	if _, err := sanitizePageBlocks(raw); err == nil {
		t.Fatal("expected unknown block type error")
	}
}

func TestSanitizePageBlocksNestedContainerAndDepthLimit(t *testing.T) {
	nested := json.RawMessage(`{
		"version": 1,
		"blocks": [
			{
				"id": "c1",
				"type": "container",
				"data": {"direction": "column"},
				"children": [
					{
						"id": "cols1",
						"type": "columns",
						"data": {"columns": 2},
						"slots": [
							[{"id": "p1", "type": "paragraph", "data": {"html": "<p>列内段落</p><script>evil()</script>"}}],
							[{"id": "btn1", "type": "button", "data": {"items": [{"text": "点我", "href": "javascript:bad()"}]}}]
						]
					}
				]
			}
		]
	}`)
	cleaned, err := sanitizePageBlocks(nested)
	if err != nil {
		t.Fatalf("unexpected error on nested container/columns: %v", err)
	}
	txt := string(cleaned)
	if strings.Contains(txt, "<script") || strings.Contains(txt, "javascript:") {
		t.Fatalf("nested child sanitization failed: %s", txt)
	}
	if !strings.Contains(txt, "列内段落") {
		t.Fatalf("expected nested paragraph text in output: %s", txt)
	}

	// Depth 5 (> maxTreeDepth=4) must fail
	tooDeep := json.RawMessage(`{
		"version": 1,
		"blocks": [{
			"id": "d1", "type": "container", "data": {}, "children": [{
				"id": "d2", "type": "container", "data": {}, "children": [{
					"id": "d3", "type": "container", "data": {}, "children": [{
						"id": "d4", "type": "container", "data": {}, "children": [{
							"id": "d5", "type": "paragraph", "data": {"html": "<p>5</p>"}
						}]
					}]
				}]
			}]
		}]
	}`)
	if _, err := sanitizePageBlocks(tooDeep); err == nil {
		t.Fatal("expected max depth error")
	}
}

func TestExtractEditorMetaDefaultsAndReadsBuilder(t *testing.T) {
	mode, blocks := extractEditorMeta(nil)
	if mode != "richtext" || blocks != nil {
		t.Fatalf("unexpected defaults: mode=%s blocks=%s", mode, string(blocks))
	}
	meta := []byte(`{"editor_mode":"builder","page_blocks":{"version":1,"blocks":[]}}`)
	mode, blocks = extractEditorMeta(meta)
	if mode != "builder" || !strings.Contains(string(blocks), `"blocks":[]`) {
		t.Fatalf("unexpected parsed meta: mode=%s blocks=%s", mode, string(blocks))
	}
}

func TestSanitizePluginNodeBlock(t *testing.T) {
	raw := []byte(`{
		"version": 1,
		"blocks": [
			{
				"id": "pn-1",
				"type": "plugin_node",
				"data": {
					"tag": "fanke-img",
					"attrs": {
						"src": "/uploads/demo.jpg",
						"des_pos": "bottom",
						"onclick": "alert(1)",
						"style": "color:red",
						"srcdoc": "<script>1</script>",
						"href": "javascript:alert(2)"
					},
					"caption": "测试图注"
				}
			},
			{
				"id": "pn-bad",
				"type": "plugin_node",
				"data": {
					"tag": "script",
					"attrs": {"src": "/evil.js"},
					"caption": "bad"
				}
			}
		]
	}`)
	cleaned, err := sanitizePageBlocks(raw)
	if err != nil {
		t.Fatalf("sanitize failed: %v", err)
	}
	s := string(cleaned)
	if !strings.Contains(s, `"tag":"fanke-img"`) || !strings.Contains(s, `"des_pos":"bottom"`) || !strings.Contains(s, `"caption":"测试图注"`) {
		t.Fatalf("expected valid plugin_node fields preserved, got: %s", s)
	}
	for _, forbidden := range []string{"onclick", "color:red", "srcdoc", "javascript:", "pn-bad", `"tag":"script"`} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("forbidden content %q leaked in output: %s", forbidden, s)
		}
	}
}
