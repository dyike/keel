//go:build ios

package window

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const phPickerAssetRepresentationModeCompatible = 2

type pendingIOSFileDialog struct {
	options FileDialogOptions
	done    func(FileDialogResult)
}

var iosFileDialog struct {
	mu           sync.Mutex
	once         sync.Once
	delegateCls  objc.Class
	delegate     objc.ID
	loadBlock    objc.Block
	active       bool
	pending      []pendingIOSFileDialog
	curDone      func(FileDialogResult)
	curRemaining int
	curPaths     []string
	curErr       error
}

func iosTopViewController() objc.ID {
	appCls := objc.GetClass("UIApplication")
	if appCls == 0 {
		return 0
	}
	app := objc.ID(appCls).Send(sel("sharedApplication"))
	if app == 0 {
		return 0
	}
	scenes := app.Send(sel("connectedScenes")).Send(sel("allObjects"))
	winSceneCls := objc.GetClass("UIWindowScene")
	var keyWin objc.ID
	for i, n := uintptr(0), uintptr(scenes.Send(sel("count"))); i < n; i++ {
		scene := scenes.Send(sel("objectAtIndex:"), i)
		if winSceneCls != 0 && byte(scene.Send(sel("isKindOfClass:"), winSceneCls)) == 0 {
			continue
		}
		if byte(scene.Send(sel("respondsToSelector:"), sel("windows"))) == 0 {
			continue
		}
		windows := scene.Send(sel("windows"))
		for j, m := uintptr(0), uintptr(windows.Send(sel("count"))); j < m; j++ {
			w := windows.Send(sel("objectAtIndex:"), j)
			if byte(w.Send(sel("isKeyWindow"))) != 0 {
				keyWin = w
				break
			}
			if keyWin == 0 {
				keyWin = w
			}
		}
		if keyWin != 0 && byte(keyWin.Send(sel("isKeyWindow"))) != 0 {
			break
		}
	}
	if keyWin == 0 {
		return 0
	}
	top := keyWin.Send(sel("rootViewController"))
	for top != 0 {
		presented := top.Send(sel("presentedViewController"))
		if presented == 0 || byte(presented.Send(sel("isBeingDismissed"))) != 0 {
			break
		}
		top = presented
	}
	return top
}

func ensureIOSPhotoPickerRuntime() bool {
	iosFileDialog.once.Do(func() {
		_, _ = purego.Dlopen("/System/Library/Frameworks/UIKit.framework/UIKit", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		_, _ = purego.Dlopen("/System/Library/Frameworks/PhotosUI.framework/PhotosUI", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		initIOSPlatformFuncs()

		var protocols []*objc.Protocol
		if p := objc.GetProtocol("PHPickerViewControllerDelegate"); p != nil {
			protocols = append(protocols, p)
		}
		if p := objc.GetProtocol("UIAdaptivePresentationControllerDelegate"); p != nil {
			protocols = append(protocols, p)
		}

		// One process-wide completion block for NSItemProvider.loadObjectOfClass:completionHandler:
		// because purego callbacks are finite and iOS presents one modal picker at a time.
		iosFileDialog.loadBlock = objc.NewBlock(func(_ objc.Block, object, errObj objc.ID) {
			pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
			defer pool.Send(sel("drain"))

			var savedPath string
			var loadErr error
			uiImageCls := objc.GetClass("UIImage")
			if errObj != 0 || object == 0 || (uiImageCls != 0 && byte(object.Send(sel("isKindOfClass:"), uiImageCls)) == 0) {
				loadErr = errors.New("window: failed to load selected photo")
			} else {
				data := iosUIImageJPEG(object, 0.88)
				ext := ".jpg"
				if len(data) == 0 {
					data = iosUIImagePNG(object)
					ext = ".png"
				}
				if len(data) == 0 {
					loadErr = errors.New("window: failed to encode selected photo")
				} else if f, err := os.CreateTemp("", "keel-photo-*"+ext); err != nil {
					loadErr = err
				} else {
					name := f.Name()
					_, wErr := f.Write(data)
					cErr := f.Close()
					if wErr != nil || cErr != nil {
						_ = os.Remove(name)
						loadErr = errors.New("window: failed to write selected photo")
					} else {
						savedPath = filepath.Clean(name)
					}
				}
			}

			var done func(FileDialogResult)
			var res FileDialogResult
			finished := false

			iosFileDialog.mu.Lock()
			if savedPath != "" {
				iosFileDialog.curPaths = append(iosFileDialog.curPaths, savedPath)
			} else if loadErr != nil && iosFileDialog.curErr == nil {
				iosFileDialog.curErr = loadErr
			}
			if iosFileDialog.curRemaining > 0 {
				iosFileDialog.curRemaining--
			}
			if iosFileDialog.curRemaining == 0 && iosFileDialog.curDone != nil {
				done = iosFileDialog.curDone
				res.Paths = iosFileDialog.curPaths
				if len(res.Paths) == 0 {
					res.Err = iosFileDialog.curErr
				}
				iosFileDialog.curDone = nil
				iosFileDialog.curPaths = nil
				iosFileDialog.curErr = nil
				finished = true
			}
			iosFileDialog.mu.Unlock()

			if finished {
				go done(res)
				startNextIOSFileDialog()
			}
		})

		cls, err := objc.RegisterClass("KeelIOSPhotoPickerDelegate", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
			{Cmd: sel("presentationControllerDidDismiss:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				finishActiveIOSFileDialog(FileDialogResult{})
			}},
			{Cmd: sel("picker:didFinishPicking:"), Fn: func(_ objc.ID, _ objc.SEL, picker, results objc.ID) {
				if picker != 0 {
					picker.Send(sel("dismissViewControllerAnimated:completion:"), true, objc.ID(0))
				}
				if results == 0 {
					finishActiveIOSFileDialog(FileDialogResult{})
					return
				}
				count := int(results.Send(sel("count")))
				if count == 0 {
					finishActiveIOSFileDialog(FileDialogResult{})
					return
				}
				uiImageCls := objc.GetClass("UIImage")
				if uiImageCls == 0 {
					finishActiveIOSFileDialog(FileDialogResult{Err: errors.New("window: UIImage unavailable")})
					return
				}
				var providers []objc.ID
				for i := 0; i < count; i++ {
					res := results.Send(sel("objectAtIndex:"), uintptr(i))
					if res == 0 {
						continue
					}
					provider := res.Send(sel("itemProvider"))
					if provider == 0 {
						continue
					}
					if byte(provider.Send(sel("canLoadObjectOfClass:"), uiImageCls)) != 0 {
						providers = append(providers, provider)
					}
				}
				if len(providers) == 0 {
					finishActiveIOSFileDialog(FileDialogResult{})
					return
				}
				iosFileDialog.mu.Lock()
				iosFileDialog.curRemaining = len(providers)
				iosFileDialog.curPaths = make([]string, 0, len(providers))
				iosFileDialog.curErr = nil
				iosFileDialog.mu.Unlock()

				for _, provider := range providers {
					provider.Send(sel("loadObjectOfClass:completionHandler:"), uiImageCls, iosFileDialog.loadBlock)
				}
			}},
		})
		if err == nil && cls != 0 {
			iosFileDialog.delegateCls = cls
			iosFileDialog.delegate = objc.ID(cls).Send(sel("new"))
		}
	})
	return iosFileDialog.delegate != 0 && objc.GetClass("PHPickerViewController") != 0
}

func finishActiveIOSFileDialog(res FileDialogResult) {
	iosFileDialog.mu.Lock()
	done := iosFileDialog.curDone
	iosFileDialog.curDone = nil
	iosFileDialog.curRemaining = 0
	iosFileDialog.curPaths = nil
	iosFileDialog.curErr = nil
	iosFileDialog.mu.Unlock()

	if done != nil {
		go done(res)
	}
	startNextIOSFileDialog()
}

func chooseFiles(options FileDialogOptions, done func(FileDialogResult)) {
	if !isImageOnlyFileDialog(options) {
		go done(FileDialogResult{Err: ErrFileDialogUnsupported})
		return
	}
	iosFileDialog.mu.Lock()
	iosFileDialog.pending = append(iosFileDialog.pending, pendingIOSFileDialog{
		options: options,
		done:    done,
	})
	shouldStart := !iosFileDialog.active
	if shouldStart {
		iosFileDialog.active = true
	}
	iosFileDialog.mu.Unlock()

	if shouldStart {
		startNextIOSFileDialog()
	}
}

func startNextIOSFileDialog() {
	iosFileDialog.mu.Lock()
	if len(iosFileDialog.pending) == 0 {
		iosFileDialog.active = false
		iosFileDialog.mu.Unlock()
		return
	}
	req := iosFileDialog.pending[0]
	iosFileDialog.pending = iosFileDialog.pending[1:]
	iosFileDialog.mu.Unlock()

	iosMainAsync(func() {
		pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		if !ensureIOSPhotoPickerRuntime() {
			go req.done(FileDialogResult{Err: ErrFileDialogUnsupported})
			startNextIOSFileDialog()
			return
		}
		presenter := iosTopViewController()
		if presenter == 0 {
			go req.done(FileDialogResult{Err: errors.New("window: no active iOS view controller")})
			startNextIOSFileDialog()
			return
		}

		cfgCls := objc.GetClass("PHPickerConfiguration")
		filterCls := objc.GetClass("PHPickerFilter")
		pickerCls := objc.GetClass("PHPickerViewController")
		if cfgCls == 0 || filterCls == 0 || pickerCls == 0 {
			go req.done(FileDialogResult{Err: ErrFileDialogUnsupported})
			startNextIOSFileDialog()
			return
		}

		config := objc.ID(cfgCls).Send(sel("alloc")).Send(sel("init"))
		if config == 0 {
			go req.done(FileDialogResult{Err: errors.New("window: failed to create PHPickerConfiguration")})
			startNextIOSFileDialog()
			return
		}
		defer config.Send(sel("release"))

		if imgFilter := objc.ID(filterCls).Send(sel("imagesFilter")); imgFilter != 0 {
			config.Send(sel("setFilter:"), imgFilter)
		}
		limit := uintptr(1)
		if req.options.Multiple {
			limit = 0 // unlimited multi-select in PHPickerConfiguration
		}
		config.Send(sel("setSelectionLimit:"), limit)
		config.Send(sel("setPreferredAssetRepresentationMode:"), uintptr(phPickerAssetRepresentationModeCompatible))

		picker := objc.ID(pickerCls).Send(sel("alloc")).Send(sel("initWithConfiguration:"), config)
		if picker == 0 {
			go req.done(FileDialogResult{Err: errors.New("window: failed to create PHPickerViewController")})
			startNextIOSFileDialog()
			return
		}
		defer picker.Send(sel("release"))

		picker.Send(sel("setDelegate:"), iosFileDialog.delegate)
		if pres := picker.Send(sel("presentationController")); pres != 0 {
			pres.Send(sel("setDelegate:"), iosFileDialog.delegate)
		}

		iosFileDialog.mu.Lock()
		iosFileDialog.curDone = req.done
		iosFileDialog.curRemaining = 0
		iosFileDialog.curPaths = nil
		iosFileDialog.curErr = nil
		iosFileDialog.mu.Unlock()

		presenter.Send(sel("presentViewController:animated:completion:"), picker, true, objc.ID(0))
	})
}
