//go:build !js

package window

import (
	"fmt"
	"os"
)

func (w *Window) saveSizeState() {
	if err := w.opts.SizeState.Save(); err != nil {
		fmt.Fprintf(os.Stderr, "keel: save window size: %v\n", err)
	}
}
