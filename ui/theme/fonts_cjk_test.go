package theme

import "testing"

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
