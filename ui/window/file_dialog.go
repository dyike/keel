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

type fileDialogMediaMode uint8

const (
	fileDialogMediaNone fileDialogMediaMode = iota
	fileDialogMediaImages
	fileDialogMediaVideos
	fileDialogMediaImagesAndVideos
)

func isImageFileExt(ext string) bool {
	switch strings.ToLower(ext) {
	case "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "tif", "tiff":
		return true
	default:
		return false
	}
}

func isVideoFileExt(ext string) bool {
	switch strings.ToLower(ext) {
	case "mp4", "mov", "m4v", "webm", "mkv", "3gp", "avi", "ogv":
		return true
	default:
		return false
	}
}

func fileDialogMediaKind(opts FileDialogOptions) fileDialogMediaMode {
	if opts.Directory || len(opts.Filters) == 0 {
		return fileDialogMediaNone
	}
	hasImage := false
	hasVideo := false
	for _, f := range opts.Filters {
		for _, ext := range normalizeFileExtensions(f.Extensions) {
			switch {
			case isImageFileExt(ext):
				hasImage = true
			case isVideoFileExt(ext):
				hasVideo = true
			default:
				return fileDialogMediaNone
			}
		}
	}
	switch {
	case hasImage && hasVideo:
		return fileDialogMediaImagesAndVideos
	case hasImage:
		return fileDialogMediaImages
	case hasVideo:
		return fileDialogMediaVideos
	default:
		return fileDialogMediaNone
	}
}

func isImageOnlyFileDialog(opts FileDialogOptions) bool {
	return fileDialogMediaKind(opts) == fileDialogMediaImages
}

func fileDialogMIMETypes(opts FileDialogOptions) []string {
	if opts.Directory || len(opts.Filters) == 0 {
		return nil
	}
	var out []string
	add := func(mime string) {
		if mime != "" && !slices.Contains(out, mime) {
			out = append(out, mime)
		}
	}
	for _, f := range opts.Filters {
		for _, ext := range normalizeFileExtensions(f.Extensions) {
			switch strings.ToLower(ext) {
			case "png":
				add("image/png")
			case "jpg", "jpeg":
				add("image/jpeg")
			case "webp":
				add("image/webp")
			case "gif":
				add("image/gif")
			case "heic":
				add("image/heic")
			case "heif":
				add("image/heif")
			case "bmp":
				add("image/bmp")
			case "tif", "tiff":
				add("image/tiff")
			case "mp4":
				add("video/mp4")
			case "mov":
				add("video/quicktime")
			case "m4v":
				add("video/x-m4v")
			case "webm":
				add("video/webm")
			case "mkv":
				add("video/x-matroska")
			case "3gp":
				add("video/3gpp")
			case "avi":
				add("video/x-msvideo")
			case "ogv":
				add("video/ogg")
			case "pdf":
				add("application/pdf")
			case "txt", "log", "md", "markdown":
				add("text/plain")
			case "json":
				add("application/json")
			case "csv":
				add("text/csv")
			case "zip":
				add("application/zip")
			default:
				// An unrecognized extension means we cannot narrow SAF reliably.
				return nil
			}
		}
	}
	return out
}
