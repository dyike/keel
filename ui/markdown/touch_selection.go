package markdown

import (
	"image"
	"math"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
)

const mdTouchHoldDelay = 350 * time.Millisecond

type mdTouchState struct {
	handleTag uint8

	pressing  bool
	pressID   pointer.ID
	pressPt   image.Point
	lastPt    image.Point
	pressTime time.Time

	active      bool
	drag        int // 0=none, 1=start handle, 2=end handle, 3=long-press sweep
	dragID      pointer.ID
	activeCaret int
}

func (s *documentSelection) ensureTouch() *mdTouchState {
	if s.touch == nil {
		s.touch = new(mdTouchState)
	}
	return s.touch
}

func (s *documentSelection) clearTouch() {
	if s.touch == nil {
		return
	}
	s.touch.pressing = false
	s.touch.active = false
	s.touch.drag = 0
}

// caretPoint maps a document rune index to exact pixel coordinates (x, yTop, yBot)
// in the document's local coordinate space using the real shaped richText pieces.
func (s *documentSelection) caretPoint(idx int) (x, yTop, yBot float32, ok bool) {
	if len(s.parts) == 0 {
		return 0, 0, 0, false
	}
	pieceCaret := func(p selectionPart, local int) (float32, float32, float32, bool) {
		pieces := p.r.rt.pieces
		if len(pieces) == 0 {
			return float32(p.rect.Min.X), float32(p.rect.Min.Y), float32(p.rect.Max.Y), true
		}
		for _, pc := range pieces {
			if local <= pc.start {
				return float32(p.rect.Min.X + pc.rect.Min.X), float32(p.rect.Min.Y + pc.rect.Min.Y), float32(p.rect.Min.Y + pc.rect.Max.Y), true
			}
			if local <= pc.start+pc.runes {
				px := pc.xAt(local - pc.start)
				return float32(p.rect.Min.X + pc.rect.Min.X + px), float32(p.rect.Min.Y + pc.rect.Min.Y), float32(p.rect.Min.Y + pc.rect.Max.Y), true
			}
		}
		last := pieces[len(pieces)-1]
		return float32(p.rect.Min.X + last.rect.Max.X), float32(p.rect.Min.Y + last.rect.Min.Y), float32(p.rect.Min.Y + last.rect.Max.Y), true
	}

	for _, p := range s.parts {
		if idx <= p.start {
			return pieceCaret(p, 0)
		}
		if idx <= p.end {
			return pieceCaret(p, idx-p.start)
		}
	}
	last := s.parts[len(s.parts)-1]
	return pieceCaret(last, last.end-last.start)
}

func (s *documentSelection) handleTouchPointer(gtx core.C, e pointer.Event, pt image.Point) (claimedFocus bool) {
	t := s.ensureTouch()
	slop := gtx.Dp(10)
	slop2 := slop * slop

	switch e.Kind {
	case pointer.Press:
		if !s.contains(pt) {
			return false
		}
		t.pressing = true
		t.pressID = e.PointerID
		t.pressPt = pt
		t.lastPt = pt
		t.pressTime = gtx.Now
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(mdTouchHoldDelay)})
	case pointer.Drag:
		if t.drag == 3 && e.PointerID == t.dragID {
			s.pointerRoot = pt.Add(s.origin)
			s.applyTouchDrag(gtx, pt)
			return false
		}
		if t.pressing && e.PointerID == t.pressID {
			t.lastPt = pt
			d := pt.Sub(t.pressPt)
			if d.X*d.X+d.Y*d.Y > slop2 {
				t.pressing = false
			}
		}
	case pointer.Release, pointer.Cancel:
		if e.PointerID == t.pressID {
			t.pressing = false
		}
		if t.drag == 3 && e.PointerID == t.dragID {
			t.drag = 0
			s.dragging = false
			s.lastScroll = time.Time{}
			s.scrollCarry = 0
		}
	}
	return false
}

func (s *documentSelection) tickTouchHold(gtx core.C) bool {
	t := s.touch
	if t == nil || !t.pressing {
		return false
	}
	due := t.pressTime.Add(mdTouchHoldDelay)
	if gtx.Now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return false
	}
	t.pressing = false
	if len(s.text) == 0 {
		return false
	}
	idx := s.hit(t.lastPt)
	lo, hi := el.TouchWordBounds(s.text, idx)
	if lo >= hi {
		return false
	}
	s.all = false
	s.sel = [2]int{lo, hi}
	s.anchor = s.sel
	s.moved = true
	s.dragging = true
	s.dragged = true
	s.pointerRoot = t.lastPt.Add(s.origin)
	t.active = true
	t.drag = 3
	t.dragID = t.pressID
	t.activeCaret = hi
	gtx.Execute(key.FocusCmd{Tag: s})
	gtx.Execute(pointer.GrabCmd{Tag: s, ID: t.dragID})
	return true
}

func (s *documentSelection) applyTouchDrag(gtx core.C, pt image.Point) {
	t := s.touch
	if t == nil || t.drag == 0 {
		return
	}
	probe := pt
	if t.drag == 1 || t.drag == 2 {
		probe.Y -= gtx.Dp(12)
	}
	idx := s.hit(probe)
	switch t.drag {
	case 1:
		s.sel[0] = idx
		t.activeCaret = idx
	case 2:
		s.sel[1] = idx
		t.activeCaret = idx
	case 3:
		if idx < s.anchor[0] {
			s.sel = [2]int{idx, s.anchor[1]}
		} else if idx > s.anchor[1] {
			s.sel = [2]int{s.anchor[0], idx}
		} else {
			s.sel = s.anchor
		}
		t.activeCaret = idx
	}
}

func (s *documentSelection) updateTouchHandles(gtx core.C, inputOrigin image.Point) (changed bool) {
	t := s.touch
	if t == nil || !t.active {
		return false
	}
	lo, hi := s.selRange()
	if lo >= hi {
		t.active = false
		return false
	}
	handleRadius := float32(gtx.Dp(8.5))
	hitRadius := float32(gtx.Dp(32))
	hr2 := hitRadius * hitRadius
	sx, _, syBot, hasStart := s.caretPoint(lo)
	ex, _, eyBot, hasEnd := s.caretPoint(hi)
	startCenter := el.TouchHandleCenter(sx, syBot, handleRadius, true)
	endCenter := el.TouchHandleCenter(ex, eyBot, handleRadius, false)

	dist2 := func(a, b f32.Point) float32 {
		dx, dy := a.X-b.X, a.Y-b.Y
		return dx*dx + dy*dy
	}

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &t.handleTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pt := pe.Position.Round().Add(inputOrigin).Sub(s.origin)
		localPt := f32.Pt(float32(pt.X), float32(pt.Y))
		switch pe.Kind {
		case pointer.Press:
			dStart := dist2(localPt, startCenter)
			dEnd := dist2(localPt, endCenter)
			s.lastScroll = time.Time{}
			s.scrollCarry = 0
			s.pointerRoot = pt.Add(s.origin)
			switch {
			case hasStart && dStart <= hr2 && (!hasEnd || dStart <= dEnd):
				t.drag = 1
				s.sel = [2]int{lo, hi}
				t.activeCaret = lo
				t.dragID = pe.PointerID
				s.dragging, s.dragged = true, true
				gtx.Execute(key.FocusCmd{Tag: s})
				gtx.Execute(pointer.GrabCmd{Tag: &t.handleTag, ID: pe.PointerID})
				changed = true
			case hasEnd && dEnd <= hr2:
				t.drag = 2
				s.sel = [2]int{lo, hi}
				t.activeCaret = hi
				t.dragID = pe.PointerID
				s.dragging, s.dragged = true, true
				gtx.Execute(key.FocusCmd{Tag: s})
				gtx.Execute(pointer.GrabCmd{Tag: &t.handleTag, ID: pe.PointerID})
				changed = true
			}
		case pointer.Drag:
			if (t.drag != 1 && t.drag != 2) || pe.PointerID != t.dragID {
				continue
			}
			s.pointerRoot = pt.Add(s.origin)
			s.applyTouchDrag(gtx, pt)
			changed = true
		case pointer.Release, pointer.Cancel:
			if (t.drag == 1 || t.drag == 2) && pe.PointerID == t.dragID {
				t.drag = 0
				s.dragging = false
				s.lastScroll = time.Time{}
				s.scrollCarry = 0
				changed = true
			}
		}
	}
	return changed
}

func (s *documentSelection) paintTouchHandles(gtx core.C, cx *el.Context, onSelectAll func()) {
	t := s.touch
	if !gtx.Enabled() || t == nil || !t.active {
		return
	}
	lo, hi := s.selRange()
	if lo >= hi {
		return
	}
	sx, syTop, syBot, hasStart := s.caretPoint(lo)
	ex, eyTop, eyBot, hasEnd := s.caretPoint(hi)
	if !hasStart || !hasEnd {
		return
	}
	handleRadius := float32(gtx.Dp(8.5))
	el.DrawTouchHandle(gtx, sx, syTop, syBot, handleRadius, true, theme.Primary)
	el.DrawTouchHandle(gtx, ex, eyTop, eyBot, handleRadius, false, theme.Primary)

	hr := int(math.Ceil(float64(gtx.Dp(32))))
	for _, c := range []f32.Point{
		el.TouchHandleCenter(sx, syBot, handleRadius, true),
		el.TouchHandleCenter(ex, eyBot, handleRadius, false),
	} {
		cxPt, cyPt := int(math.Round(float64(c.X))), int(math.Round(float64(c.Y)))
		box := image.Rect(cxPt-hr, cyPt-hr, cxPt+hr, cyPt+hr)
		area := clip.Rect(box).Push(gtx.Ops)
		event.Op(gtx.Ops, &t.handleTag)
		area.Pop()
	}

	if t.drag != 0 {
		ax, ayTop, _, aok := s.caretPoint(t.activeCaret)
		if !aok {
			ax, ayTop = ex, eyTop
		}
		caretRoot := image.Pt(s.origin.X+int(math.Round(float64(ax))), s.origin.Y+int(math.Round(float64(ayTop))))
		before, after := el.TouchPreviewWindow(s.text, t.activeCaret, 9)
		cx.ShowTouchMagnifier(caretRoot, caretRoot.Y, before, after, "")
		return
	}

	minX := min(int(math.Floor(float64(sx))), int(math.Floor(float64(ex))))
	maxX := max(int(math.Ceil(float64(sx))), int(math.Ceil(float64(ex))))
	minY := min(int(math.Floor(float64(syTop))), int(math.Floor(float64(eyTop))))
	maxY := max(int(math.Ceil(float64(syBot))), int(math.Ceil(float64(eyBot))))
	anchor := image.Rect(s.origin.X+minX, s.origin.Y+minY, s.origin.X+maxX, s.origin.Y+maxY)

	str := locale.Current()
	items := []el.TouchMenuItem{
		{
			Label:  str.Copy,
			Accent: true,
			OnClick: func() {
				if text := s.selectedText(); text != "" {
					el.WriteClipboard(text)
				}
				s.clear()
			},
		},
	}
	if lo > 0 || hi < len(s.text) {
		items = append(items, el.TouchMenuItem{
			Label: str.SelectAll,
			OnClick: func() {
				s.all = true
				s.sel = [2]int{0, len(s.text)}
				t.activeCaret = len(s.text)
				if onSelectAll != nil {
					onSelectAll()
				}
			},
		})
	}
	cx.ShowTouchPill(anchor, items, s.clear)
}
