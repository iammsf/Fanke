# code-highlighter（代码高亮展示 · Enlighter 风格）

类似 WordPress **EnlighterJS** 的 Fanke 官方代码高亮展示插件。

## 核心特性
- **9 套内置配色方案**：`auto`（跟随主题自动切亮/暗）、`enlighter`、`beyond`、`github-light`、`github-dark`、`dracula`、`monokai`、`one-dark`、`tokyo-night`。
- **接管默认代码块**：开启 `replace_pre` 后自动接管文章中的 `<pre><code>`，同时也支持显式 `<fanke-code>` 标签。
- **实用阅读工具栏**：行号、重点行高亮（`highlight="2,5-7"`）、文件名/标题栏、自动换行切换、纯文本（Raw）视图切换、一键复制。
- **编辑器智能辅助**：在富文本编辑器与 Vue 可视化搭建器中内置 **自动检测语言** 与 **按语言规则格式化代码** 能力。
- **无损回落**：通过 `info.json` 的 `fallback` 声明 `<fanke-code>` 回落模板，插件禁用时自动降级为标准 `<pre><code>`。

## 标签示例
```html
<fanke-code lang="go" title="main.go" theme="tokyo-night" highlight="2,4-6" linenumbers="true">
package main

import "fmt"

func main() {
    fmt.Println("Hello Fanke!")
}
</fanke-code>
```
