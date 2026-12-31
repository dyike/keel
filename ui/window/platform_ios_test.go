package window

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestSystemSymbolIOS(t *testing.T) {
	if objc.GetClass("UIImageSymbolConfiguration") == 0 {
		t.Skip("SF Symbols unavailable")
	}
	for i := range 300 {
		runtime.Gosched()
		img, ok := SystemSymbol("number", 24+i%3)
		if !ok || img == nil || img.Bounds().Empty() || img.Bounds().Dx() != img.Bounds().Dy() {
			t.Fatalf("iteration %d: expected a square number symbol", i)
		}
		if img, ok := SystemSymbol("keel.nonexistent.symbol", 24); ok || img != nil {
			t.Fatalf("iteration %d: unexpected image for missing symbol", i)
		}
	}
}
