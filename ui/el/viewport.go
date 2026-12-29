package el

import (
	"image"

	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/ui/internal/loop"
)

// NeedsOffscreenSemantics reports whether a platform accessibility client
// needs to discover and scroll to elements outside the visible viewport.
func (cx *Context) NeedsOffscreenSemantics() bool { return loop.Accessibility() }

// PixelScale returns the current number of physical pixels per dp.
// It is available during Render and defaults to one for an unset metric.
func (cx *Context) PixelScale() float32 {
	if scale := cx.root.e.m.PxPerDp; scale > 0 {
		return scale
	}
	return 1
}

// PaintGeometry reports the current element's origin and clipped viewport in
// enclosing root coordinates. Roots connected with LayoutIn share that space.
// Use it only from Decorate, while the element is painted. It lets input
// handlers keep a pointer stationary as ancestors scroll.
func (cx *Context) PaintGeometry() (origin image.Point, viewport image.Rectangle) {
	e := &cx.root.e
	return e.origin.Add(e.paintOffset), e.visible.Add(e.paintOffset)
}

// ScrollViewport reports the visible bounds of the nearest enclosing ScrollY
// container in enclosing-root coordinates. Unlike PaintGeometry, its bounds do
// not shrink to the currently painted child. Call during Decorate; embedded
// roots inherit it through LayoutIn. It returns an empty rectangle without a
// scrolling ancestor.
func (cx *Context) ScrollViewport() image.Rectangle {
	e := &cx.root.e
	if len(e.scrollParents) == 0 {
		return image.Rectangle{}
	}
	return e.scrollParents[len(e.scrollParents)-1].scrollBounds
}

// ScrollBy schedules a pixel delta on the nearest enclosing ScrollY container
// and returns the amount it can scroll. Call during Decorate. The next frame
// applies it before drawing children, so their input and painting agree.
func (cx *Context) ScrollBy(dy int) int {
	e := &cx.root.e
	if len(e.scrollParents) == 0 {
		return 0
	}
	st := e.scrollParents[len(e.scrollParents)-1]
	before := st.scrollY + st.scrollPending
	after := min(max(before+dy, 0), st.scrollMax)
	st.scrollPending += after - before
	if after != before {
		e.gtx.Execute(op.InvalidateCmd{})
	}
	return after - before
}

// ScrollState reports, in dp, the scroll offset, viewport height and content
// height of the ScrollY element with id as last painted; all zero before its
// first frame. Virtual lists use it to build only the rows that show.
func (cx *Context) ScrollState(id string) (offset, viewport, content float32) {
	cx.root.renderScrollState = true
	st := cx.scrollElem(id)
	if st == nil {
		return 0, 0, 0
	}
	if cx.root.e.gtx.Enabled() {
		st.scrollObservedFrame = cx.root.store.frame
	}
	px := cx.root.e.m.PxPerDp
	if px == 0 {
		px = 1
	}
	return float32(st.scrollY+st.scrollPending) / px, float32(st.scrollView) / px, float32(st.scrollContent) / px
}

// ScrollIntoView scrolls the ScrollY element with id as little as needed to
// show [top, bottom], in dp of its content. It applies when the element is
// next painted, so call it from Render or a callback.
func (cx *Context) ScrollIntoView(id string, top, bottom float32) {
	st := cx.scrollElem(id)
	if st == nil {
		return
	}
	px := cx.root.e.m.PxPerDp
	if px == 0 {
		px = 1
	}
	y := st.scrollY + st.scrollPending
	t, b := int(top*px), int(bottom*px+0.5)
	switch {
	case t < y:
		st.scrollPending += t - y
	case b > y+st.scrollView:
		st.scrollPending += min(b-(y+st.scrollView), t-y)
	}
}

func (cx *Context) scrollElem(id string) *elemState {
	for _, st := range cx.root.store.states {
		if st.id == id && st.scrollElemState != nil && (st.scrolled || st.scrolledX) {
			return st
		}
	}
	return nil
}

// ScrollStateX is ScrollState for the horizontal axis; values are in dp.
func (cx *Context) ScrollStateX(id string) (offset, viewport, content float32) {
	cx.root.renderScrollState = true
	st := cx.scrollElem(id)
	if st == nil {
		return
	}
	if cx.root.e.gtx.Enabled() {
		st.scrollObservedFrame = cx.root.store.frame
	}
	px := cx.root.e.m.PxPerDp
	if px == 0 {
		px = 1
	}
	return float32(st.scrollX+st.scrollPendingX) / px, float32(st.scrollViewX) / px, float32(st.scrollContentX) / px
}

// ScrollIntoViewX minimally reveals [left, right] in a ScrollX content box.
func (cx *Context) ScrollIntoViewX(id string, left, right float32) {
	st := cx.scrollElem(id)
	if st == nil {
		return
	}
	px := cx.root.e.m.PxPerDp
	if px == 0 {
		px = 1
	}
	x := st.scrollX + st.scrollPendingX
	l, r := int(left*px), int(right*px+0.5)
	switch {
	case l < x:
		st.scrollPendingX += l - x
	case r > x+st.scrollViewX:
		st.scrollPendingX += min(r-(x+st.scrollViewX), l-x)
	}
}

// LayoutSize returns an element's final border-box size in dp. Read it only
// during Decorate, after layout has finished; it also works for clipped rows.
func (cx *Context) LayoutSize(element Element) (width, height float32) {
	if element == nil {
		return
	}
	px := cx.root.e.m.PxPerDp
	if px == 0 {
		px = 1
	}
	size := element.node().size
	return float32(size.X) / px, float32(size.Y) / px
}

// LastSize returns the last painted border-box size of an identified element,
// in dp. Read during Render; zero means the element has not been painted or was
// clipped out. Unlike scroll state, geometry also updates on disabled frames.
func (cx *Context) LastSize(id string) (width, height float32) {
	b := cx.root.e.anchors[id]
	scale := cx.root.e.m.PxPerDp
	if scale <= 0 {
		scale = 1
	}
	return float32(b.Dx()) / scale, float32(b.Dy()) / scale
}

// ScrollTo sets a ScrollY offset in dp on its next paint. The new content
// size clamps it then, so callers can preserve an anchor as content changes.
// It does nothing before the container's first paint or in read-only layout.
func (cx *Context) ScrollTo(id string, offset float32) {
	if !cx.root.e.gtx.Enabled() {
		return
	}
	st := cx.scrollElem(id)
	if st == nil {
		return
	}
	px := cx.root.e.m.PxPerDp
	if px == 0 {
		px = 1
	}
	st.scrollPending = max(int(offset*px+0.5), 0) - st.scrollY
	cx.root.e.gtx.Execute(op.InvalidateCmd{})
}

// ViewportSize returns this root's available width and height in dp. It is
// available during Render, before child layout, for sizing window-bound overlays.
func (cx *Context) ViewportSize() (width, height float32) {
	e := &cx.root.e
	scale := e.m.PxPerDp
	if scale <= 0 {
		scale = 1
	}
	return float32(e.gtx.Constraints.Max.X) / scale, float32(e.gtx.Constraints.Max.Y) / scale
}

// ScrollToX sets a ScrollX offset in dp on its next paint. Content bounds clamp
// it during painting. Missing containers and read-only layout are ignored.
func (cx *Context) ScrollToX(id string, offset float32) {
	if !cx.root.e.gtx.Enabled() {
		return
	}
	st := cx.scrollElem(id)
	if st == nil {
		return
	}
	px := cx.root.e.m.PxPerDp
	if px == 0 {
		px = 1
	}
	st.scrollPendingX = max(int(offset*px+0.5), 0) - st.scrollX
	cx.root.e.gtx.Execute(op.InvalidateCmd{})
}

// TextScale returns the font scale relative to layout dp for this frame.
// Use it for fixed-height virtual rows; ordinary controls should size to content.
func (cx *Context) TextScale() float32 {
	m := cx.root.e.m
	dp, sp := m.PxPerDp, m.PxPerSp
	if dp <= 0 {
		dp = 1
	}
	if sp <= 0 {
		sp = 1
	}
	return sp / dp
}
