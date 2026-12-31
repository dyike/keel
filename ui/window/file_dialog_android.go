//go:build android

package window

import (
	"sync"

	gioapp "github.com/dyike/keel/gio/app"
)

type pendingAndroidFileDialog struct {
	options FileDialogOptions
	done    func(FileDialogResult)
}

var androidFileDialog struct {
	mu      sync.Mutex
	active  bool
	pending []pendingAndroidFileDialog
}

func chooseFiles(options FileDialogOptions, done func(FileDialogResult)) {
	if options.Directory {
		go done(FileDialogResult{Err: ErrFileDialogUnsupported})
		return
	}
	androidFileDialog.mu.Lock()
	androidFileDialog.pending = append(androidFileDialog.pending, pendingAndroidFileDialog{
		options: options,
		done:    done,
	})
	shouldStart := !androidFileDialog.active
	if shouldStart {
		androidFileDialog.active = true
	}
	androidFileDialog.mu.Unlock()

	if shouldStart {
		startNextAndroidFileDialog()
	}
}

func startNextAndroidFileDialog() {
	androidFileDialog.mu.Lock()
	if len(androidFileDialog.pending) == 0 {
		androidFileDialog.active = false
		androidFileDialog.mu.Unlock()
		return
	}
	req := androidFileDialog.pending[0]
	androidFileDialog.pending = androidFileDialog.pending[1:]
	androidFileDialog.mu.Unlock()

	mode := gioapp.AndroidFilePickerFiles
	switch fileDialogMediaKind(req.options) {
	case fileDialogMediaImages:
		mode = gioapp.AndroidFilePickerImages
	case fileDialogMediaVideos:
		mode = gioapp.AndroidFilePickerVideos
	case fileDialogMediaImagesAndVideos:
		mode = gioapp.AndroidFilePickerImagesAndVideos
	}
	var mimes []string
	if mode == gioapp.AndroidFilePickerFiles {
		mimes = fileDialogMIMETypes(req.options)
	}

	gioapp.ChooseAndroidFiles(gioapp.AndroidFilePickerRequest{
		Mode:      mode,
		Multiple:  req.options.Multiple,
		MIMETypes: mimes,
	}, func(paths []string, err error) {
		go req.done(FileDialogResult{Paths: paths, Err: err})
		startNextAndroidFileDialog()
	})
}
