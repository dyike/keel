package kit

import (
	"slices"
	"strconv"
	"strings"

	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
)

// SettingItem is one row of a settings page: a label, an optional
// description, and the control that changes it.
type SettingItem struct {
	Label, Description string
	Control            el.View
	// DescriptionContent replaces plain description rendering; Description remains searchable.
	DescriptionContent el.View
	Keywords           []string
	Content            el.View // Replaces the whole row body.
	Vertical, Disabled bool
	// Reset restores application-owned defaults; disabled rows are skipped.
	Reset func()
}

type settingsSection struct {
	category   string
	title      string
	items      []SettingItem
	groups     []SettingGroup
	suffix     el.View
	resettable bool
}

// SettingGroup collects rows under an optional title and an outside footer.
type SettingGroup struct {
	Title  string
	Items  []SettingItem
	Footer el.View
	// Nil inherits the settings group variant.
	Variant *GroupBoxVariant
}

// SettingPage is one navigation destination. Titles must be unique.
type SettingPage struct {
	// Category groups pages in the sidebar. Empty keeps the ungrouped layout.
	Category    string
	Title       string
	Icon        IconName
	Groups      []SettingGroup
	TitleSuffix el.View
	Resettable  bool
}

// SettingsView is a preferences page: a list of sections on the left, the
// chosen section's rows on the right, and a search box that finds rows in
// every section by label or description.
type SettingsView struct {
	size            SettingsSize
	groupNavigation bool
	searchInSidebar bool
	hideSearch      bool
	hidePageHeading bool
	availableWidth  float32
	groupTargets    map[string]settingsGroupTarget
	pendingGroup    *settingsGroupTarget
	sections        []settingsSection
	icons           []IconName
	nav             *SidebarView
	query           string
	variant         GroupBoxVariant
	spacing         float32
}

func Settings() *SettingsView {
	v := &SettingsView{nav: Sidebar().Width(180)}
	v.nav.OnChange(func(id string) {
		v.pendingGroup = nil
		if target, ok := v.groupTargets[id]; ok {
			v.pendingGroup = &target
		}
	})
	return v
}

// Section adds a section of rows; its title also names it in the side list.
func (v *SettingsView) Section(title string, icon IconName, items ...SettingItem) *SettingsView {
	v.sections = append(v.sections, settingsSection{title: title, items: cloneSettingItems(items)})
	v.icons = append(v.icons, icon)
	if v.nav.Value() == "" {
		v.nav.SetValue(title)
	}
	return v
}

// Page adds an owned snapshot of a page and its groups. Views and callbacks remain shared.
func (v *SettingsView) Page(page SettingPage) *SettingsView {
	groups := slices.Clone(page.Groups)
	for i := range groups {
		groups[i].Items = cloneSettingItems(groups[i].Items)
		if groups[i].Variant != nil {
			variant := *groups[i].Variant
			groups[i].Variant = &variant
		}
	}
	v.sections = append(v.sections, settingsSection{category: page.Category, title: page.Title, groups: groups, suffix: page.TitleSuffix, resettable: page.Resettable})
	v.icons = append(v.icons, page.Icon)
	if v.Value() == "" {
		v.SetValue(page.Title)
	}
	return v
}
func cloneSettingItems(items []SettingItem) []SettingItem {
	items = slices.Clone(items)
	for i := range items {
		items[i].Keywords = slices.Clone(items[i].Keywords)
	}
	return items
}

// GroupVariant sets the default group surface.
func (v *SettingsView) GroupVariant(variant GroupBoxVariant) *SettingsView {
	if variant <= GroupBoxRecessed {
		v.variant = variant
	}
	return v
}

// Searchable controls whether the settings search input is shown (enabled by default).
// Disabling search also clears any active query.
func (v *SettingsView) Searchable(on bool) *SettingsView {
	v.hideSearch = !on
	if v.hideSearch {
		v.query = ""
	}
	return v
}

// RowSpacing sets row vertical padding in dp; zero restores the theme default.
func (v *SettingsView) RowSpacing(dp float32) *SettingsView {
	if dp >= 0 && dp < 1024 {
		v.spacing = dp
	}
	return v
}

// SearchInSidebar places search above desktop navigation; compact layouts keep it in content.
func (v *SettingsView) SearchInSidebar(on bool) *SettingsView {
	v.searchInSidebar = on
	v.nav.Collapsible(!on)
	if on {
		v.nav.SetCollapsed(false)
		v.nav.Width(210)
	} else {
		v.nav.Width(180)
	}
	return v
}

// AvailableWidth sets the containing panel width in dp for responsive layout.
// Zero uses the window viewport. It does not change the view's requested size.
func (v *SettingsView) AvailableWidth(dp float32) *SettingsView {
	v.availableWidth = max(0, dp)
	return v
}

// PageHeading controls the page heading above groups, enabled by default.
func (v *SettingsView) PageHeading(on bool) *SettingsView { v.hidePageHeading = !on; return v }

// Query returns the current search text. SetQuery also reconciles page selection.
func (v *SettingsView) Query() string         { return v.query }
func (v *SettingsView) SetQuery(query string) { v.query = query; v.reconcileSearch() }
func settingMatches(it SettingItem, q string) bool {
	return q == "" || strings.Contains(strings.ToLower(it.Label+" "+it.Description+" "+strings.Join(it.Keywords, " ")), q)
}
func (s settingsSection) allGroups() []SettingGroup {
	if s.groups != nil {
		return s.groups
	}
	return []SettingGroup{{Items: s.items}}
}
func (s settingsSection) matches(q string) bool {
	for _, g := range s.allGroups() {
		for _, it := range g.Items {
			if settingMatches(it, q) {
				return true
			}
		}
	}
	return false
}
func (v *SettingsView) reconcileSearch() {
	q := strings.ToLower(strings.TrimSpace(v.query))
	if q == "" {
		return
	}
	first := ""
	for _, s := range v.sections {
		if !s.matches(q) {
			continue
		}
		if s.title == v.Value() {
			return
		}
		if first == "" {
			first = s.title
		}
	}
	if first != "" {
		v.SetValue(first)
	}
}

// ResetPage invokes each enabled row's reset callback, including filtered-out rows.
// Callbacks are captured before invocation so reentrant page additions do not join this reset.
func (v *SettingsView) ResetPage(title string) {
	var callbacks []func()
	for _, s := range v.sections {
		if s.title == title && s.resettable {
			for _, g := range s.allGroups() {
				for _, it := range g.Items {
					if !it.Disabled && it.Reset != nil {
						callbacks = append(callbacks, it.Reset)
					}
				}
			}
			break
		}
	}
	for _, fn := range callbacks {
		fn()
	}
}

// Value is the shown section's title; SetValue shows another.
func (v *SettingsView) Value() string {
	if target, ok := v.groupTargets[v.nav.Value()]; ok {
		return target.page
	}
	return v.nav.Value()
}
func (v *SettingsView) SetValue(title string) { v.pendingGroup = nil; v.nav.SetValue(title) }

func (v *SettingsView) row(cx *el.Context, it SettingItem, narrow bool) el.Element {
	if it.Content != nil {
		return el.Div().Role("group").Name(it.Label).Disabled(it.Disabled).Child(it.Content.Render(cx))
	}
	label, description, padding, gap, column := v.settingsMetrics()
	narrow = narrow || it.Vertical
	text := el.Div().Gap(theme.SpaceXxs).Child(el.Text(it.Label).TextSize(label))
	if it.DescriptionContent != nil {
		text.Child(it.DescriptionContent.Render(cx))
	} else if it.Description != "" {
		text.Child(el.Text(it.Description).TextSize(description).TextColor(theme.Muted))
	}
	row := el.Div().Role("group").Name(it.Label).Row().Items(el.Center).Gap(gap).Py(padding).Child(text)
	row.Disabled(it.Disabled)
	if v.spacing > 0 {
		row.Py(v.spacing)
	}
	if narrow {
		text.WFull()
		row.Col().Items(el.Stretch).Gap(theme.SpaceMd)
	} else {
		text.Grow().W(el.Dp(0))
	}
	if it.Control != nil {
		if n, ok := it.Control.(interface{ setName(string) }); ok {
			n.setName(it.Label) // the row label names an unlabelled control
		}
		// A fixed column: fields fill it, switches and checkboxes sit at its end.
		control := el.Div().NoShrink().W(el.Dp(column)).MaxW(el.Full).Items(el.End).Child(it.Control.Render(cx))
		if narrow {
			control.Items(el.Start)
		}
		row.Child(control)
	}
	return row
}

func (v *SettingsView) Render(cx *el.Context) el.Element {
	text := locale.Current()
	width, _ := cx.ViewportSize()
	if v.availableWidth > 0 {
		width = v.availableWidth
	}
	narrow := width < 600
	horizontal := narrow || v.searchInSidebar && width < 800
	v.reconcileSearch()
	q := strings.ToLower(strings.TrimSpace(v.query))
	pageValue := v.Value()
	oldSelection := v.nav.Value()
	v.groupTargets = make(map[string]settingsGroupTarget)
	nav := sidebarSection{}
	var navigationSections []sidebarSection
	for i, s := range v.sections {
		if q != "" && !s.matches(q) {
			continue
		}
		if len(nav.items) > 0 && nav.title != s.category {
			navigationSections = append(navigationSections, nav)
			nav = sidebarSection{}
		}
		nav.title = s.category
		nav.items = append(nav.items, SidebarItem{ID: s.title, Label: s.title, Icon: v.icons[i]})
		if v.groupNavigation {
			for gi, g := range s.allGroups() {
				if g.Title == "" || !settingGroupMatches(g, q) {
					continue
				}
				key := v.groupID(i, gi)
				v.groupTargets[key] = settingsGroupTarget{s.title, gi}
				nav.items = append(nav.items, SidebarItem{ID: key, Label: g.Title, Icon: IconChevronRight})
			}
		}
	}
	if oldSelection != pageValue {
		if _, ok := v.groupTargets[oldSelection]; !ok {
			v.nav.SetValue(pageValue)
			v.pendingGroup = nil
		}
	}
	if len(nav.items) > 0 {
		navigationSections = append(navigationSections, nav)
	}
	v.nav.sections = navigationSections
	id := autoID("settings", v)
	content := el.Div().ID(id + "/content").Grow().W(el.Dp(0)).ScrollY().Px(theme.Space2xl).Py(theme.SpaceXl).Items(el.Stretch)
	search := searchField(cx, id+"/searchbox", id+"/search", el.Input().ID(id+"/search").Name(text.SearchSettings).Placeholder(text.SearchSettings).Bind(&v.query)).Mb(8)
	if v.searchInSidebar {
		content.Pt(56).Pr(32).Pl(28)
		if horizontal {
			content.Pt(20).Px(24)
		}
	}
	if !v.searchInSidebar && !v.hideSearch {
		content.Child(search)
	}
	var pendingElement el.Element
	found := false
	fixedGroupTitle := ""
	for pi, s := range v.sections {
		if s.title != v.Value() {
			continue
		}
		pageID := id + "/page/" + strconv.Itoa(pi)
		var groups []el.Element
		for gi, g := range s.allGroups() {
			var rows []el.Element
			for ii, it := range g.Items {
				if !settingMatches(it, q) {
					continue
				}
				if len(rows) > 0 {
					rows = append(rows, el.Div().H(el.Dp(1)).Bg(theme.Border))
				}
				rows = append(rows, el.Div().ID(pageID+"/group/"+strconv.Itoa(gi)+"/row/"+strconv.Itoa(ii)).Child(v.row(cx, it, narrow)))
			}
			if len(rows) == 0 {
				continue
			}
			variant := v.variant
			if g.Variant != nil {
				variant = *g.Variant
			}
			groupTitle := g.Title
			if v.searchInSidebar && v.hidePageHeading && len(groups) == 0 {
				fixedGroupTitle, groupTitle = groupTitle, ""
			}
			group := GroupBox(groupTitle).Variant(variant).Footer(g.Footer).Child(el.ViewFunc(func(*el.Context) el.Element { return el.Div().Items(el.Stretch).Children(rows) }))
			if v.searchInSidebar && variant == GroupBoxNormal {
				group.ContentStyle(func(d *el.DivEl) { d.P(0) })
			}
			target := settingsGroupTarget{s.title, gi}
			groupElement := el.Div().ID(pageID + "/group/" + strconv.Itoa(gi)).Items(el.Stretch).Child(group.Render(cx))
			if v.pendingGroup != nil && *v.pendingGroup == target {
				pendingElement = groupElement
			}
			groups = append(groups, groupElement)
		}
		if len(groups) == 0 {
			continue
		}
		found = true
		header := el.Div().Row().Items(el.Center).Gap(theme.SpaceMd).Child(el.Text(s.title).TextSize(theme.TextLg).Bold())
		if s.suffix != nil {
			header.Child(s.suffix.Render(cx))
		}
		if s.resettable {
			header.Child(Button(text.ResetSettings, func() { v.ResetPage(s.title) }).Variant(ButtonGhost).Render(cx))
		}
		page := el.Div().ID(pageID).Role("group").Name(s.title).Items(el.Stretch).Gap(theme.SpaceLg)
		if !v.hidePageHeading || s.suffix != nil || s.resettable {
			page.Child(header)
		}
		content.Child(page.Children(groups))
	}
	content.Decorate(func(gtx core.C, draw func()) {
		draw()
		if v.pendingGroup == nil {
			return
		}
		if bounds, ok := el.ElementBounds(content, pendingElement); ok {
			cx.ScrollTo(id+"/content", float32(max(0, bounds.Min.Y-gtx.Dp(theme.SpaceXl)))/cx.PixelScale())
		}
		v.pendingGroup = nil
	})

	if !found {
		content.Child(el.Div().Py(theme.Space2xl).Child(el.Text(text.NoMatches).TextColor(theme.Muted)))
	}
	var body el.Element = content
	if v.searchInSidebar && v.hidePageHeading {
		// Keep the top strip empty and pin the content heading below it.
		content.Pt(0).WFull().H(el.Dp(0))
		inset := float32(28)
		if horizontal {
			inset = 24
		}
		topSpace := float32(64)
		_, height := cx.ViewportSize()
		if height < 700 {
			topSpace = 32
		}
		if horizontal {
			topSpace = 8
		}
		column := el.Div().Grow().W(el.Dp(0)).HFull().Items(el.Stretch).Child(el.Div().H(el.Dp(topSpace)).NoShrink())
		if fixedGroupTitle != "" {
			column.Child(el.Div().ID(id + "/fixed-title").H(el.Dp(40)).NoShrink().Pl(inset).Pr(32).Justify(el.Center).Child(el.Text(fixedGroupTitle).TextSize(theme.TextLg).Bold()))
		}
		body = column.Child(content)
	}
	if horizontal {
		links := el.Div().ID(id + "/tabs").Role("tablist").Row().Items(el.Stretch).ScrollX().Scrollbars(el.ScrollbarHidden).Gap(theme.SpaceXs).Px(20).Py(10).NoShrink()
		for _, s := range v.sections {
			if q != "" && !s.matches(q) {
				continue
			}
			title := s.title
			variant := ButtonGhost
			if title == v.Value() {
				variant = ButtonSecondary
			}
			links.Child(Button(title, func() { v.SetValue(title) }).Variant(variant).Render(cx).(*el.DivEl).Role("tab").NoShrink())
		}
		if v.groupNavigation {
			for _, s := range v.sections {
				if s.title == v.Value() {
					for _, g := range s.allGroups() {
						if g.Title != "" && settingGroupMatches(g, q) {
							page, title := s.title, g.Title
							links.Child(Button(title, func() { v.ShowGroup(page, title) }).Variant(ButtonGhost).Render(cx))
						}
					}
				}
			}
		}
		compact := el.Div().Grow().HFull().Items(el.Stretch)
		if v.searchInSidebar && !v.hideSearch {
			search.Mb(0).H(el.Dp(32)).W(el.Dp(220)).MaxW(el.Full).Bg(theme.Subtle).Rounded(8)
			compact.Child(el.Div().H(el.Dp(56)).NoShrink().Row().Items(el.Center).Gap(16).Pl(24).Pr(56).Child(el.Text("Settings").TextSize(20).Medium(), el.Div().Grow().W(el.Dp(0)).Items(el.End).Child(search)))
		}
		return compact.Child(links, el.Div().H(el.Dp(1)).Bg(theme.Border).NoShrink(), body.(*el.DivEl).WFull().H(el.Dp(0)))
	}
	navigation := v.nav.Render(cx)
	if v.searchInSidebar && !v.hideSearch {
		search.Bg(theme.Subtle).Rounded(8).H(el.Dp(36)).Mb(0)
		navigation = el.Div().W(el.Dp(210)).NoShrink().HFull().Items(el.Stretch).Child(el.Div().P(14).NoShrink().Child(search), el.Div().Grow().H(el.Dp(0)).Items(el.Stretch).Child(navigation.(*el.DivEl).HFull()))
	}
	root := el.Div().Row().Items(el.Stretch).Grow().HFull().Child(navigation)
	if v.searchInSidebar {
		root.Child(el.Div().W(el.Dp(1)).HFull().Bg(theme.Border).NoShrink())
	}
	return root.Child(body)
}
