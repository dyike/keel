package main

import (
	"fmt"
	"image/color"
	"time"

	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/theme"
	"github.com/dyike/keel/ui/window"
)

const (
	pageOverview    = "overview"
	pageContent     = "content"
	pageInteractive = "interactive"
	pageClarity     = "clarity"
	pageEdges       = "edges"
	pageBlur        = "blur"
)

type navEntry struct {
	id    string
	label string
	glyph string
}

var navSections = []struct {
	title string
	items []navEntry
}{
	{"Glass", []navEntry{
		{pageOverview, "Overview", "⊞"},
		{pageContent, "Over a page", "▣"},
		{pageInteractive, "Interactive", "◎"},
		{pageClarity, "Clarity", "◐"},
	}},
	{"Effects", []navEntry{
		{pageEdges, "Scroll edges", "▤"},
		{pageBlur, "Blur", "◈"},
	}},
}

var cardGrads = [][2]color.NRGBA{
	{theme.RGB(0xEF4444), theme.RGB(0xF97316)},
	{theme.RGB(0x0EA5E9), theme.RGB(0x6366F1)},
	{theme.RGB(0x10B981), theme.RGB(0x14B8A6)},
	{theme.RGB(0xA855F7), theme.RGB(0xEC4899)},
}

var sectionGrads = [][2]color.NRGBA{
	{theme.RGB(0xFF2D55), theme.RGB(0xFF9500)},
	{theme.RGB(0x5856D6), theme.RGB(0x007AFF)},
	{theme.RGB(0x34C759), theme.RGB(0x30D158)},
	{theme.RGB(0xBF5AF2), theme.RGB(0xFF2D55)},
}

type demoApp struct {
	page       string
	dark       bool
	edgeMode   int // 0=Soft, 1=Hard, 2=Progressive blur
	toast      string
	toastUntil time.Time
}

func (a *demoApp) showToast(msg string) {
	a.toast = msg
	a.toastUntil = time.Now().Add(2200 * time.Millisecond)
}

func pageTitle(id string) string {
	for _, sec := range navSections {
		for _, it := range sec.items {
			if it.id == id {
				return it.label
			}
		}
	}
	return "Overview"
}

func (a *demoApp) Render(cx *el.Context) el.Element {
	if a.dark {
		theme.Apply(theme.Dark())
	} else {
		theme.Apply(theme.Light())
	}
	if a.page == "" {
		a.page = pageOverview
	}

	bg := theme.RGB(0xFFFFFF)
	sideBg := theme.RGB(0xF5F5F7)
	divider := color.NRGBA{R: 0, G: 0, B: 0, A: 24}
	ink := theme.RGB(0x1C1C1E)
	muted := theme.RGB(0x636366)
	pillSel := color.NRGBA{R: 120, G: 120, B: 128, A: 36}
	if a.dark {
		bg = theme.RGB(0x0B0C10)
		sideBg = theme.RGB(0x16181D)
		divider = color.NRGBA{R: 255, G: 255, B: 255, A: 24}
		ink = theme.RGB(0xF5F6F8)
		muted = theme.RGB(0x9BA1AB)
		pillSel = color.NRGBA{R: 255, G: 255, B: 255, A: 34}
	}

	sidebar := el.Div().W(el.Dp(220)).NoShrink().Bg(sideBg).P(14).Gap(4).TextColor(ink).Child(
		el.Text("Keel Liquid Glass").TextSize(15).Bold().Px(10).Py(10),
	)
	for _, sec := range navSections {
		sidebar.Child(el.Text(sec.title).TextSize(12).Medium().TextColor(muted).Px(10).Pt(10).Pb(4))
		for _, it := range sec.items {
			item := it
			on := a.page == item.id
			row := el.Div().ID("nav-"+item.id).Row().Items(el.Center).Gap(10).H(el.Dp(36)).Px(10).Rounded(10).CursorPointer().
				OnClick(func() { a.page = item.id }).
				Child(
					el.Text(item.glyph).TextSize(14),
					el.Text(item.label).TextSize(14).Medium(),
				)
			if on {
				row.Bg(pillSel).TextColor(theme.RGB(0x007AFF))
			} else {
				row.TextColor(ink)
			}
			sidebar.Child(row)
		}
	}
	sidebar.Child(
		el.Div().Grow(),
		el.Div().ID("theme-toggle").Row().Items(el.Center).Justify(el.Center).H(el.Dp(36)).Rounded(18).CursorPointer().
			Glass().
			Hover(func(s *el.Style) { s.GlassBoost(0.45) }).
			Active(func(s *el.Style) { s.GlassBoost(0.95) }).
			OnClick(func() { a.dark = !a.dark }).
			Child(el.Text(func() string {
				if a.dark {
					return "Switch to Light"
				}
				return "Switch to Dark"
			}()).TextSize(13).Medium()),
	)

	var content el.Element
	switch a.page {
	case pageContent:
		content = a.contentPage()
	case pageInteractive:
		content = a.interactivePage(ink, muted)
	case pageClarity:
		content = a.clarityPage(ink, muted)
	case pageEdges:
		content = a.edgesPage(ink, muted)
	case pageBlur:
		content = a.blurPage(ink, muted)
	default:
		content = a.overviewPage(ink, muted)
	}

	header := el.Div().H(el.Dp(52)).NoShrink().Px(20).Row().Items(el.Center).Child(
		el.Text(pageTitle(a.page)).TextSize(15).Bold().TextColor(ink),
	)

	mainPane := el.Div().Grow().W(el.Dp(0)).Child(
		header,
		el.Div().H(el.Dp(1)).Bg(divider),
		el.Div().Grow().Child(content),
	)

	root := el.Div().Row().Items(el.Stretch).Grow().Bg(bg).TextColor(ink).Child(
		sidebar,
		el.Div().W(el.Dp(1)).Bg(divider),
		mainPane,
	)

	if a.toast != "" && time.Now().Before(a.toastUntil) {
		return el.Div().Grow().Child(
			root,
			el.Div().Absolute().Right(24).Bottom(24).H(el.Dp(40)).Px(18).Rounded(20).Center().
				Glass().
				Child(el.Text(a.toast).TextSize(13).Medium().TextColor(ink)),
		)
	}
	return root
}

func (a *demoApp) overviewPage(ink, muted color.NRGBA) el.Element {
	items := []struct {
		page  string
		title string
		desc  string
	}{
		{pageContent, "Over a page", "A floating Liquid Glass toolbar refracting a colorful scrolling page underneath."},
		{pageInteractive, "Interactive", "Glass that grows while pressed and lights its rim on hover."},
		{pageEdges, "Scroll edges", "Content scrolling under a bar, faded or frosted with soft, hard, or progressive edges."},
		{pageClarity, "Clarity", "Large panes that let more of what is under them read through."},
		{pageBlur, "Blur", "A GPU backdrop blur, even or fading along a gradient, without the glass rim."},
	}

	grad := el.Div().Rounded(18).P(18).Gap(12).
		BgGradient(theme.Gradient{
			From:  theme.RGB(0x0EA5E9),
			To:    theme.RGB(0xA855F7),
			Angle: 135,
		})
	for _, it := range items {
		item := it
		grad.Child(
			el.Div().Rounded(16).P(16).Gap(6).Glass().Child(
				el.Text(item.title).TextSize(15).Bold().TextColor(theme.RGB(0xFFFFFF)),
				el.Text(item.desc).TextSize(12).TextColor(color.NRGBA{R: 255, G: 255, B: 255, A: 190}),
				el.Div().Row().Pt(4).Child(
					el.Div().ID("open-"+item.page).H(el.Dp(32)).Px(16).Rounded(16).Center().CursorPointer().
						Glass().
						Hover(func(s *el.Style) { s.GlassBoost(0.45) }).
						Active(func(s *el.Style) { s.GlassBoost(0.95) }).
						OnClick(func() { a.page = item.page }).
						Child(el.Text("Open").TextSize(13).Medium().TextColor(ink)),
				),
			),
		)
	}

	return el.Div().Grow().ScrollY().Px(24).Py(20).Gap(16).Child(
		el.Text("Metal GPU backdrop-refracting Liquid Glass in Keel, from interactive buttons and clarity panes to progressive scroll edges and blur. Choose a page in the sidebar.").TextSize(13).TextColor(muted),
		grad,
	)
}

func (a *demoApp) contentPage() el.Element {
	list := el.Div().Grow().ScrollY().Bg(theme.RGB(0x101014)).Pt(84).Px(36).Pb(64).Gap(20).Child(
		el.Div().Gap(8).Pb(12).Child(
			el.Text("A page under Liquid Glass").TextSize(34).Bold().TextColor(theme.RGB(0xFFFFFF)),
			el.Text("Scroll: the sections move under the floating glass toolbar, which refracts and frosts them in real time.").TextSize(16).TextColor(color.NRGBA{R: 255, G: 255, B: 255, A: 185}),
		),
	)
	for i := range 12 {
		g := sectionGrads[i%len(sectionGrads)]
		list.Child(
			el.Div().Rounded(22).P(26).Gap(8).
				BgGradient(theme.Gradient{From: g[0], To: g[1], Angle: 135}).
				Child(
					el.Text(fmt.Sprintf("Section %d", i+1)).TextSize(24).Bold().TextColor(theme.RGB(0xFFFFFF)),
					el.Text("The glass bends the light along its convex bezel and frosts what is under its middle. Use the wheel or trackpad to scroll.").TextSize(15).TextColor(color.NRGBA{R: 255, G: 255, B: 255, A: 220}),
				),
		)
	}

	bar := el.Div().Absolute().Top(12).Left(16).Right(16).H(el.Dp(52)).Px(18).Rounded(26).
		Row().Items(el.Center).Glass().Child(
		el.Text("Liquid Glass over the page").TextSize(14).Bold().TextColor(theme.RGB(0xFFFFFF)).Grow(),
		el.Text("Scroll it").TextSize(12).TextColor(color.NRGBA{R: 255, G: 255, B: 255, A: 205}),
	)

	return el.Div().Grow().Child(list, bar)
}

func (a *demoApp) interactivePage(ink, muted color.NRGBA) el.Element {
	white := theme.RGB(0xFFFFFF)
	pills := el.Div().Row().P(28).Gap(12)
	for _, item := range []struct {
		id    string
		label string
		tint  color.NRGBA
	}{
		{"btn-default", "Default", color.NRGBA{}},
		{"btn-blue", "Blue", color.NRGBA{R: 0, G: 122, B: 255, A: 135}},
		{"btn-purple", "Purple", color.NRGBA{R: 139, G: 92, B: 246, A: 155}},
		{"btn-pink", "Pink", color.NRGBA{R: 236, G: 72, B: 153, A: 135}},
	} {
		it := item
		btn := el.Div().ID(it.id).H(el.Dp(42)).Px(20).Rounded(21).Center().CursorPointer().
			Glass().
			Hover(func(s *el.Style) { s.GlassBoost(0.55) }).
			Active(func(s *el.Style) { s.GlassBoost(1.0) }).
			OnClick(func() { a.showToast(it.label + " pressed") }).
			Child(el.Text(it.label).TextSize(14).Bold().TextColor(white))
		if it.tint.A > 0 {
			btn.GlassTint(it.tint)
		}
		pills.Child(btn)
	}

	pane := el.Div().ID("interactive-pane").Absolute().Left(28).Top(110).W(el.Dp(240)).H(el.Dp(130)).
		Rounded(28).P(18).CursorPointer().
		Glass().
		Hover(func(s *el.Style) { s.GlassBoost(0.5) }).
		Active(func(s *el.Style) { s.GlassBoost(1.0) }).
		OnClick(func() { a.showToast("The pane grew") }).
		Child(
			el.Text("A pane of interactive glass").TextSize(15).Bold().TextColor(white),
			el.Text("Press and hold to see it grow").TextSize(12).TextColor(color.NRGBA{R: 255, G: 255, B: 255, A: 185}).Pt(6),
		)

	stage := el.Div().H(el.Dp(300)).Rounded(18).
		BgGradient(theme.Gradient{
			From:  theme.RGB(0x0EA5E9),
			To:    theme.RGB(0xA855F7),
			Angle: 135,
		}).Child(pills, pane)

	return el.Div().Grow().ScrollY().Px(24).Py(20).Gap(16).Child(
		el.Text("Hover lights the rim; pressing grows the glass.").TextSize(13).TextColor(muted),
		stage,
	)
}

func cardList(n int, title string) el.Element {
	list := el.Div().Grow().ScrollY().Pt(84).Px(16).Pb(16).Gap(10)
	for i := range n {
		g := cardGrads[i%len(cardGrads)]
		list.Child(
			el.Div().Row().Items(el.Center).Gap(12).Child(
				el.Div().W(el.Dp(64)).H(el.Dp(52)).Rounded(10).NoShrink().
					BgGradient(theme.Gradient{From: g[0], To: g[1], Angle: 135}),
				el.Div().Grow().Gap(2).Child(
					el.Text(fmt.Sprintf("%s %d", title, i+1)).TextSize(14).Bold().TextColor(theme.RGB(0xFFFFFF)),
					el.Text("Scroll it under the bar.").TextSize(12).TextColor(color.NRGBA{R: 255, G: 255, B: 255, A: 160}),
				),
			),
		)
	}
	return list
}

func (a *demoApp) edgesPage(ink, muted color.NRGBA) el.Element {
	modes := []string{"Soft", "Hard", "Progressive blur"}
	seg := el.Div().Row().Gap(6).P(4).Rounded(12).Bg(color.NRGBA{R: 120, G: 120, B: 128, A: 30})
	for i, label := range modes {
		idx := i
		on := a.edgeMode == idx
		btn := el.Div().ID(fmt.Sprintf("edge-%d", idx)).H(el.Dp(30)).Px(14).Rounded(9).Center().CursorPointer().
			OnClick(func() { a.edgeMode = idx }).
			Child(el.Text(label).TextSize(13).Medium())
		if on {
			btn.Bg(theme.RGB(0x007AFF)).TextColor(theme.RGB(0xFFFFFF))
		} else {
			btn.TextColor(ink)
		}
		seg.Child(btn)
	}

	var edgeEl *el.DivEl
	switch a.edgeMode {
	case 0:
		edgeEl = el.Div().Absolute().Top(0).Left(0).Right(0).H(el.Dp(74)).
			ScrollEdge(false).GlassTint(color.NRGBA{R: 11, G: 16, B: 32, A: 170})
	case 1:
		edgeEl = el.Div().Absolute().Top(0).Left(0).Right(0).H(el.Dp(64)).
			ScrollEdge(true).GlassTint(color.NRGBA{R: 11, G: 16, B: 32, A: 145})
	default:
		edgeEl = el.Div().Absolute().Top(0).Left(0).Right(0).H(el.Dp(88)).
			BackdropBlur(6).BackdropBlurMask(0.3, 1.0)
	}

	bar := el.Div().Absolute().Top(10).Left(12).Right(12).H(el.Dp(46)).Px(14).Rounded(23).
		Row().Items(el.Center).Glass().Child(
		el.Text("Scroll edge").TextSize(14).Bold().TextColor(theme.RGB(0xFFFFFF)),
	)

	panel := el.Div().H(el.Dp(400)).Rounded(16).Bg(theme.RGB(0x0B1020)).Child(
		cardList(14, "Content"),
		edgeEl,
		bar,
	)

	return el.Div().Grow().ScrollY().Px(24).Py(20).Gap(16).Child(
		el.Text("Content scrolling under a bar, faded or frosted by soft, hard, or progressive GPU blur edges.").TextSize(13).TextColor(muted),
		el.Div().Row().Child(seg),
		panel,
	)
}

func (a *demoApp) clarityPage(ink, muted color.NRGBA) el.Element {
	row := el.Div().Row().H(el.Dp(360)).Gap(12).Items(el.Stretch)
	for _, k := range []struct {
		value float32
		about string
	}{
		{0, "frosted material"},
		{0.5, "half the blur"},
		{1, "nearly clear"},
	} {
		bgRows := el.Div().Absolute().Top(0).Left(0).Right(0).Bottom(0).P(14).Gap(8)
		for i := range 9 {
			line := el.Div().Row().Gap(8).Items(el.Center)
			for j := range 3 {
				g := cardGrads[(i+j)%len(cardGrads)]
				line.Child(el.Div().W(el.Dp(24)).H(el.Dp(24)).Rounded(6).NoShrink().
					BgGradient(theme.Gradient{From: g[0], To: g[1], Angle: 135}))
			}
			line.Child(el.Text(fmt.Sprintf("Line %d under the glass", i+1)).TextSize(13).Bold().TextColor(theme.RGB(0xFFFFFF)))
			bgRows.Child(line)
		}

		glassPane := el.Div().Absolute().Top(28).Left(16).Right(16).Bottom(16).
			Rounded(20).P(14).Gap(4).
			Glass().GlassClarity(k.value).
			Child(
				el.Text(fmt.Sprintf("Clarity %g", k.value)).TextSize(15).Bold().TextColor(theme.RGB(0xFFFFFF)),
				el.Text(k.about).TextSize(12).TextColor(color.NRGBA{R: 255, G: 255, B: 255, A: 185}),
			)

		row.Child(
			el.Div().Grow().W(el.Dp(0)).Rounded(16).Bg(theme.RGB(0x0B1020)).Child(
				bgRows,
				glassPane,
			),
		)
	}

	return el.Div().Grow().ScrollY().Px(24).Py(20).Gap(16).Child(
		el.Text("Clarity makes a large pane (like a sidebar) clearer so underlying content reads through. The three panes cover identical text and swatches: 0 is frosted material, 1 is nearly clear. Small controls up to 100dp keep full material; clarity takes full effect at 200dp.").TextSize(13).TextColor(muted),
		row,
	)
}

func (a *demoApp) blurPage(ink, muted color.NRGBA) el.Element {
	blurEdge := el.Div().Absolute().Top(0).Left(0).Right(0).H(el.Dp(90)).
		BackdropBlur(8).BackdropBlurMask(0.2, 1.0)

	bar := el.Div().Absolute().Top(10).Left(12).Right(12).H(el.Dp(46)).Px(14).Rounded(23).
		Row().Items(el.Center).Glass().Child(
		el.Text("Progressive blur").TextSize(14).Bold().TextColor(theme.RGB(0xFFFFFF)),
	)

	panel := el.Div().H(el.Dp(360)).Rounded(16).Bg(theme.RGB(0x0B1020)).Child(
		cardList(14, "Blur"),
		blurEdge,
		bar,
	)

	return el.Div().Grow().ScrollY().Px(24).Py(20).Gap(16).Child(
		el.Text("A GPU backdrop blur, even or fading along a gradient, without the glass rim.").TextSize(13).TextColor(muted),
		panel,
	)
}

func main() {
	app := &demoApp{page: pageOverview}
	window.Open(window.Options{
		Title:   "Keel Liquid Glass Gallery",
		Width:   1100,
		Height:  720,
		Content: el.Root(app),
	})
	window.Main()
}
