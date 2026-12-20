//go:build linux && !android

package theme

import (
	"strings"
	"testing"
)

func TestLinuxTypefaces(t *testing.T) {
	values := map[string]string{
		"font-name":                 "'Desktop Sans 11'",
		"monospace-font-name":       "'Editor Mono 10.5'",
		"Desktop Sans":              "Resolved Sans",
		"Desktop Sans:charset=4e2d": "User Han",
		"Editor Mono:spacing=100":   "User Mono",
	}
	ui, mono := linuxTypefaces(func(_ string, args ...string) string { return values[args[len(args)-1]] })
	if !strings.HasPrefix(string(ui), "Resolved Sans, Desktop Sans, User Han, ") ||
		!strings.HasPrefix(string(mono), "User Mono, Editor Mono, User Han, ") {
		t.Fatalf("unexpected fonts: UI %q, monospace %q", ui, mono)
	}
}

func TestLinuxTypefacesWithoutDesktopTools(t *testing.T) {
	ui, mono := linuxTypefaces(func(string, ...string) string { return "" })
	if ui != "sans-serif, "+Face || mono != "monospace, "+MonoFace {
		t.Fatalf("missing portable fallbacks: %q %q", ui, mono)
	}
}
