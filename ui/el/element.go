package el

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/ui/theme"

	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/unit"

	"github.com/dyike/keel/ui/core"
)

// Element is a node of the tree a View renders each frame. Build elements
// with Div, Text, Input and Widget. Elements created during Render expire at
// the next build pass of that root, including a rerender in the same frame.
// Keep view state and IDs across frames; use Context.Cache for retained trees.
type Element interface{ node() *Node }

// nodeExtra holds rare Node modifiers (accessibility metadata, rich text
// ranges, wrapped/grid flow positions, drag/scroll/key/context handlers,
// custom themes, shimmer, decorate, memos), allocated lazily and pooled in
// nodeArena so common Div/Text nodes pay zero memory for them.
type nodeExtra struct {
	textRanges      []TextRange
	flowPositions   []image.Point // wrapped/grid child positions within the content box
	keyContext      string
	focusOnPress    string // ID to focus on a press no child takes
	role, name      string
	value           string
	focus           func(*Style)
	disabledStyle   func(*Style)
	onKey           func(KeyEvent) bool
	onContextMenu   func()
	onDoubleClick   func()
	onDrag          func(DragEvent)
	onPointerMove   func(x, y float32)
	dragAccept      func(float32, float32) bool
	decorate        func(core.C, func())
	shimmer         *textShimmer
	contentOverflow *image.Rectangle
	palette         *theme.Palette // Themed: colors for this subtree
	onScroll        *scrollHandler
	keyHint         *actionKeyHint
	memo            *layoutMemo // allocated only for Context.Cache subtrees
	tabIndex        int
	contextButton   pointer.Buttons
	selected        optional[bool]
	selBg           color.NRGBA
	selHandle       color.NRGBA
}

// Node holds what an element was built with and, after layout, where it is.
type Node struct {
	arena         *arenaOwner
	state         *elemState // this frame's state, set by assignKeys; read through store.of
	extra         *nodeExtra // rare modifiers, allocated lazily and pooled in nodeArena
	children      []Element
	text          string
	id            string
	hover, active func(*Style)
	onClick       func()
	widget        core.Widget
	content       *ContentTransition
	input         *inputSpec
	pose          *poseSpec
	layoutMotion  *Animation
	sharedLayout  *sharedLayoutSpec
	dragMotion    *DragOptions

	style     Style
	textStyle textStyle // resolved, inherited

	// Layout results, in pixels. pos is relative to the parent's border box.
	pos, size image.Point
	forceW    int // set by the parent: stretch or flex size; -1 none
	forceH    int
	contentW  int // scroll containers: width of the content
	contentH  int // scroll containers: height of the content
	key       stateKey

	focusable         bool
	focusSet          bool
	focusTrap         bool
	tabConfigured     bool
	tabSkip           bool
	disabled          bool
	effectiveDisabled bool
	inert             bool
	effectiveInert    bool
	disabledRoot      bool // disabled here, not only by an ancestor
	isText            bool
	sharedText        bool
	sharedAuto        bool
	contentAuto       bool
	sharedSubtree     bool
	sharedFly         bool
	// Set on subtrees returned by Context.Cache: they are reused across
	// frames, so a layout with the same inputs can reuse the last result.
	cached     bool
	monotonicY bool // column children have non-decreasing Y bounds for binary-search culling
	reused     bool // this frame's layout came from memo: skip placing children
	selectable bool // TextEl.Selectable: drag-select and Cmd/Ctrl+C copy
}

func (n *Node) ensureExtra() *nodeExtra {
	if n.extra == nil {
		if buildingArena.pooled() {
			n.extra = buildingArena.allocNodeExtra()
		} else {
			n.extra = new(nodeExtra)
		}
	}
	return n.extra
}

func (n *Node) roleVal() string {
	if n.extra == nil {
		return ""
	}
	return n.extra.role
}

func (n *Node) nameVal() string {
	if n.extra == nil {
		return ""
	}
	return n.extra.name
}

func (n *Node) valueVal() string {
	if n.extra == nil {
		return ""
	}
	return n.extra.value
}

func (n *Node) selectedVal() optional[bool] {
	if n.extra == nil {
		return optional[bool]{}
	}
	return n.extra.selected
}

func (n *Node) onDoubleClickVal() func() {
	if n.extra == nil {
		return nil
	}
	return n.extra.onDoubleClick
}

func (n *Node) onContextMenuVal() func() {
	if n.extra == nil {
		return nil
	}
	return n.extra.onContextMenu
}

func (n *Node) contextButtonVal() pointer.Buttons {
	if n.extra == nil {
		return 0
	}
	return n.extra.contextButton
}

func (n *Node) onDragVal() func(DragEvent) {
	if n.extra == nil {
		return nil
	}
	return n.extra.onDrag
}

func (n *Node) dragAcceptVal() func(float32, float32) bool {
	if n.extra == nil {
		return nil
	}
	return n.extra.dragAccept
}

func (n *Node) onPointerMoveVal() func(x, y float32) {
	if n.extra == nil {
		return nil
	}
	return n.extra.onPointerMove
}

func (n *Node) onScrollVal() *scrollHandler {
	if n.extra == nil {
		return nil
	}
	return n.extra.onScroll
}

func (n *Node) onKeyVal() func(KeyEvent) bool {
	if n.extra == nil {
		return nil
	}
	return n.extra.onKey
}

func (n *Node) focusStyleVal() func(*Style) {
	if n.extra == nil {
		return nil
	}
	return n.extra.focus
}

func (n *Node) disabledStyleVal() func(*Style) {
	if n.extra == nil {
		return nil
	}
	return n.extra.disabledStyle
}

func (n *Node) decorateVal() func(core.C, func()) {
	if n.extra == nil {
		return nil
	}
	return n.extra.decorate
}

func (n *Node) paletteVal() *theme.Palette {
	if n.extra == nil {
		return nil
	}
	return n.extra.palette
}

func (n *Node) shimmerVal() *textShimmer {
	if n.extra == nil {
		return nil
	}
	return n.extra.shimmer
}

func (n *Node) contentOverflowVal() *image.Rectangle {
	if n.extra == nil {
		return nil
	}
	return n.extra.contentOverflow
}

func (n *Node) textRangesVal() []TextRange {
	if n.extra == nil {
		return nil
	}
	return n.extra.textRanges
}

func (n *Node) keyContextVal() string {
	if n.extra == nil {
		return ""
	}
	return n.extra.keyContext
}

func (n *Node) keyHintVal() *actionKeyHint {
	if n.extra == nil {
		return nil
	}
	return n.extra.keyHint
}

func (n *Node) focusOnPressVal() string {
	if n.extra == nil {
		return ""
	}
	return n.extra.focusOnPress
}

func (n *Node) memoVal() *layoutMemo {
	if n.extra == nil {
		return nil
	}
	return n.extra.memo
}

func (n *Node) tabIndexVal() int {
	if n.extra == nil {
		return 0
	}
	return n.extra.tabIndex
}

type layoutMemo struct {
	metric unit.Metric
	ok     bool
	in     [4]int
	parent textStyle
	size   image.Point
}

func (n *Node) node() *Node { return n }

func (n *Node) isFocusable() bool {
	return !n.effectiveDisabled && !n.effectiveInert && (n.focusable || !n.focusSet && n.onClick != nil)
}
func (n *Node) interactive() bool {
	return n.focusable || n.onClick != nil || n.onContextMenuVal() != nil || n.onDoubleClickVal() != nil || n.hasDrag() || n.hover != nil || n.active != nil || n.style.cursorVal() != pointer.CursorDefault
}

// Styled carries the builder methods every element shares. T is the element
// type, so each method returns it and calls chain: Div().P(8).Bg(c).Child(...).
type Styled[T any] struct {
	n          *Node
	self       *T
	generation uint64
}

// Structure and identity.

// ID names the element among its siblings. State that outlives a frame, such
// as hover, scroll position and text box content, is kept per ID; give items
// of lists that change an ID so their state follows them.
func (s *Styled[T]) ID(id string) *T { s.node().id = id; return s.self }

// Child appends children; nil elements are skipped.
func (s *Styled[T]) Child(children ...Element) *T {
	n := s.node()
	count := 0
	for _, c := range children {
		if c != nil {
			child := c.node()
			checkElementOwner(n, child)
			count++
		}
	}
	n.children = slices.Grow(n.children, count)
	for _, c := range children {
		if c != nil {
			n.children = append(n.children, c)
		}
	}
	return s.self
}

// Decorate wraps painting with custom operations, e.g. a shared input area
// around a subtree. gtx uses the element's coordinate system and exact size.
// Call draw once to paint the element and its children. This does not run
// during measurement, and must not change the element tree or its layout.
func (s *Styled[T]) Decorate(fn func(gtx core.C, draw func())) *T {
	s.node().ensureExtra().decorate = fn
	return s.self
}

// ContainerContentSize reports a container's laid-out content size in pixels,
// before its own Min/Max dimensions or Reveal are applied. Call after layout,
// for example from Decorate. Text, input and widget leaves return zero.
func ContainerContentSize(container Element) image.Point {
	if container == nil {
		return image.Point{}
	}
	n := container.node()
	return image.Pt(n.contentW, n.contentH)
}

// ElementBounds returns target's border box relative to root after layout,
// before scrolling translations. Hidden and unrelated elements return false.
// Call from Decorate, using elements from the current tree.
func ElementBounds(root, target Element) (image.Rectangle, bool) {
	if root == nil || target == nil {
		return image.Rectangle{}, false
	}
	var walk func(*Node, image.Point) (image.Rectangle, bool)
	walk = func(n *Node, origin image.Point) (image.Rectangle, bool) {
		if n.style.hidden {
			return image.Rectangle{}, false
		}
		if n == target.node() {
			return image.Rectangle{Min: origin, Max: origin.Add(n.size)}, true
		}
		for _, child := range n.children {
			c := child.node()
			if rect, ok := walk(c, origin.Add(c.pos)); ok {
				return rect, true
			}
		}
		return image.Rectangle{}, false
	}
	return walk(root.node(), image.Point{})
}

// VisitWidgets visits widgets in tree order with their content bounds relative
// to root, after layout. It includes widgets outside the viewport, skips hidden
// elements, and reports layout coordinates before any ScrollY translations.
func VisitWidgets(root Element, metric unit.Metric, visit func(core.Widget, image.Rectangle)) {
	var walk func(*Node, image.Point)
	walk = func(n *Node, origin image.Point) {
		if n.style.hidden {
			return
		}
		if n.widget != nil {
			bw := metric.Dp(unit.Dp(n.style.borderWidth))
			pad := n.style.pad
			min := image.Pt(bw+metric.Dp(unit.Dp(pad.Left)), bw+metric.Dp(unit.Dp(pad.Top)))
			max := n.size.Sub(image.Pt(bw+metric.Dp(unit.Dp(pad.Right)), bw+metric.Dp(unit.Dp(pad.Bottom))))
			visit(n.widget, image.Rectangle{Min: min, Max: max}.Add(origin))
		}
		for _, c := range n.children {
			cn := c.node()
			walk(cn, origin.Add(cn.pos))
		}
	}
	walk(root.node(), image.Point{})
}

// Children is Child for a slice, e.g. from Map.
func (s *Styled[T]) Children(children []Element) *T { return s.Child(children...) }

// When applies fn to the element if cond holds, without breaking the chain.
func (s *Styled[T]) When(cond bool, fn func(*T)) *T {
	s.node()
	if cond {
		fn(s.self)
	}
	return s.self
}

// Layout: direction, alignment, gap.

// Row lays children out left to right. The default is top to bottom.
func (s *Styled[T]) Row() *T {
	st := &s.node().style
	st.row, st.wrap = true, false
	if st.extra != nil {
		st.extra.grid, st.extra.gridCols = 0, nil
	}
	return s.self
}

// Col lays children out top to bottom (the default).
func (s *Styled[T]) Col() *T {
	st := &s.node().style
	st.row, st.wrap = false, false
	if st.extra != nil {
		st.extra.grid, st.extra.gridCols = 0, nil
	}
	return s.self
}

// Wrap lays children left to right and starts a new line when width runs out.
// Gap applies between items and lines; Grow distributes space within each line.
func (s *Styled[T]) Wrap() *T {
	st := &s.node().style
	st.row, st.wrap = true, true
	if st.extra != nil {
		st.extra.grid, st.extra.gridCols = 0, nil
	}
	s.node().style.wrapFit = false
	return s.self
}

// WrapFit wraps like Wrap but hugs each line's content when width is automatic.
// An explicit or stretched width retains normal per-line alignment and Grow.
func (s *Styled[T]) WrapFit() *T {
	s.Wrap()
	s.node().style.wrapFit = true
	return s.self
}

// Grid lays children in equal-width columns (at least one), in row order.
// Columns honor fixed/minimum child widths; rows size to their tallest child.
// Gap applies between columns and rows. Children can span tracks with ColSpan
// and RowSpan.
func (s *Styled[T]) Grid(columns int) *T {
	st := &s.node().style
	st.row, st.wrap = false, false
	ex := st.ensureExtra()
	ex.grid, ex.gridCols = max(columns, 1), nil
	return s.self
}

// GridCols lays children in columns sized by tracks (Dp, Sp, Frac, Auto, or Fr).
// An empty list is treated as a single flexible column.
func (s *Styled[T]) GridCols(tracks ...Length) *T {
	n := s.node()
	n.style.row, n.style.wrap = false, false
	ex := n.style.ensureExtra()
	if len(tracks) == 0 {
		ex.grid = 1
		ex.gridCols = nil
		return s.self
	}
	ex.grid = len(tracks)
	ex.gridCols = slices.Clone(tracks)
	return s.self
}

// ColSpan sets how many columns a child occupies in a Grid. Values are clamped
// to 1..the parent's column count; a cell that does not fit starts a new row.
func (s *Styled[T]) ColSpan(columns int) *T {
	s.node().style.ensureExtra().colSpan = max(1, columns)
	return s.self
}

// RowSpan sets how many rows a child occupies in a Grid (at least one).
func (s *Styled[T]) RowSpan(rows int) *T {
	s.node().style.ensureExtra().rowSpan = max(1, rows)
	return s.self
}

// Gap puts dp between children.
func (s *Styled[T]) Gap(dp float32) *T { s.node().style.gap = dp; return s.self }

// ColGap overrides the horizontal gap between columns/items in Grid and Wrap containers.
func (s *Styled[T]) ColGap(dp float32) *T {
	s.node().style.ensureExtra().colGap = some(dp)
	return s.self
}

// RowGap overrides the vertical gap between rows/lines in Grid and Wrap containers.
func (s *Styled[T]) RowGap(dp float32) *T {
	s.node().style.ensureExtra().rowGap = some(dp)
	return s.self
}

// Justify places children along the main axis: Start, Center, End, SpaceBetween, SpaceAround.
func (s *Styled[T]) Justify(a Align) *T { s.node().style.justify = a; return s.self }

// Items aligns children across the main axis: Start, Center, End or Stretch.
// Rows default to Center, so icons and text line up; columns and grids
// default to Stretch, so children fill the width. In rows, FirstLine lines
// up each child's first line of text (a label beside a checkbox, a field or
// a paragraph) and centers children without text, such as icons, on it.
func (s *Styled[T]) Items(a Align) *T {
	s.node().style.align, s.node().style.alignSet = a, true
	return s.self
}

// Self overrides the parent's Items cross-axis alignment for this child
// (Start, Center, End or Stretch).
func (s *Styled[T]) Self(a Align) *T {
	s.node().style.selfAlign = some(a)
	return s.self
}

// Center centers children on both axes.
func (s *Styled[T]) Center() *T {
	s.node().style.justify, s.node().style.align, s.node().style.alignSet = Center, Center, true
	return s.self
}

// Grow lets the element take free space along its parent's main axis.
func (s *Styled[T]) Grow() *T { s.node().style.grow = 1; return s.self }

// Flex grows like Grow, taking free space in proportion to w: a child with
// Flex(2) gets twice the share of one with Flex(1) or Grow.
func (s *Styled[T]) Flex(w float32) *T { s.node().style.grow = max(w, 0); return s.self }

// NoShrink keeps the element from shrinking below its content size.
func (s *Styled[T]) NoShrink() *T { s.node().style.shrink = -1; return s.self }

// Sizes.

func (s *Styled[T]) W(l Length) *T    { s.node().style.w = l; return s.self }
func (s *Styled[T]) H(l Length) *T    { s.node().style.h = l; return s.self }
func (s *Styled[T]) Size(l Length) *T { s.node().style.w, s.node().style.h = l, l; return s.self }
func (s *Styled[T]) MinW(l Length) *T { s.node().style.minW = l; return s.self }
func (s *Styled[T]) MinH(l Length) *T { s.node().style.minH = l; return s.self }
func (s *Styled[T]) MaxW(l Length) *T { s.node().style.maxW = l; return s.self }
func (s *Styled[T]) MaxH(l Length) *T { s.node().style.maxH = l; return s.self }

// AspectRatio derives an automatic height from a resolved width (width/height).
// Explicit heights take precedence. Zero clears the ratio; invalid values are ignored.
func (s *Styled[T]) AspectRatio(ratio float32) *T {
	if ratio >= 0 && !math.IsInf(float64(ratio), 0) {
		s.node().style.ensureExtra().aspectRatio = ratio
	}
	return s.self
}

// WFull and HFull fill the parent's content box.
func (s *Styled[T]) WFull() *T { return s.W(Full) }
func (s *Styled[T]) HFull() *T { return s.H(Full) }

// Spacing, in dp.

func (s *Styled[T]) P(v float32) *T { s.node().style.pad = Edges{v, v, v, v}; return s.self }
func (s *Styled[T]) Px(v float32) *T {
	s.node().style.pad.Left, s.node().style.pad.Right = v, v
	return s.self
}
func (s *Styled[T]) Py(v float32) *T {
	s.node().style.pad.Top, s.node().style.pad.Bottom = v, v
	return s.self
}
func (s *Styled[T]) Pt(v float32) *T { s.node().style.pad.Top = v; return s.self }
func (s *Styled[T]) Pb(v float32) *T { s.node().style.pad.Bottom = v; return s.self }
func (s *Styled[T]) Pl(v float32) *T { s.node().style.pad.Left = v; return s.self }
func (s *Styled[T]) Pr(v float32) *T { s.node().style.pad.Right = v; return s.self }
func (s *Styled[T]) M(v float32) *T  { s.node().style.margin = Edges{v, v, v, v}; return s.self }
func (s *Styled[T]) Mx(v float32) *T {
	s.node().style.margin.Left, s.node().style.margin.Right = v, v
	return s.self
}
func (s *Styled[T]) My(v float32) *T {
	s.node().style.margin.Top, s.node().style.margin.Bottom = v, v
	return s.self
}
func (s *Styled[T]) Mt(v float32) *T { s.node().style.margin.Top = v; return s.self }
func (s *Styled[T]) Mb(v float32) *T { s.node().style.margin.Bottom = v; return s.self }
func (s *Styled[T]) Ml(v float32) *T { s.node().style.margin.Left = v; return s.self }
func (s *Styled[T]) Mr(v float32) *T { s.node().style.margin.Right = v; return s.self }

// Scrolling and positioning.

// ScrollY clips the children and scrolls them vertically. The element needs a
// definite height: set H, or let it Grow in a column.
func (s *Styled[T]) ScrollY() *T { s.node().style.scrollY = true; return s.self }

// ScrollX clips and scrolls children horizontally. Set W or constrain the
// width through the parent. ScrollX and ScrollY can be combined.
func (s *Styled[T]) ScrollX() *T { s.node().style.scrollX = true; return s.self }

// StickToBottom keeps a ScrollY container scrolled to the end while content
// grows, as long as the user has not scrolled away from the end: a chat that
// follows a streaming answer but lets the user read back.
func (s *Styled[T]) StickToBottom() *T { s.node().style.stickBottom = true; return s.self }

// ScrollToEndOn scrolls a ScrollY container to the end whenever version
// changes, and resumes StickToBottom: pass the number of messages so that
// sending one jumps to it even after the user scrolled up to read.
func (s *Styled[T]) ScrollToEndOn(version int) *T {
	s.node().style.ensureExtra().endVersion = version
	return s.self
}

// KeepBottomOn keeps the distance from the bottom of a ScrollY element when
// version changes, so content inserted above (older chat history) does not
// move what is on screen. Bump version in the same callback that inserts.
func (s *Styled[T]) KeepBottomOn(version int) *T {
	s.node().style.ensureExtra().keepVersion = version
	return s.self
}

// Absolute takes the element out of flow and places it by Top/Right/Bottom/Left
// within its parent's padding box.
func (s *Styled[T]) Absolute() *T      { s.node().style.absolute = true; return s.self }
func (s *Styled[T]) Top(dp float32) *T { s.node().style.ensureExtra().top = some(dp); return s.self }
func (s *Styled[T]) Right(dp float32) *T {
	s.node().style.ensureExtra().right = some(dp)
	return s.self
}
func (s *Styled[T]) Bottom(dp float32) *T {
	s.node().style.ensureExtra().bottom = some(dp)
	return s.self
}
func (s *Styled[T]) Left(dp float32) *T { s.node().style.ensureExtra().left = some(dp); return s.self }

// Translate moves painting, hit areas and anchors by dp without changing layout.
func (s *Styled[T]) Translate(x, y float32) *T {
	s.node().style.ensureExtra().translate = [2]float32{x, y}
	return s.self
}

// IsHidden reports the element's declared visibility, before ancestor inheritance.
// Composite views can use it to keep adjoining controls hidden with their body.
func (s *Styled[T]) IsHidden() bool { return s.node().style.hidden }

// Hidden removes the element from layout and paint.
func (s *Styled[T]) Hidden(h bool) *T { s.node().style.hidden = h; return s.self }

// Visuals.

func (s *Styled[T]) Bg(c color.NRGBA) *T { s.node().style.Bg(c); return s.self }

// BgGradient fills the background with a linear gradient; see Style.BgGradient.
func (s *Styled[T]) BgGradient(g theme.Gradient) *T { s.node().style.BgGradient(g); return s.self }

// Glass gives the element a regular Liquid Glass surface with translucent
// luminous shading, curved upper sheen, and a directional specular rim.
func (s *Styled[T]) Glass() *T { return s.GlassStyle(GlassRegular) }

// GlassStyle selects the Liquid Glass surface style (GlassRegular, GlassClear,
// GlassProminent, or GlassNone).
func (s *Styled[T]) GlassStyle(style GlassStyle) *T {
	s.node().style.ensureGlass().Style = style
	return s.self
}

// GlassTint sets the translucent tint color of a Liquid Glass surface.
func (s *Styled[T]) GlassTint(c color.NRGBA) *T {
	s.node().style.ensureGlass().Tint = c
	return s.self
}

// GlassSpecular aims the specular rim highlight at normalized coordinates
// (0..1) inside the element, e.g. from OnPointerMove.
func (s *Styled[T]) GlassSpecular(x, y float32) *T {
	g := s.node().style.ensureGlass()
	g.HasSpec = true
	g.SpecX = min(max(x, 0), 1)
	g.SpecY = min(max(y, 0), 1)
	return s.self
}

// GlassMerge sets the proximity in dp at which adjacent native Liquid Glass
// controls merge together (NSGlassEffectContainerView.spacing on macOS 26+).
func (s *Styled[T]) GlassMerge(spacing float32) *T {
	if spacing < 0 {
		spacing = 0
	}
	s.node().style.ensureGlass().Spacing = spacing
	return s.self
}

// GlassClarity adjusts the clarity (0..1) of large Liquid Glass panes
// (>100dp, taking full effect at 200dp) so underlying content reads through.
func (s *Styled[T]) GlassClarity(clarity float32) *T {
	g := s.node().style.ensureGlass()
	if g.Style == GlassNone {
		g.Style = GlassRegular
	}
	g.Clarity = min(max(clarity, 0), 1)
	return s.self
}

// BackdropBlur applies a GPU backdrop blur of radiusDp without a refractive
// bezel or specular rim. Combine with BackdropBlurMask for progressive blur.
func (s *Styled[T]) BackdropBlur(radiusDp float32) *T {
	g := s.node().style.ensureGlass()
	g.Style = GlassBackdropBlur
	g.BlurRadius = radiusDp
	return s.self
}

// BackdropBlurMask sets a vertical smoothstep fade mask (0..1, top to bottom)
// for BackdropBlur, enabling progressive blur effects.
func (s *Styled[T]) BackdropBlurMask(start, end float32) *T {
	g := s.node().style.ensureGlass()
	g.MaskStart = start
	g.MaskEnd = end
	return s.self
}

// ScrollEdge applies a frosted scroll edge effect over scrolling content
// beneath a floating bar. Set hard=false for a soft progressive fade or
// hard=true for a crisp frosted edge.
func (s *Styled[T]) ScrollEdge(hard bool) *T {
	g := s.node().style.ensureGlass()
	if hard {
		g.Style = GlassScrollEdgeHard
	} else {
		g.Style = GlassScrollEdgeSoft
	}
	return s.self
}

// Border draws a line of width dp inside the element's edge.
func (s *Styled[T]) Border(dp float32, c color.NRGBA) *T {
	s.node().style.borderWidth, s.node().style.borderColor = dp, c
	return s.self
}

// BorderDashed draws 4dp dashes with 3dp gaps; false restores a solid border.
func (s *Styled[T]) BorderDashed(on bool) *T { s.node().style.BorderDashed(on); return s.self }

// Rounded rounds the corners by dp; backgrounds, borders and hit areas follow.
func (s *Styled[T]) Rounded(dp float32) *T {
	st := &s.node().style
	st.radius = dp
	if st.extra != nil {
		st.extra.corners = optional[[4]float32]{}
	}
	return s.self
}

// RoundedCorners rounds each corner separately, in dp: top left, top right,
// bottom right, bottom left. Joined controls, such as a button group, use it
// to round only their outer corners. A later Rounded makes them uniform again.
func (s *Styled[T]) RoundedCorners(topLeft, topRight, bottomRight, bottomLeft float32) *T {
	s.node().style.ensureExtra().corners = some([4]float32{topLeft, topRight, bottomRight, bottomLeft})
	return s.self
}

// CursorPointer shows a hand over the element.
func (s *Styled[T]) CursorPointer() *T {
	s.node().style.ensureExtra().cursor = pointer.CursorPointer
	return s.self
}

// Cursor sets the pointer shape over the element, e.g. pointer.CursorColResize
// on a splitter.
func (s *Styled[T]) Cursor(c pointer.Cursor) *T {
	s.node().style.ensureExtra().cursor = c
	return s.self
}

// Text style, inherited by descendant text like CSS.

func (s *Styled[T]) TextColor(c color.NRGBA) *T { s.node().style.text.color = some(c); return s.self }
func (s *Styled[T]) TextSize(sp float32) *T     { s.node().style.text.size = unit.Sp(sp); return s.self }
func (s *Styled[T]) Bold() *T                   { return s.Weight(font.Bold) }

// TextAlign sets alignment within wrapped text. Descendants inherit it.
// Start, Center and End are accepted; other values leave the style unchanged.
func (s *Styled[T]) TextAlign(a Align) *T {
	if a == Start || a == Center || a == End {
		s.node().style.text.align = some(a)
	}
	return s.self
}

// Medium sets a weight between regular and Bold, for emphasis that should
// not shout: selected tabs, table headers.
func (s *Styled[T]) Medium() *T { return s.Weight(font.Medium) }

// Weight sets any font weight; Bold and Medium are the common ones.
func (s *Styled[T]) Weight(w font.Weight) *T {
	t := &s.node().style.text
	t.weight, t.weightSet = int16(w), true
	return s.self
}

// Italic sets the italic style, for asides such as an agent's reasoning.
// Descendants inherit it; fonts without italics are slanted by the shaper.
func (s *Styled[T]) Italic() *T { s.node().style.text.italic = some(true); return s.self }

// Mono sets theme.SystemMonoFace(): code and numbers that must line up.
func (s *Styled[T]) Mono() *T { s.node().style.text.mono = some(true); return s.self }

// LineHeight sets the distance between lines as a multiple of the text
// size, e.g. 1.5 for long paragraphs; descendants inherit it.
func (s *Styled[T]) LineHeight(scale float32) *T {
	s.node().style.text.lineHeight = scale
	return s.self
}

// Shadow lifts the element with a soft shadow below it, in theme.Shadow's
// color: theme.ElevationMd for popovers and menus, ElevationLg for dialogs.
// The shadow is drawn outside the element and does not change its size.
func (s *Styled[T]) Shadow(e theme.Elevation) *T {
	s.node().style.ensureExtra().shadow = &e
	return s.self
}

// Opacity draws the element and its descendants at this alpha, 0..1.
func (s *Styled[T]) Opacity(a float32) *T {
	if a != a {
		return s.self
	}
	s.node().style.opacity, s.node().style.opacitySet = min(max(a, 0), 1), true
	return s.self
}

// MaxLines truncates text to n lines with an ellipsis.
func (s *Styled[T]) MaxLines(n int) *T { s.node().style.text.lines = int32(n); return s.self }

// State variants: visual changes while hovered or pressed.
func (s *Styled[T]) Hover(fn func(*Style)) *T  { s.node().hover = fn; return s.self }
func (s *Styled[T]) Active(fn func(*Style)) *T { s.node().active = fn; return s.self }

// Interaction.

// OnClick runs fn on a primary click. It runs before the next render, so the
// frame that follows already shows its effects.
func (s *Styled[T]) OnClick(fn func()) *T { s.node().onClick = fn; return s.self }

// OnDoubleClick runs fn on a double click (OnClick also sees both clicks).
func (s *Styled[T]) OnDoubleClick(fn func()) *T {
	s.node().ensureExtra().onDoubleClick = fn
	return s.self
}

// Agent semantics: roles are inferred (OnClick → button, Text → text, Input
// → textbox); these override or add to that.

// Role sets the role agents see, e.g. "tab", "row", "option", "dialog".
func (s *Styled[T]) Role(role string) *T { s.node().ensureExtra().role = role; return s.self }

// Name sets the name agents see; by default it is the text inside.
func (s *Styled[T]) Name(name string) *T { s.node().ensureExtra().name = name; return s.self }

// Value reports a value with the role, e.g. "40%" for a progressbar.
func (s *Styled[T]) Value(v string) *T { s.node().ensureExtra().value = v; return s.self }

// Selected reports a selected or checked state to agents.
func (s *Styled[T]) Selected(v bool) *T { s.node().ensureExtra().selected = some(v); return s.self }

func newNode() *Node {
	if buildingArena != nil {
		return buildingArena.alloc()
	}
	return &Node{forceW: -1, forceH: -1}
}

// DivEl is a box: the only element with children.
type DivEl struct{ Styled[DivEl] }

// Div creates an empty box. Children stack top to bottom unless Row is set.
func Div() *DivEl {
	var d *DivEl
	if buildingArena.pooled() {
		d = buildingArena.divs.alloc()
	} else {
		d = new(DivEl)
	}
	d.init(newNode(), d)
	return d
}

// TextEl is a run of text. It wraps to the available width.
type TextEl struct{ Styled[TextEl] }

// Text creates a text element; style it like any element (TextColor, TextSize,
// Bold) or let it inherit from its parent.
func Text(s string) *TextEl {
	var t *TextEl
	if buildingArena.pooled() {
		t = buildingArena.texts.alloc()
	} else {
		t = new(TextEl)
	}
	t.init(newNode(), t)
	t.node().text, t.node().isText = s, true
	return t
}

// Selectable lets the user drag-select and copy this text with Cmd/Ctrl+C
// and select all with Cmd/Ctrl+A. On touch devices a long-press selects text
// with drag handles and a floating Copy / Select All pill.
func (t *TextEl) Selectable() *TextEl {
	t.node().selectable = true
	return t
}

// SelectionColors customizes the selection highlight background and touch
// drag-handle color on Selectable text (for example on colored chat bubbles).
func (t *TextEl) SelectionColors(bg, handle color.NRGBA) *TextEl {
	ex := t.node().ensureExtra()
	ex.selBg, ex.selHandle = bg, handle
	return t
}

// WidgetEl wraps any core.Widget, such as Gio code wrapped in core.Func.
type WidgetEl struct{ Styled[WidgetEl] }

// Widget embeds w. It is laid out with the element's box as its constraints.
func Widget(w core.Widget) *WidgetEl {
	var e *WidgetEl
	if buildingArena.pooled() {
		e = buildingArena.widgets.alloc()
	} else {
		e = new(WidgetEl)
	}
	e.init(newNode(), e)
	e.node().widget = w
	return e
}

// Map builds one element per item, for Children.
func Map[T any](items []T, fn func(int, T) Element) []Element {
	out := make([]Element, 0, len(items))
	for i, it := range items {
		out = append(out, fn(i, it))
	}
	return out
}

// PinLeft keeps an element at an offset from its nearest ScrollX viewport's
// left edge. It retains layout space and paints above unpinned siblings.
func (s *Styled[T]) PinLeft(dp float32) *T {
	ex := s.node().style.ensureExtra()
	ex.pinX = -1
	ex.pinOffset = max(0, dp)
	return s.self
}

// PinRight is PinLeft relative to the right edge.
func (s *Styled[T]) PinRight(dp float32) *T {
	ex := s.node().style.ensureExtra()
	ex.pinX = 1
	ex.pinOffset = max(0, dp)
	return s.self
}

// OnContextMenu runs fn on a secondary pointer press. It does not consume
// primary clicks; add an OnKey handler for a keyboard context-menu action.
func (s *Styled[T]) OnContextMenu(fn func()) *T { return s.OnMousePress(pointer.ButtonSecondary, fn) }

// OnMousePress observes a primary, secondary or tertiary press without consuming
// descendant events or adding a Tab stop. Chords are ignored. It shares a handler
// with OnContextMenu; the last call wins. Zero clears it; invalid buttons are ignored.
func (s *Styled[T]) OnMousePress(button pointer.Buttons, fn func()) *T {
	switch button {
	case 0:
		if ex := s.node().extra; ex != nil {
			ex.onContextMenu = nil
			ex.contextButton = 0
		}
	case pointer.ButtonPrimary, pointer.ButtonSecondary, pointer.ButtonTertiary:
		ex := s.node().ensureExtra()
		ex.onContextMenu = fn
		ex.contextButton = button
	}
	return s.self
}

// Reveal exposes a fraction of this element's natural height, clipping both
// painting and input. Children retain their full layout, so text does not
// reflow vertically during an expand/collapse animation. NaN becomes zero.
func (s *Styled[T]) Reveal(fraction float32) *T {
	if fraction != fraction {
		fraction = 0
	}
	s.node().style.reveal = max(0, min(1, fraction))
	s.node().style.revealSet = true
	return s.self
}

// Themed renders a view with another palette, for a part of the window in
// different colors: a dark sidebar in a light window, a preview of a theme.
// The palette applies while the view renders and while it paints, so kit
// components and custom drawing inside follow it; the rest of the window
// keeps the global theme. The wrapper stretches its child; set its
// background to fill the area.
func (cx *Context) Themed(p theme.Palette, v View) *DivEl {
	restore := theme.Scope(p)
	child := v.Render(cx)
	restore()
	d := Div().Items(Stretch).Child(child)
	d.node().ensureExtra().palette = &p
	return d
}

// ScrollOffset controls absolute x/y offsets in dp for ScrollX/ScrollY. Offsets
// are clamped at paint time, including disabled frames. Omit it to allow user
// scrolling; when supplied, native scroll gestures and scrollbars are omitted.
func (s *Styled[T]) ScrollOffset(x, y float32) *T {
	if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) || math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) {
		return s.self
	}
	s.node().style.ensureExtra().controlledScroll = &[2]float32{x, y}
	return s.self
}

// ContentBottom selects an in-flow descendant whose border-box bottom aligns
// with siblings in a row using Items(ContentBottom). Nil, hidden, or missing
// descendants fall back to this element's bottom. This is geometric alignment,
// not a font baseline. Pass an element from the current render tree.
func (s *Styled[T]) ContentBottom(target Element) *T {
	n := s.node()
	if n.style.extra != nil {
		n.style.extra.contentBottom = nil
	}
	if target != nil {
		child := target.node()
		checkElementOwner(n, child)
		n.style.ensureExtra().contentBottom = child
	}
	return s.self
}

func (n *Node) hasDrag() bool { return n.onDragVal() != nil || n.dragMotion != nil }
func (n *Node) hasVisualMotion() bool {
	return n.pose != nil || n.layoutMotion != nil || n.dragMotion != nil || n.sharedLayout != nil
}

// OnPointerMove observes pointer entry and movement in local dp without
// consuming clicks from children. Disabled or modal-blocked elements do not
// receive these callbacks.
func (s *Styled[T]) OnPointerMove(fn func(x, y float32)) *T {
	s.node().ensureExtra().onPointerMove = fn
	return s.self
}
