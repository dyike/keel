package window

import (
	"testing"

	"github.com/dyike/keel/ui/el"
	"github.com/dyike/keel/ui/kit"
	"github.com/dyike/keel/ui/locale"
	"github.com/dyike/keel/ui/markdown"
	"github.com/dyike/keel/ui/theme"
)

func TestKitUpdatePanelSnapshot(t *testing.T) {
	l := locale.Current()
	installed := 0
	p := kit.UpdatePanel("Release 2.0", "Installed: 1.0").Source("Gitee").NotesHeight(160).
		Notes(el.ViewFunc(func(*el.Context) el.Element { return el.Text("Release details") })).
		OnInstall(func() { installed++ })
	w := openTest(t, Options{Width: 640, Height: 480, Content: el.Root(p)})
	if e := element(t, w, "Release 2.0"); e.Role != "group" {
		t.Fatalf("panel: %+v", e)
	}
	if e := element(t, w, l.ReleaseNotes); e.Role != "region" {
		t.Fatalf("notes: %+v", e)
	}
	if e := element(t, w, l.InstallUpdate); e.Role != "button" || e.Disabled {
		t.Fatalf("install: %+v", e)
	}
	if e := element(t, w, l.SkipVersion); !e.Disabled {
		t.Fatalf("missing handler: %+v", e)
	}
	w.click(element(t, w, l.AutomaticUpdates).center())
	if e := element(t, w, l.AutomaticUpdates); e.Role != "checkbox" || e.Checked == nil || !*e.Checked || !p.Value() {
		t.Fatalf("preference: %+v", e)
	}
	w.click(element(t, w, l.InstallUpdate).center())
	if installed != 1 {
		t.Fatal("install callback")
	}
	p.SetDisabled(true)
	if e := element(t, w, l.InstallUpdate); !e.Disabled {
		t.Fatalf("disabled: %+v", e)
	}
}

func TestUpdatePanelFooterTracksWindowHeight(t *testing.T) {
	for _, width := range []int{320, 530, 680} {
		p := kit.UpdatePanel("A new version is available", "Version 2.0 is ready to download.").
			Notes(el.ViewFunc(func(*el.Context) el.Element { return el.Text("Release details") })).
			OnInstall(func() {})
		w := openTest(t, Options{Width: width, Height: 640, Content: el.Root(p)})
		var previousNotesHeight int
		for _, height := range []int{640, 860} {
			w.Resize(width, height)
			button := element(t, w, locale.Current().InstallUpdate)
			gap := height - button.Y - button.Height
			if gap < int(theme.SpaceXl)-1 || gap > int(theme.SpaceXl)+1 {
				t.Fatalf("%dx%d: footer bottom gap = %d", width, height, gap)
			}
			notes := element(t, w, locale.Current().ReleaseNotes)
			if previousNotesHeight > 0 && notes.Height-previousNotesHeight != 220 {
				t.Fatalf("notes did not absorb window growth: %d -> %d", previousNotesHeight, notes.Height)
			}
			previousNotesHeight = notes.Height
		}
	}
}

func TestUpdatePanelNarrowMarkdownDoesNotOverlap(t *testing.T) {
	first := "The new memory indicator shows pressure, available memory and system usage in the menu bar."
	second := "Choose separate colors for the left earbud, right earbud and charging case in Settings."
	p := kit.UpdatePanel("A new version of Keel Studio is available", "Keel Studio 1.10.6 is available. You have 1.10.4. Would you like to update now?").
		Icon(kit.Icon(kit.IconComputer).Size(56)).Source("Gitee").
		Notes(markdown.New("## Improvements\n\n- " + first + "\n- " + second + "\n"))
	w := openTest(t, Options{Width: 320, Height: 660, Content: el.Root(el.ViewFunc(func(cx *el.Context) el.Element {
		return el.Div().WFull().Child(p.Render(cx))
	}))})
	a, b := element(t, w, first), element(t, w, second)
	if a.Height <= 0 || b.Y < a.Y+a.Height {
		t.Fatalf("release-note paragraphs overlap: %+v / %+v", a, b)
	}
}
