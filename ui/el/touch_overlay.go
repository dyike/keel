package el

import (
	"image"
	"image/color"
	"math"
	"strings"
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
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/gio/widget/material"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/theme"
)

// TouchMenuItem is one action button in a floating touch action pill
// (for example Copy, Cut, Paste, or Select All).
type TouchMenuItem struct {
	Label   string
	Accent  bool
	OnClick func()
}

type touchPillButton struct {
	tag     uint8
	pressed bool
}

type touchOverlayState struct {
	hasPill       bool
	pillAnchor    image.Rectangle // root pixel coordinates
	pillItems     []TouchMenuItem
	pillKeepFocus event.Tag
	pillKeepIME   bool
	pillDismiss   func()
	pillButtons   []touchPillButton

	hasMag       bool
	magCaret     image.Point // root pixel coordinates
	magBoxTopY   int         // root pixel coordinates
	magBefore    string
	magAfter     string
	magEmptyHint string
}

func (r *RootWidget) touchHost() *RootWidget {
	if r.e.touchHost != nil {
		return r.e.touchHost
	}
	return r
}

func (r *RootWidget) hasTouchOverlay() bool {
	return r.touchOverlay != nil && (r.touchOverlay.hasPill || r.touchOverlay.hasMag)
}

// HasTouchOverlay reports whether a floating touch action pill or caret
// magnifier is currently visible on this root (for example so a platform Back
// button can dismiss it before navigating).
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

func (r *RootWidget) setTouchMagnifier(caret image.Point, boxTopY int, before, after, emptyHint string) {
	ov := r.ensureTouchOverlay()
	ov.hasMag = true
	ov.magCaret = caret
	ov.magBoxTopY = boxTopY
	ov.magBefore = before
	ov.magAfter = after
	ov.magEmptyHint = emptyHint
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
	cx.root.touchHost().setTouchPill(anchor, items, nil, false, dismiss)
}

// ShowTouchMagnifier schedules a floating caret preview bubble on the top-level
// window root above caret / boxTopY (in root pixel coordinates).
func (cx *Context) ShowTouchMagnifier(caret image.Point, boxTopY int, before, after, emptyHint string) {
	if cx == nil || cx.root == nil {
		return
	}
	cx.root.touchHost().setTouchMagnifier(caret, boxTopY, before, after, emptyHint)
}

// TouchPreviewWindow returns short single-line context slices immediately before
// and after caret inside runes, suitable for a floating caret magnifier bubble.
func TouchPreviewWindow(runes []rune, caret, window int) (before, after string) {
	if window <= 0 {
		window = 9
	}
	caret = max(0, min(len(runes), caret))
	lo := max(0, caret-window)
	hi := min(len(runes), caret+window)
	before = strings.ReplaceAll(string(runes[lo:caret]), "\n", "↵")
	after = strings.ReplaceAll(string(runes[caret:hi]), "\n", "↵")
	if lo > 0 {
		before = "…" + before
	}
	if hi < len(runes) {
		after += "…"
	}
	return before, after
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
		// Pointed corner at top-right (x, yBot); rounded bottom-left, bottom-right, top-left.
		tip := f32.Pt(x, yBot)
		p.MoveTo(tip)
		p.LineTo(f32.Pt(x, center.Y))
		p.CubeTo(f32.Pt(x, center.Y+radius*k), f32.Pt(center.X+radius*k, center.Y+radius), f32.Pt(center.X, center.Y+radius))
		p.CubeTo(f32.Pt(center.X-radius*k, center.Y+radius), f32.Pt(center.X-radius, center.Y+radius*k), f32.Pt(center.X-radius, center.Y))
		p.CubeTo(f32.Pt(center.X-radius, center.Y-radius*k), f32.Pt(center.X-radius*k, yBot), f32.Pt(center.X, yBot))
		p.LineTo(tip)
	} else {
		// Pointed corner at top-left (x, yBot); rounded top-right, bottom-right, bottom-left.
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
	if ov.hasMag {
		r.paintTouchMagnifier(gtx, maxSize, ov)
		return
	}
	if ov.hasPill && len(ov.pillItems) > 0 {
		r.paintTouchPill(gtx, maxSize, ov)
	}
}

func (r *RootWidget) paintTouchMagnifier(gtx core.C, maxSize image.Point, ov *touchOverlayState) {
	padX := gtx.Dp(12)
	pillH := gtx.Dp(38)
	caretW := max(2, gtx.Dp(2))
	caretH := gtx.Dp(18)
	gap := gtx.Dp(6)
	fontSize := unit.Sp(14)
	hintSize := unit.Sp(12)

	measureLabel := func(s string, sp unit.Sp, bold bool, clr color.NRGBA) (material.LabelStyle, image.Point) {
		lb := material.Label(theme.Material, sp, s)
		lb.Color = clr
		lb.MaxLines = 1
		if bold {
			lb.Font.Weight = font.Medium
		}
		m := gtx.Disabled()
		m.Constraints = layout.Constraints{Max: image.Pt(max(1, maxSize.X-padX*4), pillH)}
		var scratch op.Ops
		m.Ops = &scratch
		d := lb.Layout(m)
		return lb, d.Size
	}

	empty := ov.magBefore == "" && ov.magAfter == ""
	var beforeLb, afterLb, hintLb material.LabelStyle
	var beforeSz, afterSz, hintSz image.Point
	contentW := caretW
	if empty {
		if ov.magEmptyHint != "" {
			hintLb, hintSz = measureLabel(ov.magEmptyHint, hintSize, true, theme.Muted)
			contentW += gap + hintSz.X
		}
	} else {
		if ov.magBefore != "" {
			beforeLb, beforeSz = measureLabel(ov.magBefore, fontSize, false, theme.Text)
			contentW += beforeSz.X
		}
		if ov.magAfter != "" {
			afterLb, afterSz = measureLabel(ov.magAfter, fontSize, false, theme.Text)
			contentW += afterSz.X
		}
	}

	pillW := contentW + padX*2
	maxW := max(1, maxSize.X-gtx.Dp(24))
	if pillW > maxW {
		pillW = maxW
	}
	margin := gtx.Dp(12)
	left := ov.magCaret.X - pillW/2
	left = max(margin, min(max(margin, maxSize.X-pillW-margin), left))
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
	if empty {
		cy := (pillH - caretH) / 2
		paint.FillShape(gtx.Ops, theme.Primary, clip.UniformRRect(image.Rect(x, cy, x+caretW, cy+caretH), gtx.Dp(1)).Op(gtx.Ops))
		x += caretW + gap
		if ov.magEmptyHint != "" {
			ty := (pillH - hintSz.Y) / 2
			tr := op.Offset(image.Pt(x, ty)).Push(gtx.Ops)
			g := gtx
			g.Constraints = layout.Constraints{Max: hintSz}
			hintLb.Layout(g)
			tr.Pop()
		}
		return
	}
	if ov.magBefore != "" {
		ty := (pillH - beforeSz.Y) / 2
		tr := op.Offset(image.Pt(x, ty)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: beforeSz}
		beforeLb.Layout(g)
		tr.Pop()
		x += beforeSz.X
	}
	cy := (pillH - caretH) / 2
	paint.FillShape(gtx.Ops, theme.Primary, clip.UniformRRect(image.Rect(x, cy, x+caretW, cy+caretH), gtx.Dp(1)).Op(gtx.Ops))
	x += caretW
	if ov.magAfter != "" {
		ty := (pillH - afterSz.Y) / 2
		tr := op.Offset(image.Pt(x, ty)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: afterSz}
		afterLb.Layout(g)
		tr.Pop()
	}
}

func (r *RootWidget) paintTouchPill(gtx core.C, maxSize image.Point, ov *touchOverlayState) {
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
	top := ov.pillAnchor.Min.Y - pillH - gtx.Dp(10)
	if top < gtx.Dp(8) {
		top = min(max(gtx.Dp(8), maxSize.Y-pillH-gtx.Dp(8)), ov.pillAnchor.Max.Y+gtx.Dp(14))
	}

	pillRect := image.Rect(0, 0, totalW, pillH)
	rad := corners{pillH / 2, pillH / 2, pillH / 2, pillH / 2}

	defer op.Offset(image.Pt(left, top)).Push(gtx.Ops).Pop()
	r.e.paintShadow(theme.ElevationMd, color.NRGBA{A: 36}, 6, pillRect, rad)
	paint.FillShape(gtx.Ops, theme.Surface, rad.rrect(pillRect).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, theme.Border, clip.Stroke{Path: rad.rrect(pillRect).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())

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

		if gtx.Enabled() {
			for {
				ev, ok := gtx.Event(pointer.Filter{
					Target: &btn.tag,
					Kinds:  pointer.Press | pointer.Release | pointer.Cancel,
				})
				if !ok {
					break
				}
				pe, ok := ev.(pointer.Event)
				if !ok {
					continue
				}
				switch pe.Kind {
				case pointer.Press:
					btn.pressed = true
					if ov.pillKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.pillKeepFocus})
						if ov.pillKeepIME {
							gtx.Execute(key.SoftKeyboardCmd{Show: true})
						}
					}
				case pointer.Release:
					wasPressed := btn.pressed
					btn.pressed = false
					if ov.pillKeepFocus != nil {
						gtx.Execute(key.FocusCmd{Tag: ov.pillKeepFocus})
						if ov.pillKeepIME {
							gtx.Execute(key.SoftKeyboardCmd{Show: true})
						}
					}
					if wasPressed && it.OnClick != nil {
						fn := it.OnClick
						core.Call(gtx, fn)
					}
				case pointer.Cancel:
					btn.pressed = false
				}
			}
		}

		btnArea := clip.UniformRRect(btnRect, btnH/2).Push(gtx.Ops)
		if btn.pressed {
			paint.Fill(gtx.Ops, theme.Subtle)
		}
		event.Op(gtx.Ops, &btn.tag)
		core.Role("button").Add(gtx.Ops)
		semantic.LabelOp(it.Label).Add(gtx.Ops)
		semantic.EnabledOp(true).Add(gtx.Ops)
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
