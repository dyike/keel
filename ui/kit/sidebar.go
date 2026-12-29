package kit

import (
	"image/color"
	"slices"
	"sort"
	"strconv"

	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/ui/base"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
)

// SidebarItem is one destination in a Sidebar. IDs must be unique.
type SidebarItem struct {
	ID, Label     string
	Icon          IconName // optional; IconNone shows no icon
	IconView      el.View  // optional display-only custom icon, in the same 16dp slot; overrides Icon
	Disabled      bool
	Children      []SidebarItem
	Tag           el.View   // optional display-only marker right after the label, such as a Tag; hidden when collapsed
	Badge         int       // a count shown at the end; 0 hides it
	Suffix        el.View   // optional independent trailing content, hidden when collapsed
	SuffixOnHover bool      // reveal suffix on row hover, keyboard focus, or an open context menu
	ContextMenu   *MenuView // optional menu owned by this item; do not share between items
}

type sidebarSection struct {
	title  string
	action el.View
	items  []SidebarItem
}

type sidebarRowKind uint8

const (
	sidebarRowHeading sidebarRowKind = iota
	sidebarRowDivider
	sidebarRowItem
)

type sidebarRow struct {
	kind       sidebarRowKind
	top        float32
	height     float32
	sectionIdx int
	item       *SidebarItem
	depth      int
}

// SidebarView is the app's navigation column: sections of items, one
// selected. Collapsed it shows only icons, each with a tooltip. Items take
// focus with Tab; ↑ ↓ move between them.
type SidebarView struct {
	sections       []sidebarSection
	selected       string
	collapsed      bool
	side           el.Side
	borderWidth    float32
	collapsible    bool
	width          float32
	autoWidth      bool
	compact        bool
	rowHeight      float32
	height         float32
	disabled       bool
	header, footer el.View
	titleWeight    font.Weight
	titleSize      float32
	titleColor     *color.NRGBA
	resizable      bool
	resizing       bool
	minWidth       float32
	maxWidth       float32
	resizeGrab     float32
	onResize       func(dp float32)
	query          string
	expanded       map[string]bool
	positions      map[string]float32
	rows           []sidebarRow
	visibleIDs     []string
	revealID       string
	labelIDs       map[string]string
	tips           map[string]*TooltipView
	onChange       func(id string)
}

func Sidebar() *SidebarView {
	return &SidebarView{width: 220, autoWidth: true, rowHeight: 36, side: el.Left, borderWidth: 1, collapsible: true, labelIDs: map[string]string{}, tips: map[string]*TooltipView{}, expanded: map[string]bool{}}
}

// Section adds a titled group of items; an empty title adds no heading.
func (v *SidebarView) Section(title string, items ...SidebarItem) *SidebarView {
	return v.SectionAction(title, nil, items...)
}

// SectionAction is Section with trailing content in the heading, such as an
// add button. A section with an action keeps its heading while it is empty,
// unless a filter query is active.
func (v *SidebarView) SectionAction(title string, action el.View, items ...SidebarItem) *SidebarView {
	seen := map[string]bool{}
	for _, id := range v.allIDs() {
		seen[id] = true
	}
	if copy, ok := copySidebarItems(items, seen); ok {
		v.sections = append(v.sections, sidebarSection{title, action, copy})
	}
	return v
}

// SectionTitleWeight sets the weight of section headings, regular by default.
func (v *SidebarView) SectionTitleWeight(w font.Weight) *SidebarView { v.titleWeight = w; return v }

// SectionTitleSize sets section heading size in sp; zero restores theme.TextSm.
func (v *SidebarView) SectionTitleSize(sp float32) *SidebarView {
	if sp >= 0 && finiteNumber(float64(sp)) {
		v.titleSize = sp
	}
	return v
}

// Width sets the expanded width in dp, 220 by default.
func (v *SidebarView) Width(dp float32) *SidebarView {
	if dp > 0 && finiteNumber(float64(dp)) {
		v.width = dp
		v.autoWidth = false
	}
	return v
}

// AutoWidth adapts the preferred width to large text and uses an icon rail
// when the viewport cannot fit it. Width disables this; call AutoWidth after Width.
func (v *SidebarView) AutoWidth(on bool) *SidebarView { v.autoWidth = on; return v }

func (v *SidebarView) OnChange(fn func(id string)) *SidebarView { v.onChange = fn; return v }
func (v *SidebarView) Value() string                            { return v.selected }
func (v *SidebarView) SetValue(id string) {
	v.selected = id
	v.revealID = id
	v.expandParents(id)
}
func (v *SidebarView) Collapsed() bool      { return v.collapsed || v.compact }
func (v *SidebarView) SetCollapsed(on bool) { v.collapsed = on }

// SetBadge updates an item's count.
func (v *SidebarView) SetBadge(id string, n int) {
	if it := v.find(id); it != nil {
		it.Badge = n
	}
}

func (v *SidebarView) choose(id string) {
	if it := v.find(id); it == nil || it.Disabled || v.disabled || id == v.selected {
		return
	}
	v.selected = id
	if v.onChange != nil {
		v.onChange(id)
	}
}

func (v *SidebarView) item(cx *el.Context, prefix string, it SidebarItem, ids []string, depth int) el.Element {
	on := it.ID == v.selected
	disabled := v.disabled || it.Disabled
	fg := theme.Muted
	if on {
		fg = theme.PrimaryText
	}
	if disabled {
		fg = theme.Muted
	}
	id := prefix + "/" + it.ID
	row := el.Div().ID(id).Role("link").Name(it.Label).Selected(on).Disabled(disabled).
		Row().Items(el.Center).Gap(10).H(el.Dp(v.rowHeight)).Px(10).Pl(float32(10 + depth*14)).Rounded(theme.RadiusLg).CursorPointer().TextColor(theme.Text).TextSize(theme.TextControl).
		Focusable(true).FocusStyle(func(s *el.Style) { s.BorderColor(theme.Primary) }).
		OnClick(func() {
			if len(it.Children) > 0 {
				v.expanded[it.ID] = !v.expanded[it.ID]
			} else {
				v.choose(it.ID)
			}
		}).
		OnKey(func(e el.KeyEvent) bool {
			if e.Modifiers != 0 {
				return false
			}
			if key.Name(e.Name) == key.NameRightArrow && len(it.Children) > 0 {
				if e.State == el.KeyPress {
					v.expanded[it.ID] = true
				}
				return true
			}
			if key.Name(e.Name) == key.NameLeftArrow {
				if e.State == el.KeyPress {
					if v.expanded[it.ID] {
						v.expanded[it.ID] = false
					} else if parent := v.parent(it.ID); parent != "" {
						v.focusItem(cx, parent)
					}
				}
				return true
			}
			at := 0
			for i, id := range ids {
				if id == it.ID {
					at = i
					break
				}
			}
			j, ok := base.List{Count: len(ids), Disabled: func(i int) bool { return v.find(ids[i]).Disabled }}.Key(e.Name, at)
			if ok && e.State == el.KeyPress && j >= 0 {
				v.focusItem(cx, ids[j])
			}
			return ok
		})
	if it.IconView != nil {
		row.Child(el.Div().Size(el.Dp(16)).NoShrink().Center().Child(it.IconView.Render(cx)))
	} else if it.Icon != IconNone {
		row.Child(Icon(it.Icon).Size(16).Color(fg).Render(cx))
	} else if v.Collapsed() {
		row.Child(el.Text(string([]rune(it.Label)[:min(1, len([]rune(it.Label)))])))
	}
	if len(it.Children) > 0 {
		row.Role("button").Value(strconv.FormatBool(v.expanded[it.ID]))
	}
	if disabled {
		row.TextColor(theme.Muted)
	}
	if on {
		row.Bg(theme.Subtle).Bold()
	} else {
		row.Hover(func(s *el.Style) { s.Bg(theme.SubtleHover) })
	}
	if !v.Collapsed() {
		// Keep the tag and disclosure next to the label, while the label can
		// still truncate within the remaining space before independent suffixes.
		labelID := v.labelIDs[it.ID]
		if labelID == "" {
			labelID = id + "/label"
			v.labelIDs[it.ID] = labelID
		}
		label := el.Div().Row().Items(el.Center).Gap(6).Grow().W(el.Dp(0)).Child(el.Text(it.Label).ID(labelID).MaxLines(1))
		if it.Tag != nil {
			// A selected row is bold; its marker keeps its own weight.
			label.Child(el.Div().NoShrink().Weight(font.Normal).Child(it.Tag.Render(cx)))
		}
		if len(it.Children) > 0 {
			icon := IconChevronRight
			if v.expanded[it.ID] {
				icon = IconChevronDown
			}
			label.Child(el.Div().Size(el.Dp(14)).NoShrink().Child(Icon(icon).Size(14).Color(fg).Render(cx)))
		}
		row.Child(label)
		if it.Badge > 0 {
			count := strconv.Itoa(it.Badge)
			if it.Badge > 99 {
				count = "99+"
			}
			row.Child(el.Div().Role("badge").Name(strconv.Itoa(it.Badge)).Value(count).
				MinW(el.Dp(24)).H(el.Dp(20 * max(1, cx.TextScale()))).Center().NoShrink().Rounded(theme.RadiusSm).
				TextSize(theme.TextXs).TextColor(theme.Muted).Child(el.Text(count)))
		}
		var content el.Element = row
		if it.Suffix != nil {
			row.Grow().W(el.Dp(0))
			frameID := prefix + "/" + it.ID + "/frame"
			frame := el.Div().ID(frameID).Row().Items(el.Center).H(el.Dp(v.rowHeight)).Rounded(theme.RadiusLg).Disabled(disabled)
			if on {
				frame.Bg(theme.Subtle)
			} else if !disabled {
				frame.Hover(func(s *el.Style) { s.Bg(theme.SubtleHover) })
			}
			suffix := el.Div().ID(prefix + "/" + it.ID + "/suffix").NoShrink().MaxW(el.Dp(v.width / 2)).Pr(theme.SpaceSm).Child(it.Suffix.Render(cx))
			if it.SuffixOnHover && !cx.Hovered(frameID) && !cx.FocusVisible(prefix+"/"+it.ID) && !cx.FocusWithin(prefix+"/"+it.ID+"/suffix") && (it.ContextMenu == nil || !it.ContextMenu.Value()) {
				// Preserve the title width while hiding both paint and interaction.
				suffix.Opacity(0).Disabled(true)
			}
			content = frame.Child(row, suffix)
		}
		if cx.Hovered(id) || cx.FocusWithin(id) {
			available, _ := cx.LastSize(labelID)
			weight := font.Normal
			if on {
				weight = font.Bold
			}
			needed, _ := cx.MeasureText(it.Label, theme.TextControl, weight)
			if needed > available+1 {
				tip := v.itemTooltip(it.ID)
				tip.text = it.Label
				tip.renderHint(cx, id)
			} else if tip := v.tips[it.ID]; tip != nil {
				tip.shown, tip.muted = false, false
			}
		} else if tip := v.tips[it.ID]; tip != nil {
			tip.shown, tip.muted = false, false
		}
		return v.itemMenu(cx, it, content)
	}
	// Collapsed: icon only, the label in a tooltip; a dot stands for the badge.
	row.Justify(el.Center).Px(0).WFull()
	if it.Badge > 0 {
		row = el.Div().WFull().Items(el.Stretch).Child(row, el.Div().Absolute().Top(4).Right(8).Child(Badge(1).Dot().Tone(ToneInfo).Render(cx)))
	}
	tip := v.tips[it.ID]
	if tip == nil {
		tip = &TooltipView{}
		v.tips[it.ID] = tip
	}
	tip.Placement(el.Right, el.Center).Offset(4)
	if v.side == el.Right {
		tip.Placement(el.Left, el.Center)
	}
	tip.text, tip.target = it.Label, el.ViewFunc(func(*el.Context) el.Element { return row })
	return v.itemMenu(cx, it, tip.Render(cx))
}

func (v *SidebarView) Render(cx *el.Context) el.Element {
	base := autoID("sidebar", v)
	text := locale.Current()
	width := v.adapt(cx)
	scale := max(float32(1), cx.TextScale())
	titleSize := v.titleSize
	if titleSize == 0 {
		titleSize = theme.TextSm
	}
	headingHeight := max(float32(28), titleSize+12) * scale
	if v.Collapsed() {
		width = 56
	}
	nav := el.Div().Role("navigation").Name(text.Menu).W(el.Dp(width)).NoShrink().When(theme.BgGradient.IsZero(), func(d *el.DivEl) { d.Bg(theme.Bg) }).Px(theme.SpaceLg).Py(theme.SpaceLg).Gap(theme.SpaceMd).Items(el.Stretch).Disabled(v.disabled)
	if v.Collapsed() {
		nav.Px(theme.SpaceMd)
	}
	if v.height > 0 {
		nav.H(el.Dp(v.height))
	}
	if v.header != nil {
		nav.Child(el.Div().ID(base + "/header").NoShrink().Child(v.header.Render(cx)))
	}
	// Put the 10dp scrollbar hit area in the outer gutter, leaving 2dp
	// between it and the rows. Extend into the existing navigation padding
	// so expanded labels keep their available width.
	body := el.Div().ID(base + "/scroll").Grow().MinH(el.Dp(0)).ScrollY().Gap(theme.SpaceXs).Items(el.Stretch).Mx(-12).Px(theme.SpaceLg)
	if v.Collapsed() {
		body.Mx(-8).Pl(theme.SpaceMd)
	}
	_, viewportHeight := cx.ViewportSize()
	nav.MaxH(el.Dp(viewportHeight))
	if v.revealID != "" {
		v.expandParents(v.revealID)
	}
	if v.positions == nil {
		v.positions = make(map[string]float32)
	} else {
		clear(v.positions)
	}
	v.rows = v.rows[:0]
	v.visibleIDs = v.visibleIDs[:0]
	y := float32(0)
	gap := float32(theme.SpaceXs)
	var collectItems func([]SidebarItem, int)
	collectItems = func(items []SidebarItem, depth int) {
		for i := range items {
			it := &items[i]
			if !v.shown(*it) {
				continue
			}
			v.positions[it.ID] = y
			v.visibleIDs = append(v.visibleIDs, it.ID)
			v.rows = append(v.rows, sidebarRow{
				kind:   sidebarRowItem,
				top:    y,
				height: v.rowHeight,
				item:   it,
				depth:  depth,
			})
			y += v.rowHeight + gap
			if v.open(*it) {
				collectItems(it.Children, depth+1)
			}
		}
	}
	for i := range v.sections {
		s := &v.sections[i]
		if !slices.ContainsFunc(s.items, v.shown) && (s.action == nil || v.query != "" || v.Collapsed()) {
			continue
		}
		if s.title != "" && !v.Collapsed() {
			v.rows = append(v.rows, sidebarRow{
				kind:       sidebarRowHeading,
				top:        y,
				height:     headingHeight,
				sectionIdx: i,
			})
			y += headingHeight + gap
		} else if i > 0 {
			v.rows = append(v.rows, sidebarRow{
				kind:   sidebarRowDivider,
				top:    y,
				height: 17,
			})
			y += 17 + gap
		}
		collectItems(s.items, 0)
	}
	// Close any open context menu whose item is hidden or disabled. Only touch
	// items with an open menu so scrolling stays O(1) in map allocations.
	var closeHiddenMenus func([]SidebarItem)
	closeHiddenMenus = func(items []SidebarItem) {
		for i := range items {
			it := &items[i]
			if it.ContextMenu != nil && it.ContextMenu.Value() {
				if _, ok := v.positions[it.ID]; !ok || v.disabled || it.Disabled {
					it.ContextMenu.SetValue(false)
				}
			}
			if len(it.Children) > 0 {
				closeHiddenMenus(it.Children)
			}
		}
	}
	for i := range v.sections {
		closeHiddenMenus(v.sections[i].items)
	}

	first, last := 0, len(v.rows)
	// Accessibility clients need the offscreen links and their bounds to
	// request scrolling. A spacer alone has no semantic children.
	if len(v.rows) > 0 && !cx.NeedsOffscreenSemantics() {
		off, view, _ := cx.ScrollState(base + "/scroll")
		if view <= 0 {
			if v.height > 0 {
				view = v.height
			} else if viewportHeight > 0 {
				view = viewportHeight
			} else {
				view = 600
			}
		}
		overscan := v.rowHeight * 2
		minY := max(float32(0), off-overscan)
		maxY := off + view + overscan
		first = sort.Search(len(v.rows), func(i int) bool {
			return v.rows[i].top+v.rows[i].height > minY
		})
		last = sort.Search(len(v.rows), func(i int) bool {
			return v.rows[i].top >= maxY
		})
		if first > last {
			first = last
		}
	}
	if first > 0 {
		spacerH := max(float32(0), v.rows[first].top-gap)
		body.Child(el.Div().NoShrink().H(el.Dp(spacerH)))
	}
	ids := v.visibleIDs
	for i := first; i < last; i++ {
		row := v.rows[i]
		switch row.kind {
		case sidebarRowHeading:
			s := &v.sections[row.sectionIdx]
			titleColor := theme.Muted
			if v.titleColor != nil {
				titleColor = *v.titleColor
			}
			heading := el.Div().H(el.Dp(headingHeight)).Px(10).Row().Items(el.Center).Child(el.Text(s.title).Grow().TextSize(titleSize).TextColor(titleColor).Weight(v.titleWeight))
			if s.action != nil {
				// Trailing actions sit flush with the content edge, like a header toolbar.
				heading.Pr(0).Child(s.action.Render(cx))
			}
			body.Child(heading)
		case sidebarRowDivider:
			body.Child(el.Div().H(el.Dp(17)).Px(theme.SpaceMd).Justify(el.Center).Child(el.Div().H(el.Dp(1)).Bg(theme.Border)))
		case sidebarRowItem:
			body.Child(v.item(cx, base, *row.item, ids, row.depth))
		}
	}
	if last < len(v.rows) && last > 0 {
		totalHeight := v.rows[len(v.rows)-1].top + v.rows[len(v.rows)-1].height
		lastBottom := v.rows[last-1].top + v.rows[last-1].height
		spacerH := max(float32(0), totalHeight-lastBottom-gap)
		body.Child(el.Div().NoShrink().H(el.Dp(spacerH)))
	}
	nav.Child(body)
	if v.footer != nil {
		nav.Child(el.Div().ID(base + "/footer").NoShrink().Child(v.footer.Render(cx)))
	}
	name, icon := text.CollapseSidebar, IconChevronLeft
	if v.Collapsed() {
		name, icon = text.ExpandSidebar, IconChevronRight
	}
	if v.side == el.Right {
		icon = IconChevronRight
		if v.Collapsed() {
			icon = IconChevronLeft
		}
	}
	label := name
	if v.Collapsed() {
		label = ""
	}
	if v.collapsible && !v.compact {
		nav.Child(el.Div().H(el.Dp(1)).NoShrink().Mx(8).Bg(theme.Border),
			el.Div().NoShrink().Items(el.Stretch).Child(Button(label, func() { v.collapsed = !v.collapsed; v.revealID = v.selected }).Name(name).Icon(icon).Variant(ButtonGhost).Size(28).Render(cx)))
	}
	if v.revealID != "" {
		target := v.revealID
		cx.AfterEnabled(base+"/scroll", sidebarRevealKey{v, target}, 0, func() {
			if top, ok := v.positions[target]; ok {
				cx.ScrollIntoView(base+"/scroll", top, top+v.rowHeight)
			}
			v.revealID = ""
		})
	}
	root := el.Div().Row().Items(el.Stretch)
	border := v.border(cx, base, width)
	if v.side == el.Right {
		return root.Child(border, nav)
	}
	return root.Child(nav, border)
}

// adapt keeps display density separate from accessibility text scaling.
func (v *SidebarView) adapt(cx *el.Context) float32 {
	scale := max(float32(1), cx.TextScale())
	v.rowHeight = 36 * scale
	v.compact = false
	width := v.width
	if v.autoWidth && scale > 1 {
		width *= scale
		viewport, _ := cx.ViewportSize()
		// Keep room for the page; never grow a navigation column indefinitely.
		limit := min(float32(420), max(float32(0), viewport-240))
		if limit < v.width {
			v.compact = true
		} else {
			width = min(width, limit)
		}
	}
	return width
}

func (v *SidebarView) itemTooltip(id string) *TooltipView {
	tip := v.tips[id]
	if tip == nil {
		tip = &TooltipView{}
		v.tips[id] = tip
	}
	tip.Placement(el.Right, el.Center).Offset(4)
	if v.side == el.Right {
		tip.Placement(el.Left, el.Center)
	}
	return tip
}
