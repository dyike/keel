//go:build (!darwin || ios) && (!linux || android) && !windows

package window

func chooseFiles(_ FileDialogOptions, done func(FileDialogResult)) {
	go done(FileDialogResult{Err: ErrFileDialogUnsupported})
}
