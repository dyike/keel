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
