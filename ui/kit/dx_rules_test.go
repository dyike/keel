package kit

import (
	"testing"

	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/theme"
)

func TestDialogPointerOpenHidesFocusRingAndSkipsCloseButton(t *testing.T) {
	dlg := Dialog("Settings").CloseButton(true).Body(viewFunc(func(cx *el.Context) el.Element {
		return Button("Apply", func() {}).ID("apply-btn").Render(cx)
	}))
	var closeVisible, applyFocused, applyVisible bool
	h := renderView(viewFunc(func(cx *el.Context) el.Element {
		closeVisible = cx.FocusVisible(autoID("dialog", dlg) + "/close")
		applyFocused = cx.Focused("apply-btn")
		applyVisible = cx.FocusVisible("apply-btn")
		return el.Div().Child(
			Button("Open", func() { dlg.SetValue(true) }).Render(cx),
			dlg.Render(cx),
		)
	}), 480, 1)

	click(t, h, "Open")
	h.Frame()
	if closeVisible {
		t.Fatal("dialog close button should not show a focus ring after pointer open")
	}
	if !applyFocused {
		t.Fatal("dialog initial focus should prefer body/footer controls over the header close button")
	}
	if applyVisible {
		t.Fatal("pointer-opened dialog should not show a keyboard focus ring before Tab")
	}
}

func TestConfirmDialogPointerOpenHidesFocusRing(t *testing.T) {
	dlg := Dialog("")
	var okFocused, okVisible bool
	h := renderView(viewFunc(func(cx *el.Context) el.Element {
		okID := autoID("dialog", dlg) + "/ok"
		okFocused = cx.Focused(okID)
		okVisible = cx.FocusVisible(okID)
		return el.Div().Child(
			Button("Confirm", func() {
				dlg.Confirm("Save changes", "Save 3 changes before leaving?", func() {})
			}).Render(cx),
			dlg.Render(cx),
		)
	}), 480, 1)

	click(t, h, "Confirm")
	h.Frame()
	if !okFocused {
		t.Fatal("Confirm dialog should focus OK so Enter confirms")
	}
	if okVisible {
		t.Fatal("Confirm dialog opened by pointer click must not paint focus ring on OK")
	}
}

func TestSettingsSearchableFalseAndRecessedGroupBox(t *testing.T) {
	s := Settings().Searchable(false).GroupVariant(GroupBoxRecessed).Section("General", IconSettings,
		SettingItem{Label: "Auto update", Control: Switch("Auto update", true)},
		SettingItem{Label: "Telemetry", Control: Switch("Telemetry", false)},
	)
	h := renderView(viewFunc(func(cx *el.Context) el.Element {
		return el.Div().WFull().H(el.Dp(400)).Items(el.Stretch).Child(s.Render(cx))
	}), 640, 1)
	if shown(h, locale.Current().SearchSettings) {
		t.Fatal("Searchable(false) should hide the settings search box")
	}
	if !shown(h, "Auto update") || !shown(h, "Telemetry") {
		t.Fatal("expected settings rows to render")
	}
}

func TestNewBuiltInVectorIconsDecode(t *testing.T) {
	for _, name := range []IconName{IconArrowUp, IconStop, IconEye, IconEyeOff, IconRefresh, IconSparkles} {
		iv := Icon(name)
		if iv.icon == nil {
			t.Fatalf("icon %d failed to decode", name)
		}
	}
}

func TestButtonLoadingLocksRestingWidth(t *testing.T) {
	loading := false
	btn := Button("Refresh Data", func() {})
	h := renderView(viewFunc(func(cx *el.Context) el.Element {
		return el.Div().Row().Child(btn.Loading(loading).Render(cx))
	}), 320, 1)

	restNode, ok := node(h, "Refresh Data")
	if !ok {
		t.Fatal("missing button node")
	}
	restW := restNode.Desc.Bounds.Dx()
	if restW <= 0 {
		t.Fatalf("unexpected resting width %d", restW)
	}

	loading = true
	btn.text = "" // even if text shortens/clears, width must stay locked
	h.Frame()
	loadNode, ok := node(h, "Refresh Data")
	if !ok {
		// Name falls back to text when empty; check role button
		loadNode, ok = semanticNode(h, "button:loading")
	}
	if !ok {
		t.Fatal("missing loading button node")
	}
	if gotW := loadNode.Desc.Bounds.Dx(); gotW < restW {
		t.Fatalf("loading button shrank from %d to %d", restW, gotW)
	}
}

func TestTextAreaSuffixBottomAlignAndInlineDisclosure(t *testing.T) {
	prev := theme.ReducedMotion
	theme.SetReducedMotion(true)
	defer theme.SetReducedMotion(prev)

	ta := TextArea("Prompt").Rows(4).Suffix(Button("Send", func() {}).Icon(IconArrowUp).Size(28)).SuffixAlign(el.End)
	disc := InlineDisclosure("Thinking (2s)", viewFunc(func(*el.Context) el.Element {
		return el.Text("Step 1: inspect AST").Selectable()
	}))
	h := renderView(viewFunc(func(cx *el.Context) el.Element {
		return el.Div().Gap(theme.SpaceMd).Child(ta.Render(cx), disc.Render(cx))
	}), 420, 1)

	taNode, ok := node(h, "Prompt")
	if !ok {
		t.Fatal("missing TextArea node")
	}
	sendNode, ok := node(h, "Send")
	if !ok {
		t.Fatal("missing Suffix Send button")
	}
	// With SuffixAlign(el.End) on a 4-row TextArea, the Send button must sit in the lower half.
	if sendNode.Desc.Bounds.Min.Y <= taNode.Desc.Bounds.Min.Y+taNode.Desc.Bounds.Dy()/3 {
		t.Fatalf("expected SuffixAlign(el.End) button near bottom of TextArea, got send=%v textArea=%v", sendNode.Desc.Bounds, taNode.Desc.Bounds)
	}

	if disc.Value() {
		t.Fatal("InlineDisclosure should start collapsed")
	}
	click(t, h, "Thinking (2s)")
	if !disc.Value() {
		t.Fatal("clicking InlineDisclosure header should expand it")
	}
	if !shown(h, "Step 1: inspect AST") {
		t.Fatal("expanded InlineDisclosure body not visible")
	}
	// Clicking inside the expanded body must not collapse the disclosure.
	click(t, h, "Step 1: inspect AST")
	if !disc.Value() {
		t.Fatal("clicking inside InlineDisclosure body should not collapse it")
	}
}
