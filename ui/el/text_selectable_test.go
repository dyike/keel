package el

import (
	"testing"

	"github.com/dyike/keel/gio/io/key"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/internal/uitest"
)

func TestTextSelectableDragAndSelectAll(t *testing.T) {
	root := Root(ViewFunc(func(*Context) Element {
		return Div().P(8).Child(Text("Hello selectable Keel text").ID("sel").Selectable())
	}))
	h := uitest.NewFunc(func(gtx core.C) { root.Layout(gtx) })
	h.Frame()

	// Drag across the text to focus and select a substring.
	h.Drag(10, 14, 120, 14)
	var sel *elemState
	for _, st := range root.store.states {
		if st.id == "sel" {
			sel = st
			break
		}
	}
	if sel == nil || sel.selectable == nil {
		t.Fatal("expected selectable state to be allocated")
	}
	if got := sel.selectable.SelectedText(); got == "" {
		t.Fatal("dragging across Selectable() text selected nothing")
	}

	// Cmd/Ctrl+A selects the entire text.
	h.Key("A", key.ModShortcut)
	if got := sel.selectable.SelectedText(); got != "Hello selectable Keel text" {
		t.Fatalf("Ctrl/Cmd+A selected %q, want full text", got)
	}
}
