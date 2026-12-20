//go:build linux && !android

package theme

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/dyike/keel/gio/font"
)

// Resolve once, outside the frame loop. Desktop tools are optional, and a
// stalled settings service must not block startup indefinitely.
func platformTypefaces() (font.Typeface, font.Typeface) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	query := func(tool string, args ...string) string {
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.WaitDelay = 50 * time.Millisecond
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	return linuxTypefaces(query)
}

func linuxTypefaces(query func(string, ...string) string) (font.Typeface, font.Typeface) {
	setting := func(key, fallback string) string {
		desc := strings.Trim(query("gsettings", "get", "org.gnome.desktop.interface", key), "'")
		if i := strings.LastIndexByte(desc, ' '); i > 0 {
			if _, err := strconv.ParseFloat(strings.TrimSuffix(desc[i+1:], "px"), 64); err == nil {
				desc = desc[:i]
			}
		}
		if desc == "" {
			return fallback
		}
		return desc
	}
	match := func(pattern string) string {
		return query("fc-match", "-f", "%{family[0]}", "--", pattern)
	}
	ui := setting("font-name", "sans-serif")
	mono := setting("monospace-font-name", "monospace")
	// Include Fontconfig aliases and the user's preferred Han fallback before
	// the portable list. A configured monospace font may itself cover Han.
	han := match(ui + ":charset=4e2d")
	return familyList(Face, match(ui), ui, han), familyList(MonoFace, match(mono+":spacing=100"), mono, han)
}

func familyList(fallback font.Typeface, families ...string) font.Typeface {
	var names []string
	seen := make(map[string]bool)
	for _, family := range append(families, strings.Split(string(fallback), ", ")...) {
		if family == "" || strings.ContainsAny(family, ",\"'\n\r\\") {
			continue
		}
		key := strings.ToLower(family)
		if !seen[key] {
			seen[key] = true
			names = append(names, family)
		}
	}
	return font.Typeface(strings.Join(names, ", "))
}
