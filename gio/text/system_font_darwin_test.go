//go:build darwin

package text

import (
	"testing"

	"github.com/dyike/keel/gio/font"
	"golang.org/x/image/math/fixed"
)

func TestAppleSystemUIFallback(t *testing.T) {
	sh := NewShaper(WithPlatformFonts())
	for _, sample := range []string{"A", "中"} {
		var regular uintptr
		for _, weight := range []font.Weight{font.Normal, font.Bold} {
			sh.LayoutString(Parameters{Font: font.Font{Typeface: "system-ui", Weight: weight}, PxPerEm: fixed.I(17), MaxWidth: 160}, sample)
			g, ok := sh.NextGlyph()
			if !ok || g.Advance <= 0 {
				t.Fatalf("missing %q (%v)", sample, weight)
			}
			native, _, gid, ok := sh.GlyphNativeFont(g.ID)
			if !ok || native == 0 || gid == 0 {
				t.Fatalf("no native glyph for %q (%v)", sample, weight)
			}
			path := ct.fontCreatePath(native, gid, 0)
			if path == 0 {
				t.Fatalf("no outline for %q (%v)", sample, weight)
			}
			ct.pathRelease(path)
			if weight == font.Normal {
				regular = native
			} else if ct.equal(regular, native) {
				t.Fatalf("bold %q reused regular face", sample)
			}
		}
	}
}
