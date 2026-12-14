package common

import (
	"testing"

	"github.com/dyike/keel/ui/core"
)

func TestCommonLanguagesHighlight(t *testing.T) {
	h := Chroma{}
	samples := []struct {
		lang string
		code string
	}{
		{"go", "package main\nfunc main() {}"},
		{"bash", "echo \"hello\" | grep h"},
		{"c", "int main(void) { return 0; }"},
		{"css", "body { color: #fff; }"},
		{"diff", "--- a\n+++ b\n+added\n-removed"},
		{"html", "<div class=\"a\">hi<script>let x = 1;</script></div>"},
		{"js", "const x = 42;"},
		{"json", `{"key": true, "n": 1}`},
		{"text", "plain text"},
		{"python", "def f(x):\n    return x + 1"},
		{"rust", "fn main() { let x = 1; }"},
		{"sql", "SELECT id FROM users WHERE active = 1;"},
		{"toml", "[pkg]\nname = \"keel\""},
		{"ts", "const x: number = 1;"},
		{"xml", "<root id=\"1\"/>"},
		{"yaml", "name: keel\nversion: 1"},
	}
	for _, tc := range samples {
		if got := h.Language(tc.lang); got == "" {
			t.Errorf("Language(%q) returned empty", tc.lang)
		}
		toks, ok := h.Highlight(tc.code, core.HighlightOptions{Language: tc.lang})
		if !ok || len(toks) == 0 {
			t.Errorf("Highlight(%q) failed: ok=%v len=%d", tc.lang, ok, len(toks))
		}
	}
}
