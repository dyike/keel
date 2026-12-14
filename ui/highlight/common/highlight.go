// Package common installs syntax highlighting for 16 common programming,
// markup, config and shell languages without linking Chroma's full 200+
// language registry (saving ~3-4 MB).
// Import ui/highlight instead when arbitrary languages are required.
package common

import (
	"embed"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/internal/codehighlight"
)

//go:embed embedded/*.xml
var embedded embed.FS

// Chroma highlights common languages (Go, Bash, C, CSS, Diff, HTML,
// JavaScript, JSON, Plaintext, Python, Rust, SQL, TOML, TypeScript, XML, YAML).
// Its zero value is ready to use.
type Chroma struct{}

var xmlFiles = []string{
	"embedded/bash.xml",
	"embedded/c.xml",
	"embedded/css.xml",
	"embedded/diff.xml",
	"embedded/html.xml",
	"embedded/javascript.xml",
	"embedded/json.xml",
	"embedded/plaintext.xml",
	"embedded/python.xml",
	"embedded/rust.xml",
	"embedded/sql.xml",
	"embedded/toml.xml",
	"embedded/typescript.xml",
	"embedded/xml.xml",
	"embedded/yaml.xml",
}

var selected = sync.OnceValue(func() codehighlight.Highlighter {
	r := chroma.NewLexerRegistry()
	goTemplate := r.Register(chroma.MustNewXMLLexer(
		embedded,
		"embedded/go_template.xml",
	).SetConfig(&chroma.Config{
		Name:    "Go Text Template",
		Aliases: []string{"go-text-template"},
	}))
	r.Register(chroma.MustNewLexer(
		&chroma.Config{
			Name:      "Go",
			Aliases:   []string{"go", "golang"},
			Filenames: []string{"*.go"},
			MimeTypes: []string{"text/x-gosrc"},
		},
		func() chroma.Rules { return goRules(goTemplate) },
	).SetAnalyser(func(text string) float32 {
		if strings.Contains(text, "fmt.") && strings.Contains(text, "package ") {
			return 0.5
		}
		if strings.Contains(text, "package ") {
			return 0.1
		}
		return 0.0
	}))
	for _, f := range xmlFiles {
		r.Register(chroma.MustNewXMLLexer(embedded, f))
	}
	return codehighlight.Highlighter{Get: r.Get, Analyse: r.Analyse}
})

func (Chroma) Language(name string) string { return selected().Language(name) }
func (Chroma) Highlight(code string, o core.HighlightOptions) ([]core.CodeToken, bool) {
	return selected().Highlight(code, o)
}
