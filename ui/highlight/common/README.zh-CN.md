# ui/highlight/common

[English](README.md) | 简体中文

轻量级常用语言代码高亮模块，支持 16 种高频语言，无需链接 Chroma 全量 200+ 语言词法表（可节省约 3–4 MB 包体）：

```go
import _ "github.com/dyike/keel/ui/highlight/common"
```

支持 Go、Go 文本模板、Bash/Shell、C、CSS、Diff、HTML、JavaScript、JSON、纯文本、Python、Rust、SQL、TOML、TypeScript、XML 与 YAML。未收录的语言回退为无色纯文本，全部 Chroma 配色方案仍可用。

仅需 Go 高亮时可使用 `ui/highlight/golang`；需要全量语言时改用 `ui/highlight`。内嵌词法定义改编自 Chroma v2.27.0（MIT [许可](LICENSE)）。依赖：Chroma、`ui/core`、`ui/internal/codehighlight`。
