package theme

import (
	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/text"
	gotext "github.com/dyike/keel/typesetting/font"
)

// tabBlankCmap maps horizontal tab ('\t') to a whitespace glyph in the same
// face so shapers never fall back to a missing-glyph box while preserving
// single-rune caret, selection and copy offsets.
type tabBlankCmap struct {
	gotext.Cmap
	blank gotext.GID
}

func (c tabBlankCmap) Lookup(r rune) (gotext.GID, bool) {
	if r == '\t' {
		return c.blank, true
	}
	return c.Cmap.Lookup(r)
}

type tabAwareFace struct{ source font.Face }

func (f tabAwareFace) Face() *gotext.Face {
	face := f.source.Face()
	// Share immutable glyph tables while keeping the tab mapping local to
	// each Face instance so shared theme fonts are never mutated.
	copyFont := *face.Font
	for _, blank := range []rune{'\u2003', '\u3000', ' '} {
		if gid, ok := face.NominalGlyph(blank); ok {
			copyFont.Cmap = tabBlankCmap{face.Font.Cmap, gid}
			break
		}
	}
	return gotext.NewFace(&copyFont)
}

// TabAwareFaces returns a shallow copy of faces whose Face implementations
// map horizontal tabs ('\t') to whitespace without mutating the underlying
// shared font tables.
func TabAwareFaces(faces []font.FontFace) []font.FontFace {
	wrapped := append([]font.FontFace(nil), faces...)
	for i := range wrapped {
		wrapped[i].Face = tabAwareFace{wrapped[i].Face}
	}
	return wrapped
}

// NewTabAwareShaper constructs a text.Shaper whose faces render horizontal
// tabs ('\t') as blank advance width instead of missing-glyph tofu boxes.
func NewTabAwareShaper(faces []font.FontFace, options ...text.ShaperOption) *text.Shaper {
	return text.NewShaper(append(options, text.WithCollection(TabAwareFaces(faces)))...)
}
