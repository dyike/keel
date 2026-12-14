package theme

import (
	"sync"

	"github.com/dyike/keel/gio/font"
)

// fallbackFaces include Android CJK faces and the Go fonts used when the
// system has none of the families in Face or MonoFace.
// Desktop platforms with guaranteed system sans/mono families (macOS, Windows)
// keep only Go Regular as a final safety net to save ~646 KB per binary;
// other targets (Linux, WASM, mobile) keep the 5-face subset.
var fallbackFaces = sync.OnceValue(func() []font.FontFace {
	faces := append(platformFaces(), bundledGoFonts()...)
	return faces[:len(faces):len(faces)]
})

// DefaultFontFaces returns a copy of the default face list. The immutable font
// tables are shared; callers can create independent shapers without reloading
// platform collections. Do not modify the underlying Font returned by Face().
func DefaultFontFaces() []font.FontFace {
	return append([]font.FontFace(nil), fallbackFaces()...)
}
