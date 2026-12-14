//go:build noautomation

package window

import (
	"image"

	"github.com/dyike/keel/gio/io/system"
)

type virtual struct{}

func (*virtual) setSize(image.Point) {}

func automating() bool                     { return false }
func offScreen() bool                      { return false }
func openVirtual(*Window, bool)            {}
func forgetVirtual(*Window)                {}
func queueAction(*Window, system.Action)   {}
func removeAutomationSocket()              {}

// Headless is unavailable when built with -tags noautomation.
type Headless struct{ w *Window }

// OpenHeadless panics when built with -tags noautomation.
func OpenHeadless(Options) *Headless {
	panic("window: OpenHeadless is disabled under -tags noautomation")
}

func (h *Headless) Window() *Window                 { return h.w }
func (h *Headless) Render()                         {}
func (h *Headless) Elements() []Element             { return nil }
func (h *Headless) Find(string) (Element, error)    { return Element{}, nil }
func (h *Headless) Click(string) error              { return nil }
func (h *Headless) ClickElement(Element)            {}
func (h *Headless) Type(string) error               { return nil }
func (h *Headless) Press(string) error              { return nil }
func (h *Headless) Scroll(string, float32) error    { return nil }
func (h *Headless) Resize(int, int)                 {}
func (h *Headless) Screenshot() ([]byte, error)     { return nil, nil }
func (h *Headless) Close()                          {}
