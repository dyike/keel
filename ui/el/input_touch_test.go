package el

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
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/internal/loop"
	"github.com/dyike/keel/ui/locale"
)

type touchTestHarness struct {
	router input.Router
	ops    op.Ops
	root   *RootWidget
	now    time.Time
}

func newTouchTestHarness(v View) *touchTestHarness {
	h := &touchTestHarness{
		root: Root(v),
		now:  time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC),
	}
	h.frame()
	return h
}

func (h *touchTestHarness) frame() {
	h.ops.Reset()
	gtx := layout.Context{
		Ops:         &h.ops,
		Now:         h.now,
		Source:      h.router.Source(),
		Constraints: layout.Constraints{Max: image.Pt(400, 300)},
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	loop.Lock()
	loop.Drain()
	h.root.Layout(gtx)
	loop.Unlock()
	h.router.Frame(&h.ops)
}

func (h *touchTestHarness) advance(d time.Duration) {
	h.now = h.now.Add(d)
	h.frame()
}

func (h *touchTestHarness) findSemantic(label string) (image.Rectangle, bool) {
	nodes := h.router.AppendSemantics(nil)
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

func (h *touchTestHarness) clickRect(r image.Rectangle) {
	pt := f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	h.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 9, Position: pt},
		pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 9, Position: pt},
	)
	h.frame()
	h.frame()
}

func TestInputTouchLongPressPasteAndSelectAll(t *testing.T) {
	locale.Apply(locale.Chinese())
	val := ""
	pasted := ""
	h := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().Pt(80).Px(16).Child(
			Input().ID("box").Bind(&val).H(Dp(44)).
				PasteReader(func(done func(core.ClipboardData, error)) {
					done(core.ClipboardData{Text: "hello world"}, nil)
				}).
				OnPaste(func(d core.ClipboardData) bool {
					pasted = d.Text
					return false
				}),
		)
	}))

	pt := f32.Pt(60, 102)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: pt})
	h.frame()
	h.advance(inputTouchHoldDelay + 20*time.Millisecond)
	if !h.root.hasTouchOverlay() || !h.root.touchOverlay.hasMag {
		t.Fatal("expected magnifier bubble during stationary touch hold")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 1, Position: pt})
	h.frame()
	h.frame()

	pasteRect, ok := h.findSemantic(locale.Current().Paste)
	if !ok {
		t.Fatalf("expected floating %q button after stationary touch hold", locale.Current().Paste)
	}
	h.clickRect(pasteRect)
	h.frame()
	if pasted != "hello world" || val != "hello world" {
		t.Fatalf("paste failed: pasted=%q val=%q", pasted, val)
	}

	// Hold again on populated input: Select All reveals Copy and Cut.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: pt})
	h.frame()
	h.advance(inputTouchHoldDelay + 20*time.Millisecond)
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: pt})
	h.frame()
	h.frame()

	selAllRect, ok := h.findSemantic(locale.Current().SelectAll)
	if !ok {
		t.Fatalf("expected %q button on populated input", locale.Current().SelectAll)
	}
	h.clickRect(selAllRect)
	h.frame()

	copyRect, ok := h.findSemantic(locale.Current().Copy)
	if !ok {
		t.Fatalf("expected %q button after Select All", locale.Current().Copy)
	}
	if _, ok := h.findSemantic(locale.Current().Cut); !ok {
		t.Fatalf("expected %q button after Select All", locale.Current().Cut)
	}
	h.clickRect(copyRect)
	_, copied, ok := h.router.WriteClipboard()
	if !ok || string(copied) != "hello world" {
		t.Fatalf("Copy did not write clipboard immediately: ok=%v data=%q", ok, string(copied))
	}
	if h.root.touchOverlay != nil && h.root.touchOverlay.hasPill {
		t.Fatal("expected pill to close after Copy")
	}
}

func TestInputTouchCaretScrub(t *testing.T) {
	val := "abcdefghij"
	h := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().Pt(80).Px(16).Child(
			Input().ID("scrub").Bind(&val).H(Dp(44)),
		)
	}))

	var st *elemState
	for _, s := range h.root.store.states {
		if s.id == "scrub" {
			st = s
			break
		}
	}
	if st == nil || st.editor == nil {
		t.Fatal("expected input editor state")
	}

	startPt := f32.Pt(110, 102)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 3, Position: startPt})
	h.frame()
	h.advance(inputTouchHoldDelay + 20*time.Millisecond)
	_, before := st.editor.Selection()

	// Scrub left across the text.
	dragPt := f32.Pt(32, 102)
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 3, Position: dragPt})
	h.frame()
	if !h.root.hasTouchOverlay() || !h.root.touchOverlay.hasMag {
		t.Fatal("expected magnifier bubble while scrubbing caret")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 3, Position: dragPt})
	h.frame()

	start, end := st.editor.Selection()
	if start != end || start >= before {
		t.Fatalf("expected caret to scrub left from %d, got selection [%d,%d]", before, start, end)
	}
	if h.root.touchOverlay != nil && h.root.touchOverlay.hasPill {
		t.Fatal("scrubbing release must not open the copy/paste menu")
	}
}

func TestInputTouchLongPressSurvivesKeyboardResizeAndCancelsOnScroll(t *testing.T) {
	locale.Apply(locale.Chinese())

	// 1. Bottom-anchored input shifting upward when the soft keyboard shrinks the viewport
	// must keep the pending long-press alive and open the floating Paste pill.
	val := ""
	height := 500
	var router input.Router
	var ops op.Ops
	root := Root(ViewFunc(func(*Context) Element {
		return Div().WFull().HFull().Child(
			Div().Grow(),
			Div().Px(16).Pb(12).Child(
				Input().ID("bottom-box").Name("底部输入").Bind(&val).H(Dp(44)).
					PasteReader(func(done func(core.ClipboardData, error)) {
						done(core.ClipboardData{Text: "pasted"}, nil)
					}),
			),
		)
	}))
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	frame := func(h int) {
		height = h
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Now:         now,
			Source:      router.Source(),
			Constraints: layout.Exact(image.Pt(400, height)),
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

	frame(500)
	boxRect, ok := findSemantic("底部输入")
	if !ok {
		t.Fatal("missing bottom input")
	}
	pt := f32.Pt(float32(boxRect.Min.X+boxRect.Max.X)/2, float32(boxRect.Min.Y+boxRect.Max.Y)/2)
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: pt})
	for _, h := range []int{500, 420, 340, 280} {
		now = now.Add(50 * time.Millisecond)
		frame(h)
	}
	now = now.Add(inputTouchHoldDelay)
	frame(280)
	if !root.hasTouchOverlay() || !root.touchOverlay.hasMag {
		t.Fatal("expected long-press hold to survive keyboard viewport shrink")
	}
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 1, Position: pt})
	frame(280)
	frame(280)
	pasteRect, ok := findSemantic(locale.Current().Paste)
	if !ok {
		t.Fatalf("expected floating %q button after long-press across keyboard resize", locale.Current().Paste)
	}
	c := f32.Pt(float32(pasteRect.Min.X+pasteRect.Max.X)/2, float32(pasteRect.Min.Y+pasteRect.Max.Y)/2)
	router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: c},
		pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: c},
	)
	frame(280)
	frame(280)
	frame(280)
	if val != "pasted" {
		t.Fatalf("val = %q, want %q", val, "pasted")
	}

	// 2. An input inside a scroll container that actually scrolls must still cancel hold.
	scrollVal := ""
	hScroll := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().ID("form-sc").ScrollY().H(Dp(140)).Child(
			Div().Pt(20).Px(16).Child(
				Input().ID("scrolled-box").Bind(&scrollVal).H(Dp(44)),
				Div().H(Dp(400)),
			),
		)
	}))
	scrollPt := f32.Pt(80, 42)
	hScroll.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 5, Position: scrollPt})
	hScroll.frame()
	for i := 1; i <= 6; i++ {
		hScroll.now = hScroll.now.Add(100 * time.Millisecond)
		hScroll.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 5, Position: f32.Pt(80, 42-float32(i*4))})
		hScroll.frame()
	}
	hScroll.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 5, Position: f32.Pt(80, 18)})
	hScroll.frame()
	if hScroll.root.hasTouchOverlay() {
		t.Fatal("scrolling an enclosing container must cancel pending input long-press")
	}
}

func TestInputTouchCancelMatchesPointer(t *testing.T) {
	cases := []struct {
		name     string
		activeID pointer.ID
		ev       pointer.Event
		want     bool
	}{
		{
			name:     "global synthetic cancel cancels non-zero pointer",
			activeID: 5,
			ev:       pointer.Event{Kind: pointer.Cancel},
			want:     true,
		},
		{
			name:     "matching touch pointer cancels",
			activeID: 5,
			ev:       pointer.Event{Kind: pointer.Cancel, Source: pointer.Touch, PointerID: 5},
			want:     true,
		},
		{
			name:     "unrelated non-zero touch pointer ignored",
			activeID: 5,
			ev:       pointer.Event{Kind: pointer.Cancel, Source: pointer.Touch, PointerID: 9},
			want:     false,
		},
		{
			name:     "explicit touch pointer 0 does not cancel pointer 5",
			activeID: 5,
			ev:       pointer.Event{Kind: pointer.Cancel, Source: pointer.Touch, PointerID: 0},
			want:     false,
		},
		{
			name:     "unrelated non-zero mouse cancel ignored",
			activeID: 5,
			ev:       pointer.Event{Kind: pointer.Cancel, Source: pointer.Mouse, PointerID: 9},
			want:     false,
		},
		{
			name:     "active Android finger 0 ignores pointer 1 cancel",
			activeID: 0,
			ev:       pointer.Event{Kind: pointer.Cancel, Source: pointer.Touch, PointerID: 1},
			want:     false,
		},
		{
			name:     "active Android finger 0 cancels on touch pointer 0 cancel",
			activeID: 0,
			ev:       pointer.Event{Kind: pointer.Cancel, Source: pointer.Touch, PointerID: 0},
			want:     true,
		},
		{
			name:     "active Android finger 0 cancels on global synthetic cancel",
			activeID: 0,
			ev:       pointer.Event{Kind: pointer.Cancel},
			want:     true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cancelMatchesPointer(tc.ev, tc.activeID); got != tc.want {
				t.Fatalf("cancelMatchesPointer(%+v, %d) = %v, want %v", tc.ev, tc.activeID, got, tc.want)
			}
		})
	}
}

func TestInputTouchCancelAndSourceFiltering(t *testing.T) {
	val := "hello world"
	h := newTouchTestHarness(ViewFunc(func(*Context) Element {
		return Div().Pt(80).Px(16).Child(
			Input().ID("cancel-box").Bind(&val).H(Dp(44)),
		)
	}))

	pt := f32.Pt(60, 102)

	// 1. Active touch pointer 0 (Android first finger) must ignore Mouse Move
	// and Mouse Release with PointerID 0 so it still reaches long-press hold.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 0, Position: pt})
	h.frame()
	h.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: 0, Position: f32.Pt(120, 102)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 0, Position: f32.Pt(120, 102)},
	)
	h.frame()
	h.advance(inputTouchHoldDelay + 20*time.Millisecond)
	if !h.root.hasTouchOverlay() || !h.root.touchOverlay.hasMag {
		t.Fatal("touch pointer 0 hold should survive mouse events on pointer 0")
	}

	// 2. Global pointer.Cancel clears active hold/magnifier and prevents
	// subsequent Release from opening the floating menu.
	h.router.Queue(pointer.Event{Kind: pointer.Cancel})
	h.frame()
	if h.root.hasTouchOverlay() {
		t.Fatal("pointer.Cancel did not clear active magnifier")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 0, Position: pt})
	h.frame()
	if h.root.hasTouchOverlay() {
		t.Fatal("cancelled hold must not open touch menu on Release")
	}

	// 3. Global pointer.Cancel during pending hold aborts delayed activation.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 7, Position: pt})
	h.frame()
	h.router.Queue(pointer.Event{Kind: pointer.Cancel})
	h.frame()
	h.advance(inputTouchHoldDelay + 20*time.Millisecond)
	if h.root.hasTouchOverlay() {
		t.Fatal("global synthetic pointer.Cancel must cancel pending hold")
	}
}
