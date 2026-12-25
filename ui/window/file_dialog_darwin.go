//go:build darwin && !ios

package window

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"github.com/dyike/keel/ui/internal/appkit"
	"github.com/ebitengine/purego/objc"
)

const nsModalResponseOK = 1

type pendingDarwinFileDialog struct {
	options FileDialogOptions
	done    func(FileDialogResult)
}

var darwinFileDialog struct {
	mu      sync.Mutex
	once    sync.Once
	block   objc.Block
	active  bool
	panel   appkit.ID
	done    func(FileDialogResult)
	pending []pendingDarwinFileDialog
}

func ensureDarwinFileDialogBlock() objc.Block {
	darwinFileDialog.once.Do(func() {
		// One process-wide completion block: purego callbacks are finite and
		// never freed, and AppKit presents one file sheet at a time.
		darwinFileDialog.block = appkit.NewBlock(func(_ objc.Block, response int64) {
			darwinFileDialog.mu.Lock()
			panel := darwinFileDialog.panel
			done := darwinFileDialog.done
			darwinFileDialog.panel = 0
			darwinFileDialog.done = nil
			darwinFileDialog.mu.Unlock()

			var res FileDialogResult
			if response == nsModalResponseOK && panel != 0 {
				urls := appkit.Send(panel, "URLs")
				if urls != 0 {
					count := int(appkit.Send(urls, "count"))
					res.Paths = make([]string, 0, count)
					for i := 0; i < count; i++ {
						u := appkit.Send(urls, "objectAtIndex:", uintptr(i))
						if u == 0 {
							continue
						}
						if path := appkit.GoString(appkit.Send(u, "path")); path != "" {
							res.Paths = append(res.Paths, path)
						}
					}
				}
			}
			if panel != 0 {
				appkit.Release(panel)
			}
			if done != nil {
				go done(res)
			}
			startNextDarwinFileDialog()
		})
	})
	return darwinFileDialog.block
}

func chooseFiles(options FileDialogOptions, done func(FileDialogResult)) {
	darwinFileDialog.mu.Lock()
	darwinFileDialog.pending = append(darwinFileDialog.pending, pendingDarwinFileDialog{
		options: options,
		done:    done,
	})
	shouldStart := !darwinFileDialog.active
	if shouldStart {
		darwinFileDialog.active = true
	}
	darwinFileDialog.mu.Unlock()

	if shouldStart {
		startNextDarwinFileDialog()
	}
}

func startNextDarwinFileDialog() {
	darwinFileDialog.mu.Lock()
	if len(darwinFileDialog.pending) == 0 {
		darwinFileDialog.active = false
		darwinFileDialog.mu.Unlock()
		return
	}
	req := darwinFileDialog.pending[0]
	darwinFileDialog.pending = darwinFileDialog.pending[1:]
	darwinFileDialog.mu.Unlock()

	appkit.MainAsync(func() {
		panelCls := appkit.Class("NSOpenPanel")
		if panelCls == 0 {
			go req.done(FileDialogResult{Err: errors.New("window: NSOpenPanel unavailable")})
			startNextDarwinFileDialog()
			return
		}
		panel := appkit.Send(panelCls, "openPanel")
		if panel == 0 {
			go req.done(FileDialogResult{Err: errors.New("window: failed to allocate NSOpenPanel")})
			startNextDarwinFileDialog()
			return
		}
		appkit.Retain(panel)

		appkit.Send(panel, "setCanChooseFiles:", appkit.Bool(!req.options.Directory))
		appkit.Send(panel, "setCanChooseDirectories:", appkit.Bool(req.options.Directory))
		appkit.Send(panel, "setAllowsMultipleSelection:", appkit.Bool(req.options.Multiple))
		if title := strings.TrimSpace(req.options.Title); title != "" {
			appkit.Send(panel, "setTitle:", uintptr(appkit.String(title)))
		}
		if dir := strings.TrimSpace(req.options.DefaultDirectory); dir != "" {
			if urlCls := appkit.Class("NSURL"); urlCls != 0 {
				dirURL := appkit.Send(urlCls, "fileURLWithPath:isDirectory:", uintptr(appkit.String(filepath.Clean(dir))), appkit.Bool(true))
				if dirURL != 0 {
					appkit.Send(panel, "setDirectoryURL:", uintptr(dirURL))
				}
			}
		}
		if !req.options.Directory && len(req.options.Filters) > 0 {
			var allExts []string
			for _, f := range req.options.Filters {
				allExts = append(allExts, normalizeFileExtensions(f.Extensions)...)
			}
			if len(allExts) > 0 {
				if arrCls := appkit.Class("NSMutableArray"); arrCls != 0 {
					arr := appkit.Send(arrCls, "arrayWithCapacity:", uintptr(len(allExts)))
					for _, ext := range allExts {
						appkit.Send(arr, "addObject:", uintptr(appkit.String(ext)))
					}
					appkit.Send(panel, "setAllowedFileTypes:", uintptr(arr))
				}
			}
		}

		darwinFileDialog.mu.Lock()
		darwinFileDialog.panel = panel
		darwinFileDialog.done = req.done
		darwinFileDialog.mu.Unlock()

		block := ensureDarwinFileDialogBlock()
		var keyWin appkit.ID
		if nsApp := appkit.App(); nsApp != 0 {
			keyWin = appkit.Send(nsApp, "keyWindow")
		}
		if keyWin != 0 {
			appkit.Send(panel, "beginSheetModalForWindow:completionHandler:", uintptr(keyWin), uintptr(block))
		} else {
			appkit.Send(panel, "beginWithCompletionHandler:", uintptr(block))
		}
	})
}
