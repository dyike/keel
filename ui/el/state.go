package el

import (
	"image"
	"image/color"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/gesture"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/widget"

	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/internal/editorstyle"
)

// stateKey identifies an element across frames: a hash of its path from the
// root, where each step is the element's ID or else its index among siblings.
type stateKey uint64

const (
	fnvOffset64 = 14695981039346656037
	fnvPrime64  = 1099511628211
)

func childKey(parent stateKey, id string, index int) stateKey {
	h := uint64(fnvOffset64)
	p := uint64(parent)
	h = (h ^ (p & 0xff)) * fnvPrime64
	h = (h ^ ((p >> 8) & 0xff)) * fnvPrime64
	h = (h ^ ((p >> 16) & 0xff)) * fnvPrime64
	h = (h ^ ((p >> 24) & 0xff)) * fnvPrime64
	h = (h ^ ((p >> 32) & 0xff)) * fnvPrime64
	h = (h ^ ((p >> 40) & 0xff)) * fnvPrime64
	h = (h ^ ((p >> 48) & 0xff)) * fnvPrime64
	h = (h ^ ((p >> 56) & 0xff)) * fnvPrime64
	if id != "" {
		h = (h ^ '#') * fnvPrime64
		for i := 0; i < len(id); i++ {
			h = (h ^ uint64(id[i])) * fnvPrime64
		}
	} else {
		// Match strconv.AppendInt(index, 10) byte-for-byte without allocating.
		var buf [20]byte
		pos := len(buf)
		neg := index < 0
		u := uint64(index)
		if neg {
			u = uint64(-index)
		}
		if u == 0 {
			pos--
			buf[pos] = '0'
		} else {
			for u > 0 {
				pos--
				buf[pos] = byte('0' + u%10)
				u /= 10
			}
		}
		if neg {
			pos--
			buf[pos] = '-'
		}
		for i := pos; i < len(buf); i++ {
			h = (h ^ uint64(buf[i])) * fnvPrime64
		}
	}
	return stateKey(h)
}

// bgEaseState holds background color transition state for elements with hover
// or pressed styles, allocated lazily on first eased paint.
type bgEaseState struct {
	shown, from, to color.NRGBA
	start           time.Time
}

// elemState is what an element keeps between frames.
// Fields are ordered by alignment to minimize struct padding.
type elemState struct {
	pose         *poseState
	content      *textContentState
	layoutMotion *layoutMotionState
	dragMotion   *dragMotionState
	keyParent    *elemState
	onScroll     *scrollHandler
	hold         *touchHold // a finger held down for a context menu
	bg           *bgEaseState
	*scrollElemState
	*dragElemState
	// Text editing state is large and unused by buttons, keyed rows and scroll
	// containers. Keep the editor pointer here for generic focus checks.
	editor     *widget.Editor
	selectable *widget.Selectable
	textTouch  *textTouchState
	*inputState

	onPointerMove func(x, y float32)
	onKey         func(KeyEvent) bool
	onClick       func()
	onContextMenu func()
	onDoubleClick func()

	id         string
	pressedKey key.Name
	pressFocus string
	keyFilters []event.Filter

	keyFrame     uint64
	enabledFrame uint64 // last live, visible, enabled paint
	frame        uint64 // last frame the element was painted in
	paintMark    uint64 // dedup mark for store.painted

	click    gesture.Click
	size     image.Point // painted size in px, for drag events
	hoverTag int

	contextButton pointer.Buttons
	filterMode    uint8
	hovered       bool
	blocked       bool
	focusable     bool
	disabled      bool
	// Pointer focus keeps keyboard routing without drawing a focus ring.
	pointerFocus bool
	// inputRing: the editor took focus from the keyboard or a program, so its
	// field shows a ring. A click shows only the caret, as native fields do.
	// inputSource says el already knows the source of the pending focus;
	// otherwise (Gio's own Tab, a press on the text) a recent press decides.
	inputRing, inputSource   bool
	holdFired                bool // the hold opened a menu: its release is no click
	clickable                bool // registered a click area last frame
	pressEditor              bool
	pressable                bool
	fresh                    bool // created this frame: dispatch has not seen it yet
	scrollableX, scrollableY bool
	edInit                   bool
	inputFocused             bool
	contextTag               uint8
	scrollTag                uint8
	pressTag                 uint8
}

func (st *elemState) ensureSelectable() *widget.Selectable {
	if st.selectable == nil {
		st.selectable = new(widget.Selectable)
	}
	return st.selectable
}

// scrollElemState holds gesture and scrollbar state for ScrollX/ScrollY
// containers and scrollable multiline inputs, allocated only when needed.
type scrollElemState struct {
	scrollbarX, scrollbarY  scrollbarState
	scrollHover             gesture.Hover
	scrollVisibleUntil      time.Time
	scrollShownAt           time.Time // when hidden bars began to show
	scrollWantedAt          time.Time // the last frame the bars were wanted
	scrollAlpha             float32
	scrollObservedFrame     uint64
	scrollHorizontal        gesture.Scroll
	scrollX, scrollPendingX int
	scrollMaxX, scrollViewX int
	scrollContentX          int
	scrolledX               bool
	scroll                  gesture.Scroll
	scrollPending           int
	scrollY                 int
	scrollMax               int             // maxScroll at the last frame, for StickToBottom
	scrollBounds            image.Rectangle // enclosing-root coordinates, before child clipping
	scrollView              int             // viewport and content height at the last frame, for ScrollState
	scrollContent           int
	scrolled                bool // painted before: a first frame starts at the bottom
	version                 int  // ScrollToEndOn's value last frame
	keepVersion             int  // KeepBottomOn's value last frame
}

func (st *elemState) ensureScroll() *scrollElemState {
	if st.scrollElemState == nil {
		st.scrollElemState = new(scrollElemState)
	}
	return st.scrollElemState
}

// dragElemState holds gesture and predicate state for draggable elements,
// allocated only when needed.
type dragElemState struct {
	drag            gesture.Drag
	conditionalDrag conditionalDrag
	onDrag          func(DragEvent)
	dragAccept      func(float32, float32) bool
}

func (st *elemState) ensureDrag() *dragElemState {
	if st.dragElemState == nil {
		st.dragElemState = new(dragElemState)
	}
	return st.dragElemState
}

// inputState and its editor share one allocation. Neither address changes
// during the element's lifetime: native input and Gio routing retain tags.
type inputState struct {
	editorValue           widget.Editor
	inputObjects          inputObjectLayout
	inputTokenHits        []*inputTokenHit
	inputDocument         *InputDocument
	inputDocumentRevision uint64
	inputDocumentFilters  []event.Filter
	inputComposition      key.Range
	caret                 editorstyle.Caret
	inputPaste            *inputPasteRequest
	inputActions          []InputAction
	inputSelection        *[2]int
	inputUndo, inputRedo  []InputEdit
	touch                 *inputTouchState
	lastText              string // what Bind last synced, to spot program changes
}

// inputEditor keeps the large native editor out of buttons, scroll containers
// and virtual rows. Its address remains stable for Gio's focus and event tags.
func (st *elemState) inputEditor() *widget.Editor {
	if st.editor == nil {
		st.inputState = new(inputState)
		st.editor = &st.inputState.editorValue
	}
	return st.editor
}

// store holds element state for one root. Entries not painted in a frame are
// dropped after it, so state never outlives its element by more than a frame.
type store struct {
	states  map[stateKey]*elemState
	frame   uint64
	created uint64
	stats   *stateStats
	// pressFrame is the frame of the last pointer press anywhere in the root:
	// an editor that gains focus right after one was clicked into.
	pressFrame uint64
	pressed    bool

	// painted holds states that were visibly painted on the most recent live
	// frame (plus any still-hovered/pressed/dragging states), so pointer/hover
	// dispatch scales with visible interactive nodes instead of total states.
	painted     []*elemState
	paintedNext []*elemState
	paintGen    uint64
	lastFocused event.Tag
}

func (s *store) beginPaint() {
	s.paintGen++
	next := s.paintedNext[:0]
	for _, st := range s.painted {
		dragging := st.dragElemState != nil && (st.drag.Dragging() || st.conditionalDrag.active)
		if st.hovered || st.click.Pressed() || dragging || (st.hold != nil && st.hold.active) {
			st.paintMark = s.paintGen
			next = append(next, st)
		}
	}
	s.paintedNext = next
}

func (s *store) notePainted(st *elemState) {
	if st == nil || st.paintMark == s.paintGen {
		return
	}
	st.paintMark = s.paintGen
	s.paintedNext = append(s.paintedNext, st)
}

func (s *store) endPaint() {
	s.painted, s.paintedNext = s.paintedNext, s.painted[:0]
}

// recentPress reports whether a pointer press arrived in the last two
// frames: Gio focuses an editor on the frame after the press reaches it.
func (s *store) recentPress() bool { return s.pressed && s.frame-s.pressFrame <= 2 }

func newStore() *store {
	s := &store{states: map[stateKey]*elemState{}}
	if stateStatsEnabled {
		s.stats = &stateStats{id: stateStatsSequence.Add(1), labels: make(map[stateKey]stateLabel)}
	}
	return s
}

func (s *store) get(k stateKey) *elemState {
	st := s.states[k]
	if st == nil {
		st = &elemState{fresh: true}
		s.states[k] = st
		s.created++
		if s.stats != nil {
			s.stats.note(k)
		}
	}
	st.frame = s.frame
	return st
}

// of returns n's state, if it has one: the pointer assignKeys cached on n,
// or the map entry for a state created since. Frames visit every node in
// several passes, and one map lookup per node and frame is enough.
func (s *store) of(n *Node) *elemState {
	if n.state != nil {
		return n.state
	}
	st := s.states[n.key]
	n.state = st
	return st
}

func (s *store) sweep() {
	for k, st := range s.states {
		if st.frame != s.frame {
			delete(s.states, k)
			if s.stats != nil {
				s.stats.removed++
			}
		}
	}
}

// assignKeys gives every node its state key, and keeps the state of every
// element in the tree alive, painted or not (it may be scrolled out of view).
func (s *store) assignKeys(n *Node, key stateKey) { s.assignSharedKeys(n, key, nil, 0) }

func (s *store) assignNodeKeys(n *Node, key stateKey) {
	n.key = key
	n.sharedSubtree = n.sharedLayout != nil
	if n.sharedFly && n.sharedLayout == nil {
		panic("el: Fly requires SharedLayout")
	}
	if s.stats != nil {
		s.stats.labels[key] = labelState(n)
	}
	st := s.states[key]
	n.state = st
	if st != nil {
		st.frame = s.frame
		if n.dragMotion == nil {
			st.dragMotion = nil
		}
		if n.content == nil || n.shimmerVal() != nil {
			st.content = nil
		}
		if n.pose == nil {
			st.pose = nil
		}
		if n.layoutMotion == nil {
			st.layoutMotion = nil
		}
	}
}

// touchHold tracks a touch that may become a long press.
type touchHold struct {
	active bool
	id     pointer.ID
	at     f32.Point
	due    time.Time
}

// touchHoldDelay is how long a finger rests before a long press opens the
// context menu; touchHoldSlop is how far it may drift, in dp.
const (
	touchHoldDelay = 500 * time.Millisecond
	touchHoldSlop  = 8
)

// trackTouchHold starts a hold on a single-finger touch press and drops it
// when the finger lifts, drifts or another handler takes the pointer.
func (st *elemState) trackTouchHold(gtx core.C, e pointer.Event) {
	switch e.Kind {
	case pointer.Press:
		if e.Source == pointer.Touch {
			if st.hold == nil {
				st.hold = new(touchHold)
			}
			h := st.hold
			if !h.active {
				st.holdFired = false
				*h = touchHold{active: true, id: e.PointerID, at: e.Position, due: gtx.Now.Add(touchHoldDelay)}
			} else {
				h.active = false // a second finger: a gesture, not a hold
			}
		}
	case pointer.Drag:
		if h := st.hold; h != nil && h.active && e.PointerID == h.id {
			d := e.Position.Sub(h.at)
			if slop := float32(gtx.Dp(touchHoldSlop)); d.X*d.X+d.Y*d.Y > slop*slop {
				h.active = false
			}
		}
	case pointer.Release, pointer.Cancel:
		if h := st.hold; h != nil && (e.PointerID == h.id || e.Kind == pointer.Cancel) {
			h.active = false
		}
	}
}

// focusFrom records where focus came from: a pointer focuses quietly, the
// keyboard or a program shows the ring, on a control or its input's field.
func (s *elemState) focusFrom(pointer bool) {
	s.pointerFocus, s.inputRing, s.inputSource = pointer, !pointer, true
}
