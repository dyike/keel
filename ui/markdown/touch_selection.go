package markdown

import (
	"image"
	"math"
	"time"

	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
)

const mdTouchHoldDelay = 500 * time.Millisecond

type mdTouchState struct {
	pressing     bool
	pressID      pointer.ID
	pressPt      image.Point
	pressRoot    image.Point
	pressOrigin  image.Point
	pressPartIdx int
	pressPartY   int
	lastPt       image.Point
	pressTime    time.Time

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

func (s *documentSelection) cancelTouch() {
	if s.touch == nil {
		return
	}
	s.touch.pressing = false
	if s.touch.drag == 3 {
		s.touch.drag = 0
		s.lastScroll = time.Time{}
		s.scrollCarry = 0
	}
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
	slop := gtx.Dp(8)
	slop2 := slop * slop
	rootPt := pt.Add(s.origin)

	switch e.Kind {
	case pointer.Press:
		if t.pressing && e.PointerID != t.pressID {
			// A second finger cancels any pending single-finger long-press.
			t.pressing = false
			return false
		}
		if !s.contains(pt) {
			return false
		}
		t.pressing = true
		t.pressID = e.PointerID
		t.pressPt = pt
		t.pressRoot = rootPt
		t.pressOrigin = s.origin
		t.pressPartIdx = -1
		for i, p := range s.parts {
			if pt.In(p.visible) {
				t.pressPartIdx = i
				t.pressPartY = p.rect.Min.Y
				break
			}
		}
		t.lastPt = pt
		t.pressTime = gtx.Now
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(mdTouchHoldDelay)})
	case pointer.Drag:
		if t.drag == 3 && e.PointerID == t.dragID {
			s.pointerRoot = rootPt
			s.applyTouchDrag(gtx, pt)
			return false
		}
		if t.pressing && e.PointerID == t.pressID {
			t.lastPt = pt
			d := rootPt.Sub(t.pressRoot)
			if d.X*d.X+d.Y*d.Y > slop2 {
				t.pressing = false
			}
		}
	case pointer.Release:
		if e.PointerID == t.pressID {
			t.pressing = false
		}
		if t.drag == 3 && e.PointerID == t.dragID {
			t.drag = 0
			s.dragging = false
			s.lastScroll = time.Time{}
			s.scrollCarry = 0
		}
	case pointer.Cancel:
		t.pressing = false
		if t.drag == 3 {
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
	// Cancel immediately if an enclosing scroll container moved this document
	// (for example during a drag scroll or inertial fling).
	drift := gtx.Dp(3)
	od := s.origin.Sub(t.pressOrigin)
	if od.X < -drift || od.X > drift || od.Y < -drift || od.Y > drift {
		t.pressing = false
		return false
	}
	if t.pressPartIdx >= 0 && t.pressPartIdx < len(s.parts) {
		dy := s.parts[t.pressPartIdx].rect.Min.Y - t.pressPartY
		if dy < -drift || dy > drift {
			t.pressing = false
			return false
		}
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

func (s *documentSelection) paintTouchHandles(gtx core.C, cx *el.Context, onUpdate func()) {
	t := s.touch
	if !gtx.Enabled() || t == nil || !t.active {
		return
	}
	lo, hi := s.selRange()
	if lo >= hi && t.drag == 0 {
		return
	}
	sx, syTop, syBot, hasStart := s.caretPoint(lo)
	ex, eyTop, eyBot, hasEnd := s.caretPoint(hi)
	if !hasStart || !hasEnd {
		return
	}

	probeLift := gtx.Dp(12)
	// Register start/end teardrop handles on the top-level window root so they
	// are never clipped by message/scroll bounds and touching a handle never
	// triggers root blur.
	cx.ShowTouchHandles(el.TouchHandles{
		Start: el.TouchHandle{
			X:    float32(s.origin.X) + sx,
			YTop: float32(s.origin.Y) + syTop,
			YBot: float32(s.origin.Y) + syBot,
		},
		End: el.TouchHandle{
			X:    float32(s.origin.X) + ex,
			YTop: float32(s.origin.Y) + eyTop,
			YBot: float32(s.origin.Y) + eyBot,
		},
		Color: theme.Primary,
		OnStart: func(isStart bool, rootPt image.Point) {
			l, r := s.selRange()
			s.sel = [2]int{l, r}
			s.dragging, s.dragged = true, true
			s.pointerRoot = rootPt
			s.lastScroll = time.Time{}
			s.scrollCarry = 0
			if isStart {
				t.drag = 1
				t.activeCaret = l
			} else {
				t.drag = 2
				t.activeCaret = r
			}
			if onUpdate != nil {
				onUpdate()
			}
		},
		OnDrag: func(isStart bool, rootPt image.Point) {
			s.pointerRoot = rootPt
			localPt := rootPt.Sub(s.origin)
			localPt.Y -= probeLift
			idx := s.hit(localPt)
			if isStart {
				t.drag = 1
				s.sel[0] = idx
			} else {
				t.drag = 2
				s.sel[1] = idx
			}
			t.activeCaret = idx
			if onUpdate != nil {
				onUpdate()
			}
		},
		OnEnd: func() {
			t.drag = 0
			s.dragging = false
			s.lastScroll = time.Time{}
			s.scrollCarry = 0
			l, r := s.selRange()
			if l == r && len(s.text) > 0 {
				if r < len(s.text) {
					r++
				} else if l > 0 {
					l--
				}
				s.sel = [2]int{l, r}
			}
			if onUpdate != nil {
				onUpdate()
			}
		},
	}, s, s.clear)

	if t.drag != 0 {
		ax, ayTop, _, aok := s.caretPoint(t.activeCaret)
		if !aok {
			ax, ayTop = ex, eyTop
		}
		caretRoot := image.Pt(s.origin.X+int(math.Round(float64(ax))), s.origin.Y+int(math.Round(float64(ayTop))))
		selBg := SelectionBg
		if selBg.A == 0 {
			selBg = theme.Highlight
		}
		cx.ShowTouchSelectionMagnifier(caretRoot, caretRoot.Y, s.text, t.activeCaret, lo, hi, selBg)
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
				if onUpdate != nil {
					onUpdate()
				}
			},
		})
	}
	cx.ShowTouchPill(anchor, items, s.clear)
}
