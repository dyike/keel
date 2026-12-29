package el

import (
	"strings"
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

func TestTextSelectableTouchDragHandlesAfterRelease(t *testing.T) {
	locale.Apply(locale.Chinese())
	h := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().Pt(80).Px(16).Child(
			Text("Hello Keel touch selection").ID("seltext").Selectable(),
		)
	}))

	var st *elemState
	for _, s := range h.root.store.states {
		if s.id == "seltext" {
			st = s
			break
		}
	}
	if st == nil {
		t.Fatal("expected elemState")
	}

	// Long-press on "Keel", then release finger so both teardrop handles sit idle.
	pt := f32.Pt(62, 88)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: pt})
	h.frame()
	h.advance(textTouchHoldDelay + 20*time.Millisecond)
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 1, Position: pt})
	h.frame()
	h.frame()

	if st.textTouch == nil || !st.textTouch.active || st.textTouch.drag != 0 {
		t.Fatalf("expected active idle touch selection, got %+v", st.textTouch)
	}
	if !h.root.touchOverlay.hasHandles {
		t.Fatal("expected root teardrop handles registered after release")
	}
	lo, hi := st.textTouch.normalized()

	// Wait, then grab the right teardrop handle bulb and drag it right.
	h.advance(200 * time.Millisecond)
	endH := h.root.touchOverlay.handles.End
	endBulb := TouchHandleCenter(endH.X, endH.YBot, 8.5, false)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: endBulb})
	h.frame()
	h.frame()
	if !st.textTouch.active || st.textTouch.drag != 2 {
		t.Fatalf("touching end handle cleared or missed drag: active=%v drag=%d", st.textTouch.active, st.textTouch.drag)
	}
	if !h.root.touchOverlay.hasMag {
		t.Fatal("expected zoomed magnifier while dragging end handle")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 2, Position: f32.Pt(endBulb.X+80, endBulb.Y)})
	h.frame()
	h.frame()
	_, hiAfter := st.textTouch.normalized()
	if hiAfter <= hi {
		t.Fatalf("dragging end handle right did not expand selection: hi %d -> %d (text=%q)", hi, hiAfter, st.textTouch.selectedText())
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: f32.Pt(endBulb.X+80, endBulb.Y)})
	h.frame()
	h.frame()
	if !st.textTouch.active {
		t.Fatal("selection cleared on end handle release")
	}
	if _, ok := h.findSemantic(locale.Current().Copy); !ok {
		t.Fatalf("expected %q pill after handle release", locale.Current().Copy)
	}

	// Grab the left teardrop handle bulb and drag it left.
	startH := h.root.touchOverlay.handles.Start
	startBulb := TouchHandleCenter(startH.X, startH.YBot, 8.5, true)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 3, Position: startBulb})
	h.frame()
	h.frame()
	if !st.textTouch.active || st.textTouch.drag != 1 {
		t.Fatalf("touching start handle missed drag: active=%v drag=%d", st.textTouch.active, st.textTouch.drag)
	}
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 3, Position: f32.Pt(16, startBulb.Y)})
	h.frame()
	h.frame()
	loAfter, _ := st.textTouch.normalized()
	if loAfter >= lo {
		t.Fatalf("dragging start handle left did not expand selection: lo %d -> %d (text=%q)", lo, loAfter, st.textTouch.selectedText())
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 3, Position: f32.Pt(16, startBulb.Y)})
	h.frame()
	h.frame()

	// Tap empty space outside handles and pill clears selection.
	h.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 4, Position: f32.Pt(350, 260)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 4, Position: f32.Pt(350, 260)},
	)
	h.frame()
	h.frame()
	if st.textTouch.active {
		t.Fatalf("expected tap outside to clear selection, still have %q", st.textTouch.selectedText())
	}
}

func TestTouchPreviewSanitizesControlChars(t *testing.T) {
	rs := []rune("第一行\r\n第二行\t中文选择测试")
	before, after := TouchPreviewWindow(rs, 6, 10)
	if strings.ContainsAny(before+after, "\r\n\t↵…") {
		t.Fatalf("TouchPreviewWindow left control or fallback glyph: before=%q after=%q", before, after)
	}
	sb, sa, selB, selA := touchSelectionWindow(rs, 10, 8, 12, 14)
	if strings.ContainsAny(sb+sa, "\r\n\t↵…") {
		t.Fatalf("touchSelectionWindow left control or fallback glyph: before=%q after=%q", sb, sa)
	}
	if selB != 2 || selA != 2 {
		t.Fatalf("expected selBefore=2 selAfter=2, got %d %d", selB, selA)
	}
}

func TestTextSelectableTouchCancelAndScrollDoNotTrigger(t *testing.T) {
	// 1. Gio emits pointer.Cancel with Source==0 and PointerID==0 when a scroll
	// container grabs a touch. Advancing past the hold delay must NOT trigger
	// delayed selection after the touch was cancelled.
	h := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().Pt(80).Px(16).Child(
			Text("Hello Keel touch selection").ID("seltext").Selectable(),
		)
	}))
	var st *elemState
	for _, s := range h.root.store.states {
		if s.id == "seltext" {
			st = s
			break
		}
	}
	if st == nil {
		t.Fatal("expected elemState")
	}

	pt := f32.Pt(40, 88)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 5, Position: pt})
	h.frame()
	h.router.Queue(pointer.Event{Kind: pointer.Cancel})
	h.frame()
	h.advance(textTouchHoldDelay + 100*time.Millisecond)
	if st.textTouch != nil && st.textTouch.active {
		t.Fatalf("pointer.Cancel still triggered delayed touch selection: %q", st.textTouch.selectedText())
	}

	// 2. Slowly scrolling a container that moves the text with the finger must
	// not trigger long-press selection even when held longer than hold delay.
	scrollH := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().ID("sc").ScrollY().H(Dp(120)).Child(
			Div().Py(20).Px(16).Gap(16).Child(
				Text("Scrollable selectable text line one").ID("scsel").Selectable(),
				Div().H(Dp(400)),
			),
		)
	}))
	var scSt *elemState
	for _, s := range scrollH.root.store.states {
		if s.id == "scsel" {
			scSt = s
			break
		}
	}
	if scSt == nil {
		t.Fatal("expected scsel elemState")
	}
	scrollH.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 6, Position: f32.Pt(40, 28)})
	scrollH.frame()
	for i := 1; i <= 6; i++ {
		scrollH.now = scrollH.now.Add(100 * time.Millisecond)
		scrollH.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 6, Position: f32.Pt(40, 28-float32(i*4))})
		scrollH.frame()
	}
	scrollH.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 6, Position: f32.Pt(40, 4)})
	scrollH.frame()
	if scSt.textTouch != nil && scSt.textTouch.active {
		t.Fatalf("slow scroll accidentally triggered touch selection: %q", scSt.textTouch.selectedText())
	}
}
