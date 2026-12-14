//go:build ((darwin && !ios) || windows) && !embedgofonts

package theme

import (
	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/font/gofont"
)

func bundledGoFonts() []font.FontFace {
	return gofont.Regular()
}
