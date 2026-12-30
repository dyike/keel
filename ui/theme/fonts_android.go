package theme

import "github.com/dyike/keel/gio/font"

// Gio scans system fonts through os.UserCacheDir, which has no usable default
// in Android apps. Load a single Pan-CJK proportional face (preferring
// Noto Sans CJK SC) from the platform TTC collection instead of all 10
// regional/mono variants, avoiding ~90% redundant CJK table parsing in Go heap.
func platformFaces() []font.FontFace {
	for _, path := range []string{
		"/system/fonts/NotoSansCJK-Regular.ttc",
		"/system/fonts/NotoSansSC-Regular.otf",
	} {
		data, err := mapFile(path)
		if err != nil {
			continue
		}
		if faces := loadSinglePlatformCJKFace(data, path); len(faces) > 0 {
			return faces
		}
	}
	return nil // Apps can supply OEM-specific or bundled fonts with LoadFonts.
}
