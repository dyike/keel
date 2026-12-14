# ui/highlight/common

English | [简体中文](README.zh-CN.md)

Lightweight syntax highlighting for 16 common languages without linking Chroma's full 200+ language registry:

```go
import _ "github.com/dyike/keel/ui/highlight/common"
```

Supports Go, Go text templates, Bash/Shell, C, CSS, Diff, HTML, JavaScript, JSON, Plaintext, Python, Rust, SQL, TOML, TypeScript, XML and YAML. Unknown languages fall back to uncolored text. All Chroma styles remain available.

Use `ui/highlight/golang` for Go-only apps, or `ui/highlight` when arbitrary languages are required. The embedded lexer definitions are adapted from Chroma v2.27.0 under its MIT [license](LICENSE). Dependencies: Chroma, `ui/core`, `ui/internal/codehighlight`.
