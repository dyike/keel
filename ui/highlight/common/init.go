//go:build !keel_lazy_highlight

package common

import "github.com/dyike/keel/ui/core"

func init() {
	core.SetHighlighter(Chroma{})
}
