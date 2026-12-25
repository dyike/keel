//go:build linux && !android

package window

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	portalDest             = "org.freedesktop.portal.Desktop"
	portalObjectPath       = "/org/freedesktop/portal/desktop"
	portalFileChooserIface = "org.freedesktop.portal.FileChooser"
	portalRequestIface     = "org.freedesktop.portal.Request"
)

type linuxDialogCommand struct {
	name string
	args []string
}

var (
	fileDialogLookPath = exec.LookPath
	portalOpenFileFn   = chooseFilesPortal
)

func chooseFiles(options FileDialogOptions, done func(FileDialogResult)) {
	go func() {
		done(chooseFilesLinux(options))
	}()
}

func chooseFilesLinux(options FileDialogOptions) FileDialogResult {
	if res, ok := portalOpenFileFn(options); ok {
		return res
	}
	return chooseFilesLinuxCLI(options, runLinuxDialogCommand)
}

// chooseFilesPortal invokes org.freedesktop.portal.FileChooser.OpenFile over
// the session D-Bus. ok is false when D-Bus or the portal service is
// unavailable so callers can fall back to zenity/kdialog.
func chooseFilesPortal(options FileDialogOptions) (FileDialogResult, bool) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return FileDialogResult{}, false
	}
	defer conn.Close()

	names := conn.Names()
	if len(names) == 0 {
		return FileDialogResult{}, false
	}
	sender := sanitizePortalSender(names[0])
	token := newPortalToken()
	requestPath := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + token)

	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(requestPath),
		dbus.WithMatchInterface(portalRequestIface),
		dbus.WithMatchMember("Response"),
	); err != nil {
		return FileDialogResult{}, false
	}
	defer conn.RemoveMatchSignal(
		dbus.WithMatchObjectPath(requestPath),
		dbus.WithMatchInterface(portalRequestIface),
		dbus.WithMatchMember("Response"),
	)

	sigCh := make(chan *dbus.Signal, 2)
	conn.Signal(sigCh)
	defer conn.RemoveSignal(sigCh)

	portalOpts := buildPortalOptions(options, token)
	var handle dbus.ObjectPath
	call := conn.Object(portalDest, portalObjectPath).Call(
		portalFileChooserIface+".OpenFile",
		0,
		"",
		strings.TrimSpace(options.Title),
		portalOpts,
	)
	if err := call.Store(&handle); err != nil {
		return FileDialogResult{}, false
	}

	// If the portal returned a different request handle path, listen for it too.
	if handle != "" && handle != requestPath {
		_ = conn.AddMatchSignal(
			dbus.WithMatchObjectPath(handle),
			dbus.WithMatchInterface(portalRequestIface),
			dbus.WithMatchMember("Response"),
		)
		defer conn.RemoveMatchSignal(
			dbus.WithMatchObjectPath(handle),
			dbus.WithMatchInterface(portalRequestIface),
			dbus.WithMatchMember("Response"),
		)
	}

	for sig := range sigCh {
		if sig == nil {
			break
		}
		if sig.Path != requestPath && (handle == "" || sig.Path != handle) {
			continue
		}
		if sig.Name != portalRequestIface+".Response" {
			continue
		}
		return parsePortalResponse(sig.Body), true
	}
	return FileDialogResult{}, true
}

type portalFilterRule struct {
	Type    uint32
	Pattern string
}

type portalFilter struct {
	Name  string
	Rules []portalFilterRule
}

func buildPortalOptions(options FileDialogOptions, token string) map[string]dbus.Variant {
	opts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(token),
		"modal":        dbus.MakeVariant(true),
	}
	if options.Directory {
		opts["directory"] = dbus.MakeVariant(true)
	}
	if options.Multiple {
		opts["multiple"] = dbus.MakeVariant(true)
	}
	if dir := strings.TrimSpace(options.DefaultDirectory); dir != "" {
		// Portal expects a NUL-terminated byte array (signature "ay").
		opts["current_folder"] = dbus.MakeVariant(append([]byte(filepath.Clean(dir)), 0))
	}
	if !options.Directory && len(options.Filters) > 0 {
		var filters []portalFilter
		for _, f := range options.Filters {
			exts := normalizeFileExtensions(f.Extensions)
			if len(exts) == 0 {
				continue
			}
			rules := make([]portalFilterRule, 0, len(exts))
			for _, ext := range exts {
				rules = append(rules, portalFilterRule{Type: 0, Pattern: "*." + ext})
			}
			name := strings.TrimSpace(f.Name)
			if name == "" {
				name = strings.Join(exts, ", ")
			}
			filters = append(filters, portalFilter{Name: name, Rules: rules})
		}
		if len(filters) > 0 {
			opts["filters"] = dbus.MakeVariant(filters)
		}
	}
	return opts
}

func parsePortalResponse(body []any) FileDialogResult {
	if len(body) < 2 {
		return FileDialogResult{}
	}
	code, ok := body[0].(uint32)
	if !ok || code != 0 {
		// Response 1 = cancelled, 2 = ended/closed. Both mean no selection.
		return FileDialogResult{}
	}
	results, ok := body[1].(map[string]dbus.Variant)
	if !ok {
		return FileDialogResult{}
	}
	rawURIs, ok := results["uris"]
	if !ok {
		return FileDialogResult{}
	}
	uris, ok := rawURIs.Value().([]string)
	if !ok {
		return FileDialogResult{}
	}
	paths := make([]string, 0, len(uris))
	for _, raw := range uris {
		if path, ok := parseFileURI(raw); ok {
			paths = append(paths, path)
		}
	}
	return FileDialogResult{Paths: paths}
}

func parseFileURI(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	if u.Scheme == "" {
		if raw == "" {
			return "", false
		}
		return raw, true
	}
	if !strings.EqualFold(u.Scheme, "file") {
		return "", false
	}
	decoded, err := url.PathUnescape(u.Path)
	if err != nil {
		return "", false
	}
	if decoded == "" {
		return "", false
	}
	return decoded, true
}

func sanitizePortalSender(name string) string {
	name = strings.TrimPrefix(name, ":")
	return strings.ReplaceAll(name, ".", "_")
}

func newPortalToken() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "keel_filedialog_" + hex.EncodeToString(b[:])
}

func chooseFilesLinuxCLI(options FileDialogOptions, run func(name string, args []string) (stdout, stderr string, exitCode int, err error)) FileDialogResult {
	cmd, err := resolveLinuxDialogCommand(options)
	if err != nil {
		return FileDialogResult{Err: err}
	}
	stdout, stderr, exitCode, err := run(cmd.name, cmd.args)
	if err != nil {
		if exitCode == 1 || exitCode == 5 {
			return FileDialogResult{}
		}
		if detail := strings.TrimSpace(stderr); detail != "" {
			return FileDialogResult{Err: fmt.Errorf("window: file dialog failed: %s", detail)}
		}
		return FileDialogResult{Err: fmt.Errorf("window: file dialog failed: %w", err)}
	}
	return FileDialogResult{Paths: parseLinuxDialogPaths(stdout)}
}

func resolveLinuxDialogCommand(options FileDialogOptions) (linuxDialogCommand, error) {
	if path, err := fileDialogLookPath("zenity"); err == nil {
		return linuxDialogCommand{name: path, args: buildZenityArgs(options)}, nil
	}
	if path, err := fileDialogLookPath("kdialog"); err == nil {
		return linuxDialogCommand{name: path, args: buildKDialogArgs(options)}, nil
	}
	for _, fallback := range []string{"qarma", "yad"} {
		if path, err := fileDialogLookPath(fallback); err == nil {
			return linuxDialogCommand{name: path, args: buildZenityArgs(options)}, nil
		}
	}
	return linuxDialogCommand{}, fmt.Errorf("%w (install xdg-desktop-portal, zenity, or kdialog)", ErrFileDialogUnsupported)
}

func buildZenityArgs(options FileDialogOptions) []string {
	args := []string{"--file-selection", "--separator=\n"}
	if title := strings.TrimSpace(options.Title); title != "" {
		args = append(args, "--title="+title)
	}
	if options.Directory {
		args = append(args, "--directory")
	}
	if options.Multiple {
		args = append(args, "--multiple")
	}
	if dir := strings.TrimSpace(options.DefaultDirectory); dir != "" {
		clean := filepath.Clean(dir)
		if !strings.HasSuffix(clean, "/") {
			clean += "/"
		}
		args = append(args, "--filename="+clean)
	}
	if !options.Directory {
		for _, f := range options.Filters {
			exts := normalizeFileExtensions(f.Extensions)
			if len(exts) == 0 {
				continue
			}
			globs := make([]string, 0, len(exts))
			for _, ext := range exts {
				globs = append(globs, "*."+ext)
			}
			name := strings.TrimSpace(f.Name)
			if name == "" {
				name = strings.Join(exts, ", ")
			}
			args = append(args, "--file-filter="+name+" | "+strings.Join(globs, " "))
		}
	}
	return args
}

func buildKDialogArgs(options FileDialogOptions) []string {
	var args []string
	if options.Directory {
		args = append(args, "--getexistingdirectory")
	} else {
		args = append(args, "--getopenfilename")
		if options.Multiple {
			args = append(args, "--multiple", "--separate-output")
		}
	}
	if dir := strings.TrimSpace(options.DefaultDirectory); dir != "" {
		args = append(args, filepath.Clean(dir))
	} else if !options.Directory && len(options.Filters) > 0 {
		args = append(args, ".")
	}
	if !options.Directory && len(options.Filters) > 0 {
		var specs []string
		for _, f := range options.Filters {
			exts := normalizeFileExtensions(f.Extensions)
			if len(exts) == 0 {
				continue
			}
			globs := make([]string, 0, len(exts))
			for _, ext := range exts {
				globs = append(globs, "*."+ext)
			}
			name := strings.TrimSpace(f.Name)
			if name == "" {
				name = strings.Join(exts, ", ")
			}
			specs = append(specs, fmt.Sprintf("%s (%s)", name, strings.Join(globs, " ")))
		}
		if len(specs) > 0 {
			args = append(args, strings.Join(specs, "\n"))
		}
	}
	if title := strings.TrimSpace(options.Title); title != "" {
		args = append(args, "--title", title)
	}
	return args
}

func parseLinuxDialogPaths(stdout string) []string {
	var paths []string
	for _, line := range strings.Split(strings.ReplaceAll(stdout, "\r\n", "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			paths = append(paths, trimmed)
		}
	}
	return paths
}

func runLinuxDialogCommand(name string, args []string) (string, string, int, error) {
	cmd := exec.Command(name, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
	}
	return outBuf.String(), errBuf.String(), exitCode, err
}
