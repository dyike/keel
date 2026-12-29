package window

import (
	"errors"
	"slices"
	"strings"
)

// ErrFileDialogUnsupported reports that the current platform has no native file
// picker backend available.
var ErrFileDialogUnsupported = errors.New("window: native file dialog is not supported on this platform")

// FileDialogFilter restricts selectable files to a named set of extensions.
// Extensions may be given with or without a leading dot (e.g. "png" or ".png").
type FileDialogFilter struct {
	Name       string
	Extensions []string
}

// FileDialogOptions configures a native file or directory selection dialog.
type FileDialogOptions struct {
	Title            string
	Directory        bool
	Multiple         bool
	DefaultDirectory string
	Filters          []FileDialogFilter
}

// FileDialogResult holds the paths chosen by the user, or Err if the native
// dialog could not be opened. User cancellation returns empty Paths and nil Err.
type FileDialogResult struct {
	Paths []string
	Err   error
}

// ChooseFiles opens the platform's native file or directory picker
// asynchronously and invokes done once on a background goroutine.
//
// It is safe to call from UI callbacks under the frame lock; modify UI state
// inside core.Update from done.
func ChooseFiles(options FileDialogOptions, done func(FileDialogResult)) {
	if done == nil {
		return
	}
	chooseFiles(options, done)
}

func normalizeFileExtensions(exts []string) []string {
	var out []string
	for _, raw := range exts {
		ext := strings.TrimSpace(raw)
		ext = strings.TrimPrefix(ext, "*.")
		ext = strings.TrimPrefix(ext, ".")
		if ext == "" || ext == "*" {
			continue
		}
		if !slices.Contains(out, ext) {
			out = append(out, ext)
		}
	}
	return out
}

func isImageOnlyFileDialog(opts FileDialogOptions) bool {
	if opts.Directory || len(opts.Filters) == 0 {
		return false
	}
	imageExts := []string{"png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "tif", "tiff"}
	hasAny := false
	for _, f := range opts.Filters {
		for _, ext := range normalizeFileExtensions(f.Extensions) {
			hasAny = true
			if !slices.Contains(imageExts, strings.ToLower(ext)) {
				return false
			}
		}
	}
	return hasAny
}
