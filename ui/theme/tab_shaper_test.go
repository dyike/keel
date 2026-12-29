package theme

import (
	"testing"

	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/font/opentype"
	"github.com/dyike/keel/gio/text"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/math/fixed"
)

func TestNewTabAwareShaperRendersBlankTabWithoutMutatingSource(t *testing.T) {
	faces, err := opentype.ParseCollectionShared(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	original := faces[0].Face.Face().Font
	origGlyph, origFound := original.Cmap.Lookup('\t')

	sh := NewTabAwareShaper(faces, text.NoSystemFonts())
	for _, value := range []string{"a\tb", "\t", "\t\tx", "x\t"} {
		sh.LayoutString(text.Parameters{
			Font:     font.Font{Typeface: "Go"},
			PxPerEm:  fixed.I(16),
			MaxWidth: 1000,
		}, value)
		for _, r := range value {
			g, ok := sh.NextGlyph()
			if r == '\t' && (!ok || g.Runes != 1 || g.Advance <= 0 || !g.Bounds.Empty()) {
				t.Errorf("%q tab glyph = %+v, ok=%v; want positive advance with empty bounds", value, g, ok)
			}
		}
	}

	if afterGlyph, afterFound := original.Cmap.Lookup('\t'); afterGlyph != origGlyph || afterFound != origFound {
		t.Fatal("NewTabAwareShaper mutated shared source font Cmap")
	}

	wrapped := TabAwareFaces(faces)
	a, b := wrapped[0].Face.Face(), wrapped[0].Face.Face()
	if a == b || a.Font == b.Font || a.Font == original {
		t.Fatal("TabAwareFaces returned shared mutable Face state")
	}
}
