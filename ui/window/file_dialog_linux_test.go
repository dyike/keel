//go:build linux && !android

package window

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestLinuxPortalOptionsAndResponseParsing(t *testing.T) {
	opts := buildPortalOptions(FileDialogOptions{
		Title:            "Select images",
		Multiple:         true,
		DefaultDirectory: "/home/user/Pictures",
		Filters: []FileDialogFilter{
			{Name: "Images", Extensions: []string{".png", "*.jpg"}},
		},
	}, "keel_token_1")

	if opts["handle_token"].Value() != "keel_token_1" {
		t.Fatalf("unexpected handle_token: %v", opts["handle_token"])
	}
	if opts["multiple"].Value() != true {
		t.Fatalf("expected multiple=true, got %v", opts["multiple"])
	}
	folder, ok := opts["current_folder"].Value().([]byte)
	if !ok || len(folder) == 0 || folder[len(folder)-1] != 0 || string(folder[:len(folder)-1]) != "/home/user/Pictures" {
		t.Fatalf("unexpected current_folder: %q", folder)
	}
	filters, ok := opts["filters"].Value().([]portalFilter)
	if !ok || len(filters) != 1 || filters[0].Name != "Images" || len(filters[0].Rules) != 2 || filters[0].Rules[0].Pattern != "*.png" {
		t.Fatalf("unexpected portal filters: %#v", opts["filters"].Value())
	}

	if got := sanitizePortalSender(":1.42"); got != "1_42" {
		t.Fatalf("sanitizePortalSender = %q, want 1_42", got)
	}

	// Success response with percent-encoded spaces and CJK path.
	res := parsePortalResponse([]any{
		uint32(0),
		map[string]dbus.Variant{
			"uris": dbus.MakeVariant([]string{
				"file:///home/user/My%20Docs/%E6%B5%8B%E8%AF%95.png",
				"file:///home/user/project",
			}),
		},
	})
	want := []string{"/home/user/My Docs/测试.png", "/home/user/project"}
	if res.Err != nil || !reflect.DeepEqual(res.Paths, want) {
		t.Fatalf("parsePortalResponse = %+v, want %v", res, want)
	}

	// Cancel response (1) returns empty Paths and nil Err.
	cancel := parsePortalResponse([]any{uint32(1), map[string]dbus.Variant{}})
	if cancel.Err != nil || len(cancel.Paths) != 0 {
		t.Fatalf("cancelled portal response = %+v, want empty", cancel)
	}
}

func TestLinuxFileDialogCLIFallback(t *testing.T) {
	origLook := fileDialogLookPath
	origPortal := portalOpenFileFn
	t.Cleanup(func() {
		fileDialogLookPath = origLook
		portalOpenFileFn = origPortal
	})

	portalOpenFileFn = func(FileDialogOptions) (FileDialogResult, bool) {
		return FileDialogResult{}, false
	}
	fileDialogLookPath = func(file string) (string, error) {
		if file == "zenity" {
			return "/usr/bin/zenity", nil
		}
		return "", errors.New("not found")
	}

	cmd, err := resolveLinuxDialogCommand(FileDialogOptions{
		Title:            "选择工作目录",
		Directory:        true,
		DefaultDirectory: "/tmp/work",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.name != "/usr/bin/zenity" || !slices.Contains(cmd.args, "--directory") || !slices.Contains(cmd.args, "--filename=/tmp/work/") {
		t.Fatalf("unexpected zenity cmd: %+v", cmd)
	}

	args := buildZenityArgs(FileDialogOptions{
		Multiple: true,
		Filters:  []FileDialogFilter{{Name: "Go", Extensions: []string{"go", ".mod"}}},
	})
	if !slices.Contains(args, "--multiple") || !slices.Contains(args, "--file-filter=Go | *.go *.mod") {
		t.Fatalf("unexpected zenity file filter args: %v", args)
	}

	// Cancel returns empty result without error.
	res := chooseFilesLinuxCLI(FileDialogOptions{Directory: true}, func(_ string, _ []string) (string, string, int, error) {
		return "", "", 1, errors.New("exit status 1")
	})
	if res.Err != nil || len(res.Paths) != 0 {
		t.Fatalf("cancel result = %+v, want empty", res)
	}

	// KDialog fallback when zenity is absent.
	fileDialogLookPath = func(file string) (string, error) {
		if file == "kdialog" {
			return "/usr/bin/kdialog", nil
		}
		return "", errors.New("not found")
	}
	cmd, err = resolveLinuxDialogCommand(FileDialogOptions{Title: "Pick", Multiple: true})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.name != "/usr/bin/kdialog" || !slices.Contains(cmd.args, "--getopenfilename") || !slices.Contains(cmd.args, "--multiple") {
		t.Fatalf("unexpected kdialog cmd: %+v", cmd)
	}

	// Missing all tools returns ErrFileDialogUnsupported.
	fileDialogLookPath = func(string) (string, error) { return "", errors.New("not found") }
	res = chooseFilesLinux(FileDialogOptions{Directory: true})
	if !errors.Is(res.Err, ErrFileDialogUnsupported) || !strings.Contains(res.Err.Error(), "zenity") {
		t.Fatalf("expected ErrFileDialogUnsupported, got %v", res.Err)
	}
}
