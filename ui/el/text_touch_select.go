package el

import (
	"image"
	"math"
	"time"
	"unicode/utf8"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
)

const textTouchHoldDelay = 350 * time.Millisecond

type textTouchState struct {
	holdTag    uint8
	handleTag  uint8
	focusTag   uint8
	lastOrigin image.Point

	pressing  bool
	pressID   pointer.ID
	pressPos  f32.Point
	lastPos   f32.Point
	pressTime time.Time

	active      bool
	text        string
	start       int
	end         int
	anchorStart int
	anchorEnd   int
	activeCaret int
	drag        int // 0=none, 1=start handle, 2=end handle, 3=long-press sweep
	dragID      pointer.ID
	pointerRoot f32.Point
	lastScroll  time.Time
	scrollCarry float64
	layout      touchShapedLayout
}

func (s *textTouchState) clear() {
	s.active = false
	s.start, s.end = 0, 0
	s.anchorStart, s.anchorEnd = 0, 0
	s.drag = 0
	s.lastScroll = time.Time{}
	s.scrollCarry = 0
}

func (s *textTouchState) normalized() (int, int) {
	n := utf8.RuneCountInString(s.text)
	lo, hi := min(s.start, s.end), max(s.start, s.end)
	return max(0, min(lo, n)), max(0, min(hi, n))
}

func (s *textTouchState) selectedText() string {
	lo, hi := s.normalized()
	if lo >= hi {
		return ""
	}
	rs := []rune(s.text)
	return string(rs[lo:hi])
}

func dist2Touch(a, b f32.Point) float32 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx + dy*dy
}

func (e *engine) scrollAncestors(delta int) int {
	for i := len(e.scrollParents) - 1; i >= 0; i-- {
		sc := e.scrollParents[i]
		if sc == nil || sc.scrollElemState == nil || sc.scrollMax <= 0 {
			continue
		}
		before := sc.scrollY
		next := max(0, min(sc.scrollMax, before+delta))
		if next != before {
			sc.scrollY = next
			return next - before
		}
	}
	return 0
}

func (e *engine) scrollViewportRect() image.Rectangle {
	for i := len(e.scrollParents) - 1; i >= 0; i-- {
		sc := e.scrollParents[i]
		if sc != nil && sc.scrollElemState != nil && !sc.scrollBounds.Empty() {
			return sc.scrollBounds
		}
	}
	return e.visible
}

func (e *engine) updateSelectableTouch(n *Node, st *elemState, g core.C, size image.Point) {
	if !g.Enabled() || size.X <= 0 || size.Y <= 0 || n.text == "" {
		return
	}
	tt := st.textTouch
	if tt == nil {
		tt = new(textTouchState)
		st.textTouch = tt
	}
	if tt.active && tt.text != n.text {
		tt.clear()
	}
	tt.text = n.text

	rootOrigin := e.origin.Add(e.paintOffset)
	inputOrigin := tt.lastOrigin
	movedOrigin := rootOrigin != inputOrigin
	tt.lastOrigin = rootOrigin

	ts := n.textStyle
	lineMul := ts.lineHeight
	if lineMul <= 0 {
		lineMul = 1.4
	}
	ensureLayout := func() {
		tt.layout = shapeTouchClusters(g, n.text, textFont(ts), ts.size, lineMul, size.X)
	}

	runes := []rune(n.text)
	totalRunes := len(runes)
	handleRadius := float32(g.Dp(8.5))
	hitRadius := float32(g.Dp(32))
	slop := float32(g.Dp(10))
	slop2 := slop * slop

	claimedFocus := false
	activateHold := func(localPos, rootPt f32.Point) {
		ensureLayout()
		idx := tt.layout.hitRune(localPos.X, localPos.Y, true, totalRunes)
		lo, hi := TouchWordBounds(runes, idx)
		tt.active = true
		tt.start, tt.end = lo, hi
		tt.anchorStart, tt.anchorEnd = lo, hi
		tt.activeCaret = hi
		tt.drag = 3
		tt.dragID = tt.pressID
		tt.pointerRoot = rootPt
		tt.pressing = false
		claimedFocus = true
		g.Execute(key.FocusCmd{Tag: &tt.focusTag})
		g.Execute(pointer.GrabCmd{Tag: &tt.holdTag, ID: tt.dragID})
	}

	applyDrag := func(localPt f32.Point) {
		probe := localPt
		if tt.drag == 1 || tt.drag == 2 {
			probe.Y -= handleRadius * 1.4
		}
		idx := tt.layout.hitRune(probe.X, probe.Y, true, totalRunes)
		switch tt.drag {
		case 1:
			tt.start = idx
			tt.activeCaret = idx
		case 2:
			tt.end = idx
			tt.activeCaret = idx
		case 3:
			if idx < tt.anchorStart {
				tt.start, tt.end = idx, tt.anchorEnd
			} else if idx > tt.anchorEnd {
				tt.start, tt.end = tt.anchorStart, idx
			} else {
				tt.start, tt.end = tt.anchorStart, tt.anchorEnd
			}
			tt.activeCaret = idx
		}
	}

	for {
		ev, ok := g.Event(
			pointer.Filter{Target: &tt.holdTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel},
			key.FocusFilter{Target: &tt.focusTag},
		)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case pointer.Event:
			if ev.Source != pointer.Touch {
				continue
			}
			rootPt := f32.Pt(ev.Position.X+float32(inputOrigin.X), ev.Position.Y+float32(inputOrigin.Y))
			localPt := f32.Pt(rootPt.X-float32(rootOrigin.X), rootPt.Y-float32(rootOrigin.Y))
			switch ev.Kind {
			case pointer.Press:
				tt.pressing = true
				tt.pressID = ev.PointerID
				tt.pressPos = localPt
				tt.lastPos = localPt
				tt.pressTime = g.Now
				g.Execute(op.InvalidateCmd{At: g.Now.Add(textTouchHoldDelay)})
			case pointer.Drag:
				if tt.drag == 3 && ev.PointerID == tt.dragID {
					ensureLayout()
					tt.pointerRoot = rootPt
					applyDrag(localPt)
					continue
				}
				if tt.pressing && ev.PointerID == tt.pressID {
					tt.lastPos = localPt
					if dist2Touch(localPt, tt.pressPos) > slop2 {
						tt.pressing = false
					}
				}
			case pointer.Release, pointer.Cancel:
				if ev.PointerID == tt.pressID {
					tt.pressing = false
				}
				if tt.drag == 3 && ev.PointerID == tt.dragID {
					tt.drag = 0
					tt.lastScroll = time.Time{}
					tt.scrollCarry = 0
				}
			}
		case key.FocusEvent:
			if !ev.Focus && !claimedFocus && !g.Focused(&tt.focusTag) {
				tt.clear()
			}
		}
	}

	if tt.pressing {
		due := tt.pressTime.Add(textTouchHoldDelay)
		if !g.Now.Before(due) {
			rootPt := f32.Pt(tt.lastPos.X+float32(rootOrigin.X), tt.lastPos.Y+float32(rootOrigin.Y))
			activateHold(tt.lastPos, rootPt)
		} else {
			g.Execute(op.InvalidateCmd{At: due})
		}
	}

	if !tt.active {
		return
	}

	ensureLayout()
	lo, hi := tt.normalized()
	sx, _, syBot, hasStart := tt.layout.caretPoint(lo)
	ex, _, eyBot, hasEnd := tt.layout.caretPoint(hi)
	startCenter := TouchHandleCenter(sx, syBot, handleRadius, true)
	endCenter := TouchHandleCenter(ex, eyBot, handleRadius, false)

	for {
		ev, ok := g.Event(pointer.Filter{
			Target: &tt.handleTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		rootPt := f32.Pt(pe.Position.X+float32(inputOrigin.X), pe.Position.Y+float32(inputOrigin.Y))
		localPt := f32.Pt(rootPt.X-float32(rootOrigin.X), rootPt.Y-float32(rootOrigin.Y))
		switch pe.Kind {
		case pointer.Press:
			dStart := dist2Touch(localPt, startCenter)
			dEnd := dist2Touch(localPt, endCenter)
			hr2 := hitRadius * hitRadius
			tt.lastScroll = time.Time{}
			tt.scrollCarry = 0
			tt.pointerRoot = rootPt
			switch {
			case hasStart && dStart <= hr2 && (!hasEnd || dStart <= dEnd):
				tt.drag = 1
				tt.start, tt.end = lo, hi
				tt.activeCaret = lo
				tt.dragID = pe.PointerID
				claimedFocus = true
				g.Execute(key.FocusCmd{Tag: &tt.focusTag})
				g.Execute(pointer.GrabCmd{Tag: &tt.handleTag, ID: pe.PointerID})
			case hasEnd && dEnd <= hr2:
				tt.drag = 2
				tt.start, tt.end = lo, hi
				tt.activeCaret = hi
				tt.dragID = pe.PointerID
				claimedFocus = true
				g.Execute(key.FocusCmd{Tag: &tt.focusTag})
				g.Execute(pointer.GrabCmd{Tag: &tt.handleTag, ID: pe.PointerID})
			}
		case pointer.Drag:
			if (tt.drag != 1 && tt.drag != 2) || pe.PointerID != tt.dragID {
				continue
			}
			tt.pointerRoot = rootPt
			applyDrag(localPt)
		case pointer.Release, pointer.Cancel:
			if (tt.drag == 1 || tt.drag == 2) && pe.PointerID == tt.dragID {
				tt.drag = 0
				tt.lastScroll = time.Time{}
				tt.scrollCarry = 0
			}
		}
	}

	if tt.drag != 0 {
		if movedOrigin {
			applyDrag(f32.Pt(tt.pointerRoot.X-float32(rootOrigin.X), tt.pointerRoot.Y-float32(rootOrigin.Y)))
		}
		vp := e.scrollViewportRect()
		if !vp.Empty() {
			zone := min(g.Dp(32), vp.Dy()/4)
			y := int(math.Round(float64(tt.pointerRoot.Y)))
			speed := 0
			if y < vp.Min.Y+zone {
				speed = -min(g.Dp(540), g.Dp(120)+(vp.Min.Y+zone-y)*10)
			} else if y > vp.Max.Y-zone {
				speed = min(g.Dp(540), g.Dp(120)+(y-(vp.Max.Y-zone))*10)
			}
			if speed != 0 {
				dt := time.Second / 60
				if !tt.lastScroll.IsZero() {
					dt = max(0, min(g.Now.Sub(tt.lastScroll), 50*time.Millisecond))
				}
				tt.lastScroll = g.Now
				tt.scrollCarry += float64(speed) * dt.Seconds()
				delta := int(tt.scrollCarry)
				tt.scrollCarry -= float64(delta)
				if delta != 0 {
					e.scrollAncestors(delta)
				}
				g.Execute(op.InvalidateCmd{At: g.Now.Add(time.Second / 60)})
			} else {
				tt.lastScroll = time.Time{}
				tt.scrollCarry = 0
			}
		}
	}

	// Paint selection highlight rectangles behind the text.
	lo, hi = tt.normalized()
	if lo >= hi {
		return
	}
	selBg := theme.Highlight
	if n.extra != nil && n.extra.selBg.A != 0 {
		selBg = n.extra.selBg
	}
	for lineIdx := range tt.layout.lines {
		var minX, maxX, yTop, yBot float32
		found := false
		for _, c := range tt.layout.clusters {
			if c.line != lineIdx || c.runeEnd <= lo || c.runeStart >= hi {
				continue
			}
			if !found {
				minX, maxX, yTop, yBot = c.x0, c.x1, c.yTop, c.yBottom
				found = true
			} else {
				minX = min(minX, c.x0)
				maxX = max(maxX, c.x1)
			}
		}
		if found && maxX > minX {
			r := image.Rect(int(math.Floor(float64(minX))), int(math.Floor(float64(yTop))), int(math.Ceil(float64(maxX))), int(math.Ceil(float64(yBot))))
			paint.FillShape(g.Ops, selBg, clip.UniformRRect(r, g.Dp(4)).Op(g.Ops))
		}
	}
}

func (e *engine) paintSelectableTouchHandles(n *Node, st *elemState, g core.C, size image.Point) {
	if !g.Enabled() || st.textTouch == nil {
		return
	}
	tt := st.textTouch
	// Register pass-through touch hold observer on top of widget.Selectable so
	// touch presses are always seen while normal mouse clicks/scrolls pass through.
	if size.X > 0 && size.Y > 0 && n.text != "" {
		pass := pointer.PassOp{}.Push(g.Ops)
		holdArea := clip.Rect(image.Rectangle{Max: size}).Push(g.Ops)
		event.Op(g.Ops, &tt.holdTag)
		holdArea.Pop()
		pass.Pop()
	}
	if !tt.active {
		return
	}
	lo, hi := tt.normalized()
	if lo >= hi {
		return
	}
	sx, syTop, syBot, hasStart := tt.layout.caretPoint(lo)
	ex, eyTop, eyBot, hasEnd := tt.layout.caretPoint(hi)
	if !hasStart || !hasEnd {
		return
	}
	handleClr := theme.Primary
	if n.extra != nil && n.extra.selHandle.A != 0 {
		handleClr = n.extra.selHandle
	}
	handleRadius := float32(g.Dp(8.5))
	DrawTouchHandle(g, sx, syTop, syBot, handleRadius, true, handleClr)
	DrawTouchHandle(g, ex, eyTop, eyBot, handleRadius, false, handleClr)

	hr := int(math.Ceil(float64(g.Dp(32))))
	for _, c := range []f32.Point{
		TouchHandleCenter(sx, syBot, handleRadius, true),
		TouchHandleCenter(ex, eyBot, handleRadius, false),
	} {
		cxPt, cyPt := int(math.Round(float64(c.X))), int(math.Round(float64(c.Y)))
		box := image.Rect(cxPt-hr, cyPt-hr, cxPt+hr, cyPt+hr)
		area := clip.Rect(box).Push(g.Ops)
		event.Op(g.Ops, &tt.handleTag)
		area.Pop()
	}

	host := paintingRoot
	if host != nil {
		host = host.touchHost()
	}
	if host == nil {
		return
	}
	rootOrigin := e.origin.Add(e.paintOffset)
	if tt.drag != 0 {
		ax, ayTop, _, aok := tt.layout.caretPoint(tt.activeCaret)
		if !aok {
			ax, ayTop = ex, eyTop
		}
		caretRoot := image.Pt(rootOrigin.X+int(math.Round(float64(ax))), rootOrigin.Y+int(math.Round(float64(ayTop))))
		before, after := TouchPreviewWindow([]rune(tt.text), tt.activeCaret, 9)
		host.setTouchMagnifier(caretRoot, caretRoot.Y, before, after, "")
		return
	}

	minX := min(int(math.Floor(float64(sx))), int(math.Floor(float64(ex))))
	maxX := max(int(math.Ceil(float64(sx))), int(math.Ceil(float64(ex))))
	minY := min(int(math.Floor(float64(syTop))), int(math.Floor(float64(eyTop))))
	maxY := max(int(math.Ceil(float64(syBot))), int(math.Ceil(float64(eyBot))))
	anchor := image.Rect(rootOrigin.X+minX, rootOrigin.Y+minY, rootOrigin.X+maxX, rootOrigin.Y+maxY)
	str := locale.Current()
	totalRunes := utf8.RuneCountInString(tt.text)
	items := []TouchMenuItem{
		{
			Label:  str.Copy,
			Accent: true,
			OnClick: func() {
				if sel := tt.selectedText(); sel != "" {
					WriteClipboard(sel)
				}
				tt.clear()
			},
		},
	}
	if lo > 0 || hi < totalRunes {
		items = append(items, TouchMenuItem{
			Label: str.SelectAll,
			OnClick: func() {
				tt.start, tt.end = 0, totalRunes
				tt.activeCaret = totalRunes
			},
		})
	}
	host.setTouchPill(anchor, items, &tt.focusTag, false, tt.clear)
}
