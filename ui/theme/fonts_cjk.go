package theme

import (
	"bytes"
	"strings"

	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/font/opentype"
	gotext "github.com/dyike/keel/typesetting/font"
	ot "github.com/dyike/keel/typesetting/font/opentype"
)

// pickPreferredCJKIndex selects a single Pan-CJK proportional face from a
// multi-face TTC collection such as Android's NotoSansCJK-Regular.ttc (which
// packs 10 regional/mono variants sharing the same ~65K CJK glyph set).
// Loading one face instead of all 10 cuts ~90% of CJK font heap on Android
// while preserving full SC/TC/JP/KR Unicode coverage.
func pickPreferredCJKIndex(families []string) int {
	if len(families) == 0 {
		return -1
	}
	for i, fam := range families {
		lower := strings.ToLower(strings.TrimSpace(fam))
		if strings.Contains(lower, "mono") {
			continue
		}
		if strings.Contains(lower, "cjk sc") || strings.HasSuffix(lower, " sc") {
			return i
		}
	}
	for i, fam := range families {
		if !strings.Contains(strings.ToLower(fam), "mono") {
			return i
		}
	}
	return 0
}

func loadSinglePlatformCJKFace(data []byte, path string) []font.FontFace {
	lds, err := ot.NewLoaders(fontBytes{bytes.NewReader(data), data})
	if err != nil || len(lds) == 0 {
		return nil
	}
	descs := make([]font.Font, len(lds))
	families := make([]string, len(lds))
	valid := make([]bool, len(lds))
	for i, ld := range lds {
		desc, err := gotext.Describe(ld, nil)
		if err != nil {
			continue
		}
		f := opentype.DescriptionToFont(desc)
		descs[i] = f
		families[i] = string(f.Typeface)
		valid[i] = true
	}
	idx := pickPreferredCJKIndex(families)
	if idx < 0 || !valid[idx] {
		for i, ok := range valid {
			if ok {
				idx = i
				break
			}
		}
	}
	if idx < 0 || !valid[idx] {
		return nil
	}
	return []font.FontFace{{
		Font: descs[idx],
		Face: &parsedFace{loader: lds[idx], data: data, path: path, index: idx},
	}}
}
