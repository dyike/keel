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
	h.frame()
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
