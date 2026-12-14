package window

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/io/input"
	"github.com/dyike/keel/gio/io/semantic"
)

// SocketDir is where apps started with KEEL_AUTOMATION=1 listen. keel-mcp
// computes the same path; keep the two in sync.
func SocketDir() string { return filepath.Join(os.TempDir(), "keel") }

// WindowInfo describes an open window.
type WindowInfo struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Active bool   `json:"active"`
}

// Snapshot is a window and its elements.
type Snapshot struct {
	Window   WindowInfo `json:"window"`
	Elements []Element  `json:"elements"`
}

// Element is one node of a window's semantic tree, as reported to agents.
type Element struct {
	Ref      string `json:"ref"`
	Role     string `json:"role"` // see roleOf
	Name     string `json:"name,omitempty"`
	Value    string `json:"value,omitempty"`    // textbox content, select choice, progress
	Checked  *bool  `json:"checked,omitempty"`  // checkbox, radio, switch
	Selected *bool  `json:"selected,omitempty"` // tab, row, option; a button only when selected
	Disabled bool   `json:"disabled,omitempty"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`

	parent int              // index of the enclosing container element, or -1
	id     input.SemanticID // the node it came from
	// viewport is the part of the window that can show it: the window, or
	// the scroll area or clip that holds it.
	viewport image.Rectangle
	focused  bool // it, or a node it absorbs, holds keyboard focus
}

func (e Element) box() image.Rectangle { return image.Rect(e.X, e.Y, e.X+e.Width, e.Y+e.Height) }

func (e Element) center() f32.Point {
	return f32.Pt(float32(e.X)+float32(e.Width)/2, float32(e.Y)+float32(e.Height)/2)
}

// elementsOf flattens a Gio semantic tree into the elements both agents and
// native screen readers see. visible is the window's bounds in the tree's units.
//
// Agents get what can be seen, clipped to view. Accessibility (ax) also
// gets what is scrolled out of view inside a scroll area, at its full
// bounds, so a screen reader can reach it and scroll it into view; scroll
// areas become elements of their own.
func elementsOf(nodes []input.SemanticNode, visible image.Rectangle, ax bool) []Element {
	var out []Element
	// owner is the element absorbing n, or -1.
	var walk func(n input.SemanticNode, owner int, visible image.Rectangle, parent int, inScroll bool)
	walk = func(n input.SemanticNode, owner int, visible image.Rectangle, parent int, inScroll bool) {
		d := n.Desc
		inControl := owner >= 0
		if d.Description == "el-inert" {
			return
		}
		// Gio's bounds ignore scroll clipping: a row scrolled out of a table
		// still reports where it would be. Keep only what can be seen.
		b := d.Bounds.Intersect(visible)
		if b.Empty() && !(ax && inScroll) {
			return
		}
		role, value := roleOf(d, inControl)
		if role == "scrollarea" && !ax {
			role = ""
		}
		box := b
		if ax {
			box = d.Bounds
		}
		if role == "" && d.Focused && owner >= 0 {
			out[owner].focused = true // e.g. Gio's editor inside el's textbox
		}
		self := -1
		if role != "" {
			self = len(out)
			e := Element{Role: role, Name: d.Label, Value: value, Disabled: d.Disabled, focused: d.Focused,
				X: box.Min.X, Y: box.Min.Y, Width: box.Dx(), Height: box.Dy(), parent: parent, id: n.ID, viewport: visible}
			state := d.Selected
			switch role {
			case "checkbox", "radio", "switch", "menuitemcheckbox":
				e.Checked = &state
			case "tab", "row", "option", "disclosure", "toggle", "tag", "gridcell":
				e.Selected = &state
			case "button":
				if state { // a selected button (kit.Button.Selected); others stay quiet
					e.Selected = &state
				}
			}
			if role != "text" && !containerRoles[role] && e.Name == "" {
				e.Name = childText(n)
			}
			e.Ref = fmt.Sprintf("e%d", len(out)+1)
			if containerRoles[role] {
				parent = len(out)
			}
			out = append(out, e)
		}
		// An element absorbs the nodes inside it (a button's label), except
		// containers, whose children are elements of their own.
		absorb := role != "" && !containerRoles[role] && !strings.HasPrefix(d.Description, "paragraph")
		if (role != "" || !d.Bounds.Eq(nodes[0].Desc.Bounds)) && !b.Empty() {
			visible = b // an element or clip area bounds what is inside it
		}
		inScroll = inScroll || custom(d) == "scrollarea"
		if absorb {
			owner = self
		}
		for _, c := range n.Children {
			walk(c, owner, visible, parent, inScroll)
		}
	}
	if len(nodes) > 0 {
		walk(nodes[0], -1, visible, -1, false)
	}
	return out
}

// custom is the role a node declares with core.Role.
func custom(d input.SemanticDesc) string {
	role, _, _ := strings.Cut(d.Description, ":")
	return role
}

var containerRoles = map[string]bool{"scrollarea": true, "tooltip": true, "dialog": true, "figure": true, "banner": true, "region": true, "toolbar": true, "tablist": true, "tabpanel": true, "log": true, "article": true, "tree": true, "navigation": true, "attachment": true, "menu": true, "alertdialog": true, "grid": true, "radiogroup": true, "listbox": true, "list": true, "form": true, "combobox": true, "table": true, "code": true, "footnotes": true, "accordion": true, "alert": true, "group": true, "status": true, "tag": true, "search": true}

// roleOf maps a semantic node to an element role and value. Gio's classes
// give the common roles; core.Role descriptions ("row", "select:北京") the rest.
func roleOf(d input.SemanticDesc, inControl bool) (role, value string) {
	if inControl { // part of an element already listed, e.g. Gio's own node inside our button
		return "", ""
	}
	custom, val, _ := strings.Cut(d.Description, ":")
	switch d.Class {
	case semantic.Button:
		switch custom {
		case "button", "link", "tab", "columnheader", "select", "image", "disclosure", "toggle":
			return custom, val
		}
		return "button", ""
	case semantic.CheckBox:
		return "checkbox", val
	case semantic.RadioButton:
		return "radio", ""
	case semantic.Switch:
		return "switch", ""
	case semantic.Editor:
		return "textbox", d.Description
	}
	switch custom {
	case "", "el-inert":
	case "paragraph": // text with links: listed as text, its links after it
		return "text", ""
	default: // any role a component declares with core.Role or el's Role
		return custom, val
	}
	if d.Label != "" {
		return "text", ""
	}
	return "", ""
}

func childText(n input.SemanticNode) string {
	var parts []string
	for _, c := range n.Children {
		if c.Desc.Label != "" {
			parts = append(parts, c.Desc.Label) // a labelled node speaks for what is inside it
			continue
		}
		if t := childText(c); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}
