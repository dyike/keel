package el

import (
	"image"
	"image/color"
	"math"
	"time"
	"unicode/utf8"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/text"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
	"golang.org/x/image/math/fixed"
)

const inputTouchHoldDelay = 450 * time.Millisecond

func cancelMatchesPointer(pe pointer.Event, activeID pointer.ID) bool {
	if pe.PointerID == activeID {
		return true
	}
	// Gio emits synthetic Cancel with PointerID==0 and Source==0 when a scroll
	// container grabs a gesture or resets a handler; a Cancel carrying a
	// specific pointer identity (non-zero PointerID or explicit Touch source)
	// only cancels that pointer.
	return pe.PointerID == 0 && pe.Source == 0
}

type inputTouchState struct {
	tag          uint8
	lastOrigin   image.Point
	pressScroll  image.Point
	pressing     bool
	held         bool
	scrubbed     bool
	relativeMode bool
	ptrID        pointer.ID
	pressLocal   f32.Point
	lastLocal    f32.Point
	pressRoot    f32.Point
	pressTime    time.Time
	anchorCaret  int
	currentCaret int
	lastText     string
	wasFocused   bool

	scrubActive     bool
	scrubFingerRoot f32.Point

	menuOpen       bool
	menuAnchorRoot f32.Point
	menuBoxTopY    int
	menuOpenedAt   time.Time
	menuBaseText   string
}

type touchShapedCluster struct {
	runeStart int
	runeEnd   int
	x0, x1    float32
	yTop      float32
	yBottom   float32
	line      int
}

type touchShapedLine struct {
	yTop    float32
	yBottom float32
}

type touchShapedLayout struct {
	lines    []touchShapedLine
	clusters []touchShapedCluster
}

func shapeTouchClusters(gtx core.C, str string, f font.Font, sizeSp unit.Sp, lineHeightMul float32, maxWidth int) touchShapedLayout {
	sh := theme.Material.Shaper
	if sh == nil || maxWidth <= 0 || str == "" {
		return touchShapedLayout{}
	}
	px := gtx.Sp(sizeSp)
	if px <= 0 {
		px = 14
	}
	if lineHeightMul <= 0 {
		lineHeightMul = 1.38
	}
	params := text.Parameters{
		Font:            f,
		PxPerEm:         fixed.I(px),
		MaxWidth:        maxWidth,
		LineHeight:      fixed.I(int(math.Round(float64(px) * float64(lineHeightMul)))),
		LineHeightScale: 1,
	}
	sh.LayoutString(params, str)

	var out touchShapedLayout
	var lineAscent, lineDescent fixed.Int26_6
	var lineY int32
	hasLine := false
	runeCursor := 0
	var clusterStartX, clusterAdvance fixed.Int26_6
	clusterOpen := false

	flushLine := func() {
		if !hasLine {
			return
		}
		yTop := float32(lineY) - float32(lineAscent)/64.0
		yBot := float32(lineY) + float32(lineDescent)/64.0
		if yBot <= yTop {
			yBot = yTop + float32(px)
		}
		lineIdx := len(out.lines)
		out.lines = append(out.lines, touchShapedLine{yTop: yTop, yBottom: yBot})
		for i := len(out.clusters) - 1; i >= 0 && out.clusters[i].line == lineIdx; i-- {
			out.clusters[i].yTop = yTop
			out.clusters[i].yBottom = yBot
		}
		lineAscent, lineDescent = 0, 0
		hasLine = false
	}

	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		if hasLine && g.Y != lineY {
			flushLine()
		}
		if !hasLine {
			hasLine = true
			lineY = g.Y
		}
		if g.Ascent > lineAscent {
			lineAscent = g.Ascent
		}
		if g.Descent > lineDescent {
			lineDescent = g.Descent
		}
		if !clusterOpen {
			clusterStartX = g.X
			clusterAdvance = 0
			clusterOpen = true
		}
		clusterAdvance += g.Advance
		if g.Flags&text.FlagClusterBreak != 0 {
			nRunes := int(g.Runes)
			if nRunes > 0 {
				x0 := float32(clusterStartX) / 64.0
				x1 := float32(clusterStartX+clusterAdvance) / 64.0
				if x1 < x0 {
					x0, x1 = x1, x0
				}
				out.clusters = append(out.clusters, touchShapedCluster{
					runeStart: runeCursor,
					runeEnd:   runeCursor + nRunes,
					x0:        x0,
					x1:        x1,
					line:      len(out.lines),
				})
				runeCursor += nRunes
			}
			clusterOpen = false
		}
	}
	flushLine()
	if len(out.lines) > 0 && out.lines[0].yTop < 0 {
		shift := float32(math.Ceil(float64(-out.lines[0].yTop)))
		for i := range out.lines {
			out.lines[i].yTop += shift
			out.lines[i].yBottom += shift
		}
		for i := range out.clusters {
			out.clusters[i].yTop += shift
			out.clusters[i].yBottom += shift
		}
	}
	return out
}

func (l touchShapedLayout) hitRune(x, y float32, multiline bool, totalRunes int) int {
	if len(l.clusters) == 0 || len(l.lines) == 0 {
		return totalRunes
	}
	if !multiline {
		y = (l.lines[0].yTop + l.lines[0].yBottom) * 0.5
	}
	bestLine := 0
	bestDistY := float32(math.MaxFloat32)
	for li, ln := range l.lines {
		var dy float32
		if y < ln.yTop {
			dy = ln.yTop - y
		} else if y > ln.yBottom {
			dy = y - ln.yBottom
		}
		if dy < bestDistY {
			bestDistY = dy
			bestLine = li
		}
	}
	firstIdx, lastIdx := -1, -1
	for ci, cl := range l.clusters {
		if cl.line != bestLine {
			continue
		}
		if firstIdx < 0 {
			firstIdx = ci
		}
		lastIdx = ci
		if x <= cl.x0 {
			return cl.runeStart
		}
		if x < cl.x1 {
			if x < (cl.x0+cl.x1)*0.5 {
				return cl.runeStart
			}
			return cl.runeEnd
		}
	}
	if firstIdx < 0 {
		return totalRunes
	}
	if x <= l.clusters[firstIdx].x0 {
		return l.clusters[firstIdx].runeStart
	}
	return min(l.clusters[lastIdx].runeEnd, totalRunes)
}

func (l touchShapedLayout) caretPoint(idx int) (x, yTop, yBot float32, ok bool) {
	if len(l.clusters) == 0 {
		return 0, 0, 0, false
	}
	for _, c := range l.clusters {
		if idx <= c.runeStart {
			return c.x0, c.yTop, c.yBottom, true
		}
		if idx < c.runeEnd {
			frac := float32(idx-c.runeStart) / float32(c.runeEnd-c.runeStart)
			return c.x0 + (c.x1-c.x0)*frac, c.yTop, c.yBottom, true
		}
	}
	last := l.clusters[len(l.clusters)-1]
	return last.x1, last.yTop, last.yBottom, true
}

func (e *engine) scrollParentOffset() image.Point {
	var total image.Point
	for _, sc := range e.scrollParents {
		if sc != nil && sc.scrollElemState != nil {
			total.X += sc.scrollX
			total.Y += sc.scrollY
		}
	}
	return total
}

func (e *engine) paintInputTouch(n *Node, st *elemState, boxSize image.Point, inner image.Rectangle, focused bool) {
	gtx := e.gtx
	if !gtx.Enabled() || n.effectiveDisabled || e.blockInput || boxSize.X <= 0 || boxSize.Y <= 0 {
		return
	}
	spec := n.input
	ed := st.editor
	if ed == nil {
		return
	}
	touch := st.inputState.touch
	if touch == nil {
		touch = new(inputTouchState)
		st.inputState.touch = touch
	}

	rootOrigin := e.origin.Add(e.paintOffset)
	inputOrigin := touch.lastOrigin
	touch.lastOrigin = rootOrigin

	// Observe touch events across the input box in pass-through mode so normal
	// taps and scrolling reach widget.Editor untouched, while long-press and
	// horizontal caret scrubbing can grab cleanly.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect(image.Rectangle{Max: boxSize}).Push(gtx.Ops)
	event.Op(gtx.Ops, &touch.tag)
	area.Pop()
	pass.Pop()

	curText := ed.Text()
	selStart, _ := ed.Selection()
	if touch.menuOpen {
		if curText != touch.menuBaseText && !touch.menuOpenedAt.IsZero() && gtx.Now.Sub(touch.menuOpenedAt) > 150*time.Millisecond {
			touch.menuOpen = false
		} else if !focused && !touch.menuOpenedAt.IsZero() && gtx.Now.Sub(touch.menuOpenedAt) > 250*time.Millisecond {
			touch.menuOpen = false
		}
	}

	keepIME := func() {
		if !spec.readOnly {
			gtx.Execute(key.FocusCmd{Tag: ed})
			gtx.Execute(key.SoftKeyboardCmd{Show: true})
		}
	}

	ts := n.textStyle
	f := textFont(ts)
	maxW := max(16, inner.Dx())
	shapeMaxW := maxW
	if !spec.multiline {
		shapeMaxW = 1 << 20
	}

	resolveCaret := func(localPt f32.Point, str string) int {
		runes := []rune(str)
		if len(runes) == 0 {
			return 0
		}
		if touch.relativeMode {
			stepPx := float32(gtx.Sp(ts.size)) * 0.62
			if stepPx < 8 {
				stepPx = 8
			}
			delta := int(math.Round(float64(localPt.X-touch.pressLocal.X) / float64(stepPx)))
			return max(0, min(len(runes), touch.anchorCaret+delta))
		}
		sh := shapeTouchClusters(gtx, str, f, ts.size, ts.lineHeight, shapeMaxW)
		return sh.hitRune(localPt.X-float32(inner.Min.X), localPt.Y-float32(inner.Min.Y), spec.multiline, len(runes))
	}

	enterHold := func(localPt, rootPt f32.Point, startScrub bool) {
		touch.held = true
		touch.scrubbed = startScrub
		keepIME()
		gtx.Execute(pointer.GrabCmd{Tag: &touch.tag, ID: touch.ptrID})

		textVal := ed.Text()
		start, end := ed.Selection()
		touch.lastText = textVal
		touch.relativeMode = false
		if !spec.multiline && textVal != "" {
			sh := shapeTouchClusters(gtx, textVal, f, ts.size, ts.lineHeight, 1<<20)
			if len(sh.clusters) > 0 && sh.clusters[len(sh.clusters)-1].x1 > float32(maxW) {
				touch.relativeMode = true
			}
		}
		if startScrub || start == end {
			if touch.relativeMode {
				touch.anchorCaret = start
				touch.currentCaret = resolveCaret(localPt, textVal)
			} else {
				pos := resolveCaret(localPt, textVal)
				touch.anchorCaret = pos
				touch.currentCaret = pos
			}
			ed.SetCaret(touch.currentCaret, touch.currentCaret)
		} else {
			touch.anchorCaret = start
			touch.currentCaret = end
		}
		touch.scrubActive = true
		touch.scrubFingerRoot = rootPt
	}

	slop := float32(gtx.Dp(8))
	slop2 := slop * slop
	horizStart := float32(gtx.Dp(18))

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &touch.tag,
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

		switch pe.Kind {
		case pointer.Press:
			if pe.Source != pointer.Touch {
				touch.menuOpen = false
				continue
			}
			if touch.pressing && pe.PointerID != touch.ptrID {
				touch.pressing = false
				touch.held = false
				touch.scrubbed = false
				touch.scrubActive = false
				continue
			}
			keepIME()
			touch.menuOpen = false
			touch.pressing = true
			touch.held = false
			touch.scrubbed = false
			touch.relativeMode = false
			touch.ptrID = pe.PointerID
			touch.pressLocal = pe.Position
			touch.lastLocal = pe.Position
			touch.pressRoot = rootPt
			touch.pressScroll = e.scrollParentOffset()
			touch.pressTime = gtx.Now
			touch.wasFocused = focused
			touch.anchorCaret = selStart
			touch.currentCaret = selStart
			touch.lastText = curText
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(inputTouchHoldDelay)})

		case pointer.Drag:
			if pe.Source != pointer.Touch || !touch.pressing || pe.PointerID != touch.ptrID {
				continue
			}
			touch.lastLocal = pe.Position
			dx := rootPt.X - touch.pressRoot.X
			dy := rootPt.Y - touch.pressRoot.Y

			if !touch.held {
				if touch.wasFocused && len(curText) > 0 &&
					float32(math.Abs(float64(dx))) >= horizStart &&
					math.Abs(float64(dx)) > math.Abs(float64(dy))*2.2 {
					enterHold(pe.Position, rootPt, true)
					continue
				}
				if dx*dx+dy*dy > slop2 {
					touch.pressing = false
				}
				continue
			}

			keepIME()
			textVal := ed.Text()
			touch.lastText = textVal
			newPos := resolveCaret(pe.Position, textVal)
			if newPos != touch.currentCaret {
				touch.currentCaret = newPos
				touch.scrubbed = true
				ed.SetCaret(newPos, newPos)
			} else if dx*dx+dy*dy > slop2 {
				touch.scrubbed = true
			}
			touch.scrubActive = true
			touch.scrubFingerRoot = rootPt

		case pointer.Release:
			if pe.Source != pointer.Touch || !touch.pressing || pe.PointerID != touch.ptrID {
				continue
			}
			wasHeld := touch.held
			wasScrubbed := touch.scrubbed
			finalCaret := touch.currentCaret
			touch.pressing = false
			touch.held = false
			touch.scrubbed = false
			touch.scrubActive = false
			if wasHeld {
				keepIME()
				if wasScrubbed {
					ed.SetCaret(finalCaret, finalCaret)
				} else {
					touch.menuOpen = true
					touch.menuAnchorRoot = rootPt
					touch.menuBoxTopY = rootOrigin.Y
					touch.menuOpenedAt = gtx.Now
					touch.menuBaseText = ed.Text()
				}
			}

		case pointer.Cancel:
			if touch.pressing && cancelMatchesPointer(pe, touch.ptrID) {
				touch.pressing = false
				touch.held = false
				touch.scrubbed = false
				touch.scrubActive = false
			}
		}
	}

	if touch.pressing && !touch.held {
		// Cancel if an enclosing scroll container scrolled, while allowing
		// soft-keyboard insets or bottom-dock expansion to shift the field.
		drift := gtx.Dp(3)
		sd := e.scrollParentOffset().Sub(touch.pressScroll)
		if sd.X < -drift || sd.X > drift || sd.Y < -drift || sd.Y > drift {
			touch.pressing = false
		}
	}
	if touch.pressing && !touch.held {
		due := touch.pressTime.Add(inputTouchHoldDelay)
		if !gtx.Now.Before(due) {
			enterHold(touch.pressLocal, touch.pressRoot, false)
		} else {
			gtx.Execute(op.InvalidateCmd{At: due})
		}
	}

	host := paintingRoot
	if host != nil {
		host = host.touchHost()
	}
	if host == nil {
		return
	}

	if touch.scrubActive {
		textVal := ed.Text()
		if spec.password {
			textVal = ""
		}
		before, after := TouchPreviewWindow([]rune(textVal), touch.currentCaret, 10)
		hint := ""
		if !spec.readOnly && len(textVal) == 0 {
			hint = locale.Current().Paste
		}
		host.setTouchMagnifier(touch.scrubFingerRoot.Round(), rootOrigin.Y, before, after, hint, 0, 0, color.NRGBA{})
		return
	}

	if touch.menuOpen {
		str := locale.Current()
		textVal := ed.Text()
		totalRunes := utf8.RuneCountInString(textVal)
		start, end := ed.Selection()
		hasText := totalRunes > 0
		hasSel := start != end
		selLo, selHi := min(start, end), max(start, end)
		allSel := hasText && selLo == 0 && selHi == totalRunes

		var items []TouchMenuItem
		if hasSel && !spec.password {
			items = append(items, TouchMenuItem{
				Label:  str.Copy,
				Accent: true,
				OnClick: func() {
					if sel := ed.SelectedText(); sel != "" {
						WriteClipboard(sel)
					} else {
						st.inputActions = append(st.inputActions, InputCopy)
					}
					touch.menuOpen = false
				},
			})
		}
		if hasSel && !spec.password && !spec.readOnly {
			items = append(items, TouchMenuItem{
				Label: str.Cut,
				OnClick: func() {
					if sel := ed.SelectedText(); sel != "" {
						WriteClipboard(sel)
					}
					st.inputActions = append(st.inputActions, InputCut)
					touch.menuOpen = false
				},
			})
		}
		if !spec.readOnly {
			items = append(items, TouchMenuItem{
				Label:  str.Paste,
				Accent: !hasSel,
				OnClick: func() {
					st.inputActions = append(st.inputActions, InputPaste)
					touch.menuOpen = false
				},
			})
		}
		if hasText && !allSel {
			items = append(items, TouchMenuItem{
				Label: str.SelectAll,
				OnClick: func() {
					st.inputActions = append(st.inputActions, InputSelectAll)
					touch.menuOpenedAt = gtx.Now
				},
			})
		}
		if len(items) > 0 {
			ax := int(math.Round(float64(touch.menuAnchorRoot.X)))
			anchor := image.Rect(ax, rootOrigin.Y, ax, rootOrigin.Y+boxSize.Y)
			host.setTouchPill(anchor, items, ed, !spec.readOnly, func() { touch.menuOpen = false })
		} else {
			touch.menuOpen = false
		}
	}
}
