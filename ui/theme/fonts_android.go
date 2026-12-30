package theme

import (
	"bytes"

	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/font/opentype"
	gotext "github.com/dyike/keel/typesetting/font"
	ot "github.com/dyike/keel/typesetting/font/opentype"
)

// Gio scans system fonts through os.UserCacheDir, which has no usable default
// in Android apps. Register the platform's CJK collection lazily so Chinese
// text works before the first window without eagerly parsing all 10 CJK TTC
// faces (JP/KR/SC/TC/HK proportional + mono) into Go heap at startup.
func platformFaces() []font.FontFace {
	for _, path := range []string{
		"/system/fonts/NotoSansCJK-Regular.ttc",
		"/system/fonts/NotoSansSC-Regular.otf",
	} {
		data, err := mapFile(path)
		if err != nil {
			continue
		}
		lds, err := ot.NewLoaders(fontBytes{bytes.NewReader(data), data})
		if err != nil {
			continue
		}
		faces := make([]font.FontFace, 0, len(lds))
		for index, ld := range lds {
			desc, err := gotext.Describe(ld, nil)
			if err != nil {
				continue
			}
			f := opentype.DescriptionToFont(desc)
			faces = append(faces, font.FontFace{
				Font: f,
				Face: &parsedFace{loader: ld, data: data, path: path, index: index},
			})
		}
		if len(faces) > 0 {
			return faces
		}
	}
	return nil // Apps can supply OEM-specific or bundled fonts with LoadFonts.
}
