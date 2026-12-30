package theme

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func TestPickPreferredCJKIndex(t *testing.T) {
	androidTTC := []string{
		"Noto Sans CJK JP",
		"Noto Sans CJK KR",
		"Noto Sans CJK SC",
		"Noto Sans CJK TC",
		"Noto Sans CJK HK",
		"Noto Sans Mono CJK JP",
		"Noto Sans Mono CJK KR",
		"Noto Sans Mono CJK SC",
		"Noto Sans Mono CJK TC",
		"Noto Sans Mono CJK HK",
	}
	if got := pickPreferredCJKIndex(androidTTC); got != 2 {
		t.Fatalf("pickPreferredCJKIndex(androidTTC) = %d (%q), want 2 (Noto Sans CJK SC)", got, androidTTC[got])
	}
	if got := pickPreferredCJKIndex([]string{"Noto Sans Mono CJK SC", "Noto Sans SC"}); got != 1 {
		t.Fatalf("should prefer proportional SC over mono, got %d", got)
	}
	if got := pickPreferredCJKIndex([]string{"Noto Sans CJK JP", "Noto Sans CJK TC"}); got != 0 {
		t.Fatalf("fallback should pick first non-mono face, got %d", got)
	}
	if got := pickPreferredCJKIndex(nil); got != -1 {
		t.Fatalf("empty input should return -1, got %d", got)
	}
}

func TestLoadSinglePlatformCJKFaceLoadsRealFont(t *testing.T) {
	faces := loadSinglePlatformCJKFace(goregular.TTF, "goregular.ttf")
	if len(faces) != 1 {
		t.Fatalf("loadSinglePlatformCJKFace returned %d faces, want 1", len(faces))
	}
	if faces[0].Font.Typeface == "" {
		t.Fatalf("expected non-empty typeface, got %+v", faces[0].Font)
	}
	if faces[0].Face.Face() == nil {
		t.Fatalf("expected lazy Face() to parse successfully")
	}
}
