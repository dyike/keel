package el

import (
	"image"
	"image/color"
	"math"
	"unicode"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/io/semantic"
	"github.com/dyike/keel/gio/layout"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/gio/text"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/gio/widget/material"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/theme"
	"golang.org/x/image/math/fixed"
)

// TouchMenuItem is one action button in a floating touch action pill
// (for example Copy, Cut, Paste, or Select All).
type TouchMenuItem struct {
	Label   string
	Accent  bool
	OnClick func()
}

// TouchHandle locates one selection endpoint in root pixel coordinates.
type TouchHandle struct {
	X, YTop, YBot float32
}

// TouchHandles describes a pair of start/end selection drag handles painted
// and hit-tested on the top-level window root (outside scroll clips and blur).
type TouchHandles struct {
	Start, End TouchHandle
	Color      color.NRGBA
	OnStart    func(isStart bool, rootPt image.Point)
	OnDrag     func(isStart bool, rootPt image.Point)
	OnEnd      func()
}

type touchPillButton struct {
	tag     uint8
	pressed bool
	ptrID   pointer.ID
}

type touchOverlayState struct {
	hasPill       bool
	pillAnchor    image.Rectangle // root pixel coordinates
	pillItems     []TouchMenuItem
	pillKeepFocus event.Tag
	pillKeepIME   bool
	pillDismiss   func()
	pillBgTag     uint8
	pillButtons   []touchPillButton

	hasHandles      bool
	handles         TouchHandles
	handleKeepFocus event.Tag
	handleTag       uint8
	handleDragging  int // 0=none, 1=start, 2=end
	handlePtrID     pointer.ID

	hasMag       bool
	magCaret     image.Point // root pixel coordinates
	magBoxTopY   int         // root pixel coordinates
	magBefore    string
	magAfter     string
	magEmptyHint string
	magSelBefore int // runes of magBefore highlighted (trailing)
	magSelAfter  int // runes of magAfter highlighted (leading)
	magSelBg     color.NRGBA
}

func activeTouchFace() font.Typeface {
	if theme.Material != nil && theme.Material.Face != "" {
		return theme.Material.Face
	}
	return theme.Face
}

func (r *RootWidget) touchHost() *RootWidget {
	if r.e.touchHost != nil {
		return r.e.touchHost
	}
	return r
}

func (r *RootWidget) hasTouchOverlay() bool {
	return r.touchOverlay != nil && (r.touchOverlay.hasPill || r.touchOverlay.hasMag || r.touchOverlay.hasHandles)
}

// HasTouchOverlay reports whether a floating touch action pill, selection
// handle, or caret magnifier is currently visible on this root (for example so
// a platform Back button can dismiss it before navigating).
func (r *RootWidget) HasTouchOverlay() bool {
	return r.touchHost().hasTouchOverlay()
}

// DismissTouchOverlay closes any visible floating touch action pill or touch
// selection overlay on this root.
func (r *RootWidget) DismissTouchOverlay() {
	host := r.touchHost()
	if host.touchOverlay == nil {
		return
	}
	if fn := host.touchOverlay.pillDismiss; fn != nil {
		fn()
	}
	host.touchOverlay.hasPill = false
	host.touchOverlay.hasMag = false
	host.touchOverlay.hasHandles = false
	host.touchOverlay.handleDragging = 0
	host.touchOverlay.pillDismiss = nil
}

func (r *RootWidget) beginTouchOverlay() {
	if r.e.touchHost != nil || r.touchOverlay == nil {
		return
	}
	r.touchOverlay.hasPill = false
	r.touchOverlay.pillItems = r.touchOverlay.pillItems[:0]
	r.touchOverlay.pillKeepFocus = nil
	r.touchOverlay.pillKeepIME = false
	r.touchOverlay.pillDismiss = nil
	r.touchOverlay.hasHandles = false
	r.touchOverlay.handleKeepFocus = nil
	r.touchOverlay.hasMag = false
}

func (r *RootWidget) ensureTouchOverlay() *touchOverlayState {
	if r.touchOverlay == nil {
		r.touchOverlay = new(touchOverlayState)
	}
	return r.touchOverlay
}

func (r *RootWidget) setTouchPill(anchor image.Rectangle, items []TouchMenuItem, keepFocus event.Tag, keepIME bool, onDismiss func()) {
	if len(items) == 0 {
		return
	}
	ov := r.ensureTouchOverlay()
	ov.hasPill = true
	ov.pillAnchor = anchor
	ov.pillItems = append(ov.pillItems[:0], items...)
	ov.pillKeepFocus = keepFocus
	ov.pillKeepIME = keepIME
	ov.pillDismiss = onDismiss
	if len(ov.pillButtons) < len(items) {
		extra := make([]touchPillButton, len(items)-len(ov.pillButtons))
		ov.pillButtons = append(ov.pillButtons, extra...)
	}
}

func (r *RootWidget) setTouchHandles(handles TouchHandles, keepFocus event.Tag, onDismiss func()) {
	ov := r.ensureTouchOverlay()
	ov.hasHandles = true
	ov.handles = handles
	ov.handleKeepFocus = keepFocus
	if ov.pillDismiss == nil {
		ov.pillDismiss = onDismiss
	}
}

func (r *RootWidget) setTouchMagnifier(caret image.Point, boxTopY int, before, after, emptyHint string, selBefore, selAfter int, selBg color.NRGBA) {
	ov := r.ensureTouchOverlay()
	ov.hasMag = true
	ov.magCaret = caret
	ov.magBoxTopY = boxTopY
	ov.magBefore = before
	ov.magAfter = after
	ov.magEmptyHint = emptyHint
	ov.magSelBefore = selBefore
	ov.magSelAfter = selAfter
	ov.magSelBg = selBg
}

// ShowTouchPill schedules a floating touch action pill (such as Copy / Select All)
// on the top-level window root above anchor (in root pixel coordinates), so it is
// never clipped by enclosing scroll containers. An optional onDismiss callback
// runs if the host calls DismissTouchOverlay.
func (cx *Context) ShowTouchPill(anchor image.Rectangle, items []TouchMenuItem, onDismiss ...func()) {
	if cx == nil || cx.root == nil || len(items) == 0 {
		return
	}
	var dismiss func()
	if len(onDismiss) > 0 {
		dismiss = onDismiss[0]
	}
	host := cx.root.touchHost()
	var keepFocus event.Tag
	if host.touchOverlay != nil && host.touchOverlay.hasHandles {
		keepFocus = host.touchOverlay.handleKeepFocus
	}
	host.setTouchPill(anchor, items, keepFocus, false, dismiss)
}

// ShowTouchHandles registers start/end teardrop selection handles on the
// top-level window root so they are never clipped by scroll/text bounds and
// touching a handle never triggers root blur.
func (cx *Context) ShowTouchHandles(handles TouchHandles, keepFocus event.Tag, onDismiss ...func()) {
	if cx == nil || cx.root == nil {
		return
	}
	var dismiss func()
	if len(onDismiss) > 0 {
		dismiss = onDismiss[0]
	}
	cx.root.touchHost().setTouchHandles(handles, keepFocus, dismiss)
}

// ShowTouchMagnifier schedules a floating caret preview loupe on the top-level
// window root above caret / boxTopY (in root pixel coordinates).
func (cx *Context) ShowTouchMagnifier(caret image.Point, boxTopY int, before, after, emptyHint string) {
	if cx == nil || cx.root == nil {
		return
	}
	cx.root.touchHost().setTouchMagnifier(caret, boxTopY, before, after, emptyHint, 0, 0, color.NRGBA{})
}

// ShowTouchSelectionMagnifier schedules a zoomed selection loupe showing
// highlighted text around caret in runes.
func (cx *Context) ShowTouchSelectionMagnifier(caret image.Point, boxTopY int, runes []rune, caretIdx, selLo, selHi int, selBg color.NRGBA) {
	if cx == nil || cx.root == nil {
		return
	}
	before, after, selBefore, selAfter := touchSelectionWindow(runes, caretIdx, selLo, selHi, 14)
	cx.root.touchHost().setTouchMagnifier(caret, boxTopY, before, after, "", selBefore, selAfter, selBg)
}

func sanitizeTouchPreviewRunes(rs []rune) string {
	out := make([]rune, len(rs))
	for i, r := range rs {
		switch r {
		case '\n', '\r', '\t':
			out[i] = ' '
		default:
			if unicode.IsControl(r) {
				out[i] = ' '
			} else {
				out[i] = r
			}
		}
	}
	return string(out)
}

// TouchPreviewWindow returns short single-line context slices immediately before
// and after caret inside runes, suitable for a floating caret magnifier bubble.
func TouchPreviewWindow(runes []rune, caret, window int) (before, after string) {
	if window <= 0 {
		window = 14
	}
	caret = max(0, min(len(runes), caret))
	lo := max(0, caret-window)
	hi := min(len(runes), caret+window)
	before = sanitizeTouchPreviewRunes(runes[lo:caret])
	after = sanitizeTouchPreviewRunes(runes[caret:hi])
	return before, after
}

func touchSelectionWindow(runes []rune, caret, selLo, selHi, window int) (before, after string, selBefore, selAfter int) {
	if window <= 0 {
		window = 14
	}
	caret = max(0, min(len(runes), caret))
	lo := caret
	for lo > 0 && runes[lo-1] != '\n' && caret-lo < window {
		lo--
	}
	hi := caret
	for hi < len(runes) && runes[hi] != '\n' && hi-caret < window {
		hi++
	}
	before = sanitizeTouchPreviewRunes(runes[lo:caret])
	after = sanitizeTouchPreviewRunes(runes[caret:hi])
	if selLo < selHi {
		if selLo < caret && selHi > lo {
			selBefore = min(caret, selHi) - max(lo, selLo)
		}
		if selHi > caret && selLo < hi {
			selAfter = min(hi, selHi) - max(caret, selLo)
		}
	}
	return before, after, max(0, selBefore), max(0, selAfter)
}

// TouchWordBounds returns an initial [start, end) rune selection range around
// idx for a touch long-press, picking an ASCII/Latin word or a short CJK span.
func TouchWordBounds(runes []rune, idx int) (int, int) {
	n := len(runes)
	if n == 0 {
		return 0, 0
	}
	if idx >= n {
		idx = n - 1
	}
	if idx < 0 {
		idx = 0
	}
	isASCIIWord := func(r rune) bool {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.'
	}
	isCJK := func(r rune) bool {
		return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
	}
	r := runes[idx]
	switch {
	case isASCIIWord(r):
		lo, hi := idx, idx+1
		for lo > 0 && isASCIIWord(runes[lo-1]) {
			lo--
		}
		for hi < n && isASCIIWord(runes[hi]) {
			hi++
		}
		return lo, hi
	case isCJK(r):
		hi := min(n, idx+2)
		if hi == idx+1 && idx > 0 && isCJK(runes[idx-1]) {
			return idx - 1, hi
		}
		return idx, hi
	default:
		return idx, min(n, idx+1)
	}
}

// TouchHandleCenter returns the center of the circular teardrop bulb for a
// selection handle anchored at (x, yBot).
func TouchHandleCenter(x, yBot, radius float32, isStart bool) f32.Point {
	cx := x + radius
	if isStart {
		cx = x - radius
	}
	return f32.Pt(cx, yBot+radius)
}

// DrawTouchHandle draws a vertical caret stem and teardrop drag handle at
// (x, yTop..yBot). A transparent clr falls back to theme.Primary.
func DrawTouchHandle(gtx core.C, x, yTop, yBot, radius float32, isStart bool, clr color.NRGBA) {
	if clr.A == 0 {
		clr = theme.Primary
	}
	stemW := max(2, gtx.Dp(2))
	sx := int(math.Round(float64(x))) - stemW/2
	stem := image.Rect(sx, int(math.Floor(float64(yTop))), sx+stemW, int(math.Ceil(float64(yBot))))
	paint.FillShape(gtx.Ops, clr, clip.Rect(stem).Op())

	center := TouchHandleCenter(x, yBot, radius, isStart)
	var p clip.Path
	p.Begin(gtx.Ops)
	const k = float32(0.55228475)
	if isStart {
		tip := f32.Pt(x, yBot)
		p.MoveTo(tip)
		p.LineTo(f32.Pt(x, center.Y))
		p.CubeTo(f32.Pt(x, center.Y+radius*k), f32.Pt(center.X+radius*k, center.Y+radius), f32.Pt(center.X, center.Y+radius))
		p.CubeTo(f32.Pt(center.X-radius*k, center.Y+radius), f32.Pt(center.X-radius, center.Y+radius*k), f32.Pt(center.X-radius, center.Y))
		p.CubeTo(f32.Pt(center.X-radius, center.Y-radius*k), f32.Pt(center.X-radius*k, yBot), f32.Pt(center.X, yBot))
		p.LineTo(tip)
	} else {
		tip := f32.Pt(x, yBot)
		p.MoveTo(tip)
		p.LineTo(f32.Pt(center.X, yBot))
		p.CubeTo(f32.Pt(center.X+radius*k, yBot), f32.Pt(center.X+radius, center.Y-radius*k), f32.Pt(center.X+radius, center.Y))
		p.CubeTo(f32.Pt(center.X+radius, center.Y+radius*k), f32.Pt(center.X+radius*k, center.Y+radius), f32.Pt(center.X, center.Y+radius))
		p.CubeTo(f32.Pt(center.X-radius*k, center.Y+radius), f32.Pt(x, center.Y+radius*k), f32.Pt(x, center.Y))
		p.LineTo(tip)
	}
	p.Close()
	paint.FillShape(gtx.Ops, clr, clip.Outline{Path: p.End()}.Op())
}

func (r *RootWidget) paintTouchOverlay(gtx core.C, maxSize image.Point) {
	if r.e.touchHost != nil || r.touchOverlay == nil {
		return
	}
	ov := r.touchOverlay
	if ov.hasHandles {
		r.paintTouchHandlesOverlay(gtx, ov)
	} else {
		ov.handleDragging = 0
	}
	if ov.hasMag {
		r.paintTouchMagnifier(gtx, maxSize, ov)
		return
	}
	if ov.hasPill && len(ov.pillItems) > 0 {
		r.paintTouchPill(gtx, maxSize, ov)
	} else {
		for i := range ov.pillButtons {
			ov.pillButtons[i].pressed = false
		}
	}
}

func (r *RootWidget) paintTouchHandlesOverlay(gtx core.C, ov *touchOverlayState) {
	h := ov.handles
	handleRadius := float32(gtx.Dp(8.5))
	hitRadius := float32(gtx.Dp(36))
	hr2 := hitRadius * hitRadius
	startCenter := TouchHandleCenter(h.Start.X, h.Start.YBot, handleRadius, true)
	endCenter := TouchHandleCenter(h.End.X, h.End.YBot, handleRadius, false)

	if gtx.Enabled() {
		for {
			ev, ok := gtx.Event(pointer.Filter{
				Target: &ov.handleTag,
				Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
			})
			if !ok {
				break
			}
			pe, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			if pe.Kind == pointer.Cancel {
				if ov.handleDragging != 0 && cancelMatchesPointer(pe, ov.handlePtrID) {
					ov.handleDragging = 0
					if ov.handleKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.handleKeepFocus})
					}
					if h.OnEnd != nil {
						fn := h.OnEnd
						core.Call(gtx, fn)
					}
				}
				continue
			}
			if pe.Source != pointer.Touch {
				continue
			}
			pt := pe.Position
			switch pe.Kind {
			case pointer.Press:
				dStart := dist2Touch(pt, startCenter)
				dEnd := dist2Touch(pt, endCenter)
				switch {
				case dStart <= hr2 && dStart <= dEnd:
					ov.handleDragging = 1
					ov.handlePtrID = pe.PointerID
					if ov.handleKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.handleKeepFocus})
					}
					gtx.Execute(pointer.GrabCmd{Tag: &ov.handleTag, ID: pe.PointerID})
					if h.OnStart != nil {
						fn := h.OnStart
						core.Call(gtx, func() { fn(true, pt.Round()) })
					}
				case dEnd <= hr2:
					ov.handleDragging = 2
					ov.handlePtrID = pe.PointerID
					if ov.handleKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.handleKeepFocus})
					}
					gtx.Execute(pointer.GrabCmd{Tag: &ov.handleTag, ID: pe.PointerID})
					if h.OnStart != nil {
						fn := h.OnStart
						core.Call(gtx, func() { fn(false, pt.Round()) })
					}
				}
			case pointer.Drag:
				if ov.handleDragging == 0 || pe.PointerID != ov.handlePtrID {
					continue
				}
				if ov.handleKeepFocus != nil {
					gtx.Execute(key.FocusCmd{Tag: ov.handleKeepFocus})
				}
				isStart := ov.handleDragging == 1
				if h.OnDrag != nil {
					fn := h.OnDrag
					core.Call(gtx, func() { fn(isStart, pt.Round()) })
				}
			case pointer.Release:
				if ov.handleDragging != 0 && pe.PointerID == ov.handlePtrID {
					ov.handleDragging = 0
					if ov.handleKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.handleKeepFocus})
					}
					if h.OnEnd != nil {
						fn := h.OnEnd
						core.Call(gtx, fn)
					}
				}
			}
		}
	}

	DrawTouchHandle(gtx, h.Start.X, h.Start.YTop, h.Start.YBot, handleRadius, true, h.Color)
	DrawTouchHandle(gtx, h.End.X, h.End.YTop, h.End.YBot, handleRadius, false, h.Color)

	hr := int(math.Ceil(float64(hitRadius)))
	for _, c := range []f32.Point{startCenter, endCenter} {
		cxPt, cyPt := int(math.Round(float64(c.X))), int(math.Round(float64(c.Y)))
		box := image.Rect(cxPt-hr, cyPt-hr, cxPt+hr, cyPt+hr)
		area := clip.Rect(box).Push(gtx.Ops)
		event.Op(gtx.Ops, &ov.handleTag)
		area.Pop()
	}
}

func (r *RootWidget) paintTouchMagnifier(gtx core.C, maxSize image.Point, ov *touchOverlayState) {
	sh := theme.Material.Shaper
	if sh == nil {
		return
	}
	face := activeTouchFace()
	empty := ov.magBefore == "" && ov.magAfter == ""

	// When empty (e.g. holding an empty input), draw a compact hint pill with
	// the active CJK-capable theme face.
	if empty {
		padX := gtx.Dp(12)
		pillH := gtx.Dp(38)
		caretW := max(2, gtx.Dp(2))
		caretH := gtx.Dp(18)
		gap := gtx.Dp(6)
		var hintLb material.LabelStyle
		var hintSz image.Point
		contentW := caretW
		if ov.magEmptyHint != "" {
			hintLb = material.Label(theme.Material, unit.Sp(12), ov.magEmptyHint)
			hintLb.Font.Typeface = face
			hintLb.Font.Weight = font.Medium
			hintLb.Color = theme.Muted
			hintLb.MaxLines = 1
			m := gtx.Disabled()
			m.Constraints = layout.Constraints{Max: image.Pt(max(1, maxSize.X-padX*4), pillH)}
			var scratch op.Ops
			m.Ops = &scratch
			hintSz = hintLb.Layout(m).Size
			contentW += gap + hintSz.X
		}
		pillW := min(max(1, maxSize.X-gtx.Dp(24)), contentW+padX*2)
		margin := gtx.Dp(12)
		left := max(margin, min(max(margin, maxSize.X-pillW-margin), ov.magCaret.X-pillW/2))
		top := ov.magBoxTopY - pillH - gtx.Dp(14)
		if top < gtx.Dp(10) {
			top = min(max(gtx.Dp(10), maxSize.Y-pillH-gtx.Dp(10)), ov.magCaret.Y+gtx.Dp(34))
		}
		rect := image.Rect(0, 0, pillW, pillH)
		rad := corners{pillH / 2, pillH / 2, pillH / 2, pillH / 2}
		defer op.Offset(image.Pt(left, top)).Push(gtx.Ops).Pop()
		r.e.paintShadow(theme.ElevationMd, color.NRGBA{A: 36}, 6, rect, rad)
		paint.FillShape(gtx.Ops, theme.Surface, rad.rrect(rect).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, theme.Primary, clip.Stroke{Path: rad.rrect(rect).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())

		x := padX
		cy := (pillH - caretH) / 2
		paint.FillShape(gtx.Ops, theme.Primary, clip.UniformRRect(image.Rect(x, cy, x+caretW, cy+caretH), gtx.Dp(1)).Op(gtx.Ops))
		if ov.magEmptyHint != "" {
			tr := op.Offset(image.Pt(x+caretW+gap, (pillH-hintSz.Y)/2)).Push(gtx.Ops)
			g := gtx
			g.Constraints = layout.Constraints{Max: hintSz}
			hintLb.Layout(g)
			tr.Pop()
		}
		return
	}

	// Zoomed floating pill magnifier centered on the active caret, using the
	// active theme typeface so CJK and Latin render with zero tofu glyphs.
	loupeW := min(gtx.Dp(184), max(gtx.Dp(120), maxSize.X-gtx.Dp(24)))
	loupeH := gtx.Dp(46)
	loupeR := loupeH / 2
	gapAbove := gtx.Dp(48)

	margin := gtx.Dp(10)
	left := max(margin, min(max(margin, maxSize.X-loupeW-margin), ov.magCaret.X-loupeW/2))
	top := ov.magBoxTopY - gapAbove - loupeH
	if top < gtx.Dp(8) {
		top = min(max(gtx.Dp(8), maxSize.Y-loupeH-gtx.Dp(8)), ov.magCaret.Y+gtx.Dp(34))
	}
	rect := image.Rect(0, 0, loupeW, loupeH)
	rad := corners{loupeR, loupeR, loupeR, loupeR}

	snippet := ov.magBefore + ov.magAfter
	beforeRunes := len([]rune(ov.magBefore))
	zoomSp := unit.Sp(float32(theme.BodySize) * 1.25)
	if zoomSp < 17 {
		zoomSp = 17
	}
	px := gtx.Sp(zoomSp)
	sh.LayoutString(text.Parameters{
		Font:            font.Font{Typeface: face, Weight: font.Normal},
		PxPerEm:         fixed.I(px),
		MaxWidth:        1 << 20,
		LineHeight:      fixed.I(int(math.Round(float64(px) * 1.2))),
		LineHeightScale: 1,
	}, snippet)

	var glyphs []text.Glyph
	var clusters []touchShapedCluster
	var cStartX, cAdv fixed.Int26_6
	cOpen := false
	runeCursor := 0
	var minTop, maxBot int
	hasGlyph := false
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		top := int(g.Y) - g.Ascent.Ceil()
		bot := int(g.Y) + g.Descent.Ceil()
		if !hasGlyph {
			hasGlyph = true
			minTop = top
			maxBot = bot
		} else {
			minTop = min(minTop, top)
			maxBot = max(maxBot, bot)
		}
		glyphs = append(glyphs, g)
		if !cOpen {
			cStartX = g.X
			cAdv = 0
			cOpen = true
		}
		cAdv += g.Advance
		if g.Flags&text.FlagClusterBreak != 0 {
			if nR := int(g.Runes); nR > 0 {
				x0 := float32(cStartX) / 64.0
				x1 := float32(cStartX+cAdv) / 64.0
				if x1 < x0 {
					x0, x1 = x1, x0
				}
				clusters = append(clusters, touchShapedCluster{
					runeStart: runeCursor,
					runeEnd:   runeCursor + nR,
					x0:        x0,
					x1:        x1,
				})
				runeCursor += nR
			}
			cOpen = false
		}
	}

	xAtRune := func(idx int) float32 {
		if len(clusters) == 0 {
			return 0
		}
		for _, c := range clusters {
			if idx <= c.runeStart {
				return c.x0
			}
			if idx < c.runeEnd {
				return c.x0 + (c.x1-c.x0)*float32(idx-c.runeStart)/float32(c.runeEnd-c.runeStart)
			}
		}
		return clusters[len(clusters)-1].x1
	}

	caretLocalX := xAtRune(beforeRunes)

	defer op.Offset(image.Pt(left, top)).Push(gtx.Ops).Pop()
	r.e.paintShadow(theme.ElevationMd, color.NRGBA{A: 36}, 6, rect, rad)
	paint.FillShape(gtx.Ops, theme.Surface, rad.rrect(rect).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, theme.Border, clip.Stroke{Path: rad.rrect(rect).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())

	innerClip := clip.UniformRRect(rect.Inset(gtx.Dp(2)), max(4, loupeR-gtx.Dp(2))).Push(gtx.Ops)
	centerX := float32(loupeW) * 0.5
	textX := centerX - caretLocalX

	if ov.magSelBefore > 0 || ov.magSelAfter > 0 {
		selLo := max(0, beforeRunes-ov.magSelBefore)
		selHi := min(runeCursor, beforeRunes+ov.magSelAfter)
		if selLo < selHi {
			sx0 := xAtRune(selLo)
			sx1 := xAtRune(selHi)
			selClr := ov.magSelBg
			if selClr.A == 0 {
				selClr = theme.Highlight
			}
			hr := image.Rect(int(math.Floor(float64(textX+sx0))), gtx.Dp(7), int(math.Ceil(float64(textX+sx1))), loupeH-gtx.Dp(7))
			if hr.Dx() > 0 {
				paint.FillShape(gtx.Ops, selClr, clip.UniformRRect(hr, gtx.Dp(4)).Op(gtx.Ops))
			}
		}
	}

	if len(glyphs) > 0 {
		textH := float32(maxBot - minTop)
		textY := (float32(loupeH)-textH)*0.5 - float32(minTop)
		originPt := f32.Pt(textX+float32(glyphs[0].X)/64.0, textY+float32(glyphs[0].Y))
		theme.PaintGlyphs(gtx.Ops, sh, glyphs, theme.Text, originPt)
	}

	cw := max(2, gtx.Dp(2))
	cx := int(math.Round(float64(centerX)))
	paint.FillShape(gtx.Ops, theme.Primary, clip.Rect(image.Rect(cx-cw/2, gtx.Dp(8), cx+cw/2+cw%2, loupeH-gtx.Dp(8))).Op())
	innerClip.Pop()
}

func (r *RootWidget) paintTouchPill(gtx core.C, maxSize image.Point, ov *touchOverlayState) {
	face := activeTouchFace()
	padOuter := gtx.Dp(4)
	btnPadX := gtx.Dp(15)
	btnH := gtx.Dp(40)
	pillH := btnH + gtx.Dp(2)
	divW := max(1, gtx.Dp(1))
	divH := gtx.Dp(18)
	fontSize := unit.Sp(13)

	type measuredBtn struct {
		lb   material.LabelStyle
		sz   image.Point
		btnW int
	}
	measured := make([]measuredBtn, len(ov.pillItems))
	totalW := padOuter * 2
	for i, it := range ov.pillItems {
		lb := material.Label(theme.Material, fontSize, it.Label)
		lb.Font.Typeface = face
		lb.MaxLines = 1
		if it.Accent {
			lb.Color = theme.PrimaryText
			lb.Font.Weight = font.Bold
		} else {
			lb.Color = theme.Text
			lb.Font.Weight = font.Medium
		}
		m := gtx.Disabled()
		m.Constraints = layout.Constraints{Max: image.Pt(max(1, maxSize.X), btnH)}
		var scratch op.Ops
		m.Ops = &scratch
		d := lb.Layout(m)
		w := d.Size.X + btnPadX*2
		measured[i] = measuredBtn{lb: lb, sz: d.Size, btnW: w}
		totalW += w
		if i > 0 {
			totalW += divW
		}
	}

	margin := gtx.Dp(12)
	cx := (ov.pillAnchor.Min.X + ov.pillAnchor.Max.X) / 2
	left := cx - totalW/2
	left = max(margin, min(max(margin, maxSize.X-totalW-margin), left))
	top := ov.pillAnchor.Min.Y - pillH - gtx.Dp(12)
	if top < gtx.Dp(8) {
		top = min(max(gtx.Dp(8), maxSize.Y-pillH-gtx.Dp(8)), ov.pillAnchor.Max.Y+gtx.Dp(34))
	}

	pillRect := image.Rect(0, 0, totalW, pillH)
	rad := corners{pillH / 2, pillH / 2, pillH / 2, pillH / 2}

	defer op.Offset(image.Pt(left, top)).Push(gtx.Ops).Pop()
	r.e.paintShadow(theme.ElevationMd, color.NRGBA{A: 36}, 6, pillRect, rad)
	paint.FillShape(gtx.Ops, theme.Surface, rad.rrect(pillRect).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, theme.Border, clip.Stroke{Path: rad.rrect(pillRect).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())

	// Absorb touches across the entire pill so tapping near the rounded edge,
	// outer padding, or divider never leaks through to the root blur handler
	// and dismisses selection without copying.
	if gtx.Enabled() {
		for {
			ev, ok := gtx.Event(pointer.Filter{
				Target: &ov.pillBgTag,
				Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
			})
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok && pe.Source == pointer.Touch && (pe.Kind == pointer.Press || pe.Kind == pointer.Release) && ov.pillKeepFocus != nil {
				gtx.Execute(key.FocusCmd{Tag: ov.pillKeepFocus})
				if ov.pillKeepIME {
					gtx.Execute(key.SoftKeyboardCmd{Show: true})
				}
			}
		}
	}
	pillArea := clip.Rect(pillRect).Push(gtx.Ops)
	event.Op(gtx.Ops, &ov.pillBgTag)
	pillArea.Pop()

	x := padOuter
	btnY := (pillH - btnH) / 2
	for i, it := range ov.pillItems {
		if i > 0 {
			dy := (pillH - divH) / 2
			paint.FillShape(gtx.Ops, theme.Border, clip.Rect(image.Rect(x, dy, x+divW, dy+divH)).Op())
			x += divW
		}
		mb := measured[i]
		btn := &ov.pillButtons[i]
		btnRect := image.Rect(x, btnY, x+mb.btnW, btnY+btnH)
		// Gapless hit rect covering outer padding, rounded corners, and divider
		// so thumb taps near button edges always register reliably.
		hitMinX, hitMaxX := x, x+mb.btnW
		if i == 0 {
			hitMinX = 0
		} else {
			hitMinX -= divW
		}
		if i == len(ov.pillItems)-1 {
			hitMaxX = totalW
		}
		hitRect := image.Rect(hitMinX, 0, hitMaxX, pillH)

		if gtx.Enabled() {
			for {
				ev, ok := gtx.Event(pointer.Filter{
					Target: &btn.tag,
					Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
				})
				if !ok {
					break
				}
				pe, ok := ev.(pointer.Event)
				if !ok {
					continue
				}
				if pe.Kind == pointer.Cancel {
					if btn.pressed && cancelMatchesPointer(pe, btn.ptrID) {
						btn.pressed = false
					}
					continue
				}
				if pe.Source != pointer.Touch {
					continue
				}
				switch pe.Kind {
				case pointer.Press:
					btn.pressed = true
					btn.ptrID = pe.PointerID
					gtx.Execute(pointer.GrabCmd{Tag: &btn.tag, ID: pe.PointerID})
					if ov.pillKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.pillKeepFocus})
						if ov.pillKeepIME {
							gtx.Execute(key.SoftKeyboardCmd{Show: true})
						}
					}
				case pointer.Release:
					if !btn.pressed || pe.PointerID != btn.ptrID {
						continue
					}
					btn.pressed = false
					if ov.pillKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.pillKeepFocus})
						if ov.pillKeepIME {
							gtx.Execute(key.SoftKeyboardCmd{Show: true})
						}
					}
					if it.OnClick != nil {
						fn := it.OnClick
						core.Call(gtx, fn)
					}
				}
			}
		}

		hitArea := clip.Rect(hitRect).Push(gtx.Ops)
		event.Op(gtx.Ops, &btn.tag)
		core.Role("button").Add(gtx.Ops)
		semantic.LabelOp(it.Label).Add(gtx.Ops)
		semantic.EnabledOp(true).Add(gtx.Ops)
		hitArea.Pop()

		btnArea := clip.UniformRRect(btnRect, btnH/2).Push(gtx.Ops)
		if btn.pressed {
			paint.Fill(gtx.Ops, theme.Subtle)
		}
		tx := x + (mb.btnW-mb.sz.X)/2
		ty := btnY + (btnH-mb.sz.Y)/2
		tr := op.Offset(image.Pt(tx, ty)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: mb.sz}
		mb.lb.Layout(g)
		tr.Pop()
		btnArea.Pop()

		x += mb.btnW
	}
}
