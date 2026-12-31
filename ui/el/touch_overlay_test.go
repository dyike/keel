package el

import (
	"image"
	"testing"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/input"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/ui/core"
)

func TestTouchOverlayFiltersPointerSource(t *testing.T) {
	var focusTag uint8
	var handleStarts, handleDrags, handleEnds int
	var pillClicks int

	anchor := image.Rect(140, 120, 220, 160)
	startH := TouchHandle{X: 110, YTop: 120, YBot: 144}
	endH := TouchHandle{X: 250, YTop: 120, YBot: 144}

	h := newTouchTestHarness(ViewFunc(func(cx *Context) Element {
		return Div().WFull().HFull().Child(Widget(core.Func(func(gtx core.C) core.D {
			event.Op(gtx.Ops, &focusTag)
			for {
				if _, ok := gtx.Event(key.FocusFilter{Target: &focusTag}); !ok {
					break
				}
			}
			cx.ShowTouchHandles(TouchHandles{
				Start: startH,
				End:   endH,
				OnStart: func(bool, image.Point) {
					handleStarts++
				},
				OnDrag: func(bool, image.Point) {
					handleDrags++
				},
				OnEnd: func() {
					handleEnds++
				},
			}, &focusTag)
			cx.root.touchHost().setTouchPill(anchor, []TouchMenuItem{
				{
					Label:  "Copy",
					Accent: true,
					OnClick: func() {
						pillClicks++
					},
				},
			}, &focusTag, true, nil)
			return core.D{Size: gtx.Constraints.Max}
		})))
	}))

	// Clear any initial TextInputState from frame 0.
	_ = h.router.TextInputState()

	// 1. Mouse press/drag/release on both teardrop handles must be ignored.
	startBulb := TouchHandleCenter(startH.X, startH.YBot, 8.5, true)
	endBulb := TouchHandleCenter(endH.X, endH.YBot, 8.5, false)
	for _, bulb := range []f32.Point{startBulb, endBulb} {
		h.router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 0, Position: bulb},
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 0, Position: f32.Pt(bulb.X+20, bulb.Y)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 0, Position: f32.Pt(bulb.X+20, bulb.Y)},
		)
		h.frame()
		h.frame()
	}
	if handleStarts != 0 || handleDrags != 0 || handleEnds != 0 {
		t.Fatalf("mouse events triggered touch handle callbacks: start=%d drag=%d end=%d", handleStarts, handleDrags, handleEnds)
	}
	if h.root.touchOverlay.handleDragging != 0 {
		t.Fatalf("mouse press set handleDragging=%d", h.root.touchOverlay.handleDragging)
	}
	if h.router.Source().Focused(&focusTag) || h.router.TextInputState() == input.TextInputOpen {
		t.Fatal("mouse events on handles unexpectedly claimed focus or opened soft keyboard")
	}

	// 2. Mouse press/release on the touch pill button must be ignored and must
	// not open the soft keyboard or set pressed state.
	copyRect, ok := h.findSemantic("Copy")
	if !ok {
		t.Fatal("expected Copy button in touch pill")
	}
	copyPt := f32.Pt(float32(copyRect.Min.X+copyRect.Max.X)/2, float32(copyRect.Min.Y+copyRect.Max.Y)/2)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 0, Position: copyPt})
	h.frame()
	if h.root.touchOverlay.pillButtons[0].pressed {
		t.Fatal("mouse press unexpectedly set touch pill button pressed state")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 0, Position: copyPt})
	h.frame()
	if pillClicks != 0 {
		t.Fatalf("mouse click invoked touch pill OnClick %d times", pillClicks)
	}
	if h.router.Source().Focused(&focusTag) || h.router.TextInputState() == input.TextInputOpen {
		t.Fatal("mouse click on touch pill button unexpectedly claimed focus or opened soft keyboard")
	}

	// 3. Touch press on pill button ignores mouse Release on pointer 0, then
	// fires OnClick on matching touch Release and requests IME retention.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 0, Position: copyPt})
	h.frame()
	if !h.root.touchOverlay.pillButtons[0].pressed {
		t.Fatal("touch press did not set pill button pressed state")
	}
	if h.router.TextInputState() != input.TextInputOpen {
		t.Fatal("touch press on pill button with keepIME should request TextInputOpen")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 0, Position: copyPt})
	h.frame()
	if pillClicks != 0 || !h.root.touchOverlay.pillButtons[0].pressed {
		t.Fatalf("mouse release interfered with active touch press: clicks=%d pressed=%v", pillClicks, h.root.touchOverlay.pillButtons[0].pressed)
	}
	if h.router.TextInputState() == input.TextInputOpen {
		t.Fatal("mouse release on pill button unexpectedly requested TextInputOpen")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 0, Position: copyPt})
	h.frame()
	if h.router.TextInputState() != input.TextInputOpen {
		t.Fatal("touch release on pill button with keepIME should request TextInputOpen")
	}
	h.frame()
	if pillClicks != 1 {
		t.Fatalf("touch tap on pill button got %d clicks, want 1", pillClicks)
	}

	// 4. Touch drag on handles works normally.
	h.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: startBulb},
		pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 2, Position: f32.Pt(startBulb.X+24, startBulb.Y)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: f32.Pt(startBulb.X+24, startBulb.Y)},
	)
	h.frame()
	h.frame()
	if handleStarts != 1 || handleDrags == 0 || handleEnds != 1 {
		t.Fatalf("touch drag on handle failed: start=%d drag=%d end=%d", handleStarts, handleDrags, handleEnds)
	}
}

func TestTouchOverlayCancelResetsActiveState(t *testing.T) {
	var handleEnds int
	var pillClicks int

	anchor := image.Rect(140, 120, 220, 160)
	startH := TouchHandle{X: 110, YTop: 120, YBot: 144}
	endH := TouchHandle{X: 250, YTop: 120, YBot: 144}

	h := newTouchTestHarness(ViewFunc(func(cx *Context) Element {
		return Div().WFull().HFull().Child(Widget(core.Func(func(gtx core.C) core.D {
			cx.ShowTouchHandles(TouchHandles{
				Start: startH,
				End:   endH,
				OnEnd: func() {
					handleEnds++
				},
			}, nil)
			cx.ShowTouchPill(anchor, []TouchMenuItem{
				{
					Label: "Copy",
					OnClick: func() {
						pillClicks++
					},
				},
			})
			return core.D{Size: gtx.Constraints.Max}
		})))
	}))

	ov := h.root.touchOverlay
	startBulb := TouchHandleCenter(startH.X, startH.YBot, 8.5, true)

	// Start dragging handle with pointer 4, then send global pointer.Cancel.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 4, Position: startBulb})
	h.frame()
	if ov.handleDragging != 1 {
		t.Fatalf("expected handleDragging=1, got %d", ov.handleDragging)
	}
	h.router.Queue(pointer.Event{Kind: pointer.Cancel})
	h.frame()
	if ov.handleDragging != 0 || handleEnds != 1 {
		t.Fatalf("pointer.Cancel did not end handle drag: dragging=%d ends=%d", ov.handleDragging, handleEnds)
	}

	// Press pill button with pointer 6, then cancel; subsequent Release must
	// not invoke OnClick.
	copyRect, ok := h.findSemantic("Copy")
	if !ok {
		t.Fatal("expected Copy button in touch pill")
	}
	copyPt := f32.Pt(float32(copyRect.Min.X+copyRect.Max.X)/2, float32(copyRect.Min.Y+copyRect.Max.Y)/2)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 6, Position: copyPt})
	h.frame()
	if !ov.pillButtons[0].pressed {
		t.Fatal("expected pill button to be pressed")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Cancel})
	h.frame()
	if ov.pillButtons[0].pressed {
		t.Fatal("pointer.Cancel did not clear pill button pressed state")
	}
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 6, Position: copyPt})
	h.frame()
	if pillClicks != 0 {
		t.Fatalf("cancelled pill button still clicked (%d)", pillClicks)
	}
}
