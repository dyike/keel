package el

import (
	"image/color"

	"github.com/dyike/keel/ui/theme"

	"github.com/dyike/keel/gio/io/pointer"
	"github.com/dyike/keel/gio/unit"
)

// Length is a size along one axis: automatic, a fixed number of dp or sp, or a
// fraction of the parent's content box.
type Length struct {
	kind  lengthKind
	value float32
}

type lengthKind uint8

const (
	autoLen lengthKind = iota
	dpLen
	fracLen
	spLen
	frLen
)

// Auto sizes an element to its content, or stretches it where the parent aligns
// items with Stretch.
var Auto = Length{}

// Dp is a fixed length.
func Dp(v float32) Length { return Length{dpLen, v} }

// Sp is a fixed length that follows the user's font scale.
func Sp(v float32) Length { return Length{spLen, v} }

// Frac is a fraction of the parent's content box: Frac(1) is the full width.
func Frac(f float32) Length { return Length{fracLen, f} }

// Fr is a flexible track weight in GridCols: Fr(2) takes twice the free space
// of Fr(1). Outside GridCols it behaves as Auto.
func Fr(weight float32) Length {
	if weight < 0 {
		weight = 0
	}
	return Length{frLen, weight}
}

// Full is Frac(1).
var Full = Frac(1)

// px resolves l against a parent size in pixels; -1 means automatic.
func (l Length) px(m unit.Metric, parent int) int {
	switch l.kind {
	case dpLen:
		return m.Dp(unit.Dp(l.value))
	case spLen:
		return m.Sp(unit.Sp(l.value))
	case fracLen:
		if parent < 0 || parent >= inf {
			return -1
		}
		return int(float32(parent) * l.value)
	}
	return -1
}

// Edges are per-side lengths in dp.
type Edges struct{ Top, Right, Bottom, Left float32 }

// Align positions children along an axis.
type Align uint8

const (
	Start Align = iota
	Center
	End
	Stretch       // cross axis only: fill the container
	SpaceBetween  // main axis only
	SpaceAround   // main axis only
	ContentBottom // row cross axis only: align selected descendant bottoms
	FirstLine     // row cross axis only: line up first lines of text; children without text center on it
)

// styleExtra holds rare Style modifiers (grid, Liquid Glass, per-corner radii,
// absolute edge offsets, gradients, shadows, cursors, pinning, translations,
// scroll versions), allocated lazily and pooled in nodeArena.
type styleExtra struct {
	gridCols                 []Length
	sharedGradient           *sharedGradient // paint-only shared handoff
	contentBottom            *Node
	controlledScroll         *[2]float32
	gradient                 *theme.Gradient // painted instead of bg when set
	shadow                   *theme.Elevation
	cursor                   pointer.Cursor
	grid, colSpan, rowSpan   int
	pinX                     int // -1 left, +1 right of nearest horizontal viewport
	endVersion, keepVersion  int // ScrollToEndOn; jumps to the end when it changes
	colGap, rowGap           optional[float32]
	top, right, bottom, left optional[float32]
	corners                  optional[[4]float32]
	glass                    GlassSurface
	translate                [2]float32
	aspectRatio              float32
	pinOffset                float32
}

// Style is everything an element can look like. Build it with the methods
// shared by all elements (see Styled); Hover and Active take a func that
// changes a Style, whose methods mirror the element ones.
type Style struct {
	extra *styleExtra // rare modifiers, allocated lazily and pooled in nodeArena

	w, h, minW, minH Length
	maxW, maxH       Length
	pad, margin      Edges
	text             textStyle

	reveal      float32
	gap         float32
	grow        float32
	shrink      float32
	borderWidth float32
	radius      float32
	opacity     float32
	borderColor color.NRGBA
	bg          optional[color.NRGBA]

	justify, align   Align
	selfAlign        optional[Align]
	scrollbarMode    ScrollbarMode
	revealSet        bool
	wrap             bool
	wrapFit          bool
	row              bool // lay children out left to right; default top to bottom
	alignSet         bool // align was set by Items; see crossAlign
	scrollX, scrollY bool
	scrollbarModeSet bool
	stickBottom      bool
	absolute         bool
	borderDashed     bool
	hidden           bool
	opacitySet       bool
}

func (s *Style) ensureExtra() *styleExtra {
	if s.extra == nil {
		if buildingArena.pooled() {
			s.extra = buildingArena.styleExtras.alloc()
		} else {
			s.extra = new(styleExtra)
		}
	}
	return s.extra
}

func (s *Style) ensureGlass() *GlassSurface {
	return &s.ensureExtra().glass
}

func (s *Style) glassStyle() GlassStyle {
	if s.extra == nil {
		return GlassNone
	}
	return s.extra.glass.Style
}

func (s *Style) gridCount() int {
	if s.extra == nil {
		return 0
	}
	return s.extra.grid
}

func (s *Style) gridColsSlice() []Length {
	if s.extra == nil {
		return nil
	}
	return s.extra.gridCols
}

func (s *Style) colSpanVal() int {
	if s.extra == nil {
		return 0
	}
	return s.extra.colSpan
}

func (s *Style) rowSpanVal() int {
	if s.extra == nil {
		return 0
	}
	return s.extra.rowSpan
}

func (s *Style) pinXVal() int {
	if s.extra == nil {
		return 0
	}
	return s.extra.pinX
}

func (s *Style) pinOffsetVal() float32 {
	if s.extra == nil {
		return 0
	}
	return s.extra.pinOffset
}

func (s *Style) endVersionVal() int {
	if s.extra == nil {
		return 0
	}
	return s.extra.endVersion
}

func (s *Style) keepVersionVal() int {
	if s.extra == nil {
		return 0
	}
	return s.extra.keepVersion
}

func (s *Style) controlledScrollVal() *[2]float32 {
	if s.extra == nil {
		return nil
	}
	return s.extra.controlledScroll
}

func (s *Style) contentBottomNode() *Node {
	if s.extra == nil {
		return nil
	}
	return s.extra.contentBottom
}

func (s *Style) aspectRatioVal() float32 {
	if s.extra == nil {
		return 0
	}
	return s.extra.aspectRatio
}

func (s *Style) translateVal() [2]float32 {
	if s.extra == nil {
		return [2]float32{}
	}
	return s.extra.translate
}

func (s *Style) cursorVal() pointer.Cursor {
	if s.extra == nil {
		return pointer.CursorDefault
	}
	return s.extra.cursor
}

func (s *Style) gradientVal() *theme.Gradient {
	if s.extra == nil {
		return nil
	}
	return s.extra.gradient
}

func (s *Style) sharedGradientVal() *sharedGradient {
	if s.extra == nil {
		return nil
	}
	return s.extra.sharedGradient
}

func (s *Style) shadowVal() *theme.Elevation {
	if s.extra == nil {
		return nil
	}
	return s.extra.shadow
}

// Optional values stay inline. Presence is independent of the value: transparent
// colors, Start alignment, zero offsets and normal weight override inheritance.
// Unlike pointers into a Style, these remain independent when a style is copied.
type optional[T any] struct {
	value T
	set   bool
}

func some[T any](v T) optional[T] { return optional[T]{value: v, set: true} }

func (o optional[T]) or(fallback T) T {
	if o.set {
		return o.value
	}
	return fallback
}

// textStyle is inherited by descendants unless they set their own.
type textStyle struct {
	size       unit.Sp               // 4
	lineHeight float32               // 4: multiple of the size; 0 keeps the font's own
	lines      int32                 // 4
	color      optional[color.NRGBA] // 5
	weight     int16                 // 2
	weightSet  bool                  // 1
	align      optional[Align]       // 2
	mono       optional[bool]        // 2
	italic     optional[bool]        // 2
}

func (t textStyle) inherit(parent textStyle) textStyle {
	if !t.align.set {
		t.align = parent.align
	}
	if !t.color.set {
		t.color = parent.color
	}
	if t.size == 0 {
		t.size = parent.size
	}
	if !t.weightSet {
		t.weight, t.weightSet = parent.weight, parent.weightSet
	}
	if !t.mono.set {
		t.mono = parent.mono
	}
	if !t.italic.set {
		t.italic = parent.italic
	}
	if t.lineHeight == 0 {
		t.lineHeight = parent.lineHeight
	}
	if t.lines == 0 {
		t.lines = parent.lines
	}
	return t
}

// Visual changes, usable in Hover and Active. They return the Style so calls chain.
func (s *Style) Bg(c color.NRGBA) *Style {
	s.bg = some(c)
	if s.extra != nil {
		s.extra.gradient, s.extra.sharedGradient = nil, nil
	}
	return s
}

// BgGradient fills the background with a linear gradient instead of a solid
// color; a later Bg replaces it. A zero gradient changes nothing, so a
// theme's optional gradient can be passed as is.
func (s *Style) BgGradient(g theme.Gradient) *Style {
	if !g.IsZero() {
		ex := s.ensureExtra()
		ex.gradient, ex.sharedGradient = &g, nil
	}
	return s
}
func (s *Style) BorderColor(c color.NRGBA) *Style { s.borderColor = c; return s }
func (s *Style) TextColor(c color.NRGBA) *Style   { s.text.color = some(c); return s }

// GlassBoost lifts the specular luminance of a Liquid Glass surface (0..1),
// intended for Hover and Active style callbacks.
func (s *Style) GlassBoost(boost float32) *Style {
	s.ensureGlass().Boost = boost
	return s
}

// GlassTint sets the translucent tint color of a Liquid Glass surface.
func (s *Style) GlassTint(c color.NRGBA) *Style {
	s.ensureGlass().Tint = c
	return s
}

// GlassClarity adjusts the clarity (0..1) of large Liquid Glass panes.
func (s *Style) GlassClarity(clarity float32) *Style {
	s.ensureGlass().Clarity = min(max(clarity, 0), 1)
	return s
}

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

// BorderDashed switches the border between dashed and solid.
func (s *Style) BorderDashed(on bool) *Style { s.borderDashed = on; return s }

// crossAlign is the cross-axis alignment in effect. Rows center their
// children by default, so an icon beside text lines up without Items(Center):
// stretching left text drawn at the top of a taller box. Columns and grids
// stretch, so blocks fill the width and grid cells share a row's height.
func (s *Style) crossAlign() Align {
	if s.alignSet {
		return s.align
	}
	if s.row && s.gridCount() == 0 {
		return Center
	}
	return Stretch
}

// itemAlign returns the cross-axis alignment for a child, honoring Self over
// the parent's Items alignment.
func (s *Style) itemAlign(parent Align) Align {
	if s.selfAlign.set {
		return s.selfAlign.value
	}
	return parent
}

func (s *Style) colGapDp() float32 {
	if s.extra != nil && s.extra.colGap.set {
		return s.extra.colGap.value
	}
	return s.gap
}

func (s *Style) rowGapDp() float32 {
	if s.extra != nil && s.extra.rowGap.set {
		return s.extra.rowGap.value
	}
	return s.gap
}
