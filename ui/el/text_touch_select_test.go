package el

import (
	"testing"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/ui/locale"
)

func TestTextSelectableTouchLongPressAndCopy(t *testing.T) {
	locale.Apply(locale.Chinese())
	h := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().Pt(80).Px(16).Child(
			Text("Hello Keel touch selection").ID("seltext").Selectable(),
		)
	}))

	// Quick vertical swipe must not trigger touch selection.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(40, 88)})
	h.frame()
	h.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(40, 128)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(40, 128)},
	)
	h.frame()
	var st *elemState
	for _, s := range h.root.store.states {
		if s.id == "seltext" {
			st = s
			break
		}
	}
	if st == nil || st.textTouch == nil {
		t.Fatal("expected text touch state")
	}
	if st.textTouch.active {
		t.Fatal("quick vertical swipe unexpectedly activated touch selection")
	}

	// Stationary long-press selects a word and reveals Copy / Select All pill.
	pt := f32.Pt(40, 88)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: pt})
	h.frame()
	h.advance(textTouchHoldDelay + 20*time.Millisecond)
	if !st.textTouch.active {
		t.Fatal("expected touch selection to activate after long-press")
	}
	if !h.root.hasTouchOverlay() || !h.root.touchOverlay.hasMag {
		t.Fatal("expected magnifier during long-press sweep")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: pt})
	h.frame()
	h.frame()

	if got := st.textTouch.selectedText(); got == "" {
		t.Fatal("expected non-empty word selection after touch long-press")
	}
	selAllRect, ok := h.findSemantic(locale.Current().SelectAll)
	if !ok {
		t.Fatalf("expected floating %q button", locale.Current().SelectAll)
	}
	h.clickRect(selAllRect)
	h.frame()
	if got := st.textTouch.selectedText(); got != "Hello Keel touch selection" {
		t.Fatalf("Select All selected %q, want full text", got)
	}

	copyRect, ok := h.findSemantic(locale.Current().Copy)
	if !ok {
		t.Fatalf("expected floating %q button", locale.Current().Copy)
	}
	h.clickRect(copyRect)
	h.frame()
	if st.textTouch.active {
		t.Fatal("expected Copy to clear touch selection")
	}
}
