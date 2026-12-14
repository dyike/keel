//go:build !((darwin && !ios) || windows) || embedgofonts

package theme

import (
	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/font/gofont"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
)

// Gio's gofont.Collection has 14 faces (medium, small caps and more) and
// adds about 2 MB to every binary; the shaper synthesizes the rest.
func bundledGoFonts() []font.FontFace {
	faces := append([]font.FontFace(nil), gofont.Regular()...)
	// Compiled in, so their bytes never change: parse them in place.
	parsed, err := parseFaces(func(font.Font) bool { return true }, [][]byte{gobold.TTF, goitalic.TTF, gomono.TTF, gomonobold.TTF})
	if err != nil {
		panic(err) // the fonts are compiled in
	}
	return append(faces, parsed...)
}
