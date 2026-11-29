package kit

import (
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
)

// UpdatePanelView presents a release with scrollable notes and update actions.
// It can be a native window's content or a Dialog body. The application owns
// checking, downloading, installing, preference persistence and window dismissal.
type UpdatePanelView struct {
	title, summary, source     string
	icon, notes                el.View
	notesHeight                float32
	automatic                  *CheckboxView
	disabled                   bool
	onSkip, onLater, onInstall func()
}

func UpdatePanel(title, summary string) *UpdatePanelView {
	return &UpdatePanelView{title: title, summary: summary, automatic: Checkbox("", false)}
}

func (v *UpdatePanelView) SetTitle(s string)   { v.title = s }
func (v *UpdatePanelView) SetSummary(s string) { v.summary = s }

// Icon supplies an application image or icon. Nil omits the icon slot.
func (v *UpdatePanelView) Icon(icon el.View) *UpdatePanelView { v.icon = icon; return v }

// Notes accepts retained rich content, including an application's markdown.Doc.
// Nil omits the notes, while Source can still identify the release feed.
func (v *UpdatePanelView) Notes(notes el.View) *UpdatePanelView { v.notes = notes; return v }
func (v *UpdatePanelView) Source(s string) *UpdatePanelView     { v.source = s; return v }

// NotesHeight sets an explicit scroll viewport in dp for content-sized panels.
// Zero (the default) fills the available height between the header and actions.
// Short windows reduce explicit heights to leave room for the actions.
func (v *UpdatePanelView) NotesHeight(dp float32) *UpdatePanelView {
	if dp >= 0 && finiteNumber(float64(dp)) {
		v.notesHeight = dp
	}
	return v
}

// Value reports the automatic-download-and-install preference.
func (v *UpdatePanelView) Value() bool { return v.automatic.Value() }

// SetValue updates the preference without calling OnChange.
func (v *UpdatePanelView) SetValue(on bool) { v.automatic.SetValue(on) }
func (v *UpdatePanelView) OnChange(fn func(bool)) *UpdatePanelView {
	v.automatic.OnChange(fn)
	return v
}
func (v *UpdatePanelView) SetDisabled(on bool)                  { v.disabled = on }
func (v *UpdatePanelView) OnSkip(fn func()) *UpdatePanelView    { v.onSkip = fn; return v }
func (v *UpdatePanelView) OnLater(fn func()) *UpdatePanelView   { v.onLater = fn; return v }
func (v *UpdatePanelView) OnInstall(fn func()) *UpdatePanelView { v.onInstall = fn; return v }

func (v *UpdatePanelView) Render(cx *el.Context) el.Element {
	id := autoID("update-panel", v)
	strings := locale.Current()
	width, height := cx.ViewportSize()
	reserved := float32(260)
	if width < 480 {
		reserved = 360 // Wrapped header and actions need more vertical room.
	}
	header := el.Div().ID(id + "/header").NoShrink().Row().Items(el.Center).Gap(theme.SpaceXl)
	if v.icon != nil {
		header.Child(el.Div().ID(id + "/icon").Size(el.Dp(64)).NoShrink().Center().Child(v.icon.Render(cx)))
	}
	header.Child(el.Div().ID(id+"/description").Grow().MinW(el.Dp(0)).Gap(theme.SpaceSm).Child(
		el.Text(v.title).Bold().TextSize(theme.TextLg),
		el.Text(v.summary).TextColor(theme.Muted),
	))
	fill := v.notesHeight == 0 && height >= reserved && (v.notes != nil || v.source != "")
	panel := el.Div().ID(id).Role("group").Name(v.title).WFull().P(theme.SpaceXl).
		Gap(theme.SpaceXl).Items(el.Stretch).TextColor(theme.Text).Disabled(v.disabled).Child(header)
	if fill {
		panel.Grow().HFull()
	} else {
		// Content-sized and very short hosts retain outer scrolling rather
		// than compressing the header, notes or actions.
		panel.NoShrink().ScrollY()
	}
	if v.notes != nil || v.source != "" {
		notes := el.Div().ID(id+"/notes").Role("region").Name(strings.ReleaseNotes).
			WFull().ScrollY().
			Border(1, theme.Outline).Rounded(theme.RadiusMd).P(theme.SpaceLg).Gap(theme.SpaceLg).Items(el.Stretch)
		if fill {
			notes.Grow().MinH(el.Dp(0))
		} else {
			notes.H(el.Dp(min(max(80, v.notesHeight), max(80, height-reserved))))
		}
		if v.source != "" {
			notes.Child(el.Text(strings.Detail(strings.UpdateSource, v.source)).Bold())
		}
		if v.notes != nil {
			notes.Child(el.Div().ID(id + "/content").WFull().NoShrink().Child(v.notes.Render(cx)))
		}
		panel.Child(notes)
	}
	v.automatic.SetLabel(strings.AutomaticUpdates)
	v.automatic.SetDisabled(v.disabled)
	action := func(suffix, label string, variant ButtonVariant, fn func()) el.Element {
		b := Button(label, fn).ID(id + suffix).Variant(variant)
		b.SetDisabled(v.disabled || fn == nil)
		return b.renderWithRadius(cx, theme.RadiusFull)
	}
	panel.Child(el.Div().ID(id+"/footer").NoShrink().Gap(theme.SpaceMd).Items(el.Stretch).Child(
		v.automatic.Render(cx),
		el.Div().Row().Wrap().Gap(theme.SpaceMd).Items(el.Center).Child(
			action("/skip", strings.SkipVersion, ButtonSecondary, v.onSkip),
			el.Div().Grow(),
			action("/later", strings.RemindLater, ButtonSecondary, v.onLater),
			action("/install", strings.InstallUpdate, ButtonPrimary, v.onInstall),
		),
	))
	return panel
}
