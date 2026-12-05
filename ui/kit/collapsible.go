package kit

import (
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/theme"
)

// CollapsibleView owns one disclosure's state. Trigger and Content can be
// composed separately; Render combines them in a filled panel.
type CollapsibleView struct {
	label          string
	body, heading  el.View
	open, disabled bool
	inline         bool
	motion         disclosureMotion
	onChange       func(bool)
}

func Collapsible(label string, body el.View) *CollapsibleView {
	return &CollapsibleView{label: label, body: body}
}

// InlineDisclosure creates a borderless inline disclosure suitable for AI
// thinking traces, tool calls, or secondary details. Only the header row
// responds to clicks; expanded content remains freely selectable.
func InlineDisclosure(label string, body el.View) *CollapsibleView {
	return &CollapsibleView{label: label, body: body, inline: true}
}

// Inline switches between the bordered card panel (false, default for
// Collapsible) and the borderless inline layout (true, default for InlineDisclosure).
func (v *CollapsibleView) Inline(on bool) *CollapsibleView         { v.inline = on; return v }
func (v *CollapsibleView) Heading(view el.View) *CollapsibleView   { v.heading = view; return v }
func (v *CollapsibleView) Value() bool                             { return v.open }
func (v *CollapsibleView) SetValue(open bool)                      { v.open = open }
func (v *CollapsibleView) SetDisabled(on bool)                     { v.disabled = on }
func (v *CollapsibleView) OnChange(fn func(bool)) *CollapsibleView { v.onChange = fn; return v }
func (v *CollapsibleView) toggle() {
	if v.disabled {
		return
	}
	v.open = !v.open
	if v.onChange != nil {
		v.onChange(v.open)
	}
}
func (v *CollapsibleView) Trigger() el.View {
	return el.ViewFunc(func(cx *el.Context) el.Element {
		id := autoID("collapsible", v) + "/trigger"
		if !v.inline {
			return disclosureTrigger(cx, id, v.label, v.heading, v.open, v.disabled, v.toggle, defaultDisclosureStyle())
		}
		state, icon := "collapsed", IconChevronRight
		if v.open {
			state = "expanded"
			icon = IconChevronDown
		}
		head := el.Div().ID(id).Role("disclosure").Name(v.label).Value(state).Disabled(v.disabled).
			Row().Items(el.Center).Gap(theme.SpaceXs).Px(theme.SpaceXs).Py(theme.SpaceXxs).Rounded(theme.RadiusSm).
			Focusable(true).FocusStyle(func(s *el.Style) { s.BorderColor(theme.Primary) }).OnClick(v.toggle)
		head.Child(Icon(icon).Size(14).Color(theme.Muted).Render(cx))
		if v.heading == nil {
			head.Child(el.Text(v.label).TextSize(theme.TextSm).TextColor(theme.Muted))
		} else {
			head.Child(el.Div().MinW(el.Dp(0)).Child(v.heading.Render(cx)))
		}
		if !v.disabled {
			head.CursorPointer().Hover(func(s *el.Style) { s.Bg(theme.Subtle) })
		}
		return head
	})
}
func (v *CollapsibleView) Content() el.View {
	return el.ViewFunc(func(cx *el.Context) el.Element {
		if !v.inline {
			return disclosureContent(cx, autoID("collapsible", v)+"/content", autoID("collapsible", v)+"/trigger", v.body, v.open, v.disabled, &v.motion, defaultDisclosureStyle())
		}
		id := autoID("collapsible", v) + "/content"
		trigger := autoID("collapsible", v) + "/trigger"
		p := v.motion.progress(cx, v.open)
		if !v.open && cx.FocusWithin(id) {
			cx.Focus(trigger)
		}
		box := el.Div().ID(id).Items(el.Stretch).Reveal(p).Disabled(v.disabled || !v.open).Hidden(p == 0 && !v.open)
		if v.body != nil {
			inner := el.Div().Pl(theme.SpaceMd).Pt(theme.SpaceXs).Pb(theme.SpaceXs).Items(el.Stretch).Child(v.body.Render(cx))
			box.Child(el.Div().Row().Items(el.Stretch).Pl(theme.SpaceSm).Child(
				el.Div().W(el.Dp(1)).Bg(theme.Border).NoShrink(),
				inner.Grow(),
			))
		}
		return box
	})
}
func (v *CollapsibleView) Render(cx *el.Context) el.Element {
	if v.inline {
		return el.Div().Role("group").Items(el.Stretch).Gap(theme.SpaceXxs).Child(v.Trigger().Render(cx), v.Content().Render(cx))
	}
	return el.Div().Role("group").Items(el.Stretch).Rounded(theme.RadiusLg).Border(1, theme.Outline).Bg(theme.Surface).Child(v.Trigger().Render(cx), v.Content().Render(cx))
}
