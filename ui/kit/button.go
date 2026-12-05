package kit

import (
	"image/color"
	"math"

	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/theme"
)

// ButtonVariant selects the button's visual treatment.
type ButtonVariant uint8

const (
	ButtonPrimary ButtonVariant = iota
	ButtonSecondary
	ButtonGhost
	ButtonDanger
	ButtonLink
	ButtonText
	ButtonSuccess
	ButtonWarning
	ButtonInfo
	ButtonGlass
)

// ButtonAppearance contains colors for a button's normal and interactive states.
// Transparent colors are valid; disabled colors are supplied by the theme.
type ButtonAppearance struct {
	Background, Foreground            color.NRGBA
	Hover, Active                     color.NRGBA
	HoverForeground, ActiveForeground color.NRGBA
	// Focus colors the keyboard focus ring; buttons draw no other border.
	Focus color.NRGBA
}

// Only immutable visual values are shared. Never cache user callbacks, views,
// contexts or frame handles here; a button's appearance is still resolved on
// every Render, including application-supplied Appearance transforms.
type buttonStyleKey struct {
	focus, hover, hoverText, active, activeText color.NRGBA
	gradient                                    theme.Gradient
}

type buttonStyles struct {
	focus, hover, active func(*el.Style)
}

var buttonStyleCache = make(map[buttonStyleKey]buttonStyles)

func resolveButtonStyles(a ButtonAppearance, gradient theme.Gradient) buttonStyles {
	key := buttonStyleKey{a.Focus, a.Hover, a.HoverForeground, a.Active, a.ActiveForeground, gradient}
	if styles, ok := buttonStyleCache[key]; ok {
		return styles
	}
	styles := buttonStyles{
		focus:  func(s *el.Style) { s.BorderColor(key.focus) },
		hover:  func(s *el.Style) { s.Bg(key.hover).TextColor(key.hoverText) },
		active: func(s *el.Style) { s.Bg(key.active).TextColor(key.activeText) },
	}
	if !gradient.IsZero() {
		styles.hover = func(s *el.Style) { s.BgGradient(shadeGradient(gradient, 9)) }
		styles.active = func(s *el.Style) { s.BgGradient(shadeGradient(gradient, 8)) }
	}
	if len(buttonStyleCache) >= 256 {
		clear(buttonStyleCache)
	}
	buttonStyleCache[key] = styles
	return styles
}

// ButtonView is an action with pointer and keyboard activation.
type ButtonView struct {
	id, name          string
	text              string
	onClick           func()
	variant           ButtonVariant
	height            float32
	icon              *IconView
	disabled, loading bool
	outline, compact  bool
	selected          bool
	content           el.View
	appearance        func(ButtonAppearance) ButtonAppearance
	glassTint         color.NRGBA
	glassSpec         [2]float32
	hasGlassSpec      bool
	restWidth         float32
	tabStop           *bool
	tabIndex          *int
}

func Button(text string, onClick func()) *ButtonView {
	return &ButtonView{text: text, onClick: onClick, height: 32}
}
func (v *ButtonView) Variant(variant ButtonVariant) *ButtonView {
	if variant <= ButtonGlass {
		v.variant = variant
	}
	return v
}

// GlassTint tints a ButtonGlass button with a translucent Liquid Glass color
// (e.g. theme.Primary for a prominent Apple-style glass action).
func (v *ButtonView) GlassTint(c color.NRGBA) *ButtonView {
	v.glassTint = c
	return v
}

// TabStop controls whether sequential Tab navigation visits this button.
func (v *ButtonView) TabStop(on bool) *ButtonView { v.tabStop = &on; return v }

// TabIndex sets the button's position in Tab order (default 0).
func (v *ButtonView) TabIndex(index int) *ButtonView { v.tabIndex = &index; return v }

// Outline uses colored text on a transparent background, with no border.
func (v *ButtonView) Outline(on bool) *ButtonView { v.outline = on; return v }

// Compact reduces horizontal padding, preserving the configured height.
func (v *ButtonView) Compact(on bool) *ButtonView { v.compact = on; return v }

// Content replaces the icon and visible label. Supply display-only content;
// the constructor label (or Name) remains the accessible name. Nil restores it.
func (v *ButtonView) Content(content el.View) *ButtonView { v.content = content; return v }

// Appearance transforms variant colors on each Render, before disabled styling.
// Nil restores theme colors. It can reference the current theme at render time.
func (v *ButtonView) Appearance(fn func(ButtonAppearance) ButtonAppearance) *ButtonView {
	v.appearance = fn
	return v
}

// Size sets the minimum height in dp. Recommended heights are 28, 32 and 40.
func (v *ButtonView) Size(dp float32) *ButtonView {
	if dp > 0 && !math.IsInf(float64(dp), 0) {
		v.height = dp
	}
	return v
}

// ID names the button for el: cx.Focus, cx.Hovered and anchored layers.
func (v *ButtonView) ID(id string) *ButtonView { v.id = id; return v }

// Name sets the accessible name; icon-only buttons need one.
func (v *ButtonView) Name(s string) *ButtonView      { v.name = s; return v }
func (v *ButtonView) Icon(name IconName) *ButtonView { v.icon = Icon(name); return v }
func (v *ButtonView) Loading(on bool) *ButtonView    { v.SetLoading(on); return v }
func (v *ButtonView) SetText(s string)               { v.text = s }
func (v *ButtonView) SetDisabled(on bool)            { v.disabled = on }

// Selected shows the button as chosen, such as the current view in a toolbar
// or the active filter, and reports it to agents. Filled buttons darken;
// secondary, ghost, text and outline buttons take the selection colors.
// Clicking does not toggle it: set it from OnClick. For a set of mutually
// exclusive options, use ToggleGroup.
func (v *ButtonView) Selected(on bool) *ButtonView { v.selected = on; return v }
func (v *ButtonView) SetSelected(on bool)          { v.selected = on }
func (v *ButtonView) IsSelected() bool             { return v.selected }
func (v *ButtonView) SetLoading(on bool)           { v.loading = on }
func (v *ButtonView) activate() {
	if !v.disabled && !v.loading && v.onClick != nil {
		v.onClick()
	}
}

func (v *ButtonView) Render(cx *el.Context) el.Element {
	if v.variant == ButtonGlass {
		return v.renderWithRadius(cx, v.height/2)
	}
	return v.renderWithRadius(cx, theme.RadiusMd)
}

// renderWithRadius lets composite controls refine corners without mutating the button.
func (v *ButtonView) renderWithRadius(cx *el.Context, radius float32) *el.DivEl {
	return v.renderCorners(cx, [4]float32{radius, radius, radius, radius})
}

// renderCorners rounds each corner separately (top left, top right, bottom
// right, bottom left), for buttons joined into a group.
func (v *ButtonView) renderCorners(cx *el.Context, corners [4]float32) *el.DivEl {
	bg, hover, fg := theme.Primary, theme.PrimaryHover, theme.OnColor
	switch v.variant {
	case ButtonSecondary:
		bg, hover, fg = theme.Subtle, theme.SubtleHover, theme.Text
	case ButtonGhost:
		bg, hover, fg = color.NRGBA{}, theme.Subtle, theme.Text
	case ButtonDanger:
		bg, hover, fg = theme.Danger, theme.DangerHover, theme.OnColor
	case ButtonLink:
		bg, hover, fg = color.NRGBA{}, color.NRGBA{}, theme.PrimaryText
	case ButtonText:
		bg, hover, fg = color.NRGBA{}, color.NRGBA{}, theme.Text
	case ButtonSuccess:
		bg, hover, fg = theme.Success, theme.Success, theme.OnColor
	case ButtonWarning:
		bg, hover, fg = theme.Warning, theme.Warning, theme.OnColor
	case ButtonInfo:
		bg, hover, fg = theme.Info, theme.Info, theme.OnColor
	case ButtonGlass:
		bg, hover, fg = color.NRGBA{}, color.NRGBA{}, theme.Text
		if v.glassTint.A > 0 || v.selected {
			tint := v.glassTint
			if tint.A == 0 {
				tint = theme.Primary
			}
			fg = contrastingText(tint)
		}
	}
	if v.variant >= ButtonSuccess && v.variant != ButtonGlass {
		fg = contrastingText(bg)
	}
	// Active is a stronger shade of the hover background; resolve every Render.
	active := hover
	active.R = uint8(uint16(active.R) * 9 / 10)
	active.G = uint8(uint16(active.G) * 9 / 10)
	active.B = uint8(uint16(active.B) * 9 / 10)
	focus := theme.PrimaryText
	if v.variant == ButtonPrimary || v.variant == ButtonDanger || v.variant >= ButtonSuccess {
		focus = fg
	}
	appearance := ButtonAppearance{Background: bg, Foreground: fg, Hover: hover, Active: active, HoverForeground: fg, ActiveForeground: fg, Focus: focus}
	if v.variant == ButtonLink || v.variant == ButtonText {
		appearance.HoverForeground, appearance.ActiveForeground = theme.PrimaryHover, theme.PrimaryText
	}
	if v.outline {
		text := bg
		switch v.variant {
		case ButtonPrimary:
			text = theme.PrimaryText
		case ButtonDanger:
			text = theme.DangerText
		case ButtonSecondary, ButtonGhost, ButtonText:
			text = theme.Text
		case ButtonLink:
			text = theme.PrimaryText
		}
		appearance = ButtonAppearance{Foreground: text, Hover: theme.Subtle, Active: theme.SubtleHover, HoverForeground: text, ActiveForeground: text, Focus: theme.PrimaryText}
	}
	if v.appearance != nil {
		appearance = v.appearance(appearance)
	}
	if v.selected {
		filled := !v.outline && appearance.Background.A > 0 && v.variant != ButtonSecondary
		if filled {
			appearance.Background, appearance.Hover = appearance.Active, appearance.Active
		} else {
			appearance.Background, appearance.Hover, appearance.Active = theme.Highlight, theme.Highlight, theme.Highlight
			appearance.Foreground, appearance.HoverForeground, appearance.ActiveForeground = theme.PrimaryText, theme.PrimaryText, theme.PrimaryText
		}
	}
	bg, fg = appearance.Background, appearance.Foreground
	disabledBg := theme.Subtle
	if v.outline || v.variant == ButtonGhost || v.variant == ButtonLink || v.variant == ButtonText {
		disabledBg = color.NRGBA{}
	}
	if v.disabled {
		bg, fg = disabledBg, theme.Muted
	}
	font, iconSize, padding := float32(theme.TextControl), float32(16), float32(16)
	if v.height <= 28 {
		font, iconSize, padding = theme.TextSm, 14, 10
	} else if v.height >= 40 {
		font, iconSize, padding = theme.TextBody, 20, 22
	}
	if v.compact {
		padding = theme.SpaceSm
	}
	if v.variant == ButtonLink {
		padding = 0
	}
	name := v.name
	if name == "" {
		name = v.text
	}
	var gradient theme.Gradient
	if g := theme.PrimaryGradient; v.variant == ButtonPrimary && !v.outline && v.appearance == nil && !v.disabled && !g.IsZero() {
		gradient = g
	}
	styles := resolveButtonStyles(appearance, gradient)
	box := el.Div().ID(v.id).Role("button").Name(name).MinH(el.Dp(v.height)).MaxW(el.Full).Px(padding).Row().Gap(theme.SpaceSm).Items(el.Center).Justify(el.Center)
	if v.loading && v.restWidth > 0 {
		box.MinW(el.Dp(v.restWidth))
	} else if !v.loading {
		box.Decorate(func(gtx core.C, draw func()) {
			if gtx.Constraints.Min.X > 0 {
				scale := gtx.Metric.PxPerDp
				if scale <= 0 {
					scale = 1
				}
				v.restWidth = float32(gtx.Constraints.Min.X) / scale
			}
			draw()
		})
	}
	if corners[0] == corners[1] && corners[0] == corners[2] && corners[0] == corners[3] {
		box.Rounded(corners[0])
	} else {
		box.RoundedCorners(corners[0], corners[1], corners[2], corners[3])
	}
	box.Bg(bg).TextColor(fg).TextSize(font).Focusable(true).OnClick(v.activate).
		Disabled(v.disabled).
		FocusStyle(styles.focus)
	if v.tabStop != nil {
		box.TabStop(*v.tabStop)
	}
	if v.tabIndex != nil {
		box.TabIndex(*v.tabIndex)
	}
	if v.text != "" || v.content != nil {
		box.Py(2)
	}
	if v.content == nil && v.text == "" && v.icon != nil {
		box.W(el.Dp(v.height)).Px(0)
	}

	if v.variant == ButtonGlass && !v.disabled {
		if v.glassTint.A > 0 || v.selected {
			tint := v.glassTint
			if tint.A == 0 {
				tint = theme.Primary
			}
			box.GlassStyle(el.GlassProminent).GlassTint(tint).GlassMerge(12)
		} else {
			box.Glass().GlassMerge(12)
		}
		if v.hasGlassSpec {
			box.GlassSpecular(v.glassSpec[0], v.glassSpec[1])
		}
		if !v.loading {
			box.CursorPointer().
				Hover(func(s *el.Style) { s.GlassBoost(0.45) }).
				Active(func(s *el.Style) { s.GlassBoost(0.9) }).
				OnPointerMove(func(x, y float32) {
					w, h := float32(120), v.height
					if v.id != "" {
						if lw, lh := cx.LastSize(v.id); lw > 0 && lh > 0 {
							w, h = lw, lh
						}
					}
					v.glassSpec = [2]float32{x / max(w, 1), y / max(h, 1)}
					v.hasGlassSpec = true
				})
		}
	} else if !gradient.IsZero() {
		box.BgGradient(gradient)
		if !v.loading {
			box.CursorPointer().Hover(styles.hover).Active(styles.active)
		}
	} else if !v.loading && !v.disabled {
		box.CursorPointer().Hover(styles.hover).Active(styles.active)
	}
	if v.loading {
		box.Value("loading")
	}
	if v.selected {
		box.Selected(true)
	}
	if v.content != nil {
		content := el.Div().MaxW(el.Full).Child(v.content.Render(cx))
		if v.loading {
			content.Opacity(0)
		}
		box.Child(content)
		if v.loading {
			box.Child(el.Div().Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Child(spinnerRing(cx, iconSize, fg)))
		}
		return box
	}

	if v.icon != nil {
		if v.loading {
			box.Child(spinnerRing(cx, iconSize, fg))
		} else {
			icon := *v.icon
			box.Child(icon.Size(iconSize).Color(fg).Render(cx))
		}
	}
	if v.text != "" {
		text := el.Text(v.text).MaxLines(1)
		if v.loading && v.icon == nil {
			text.TextColor(color.NRGBA{}).DisabledStyle(func(s *el.Style) { s.TextColor(color.NRGBA{}) })
		}
		box.Child(text)
	}
	if v.loading && v.icon == nil {
		// Keep the label's measured width while displaying the spinner above it.
		box.Child(el.Div().Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Child(spinnerRing(cx, iconSize, fg)))
	}
	return box
}

// shadeGradient darkens both ends of g to tenths of their brightness, for a
// gradient button's hover and pressed states.
func shadeGradient(g theme.Gradient, tenths uint16) theme.Gradient {
	shade := func(c color.NRGBA) color.NRGBA {
		c.R, c.G, c.B = uint8(uint16(c.R)*tenths/10), uint8(uint16(c.G)*tenths/10), uint8(uint16(c.B)*tenths/10)
		return c
	}
	g.From, g.To = shade(g.From), shade(g.To)
	return g
}
