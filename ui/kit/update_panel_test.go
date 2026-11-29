package kit

import (
	"testing"

	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/locale"
)

func TestUpdatePanelActionsAndPreference(t *testing.T) {
	l := locale.Current()
	changes, skips, laters, installs := 0, 0, 0, 0
	v := UpdatePanel("New release", "2.0 is available; installed: 1.0").
		OnChange(func(bool) { changes++ }).OnSkip(func() { skips++ }).
		OnLater(func() { laters++ }).OnInstall(func() { installs++ })
	v.SetValue(true)
	if changes != 0 || !v.Value() {
		t.Fatal("programmatic assignment called OnChange")
	}
	h := renderView(v, 640, 1)
	click(t, h, l.AutomaticUpdates)
	h.Key(key.NameSpace, 0)
	if changes != 2 || !v.Value() {
		t.Fatal("pointer/keyboard preference changes", changes)
	}
	click(t, h, l.SkipVersion)
	click(t, h, l.RemindLater)
	click(t, h, l.InstallUpdate)
	h.Key(key.NameReturn, 0)
	if skips != 1 || laters != 1 || installs != 2 {
		t.Fatal("action routing", skips, laters, installs)
	}
	v.SetDisabled(true)
	h.Frame()
	click(t, h, l.AutomaticUpdates)
	click(t, h, l.InstallUpdate)
	h.Key(key.NameSpace, 0)
	if changes != 2 || installs != 2 || !v.Value() {
		t.Fatal("disabled panel activated")
	}
	v.SetDisabled(false)
	h.Frame()
	click(t, h, l.InstallUpdate)
	if installs != 3 {
		t.Fatal("panel did not reenable")
	}
}

func TestUpdatePanelScrollAndNarrowLayout(t *testing.T) {
	for _, width := range []int{320, 640} {
		for _, scale := range []int{1, 2} {
			v := UpdatePanel("New release", "Version 2.0").NotesHeight(180).Source("Gitee").Notes(viewFunc(func(*el.Context) el.Element {
				return el.Div().Gap(12).Child(el.Text("First note"), el.Div().H(el.Dp(600)).NoShrink(), el.Text("Last note"))
			})).OnSkip(func() {}).OnLater(func() {}).OnInstall(func() {})
			h := renderView(v, width, scale)
			footer := bounds(h, locale.Current().InstallUpdate)
			for _, name := range []string{locale.Current().SkipVersion, locale.Current().RemindLater, locale.Current().InstallUpdate, locale.Current().AutomaticUpdates} {
				b := bounds(h, name)
				if b.Empty() || b.Min.X < 0 || b.Max.X > width*scale {
					t.Fatalf("%d/%d %s out of bounds: %v", width, scale, name, b)
				}
			}
			before := bounds(h, "First note")
			r := bounds(h, locale.Current().ReleaseNotes)
			h.Scroll(float32(r.Min.X+20), float32(r.Min.Y+40), 500*float32(scale))
			h.Frame()
			if after := bounds(h, "First note"); !after.Empty() && after.Min.Y >= before.Min.Y {
				t.Fatal("notes did not scroll")
			}
			if bounds(h, locale.Current().InstallUpdate) != footer {
				t.Fatal("scroll moved footer")
			}
		}
	}
}

func TestUpdatePanelLocaleAndMissingHandlers(t *testing.T) {
	old := locale.Current()
	defer locale.Apply(old)
	v := UpdatePanel("Release", "Details")
	h := renderView(v, 640, 1)
	for _, lang := range []locale.Strings{locale.English(), locale.Chinese()} {
		locale.Apply(lang)
		h.Frame()
		n, ok := node(h, lang.InstallUpdate)
		if !ok || !n.Desc.Disabled {
			t.Fatal("missing translated disabled install action")
		}
		if _, ok := node(h, lang.AutomaticUpdates); !ok {
			t.Fatal("missing translated preference")
		}
	}
}
