package el

import (
	"github.com/dyike/keel/gio/gesture"
	"github.com/dyike/keel/gio/io/event"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/ui/core"
)

// KeyState distinguishes key presses from releases.
type KeyState uint8

const (
	KeyPress KeyState = iota
	KeyRelease
)

// KeyEvent keeps the el API independent of the Gio event structure.
type KeyEvent struct {
	Name      string
	Modifiers key.Modifiers
	State     KeyState
}

const allKeyModifiers = key.ModCtrl | key.ModCommand | key.ModShift | key.ModAlt | key.ModSuper

// FocusOnPress makes a press anywhere in this box that no child takes focus
// the element with id, such as the input inside a field's frame: clicking the
// frame's padding or beside the text then focuses the text. The box shows the
// text cursor; it gets no role and no Tab stop. It needs an ID of its own.
// An Input already does this for its own padding.
func (s *Styled[T]) FocusOnPress(id string) *T {
	s.node().ensureExtra().focusOnPress = id
	return s.self
}

// Focusable adds the element to the native Tab order and focuses it on press.
// Input and TextArea already manage their native editor focus.
func (s *Styled[T]) Focusable(on bool) *T {
	s.node().focusSet = true
	s.node().focusable = on
	return s.self
}

// FocusTrap cycles Tab and Shift+Tab within this subtree while it contains
// focus. Nested traps use the innermost focused scope. Pointer and explicit
// Context.Focus requests can move to another scope; this does not open a modal,
// focus on mount, or restore focus on removal. Use Layer.TrapFocus for overlays.
// Embedded el roots participate in traversal; other widgets own their focus.
func (s *Styled[T]) FocusTrap(on bool) *T { s.node().focusTrap = on; return s.self }

// TabStop controls sequential Tab traversal without disabling pointer/programmatic
// focus. Explicit Tab configuration is scoped to this el root and its active trap.
func (s *Styled[T]) TabStop(on bool) *T {
	s.node().tabConfigured, s.node().tabSkip = true, !on
	return s.self
}

// TabIndex orders stops by ascending index, with tree order breaking ties.
// Negative indexes skip Tab traversal. The default index is zero.
func (s *Styled[T]) TabIndex(index int) *T {
	n := s.node()
	n.tabConfigured = true
	n.ensureExtra().tabIndex = index
	return s.self
}

// OnKey handles keys from a focused Focusable element, bubbling through its
// ancestors. Return true to stop bubbling and suppress default activation.
// Tab remains platform focus navigation; use Context.Shortcut for global keys.
func (s *Styled[T]) OnKey(fn func(KeyEvent) bool) *T {
	s.node().ensureExtra().onKey = fn
	return s.self
}

// FocusStyle sets a visual keyboard/programmatic focus style, like Hover.
// Pointer focus on non-input elements does not show it. Inputs always show it.
// It does not change layout.
// The default focus style is a 2dp Primary border inside the element bounds.
func (s *Styled[T]) FocusStyle(fn func(*Style)) *T { s.node().ensureExtra().focus = fn; return s.self }

func (s *Styled[T]) Disabled(v bool) *T { s.node().disabled = v; return s.self }
func (s *Styled[T]) DisabledStyle(fn func(*Style)) *T {
	s.node().ensureExtra().disabledStyle = fn
	return s.self
}

// FocusWithin reports whether the element with id, or anything inside it,
// had focus in the last painted frame. Tooltips use it for keyboard focus.
func (cx *Context) FocusWithin(id string) bool {
	if id == "" {
		return false
	}
	cx.root.renderQueries = true
	cx.prepareInteractionNodes()
	return cx.queryNodes[id].focused
}

// FocusVisibleWithin is FocusWithin for focus rings: it reports focus in the
// subtree that came from the keyboard or a program, like FocusVisible. A
// field frame uses it so a click or a pointer pick shows no ring.
func (cx *Context) FocusVisibleWithin(id string) bool {
	if id == "" {
		return false
	}
	cx.root.renderQueries = true
	cx.prepareInteractionNodes()
	return cx.queryNodes[id].visible
}

// Enabled reports whether the last declared element with id accepts input,
// including ancestor disabled state and modal blocking. Missing IDs are false.
// During Render this describes the previous declaration, like FocusWithin.
func (cx *Context) Enabled(id string) bool {
	if id == "" {
		return false
	}
	for _, st := range cx.root.store.states {
		if st.id == id {
			return !st.disabled && !st.blocked
		}
	}
	return false
}

func (cx *Context) Focused(id string) bool {
	if id == "" {
		return false
	}
	cx.root.renderQueries = true
	for _, st := range cx.root.store.states {
		if st.id == id && !st.disabled && (cx.root.source.Focused(st) || (st.editor != nil && cx.root.source.Focused(st.editor))) {
			return true
		}
	}
	return false
}

// FocusVisible reports whether the element with id has focus that should
// show a ring: focus from the keyboard or a program, not from a pointer
// press. Controls that draw their ring on a part use it with a transparent
// FocusStyle on the focusable element. An input clicked into shows only its
// caret, as native fields do; one reached with Tab shows its ring.
func (cx *Context) FocusVisible(id string) bool {
	if id == "" {
		return false
	}
	cx.root.renderQueries = true
	cx.prepareInteractionQueries()
	for _, st := range cx.queryFocus[id] {
		if !st.disabled && (!st.pointerFocus && cx.root.source.Focused(st) || st.inputRing && (st.editor != nil && cx.root.source.Focused(st.editor))) {
			return true
		}
	}
	return false
}

// Focus requests focus by ID in this root. It is applied after painting.
// The first visible Focusable element or input with that ID wins. An empty ID clears
// focus; missing, hidden or off-screen targets leave the current focus alone.
// Call from Render or its callbacks; IDs should be unique within a root.
func (cx *Context) Focus(id string) {
	cx.root.focusID = id
	cx.root.focusPending = true
	cx.root.focusFromPointer = cx.root.pointerDispatch
}

func (r *RootWidget) prepareKeys(n *Node, parent *elemState, disabled bool) {
	r.prepareKeysInert(n, parent, disabled, false)
}

func (r *RootWidget) prepareKeysInert(n *Node, parent *elemState, disabled, inert bool) {
	n.effectiveInert = inert || n.inert
	n.effectiveDisabled = disabled || n.disabled || n.style.hidden || n.style.revealSet && n.style.reveal <= 0
	n.disabledRoot = n.effectiveDisabled && !disabled
	st := r.store.of(n)
	if n.id != "" || n.isFocusable() || n.onKeyVal() != nil || n.input != nil || n.interactive() || n.onScrollVal() != nil || n.style.scrollX || n.style.scrollY {
		st = r.store.get(n.key)
		n.state = st
	}
	if n.input != nil {
		st.inputEditor()
	}
	if st != nil && r.e.gtx.Enabled() {
		st.id = n.id
		st.scrollableX, st.scrollableY = n.style.scrollX, n.style.scrollY
		if n.style.scrollX || n.style.scrollY {
			st.ensureScroll()
		}
		st.disabled = n.effectiveDisabled || n.effectiveInert
		st.focusable = n.isFocusable() && n.input == nil
		st.onKey, st.keyParent = n.onKeyVal(), parent
		st.onContextMenu, st.contextButton = n.onContextMenuVal(), n.contextButtonVal()
		st.onClick, st.onDoubleClick = n.onClick, n.onDoubleClickVal()
		st.onScroll = n.onScrollVal()
		if n.onDragVal() != nil || n.dragPredicate() != nil || n.dragMotion != nil {
			ds := st.ensureDrag()
			ds.onDrag = n.onDragVal()
			if (ds.dragAccept == nil) != (n.dragPredicate() == nil) {
				ds.drag = gesture.Drag{}
				ds.conditionalDrag = conditionalDrag{}
				st.fresh = true
			}
			ds.dragAccept = n.dragPredicate()
			if n.dragMotion != nil {
				if n.onDragVal() != nil || n.dragAcceptVal() != nil {
					panic("el: Draggable cannot be combined with OnDrag or DragAccept")
				}
				st.prepareDrag(*n.dragMotion)
			}
		} else if st.dragElemState != nil {
			st.onDrag = nil
			if st.dragAccept != nil {
				st.drag = gesture.Drag{}
				st.conditionalDrag = conditionalDrag{}
				st.dragAccept = nil
				st.fresh = true
			}
		}
		if st.disabled {
			if st.dragMotion != nil {
				st.dragMotion.cancel()
			}
			if st.inputState != nil {
				st.inputPaste = nil
			}
			st.pressedKey = ""
			st.click = gesture.Click{}
			if st.dragElemState != nil {
				st.drag = gesture.Drag{}
				st.conditionalDrag = conditionalDrag{}
			}
			if st.scrollElemState != nil {
				st.scrollbarX, st.scrollbarY = scrollbarState{}, scrollbarState{}
			}
			st.fresh = true
			if r.e.gtx.Focused(st) || (st.editor != nil && r.e.gtx.Focused(st.editor)) {
				r.e.gtx.Execute(key.FocusCmd{})
			}
		}
	}
	if st != nil && (n.isFocusable() || n.onKeyVal() != nil || n.style.scrollX || n.style.scrollY) {
		parent = st
	}
	for _, c := range n.children {
		r.prepareKeysInert(c.node(), parent, n.effectiveDisabled, n.effectiveInert)
	}
}
func (r *RootWidget) applyFocus(gtx core.C, n *Node) {
	if !r.focusPending || !gtx.Enabled() {
		return
	}
	r.focusPending = false
	if r.focusID == "" {
		gtx.Execute(key.FocusCmd{})
		return
	}
	var find func(*Node) bool
	find = func(n *Node) bool {
		if n.effectiveDisabled || n.effectiveInert {
			return false
		}
		if n.id == r.focusID && (n.isFocusable() || n.input != nil) {
			st := r.store.of(n)
			if st != nil && st.keyFrame == r.store.frame {
				if n.input != nil {
					st.inputRing, st.inputSource = !r.focusFromPointer, true
					gtx.Execute(key.FocusCmd{Tag: st.editor})
				} else {
					st.pointerFocus = r.focusFromPointer || !r.keyboardModality
					gtx.Execute(key.FocusCmd{Tag: st})
				}
				return true
			}
		}
		for _, c := range n.children {
			if find(c.node()) {
				return true
			}
		}
		return false
	}
	find(n)
}
func (r *RootWidget) dispatchKeys(gtx core.C) {
	for _, st := range r.store.states {
		// Clear the previous pointer origin before dispatch, never in prepareKeys:
		// a pointer FocusCmd may still be pending during the second preparation pass.
		if !gtx.Focused(st) {
			st.pointerFocus = false
		}
		// Clear an input's ring source only once it loses focus: Tab sets it
		// before its FocusCmd lands, while the editor is still unfocused.
		if st.inputFocused && !(st.editor != nil && gtx.Focused(st.editor)) {
			st.inputRing, st.inputSource = false, false
		}
		if !st.focusable || st.disabled || st.blocked || st.frame != r.store.frame || st.keyFrame+1 != r.store.frame {
			continue
		}
		for {
			ev, ok := gtx.Event(focusFilters(st)...)
			if !ok {
				break
			}
			switch ev := ev.(type) {
			case key.FocusEvent:
				st.pressedKey = ""
			case key.Event:
				if !gtx.Focused(st) {
					continue
				}
				st.pointerFocus = false
				r.keyboardModality = true
				handled := false
				for node := st; node != nil; node = node.keyParent {
					if node.onKey != nil {
						core.Call(gtx, func() {
							r.callbacks = true
							state := KeyPress
							if ev.State == key.Release {
								state = KeyRelease
							}
							handled = node.onKey(KeyEvent{Name: string(ev.Name), Modifiers: ev.Modifiers, State: state})
						})
					}
					if handled {
						break
					}
				}
				// Explicit handlers get first refusal across the whole focus chain.
				// Otherwise a nested viewport consumes navigation meant for its owner.
				if !handled {
					for node := st; node != nil; node = node.keyParent {
						if !node.disabled && !node.blocked {
							handled = node.scrollKey(gtx, ev)
						}
						if handled {
							if ev.State == key.Press {
								r.callbacks = true
							}
							break
						}
					}
				}
				if handled {
					st.pressedKey = ""
					continue
				}
				activation := ev.Name == key.NameSpace || ev.Name == key.NameReturn || ev.Name == key.NameEnter
				if !activation || ev.Modifiers != 0 {
					continue
				}
				if ev.State == key.Press {
					st.pressedKey = ev.Name
				} else if st.pressedKey == ev.Name {
					st.pressedKey = ""
					core.Call(gtx, func() {
						if st.onClick != nil {
							r.callbacks = true
							st.onClick()
						}
					})
				}
			}
		}
	}
}

var scrollFocusKeys = [...]key.Name{
	key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
	key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
}

var activationFocusKeys = [...]key.Name{key.NameSpace, key.NameReturn, key.NameEnter}

func focusFilters(st *elemState) []event.Filter {
	mode := uint8(0)
	for p := st; p != nil; p = p.keyParent {
		if p.onKey != nil {
			mode = 2
			break
		}
		if p.scrollableX || p.scrollableY {
			mode = 1
		}
	}
	if st.keyFilters != nil && st.filterMode == mode {
		return st.keyFilters
	}
	filters := st.keyFilters[:0]
	filters = append(filters, key.FocusFilter{Target: st})
	if mode == 2 {
		filters = append(filters, key.Filter{Focus: st, Optional: allKeyModifiers})
	} else if mode == 1 {
		for _, name := range scrollFocusKeys {
			filters = append(filters, key.Filter{Focus: st, Name: name, Optional: key.ModShift})
		}
	}
	if mode != 2 {
		for _, name := range activationFocusKeys {
			filters = append(filters, key.Filter{Focus: st, Name: name})
		}
	}
	st.keyFilters, st.filterMode = filters, mode
	return st.keyFilters
}
