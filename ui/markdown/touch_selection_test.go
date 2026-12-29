package markdown

import (
	"image"
	"testing"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/input"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/layout"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/internal/loop"
	"github.com/dyike/keel/ui/locale"
)

func TestMarkdownTouchLongPressAndCopy(t *testing.T) {
	locale.Apply(locale.Chinese())
	doc := New("Hello **Keel** markdown selection")
	root := el.Root(el.ViewFunc(func(cx *el.Context) el.Element {
		return el.Div().Pt(80).Px(16).Child(doc.Render(cx))
	}))

	var router input.Router
	var ops op.Ops
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now,
			Source:      router.Source(),
			Constraints: layout.Constraints{Max: image.Pt(400, 300)},
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		}
		loop.Lock()
		loop.Drain()
		root.Layout(gtx)
		loop.Unlock()
		router.Frame(&ops)
	}
	findSemantic := func(label string) (image.Rectangle, bool) {
		nodes := router.AppendSemantics(nil)
		var walk func(n input.SemanticNode) (image.Rectangle, bool)
		walk = func(n input.SemanticNode) (image.Rectangle, bool) {
			if n.Desc.Label == label {
				return n.Desc.Bounds, true
			}
			for _, c := range n.Children {
				if r, ok := walk(c); ok {
					return r, true
				}
			}
			return image.Rectangle{}, false
		}
		for _, n := range nodes {
			if r, ok := walk(n); ok {
				return r, true
			}
		}
		return image.Rectangle{}, false
	}

	frame()

	// Quick touch vertical swipe must not select text.
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(40, 88)})
	frame()
	router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(40, 140)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 1, Position: f32.Pt(40, 140)},
	)
	frame()
	if doc.selection.selectedText() != "" {
		t.Fatalf("quick touch swipe selected %q", doc.selection.selectedText())
	}

	// Stationary touch hold activates touch selection and floats Copy / Select All pill.
	pt := f32.Pt(40, 88)
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: pt})
	frame()
	now = now.Add(mdTouchHoldDelay + 20*time.Millisecond)
	frame()
	if doc.selection.touch == nil || !doc.selection.touch.active {
		t.Fatal("expected markdown touch selection after long-press")
	}
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: pt})
	frame()
	frame()

	if got := doc.selection.selectedText(); got == "" {
		t.Fatal("expected non-empty selection after long-press")
	}
	selAllRect, ok := findSemantic(locale.Current().SelectAll)
	if !ok {
		t.Fatalf("expected floating %q button", locale.Current().SelectAll)
	}
	click := func(r image.Rectangle) {
		c := f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
		router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 8, Position: c},
			pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 8, Position: c},
		)
		frame()
		frame()
	}
	click(selAllRect)
	if got := doc.selection.selectedText(); got != "Hello Keel markdown selection" {
		t.Fatalf("Select All selected %q, want full markdown text", got)
	}
	copyRect, ok := findSemantic(locale.Current().Copy)
	if !ok {
		t.Fatalf("expected floating %q button", locale.Current().Copy)
	}
	click(copyRect)
	if doc.selection.selectedText() != "" {
		t.Fatalf("expected Copy to clear selection, still have %q", doc.selection.selectedText())
	}
}

func TestMarkdownTouchDragHandlesAfterRelease(t *testing.T) {
	locale.Apply(locale.Chinese())
	doc := New("Hello **Keel** markdown selection")
	root := el.Root(el.ViewFunc(func(cx *el.Context) el.Element {
		return el.Div().Pt(80).Px(16).Child(doc.Render(cx))
	}))

	var router input.Router
	var ops op.Ops
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now,
			Source:      router.Source(),
			Constraints: layout.Constraints{Max: image.Pt(400, 300)},
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		}
		loop.Lock()
		loop.Drain()
		root.Layout(gtx)
		loop.Unlock()
		router.Frame(&ops)
	}
	findSemantic := func(label string) (image.Rectangle, bool) {
		nodes := router.AppendSemantics(nil)
		var walk func(n input.SemanticNode) (image.Rectangle, bool)
		walk = func(n input.SemanticNode) (image.Rectangle, bool) {
			if n.Desc.Label == label {
				return n.Desc.Bounds, true
			}
			for _, c := range n.Children {
				if r, ok := walk(c); ok {
					return r, true
				}
			}
			return image.Rectangle{}, false
		}
		for _, n := range nodes {
			if r, ok := walk(n); ok {
				return r, true
			}
		}
		return image.Rectangle{}, false
	}

	frame()

	// Long-press on "Keel", then release finger so both teardrop handles sit idle.
	pt := f32.Pt(62, 88)
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: pt})
	frame()
	now = now.Add(mdTouchHoldDelay + 20*time.Millisecond)
	frame()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 1, Position: pt})
	frame()
	frame()

	initial := doc.selection.selectedText()
	if initial == "" {
		t.Fatal("expected initial selection after long-press")
	}
	if doc.selection.touch == nil || !doc.selection.touch.active || doc.selection.touch.drag != 0 {
		t.Fatalf("expected active idle touch selection, got %+v", doc.selection.touch)
	}

	// Grab the right teardrop handle bulb after releasing and drag it right.
	now = now.Add(200 * time.Millisecond)
	frame()
	lo, hi := doc.selection.selRange()
	ex, _, eyBot, ok := doc.selection.caretPoint(hi)
	if !ok {
		t.Fatal("expected end caret point")
	}
	endBulb := el.TouchHandleCenter(float32(doc.selection.origin.X)+ex, float32(doc.selection.origin.Y)+eyBot, 8.5, false)
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: endBulb})
	frame()
	frame()
	if !doc.selection.touch.active || doc.selection.touch.drag != 2 {
		t.Fatalf("touching end handle cleared or missed drag: active=%v drag=%d", doc.selection.touch.active, doc.selection.touch.drag)
	}
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 2, Position: f32.Pt(endBulb.X+90, endBulb.Y)})
	frame()
	frame()
	_, hiAfter := doc.selection.selRange()
	if hiAfter <= hi {
		t.Fatalf("dragging end handle right did not expand selection: hi %d -> %d (text=%q)", hi, hiAfter, doc.selection.selectedText())
	}
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: f32.Pt(endBulb.X+90, endBulb.Y)})
	frame()
	frame()
	if !doc.selection.touch.active {
		t.Fatal("selection cleared on end handle release")
	}
	if _, ok := findSemantic(locale.Current().Copy); !ok {
		t.Fatalf("expected %q button after releasing end handle", locale.Current().Copy)
	}

	// Grab the left teardrop handle bulb and drag it left toward "Hello".
	sx, _, syBot, ok := doc.selection.caretPoint(lo)
	if !ok {
		t.Fatal("expected start caret point")
	}
	startBulb := el.TouchHandleCenter(float32(doc.selection.origin.X)+sx, float32(doc.selection.origin.Y)+syBot, 8.5, true)
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 3, Position: startBulb})
	frame()
	frame()
	if !doc.selection.touch.active || doc.selection.touch.drag != 1 {
		t.Fatalf("touching start handle missed drag: active=%v drag=%d", doc.selection.touch.active, doc.selection.touch.drag)
	}
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 3, Position: f32.Pt(16, startBulb.Y)})
	frame()
	frame()
	loAfter, _ := doc.selection.selRange()
	if loAfter >= lo {
		t.Fatalf("dragging start handle left did not expand selection: lo %d -> %d (text=%q)", lo, loAfter, doc.selection.selectedText())
	}
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 3, Position: f32.Pt(16, startBulb.Y)})
	frame()
	frame()

	// Tapping empty space outside handles and pill clears selection.
	router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 4, Position: f32.Pt(350, 260)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 4, Position: f32.Pt(350, 260)},
	)
	frame()
	frame()
	if doc.selection.selectedText() != "" {
		t.Fatalf("expected tap outside to clear selection, still have %q", doc.selection.selectedText())
	}
}

func TestMarkdownTouchCancelAndScrollDoNotTrigger(t *testing.T) {
	doc := New("Hello **Keel** markdown selection")
	root := el.Root(el.ViewFunc(func(cx *el.Context) el.Element {
		return el.Div().ID("mdsc").ScrollY().H(el.Dp(120)).Child(
			el.Div().Py(20).Px(16).Child(
				doc.Render(cx),
				el.Div().H(el.Dp(400)),
			),
		)
	}))

	var router input.Router
	var ops op.Ops
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now,
			Source:      router.Source(),
			Constraints: layout.Constraints{Max: image.Pt(400, 300)},
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		}
		loop.Lock()
		loop.Drain()
		root.Layout(gtx)
		loop.Unlock()
		router.Frame(&ops)
	}

	frame()

	// 1. pointer.Cancel with Source==0 and PointerID==0 must cancel pending hold.
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 5, Position: f32.Pt(40, 28)})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Cancel})
	frame()
	now = now.Add(mdTouchHoldDelay + 100*time.Millisecond)
	frame()
	if doc.selection.selectedText() != "" || (doc.selection.touch != nil && doc.selection.touch.active) {
		t.Fatalf("pointer.Cancel still triggered delayed markdown selection: %q", doc.selection.selectedText())
	}

	// 2. Slow vertical scroll longer than hold delay must not trigger selection.
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 6, Position: f32.Pt(40, 28)})
	frame()
	for i := 1; i <= 6; i++ {
		now = now.Add(100 * time.Millisecond)
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 6, Position: f32.Pt(40, 28-float32(i*4))})
		frame()
	}
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 6, Position: f32.Pt(40, 4)})
	frame()
	if doc.selection.selectedText() != "" || (doc.selection.touch != nil && doc.selection.touch.active) {
		t.Fatalf("slow scroll accidentally triggered markdown selection: %q", doc.selection.selectedText())
	}
}
