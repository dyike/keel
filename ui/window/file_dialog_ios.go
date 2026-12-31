//go:build ios

package window

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const phPickerAssetRepresentationModeCompatible = 2

type pendingIOSFileDialog struct {
	options FileDialogOptions
	mode    fileDialogMediaMode
	done    func(FileDialogResult)
}

var iosFileDialog struct {
	mu             sync.Mutex
	once           sync.Once
	delegateCls    objc.Class
	delegate       objc.ID
	loadImageBlock objc.Block
	loadVideoBlock objc.Block
	active         bool
	pending        []pendingIOSFileDialog
	curMode        fileDialogMediaMode
	curDone        func(FileDialogResult)
	curRemaining   int
	curPaths       []string
	curErr         error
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

func recordIOSFileDialogItem(savedPath string, loadErr error) {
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
}

func copyFileToTemp(srcPath, defaultExt string) (string, error) {
	src, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer src.Close()

	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext == "" || len(ext) > 12 {
		ext = defaultExt
	}
	dst, err := os.CreateTemp("", "keel-photo-*"+ext)
	if err != nil {
		return "", err
	}
	name := dst.Name()
	n, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil || n == 0 {
		_ = os.Remove(name)
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		return "", errors.New("window: selected file is empty")
	}
	return filepath.Clean(name), nil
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

		// Two process-wide completion blocks (images + videos) because purego
		// callbacks are finite and iOS presents one modal picker at a time.
		iosFileDialog.loadImageBlock = objc.NewBlock(func(_ objc.Block, object, errObj objc.ID) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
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
			recordIOSFileDialogItem(savedPath, loadErr)
		})

		iosFileDialog.loadVideoBlock = objc.NewBlock(func(_ objc.Block, urlObj, errObj objc.ID) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
			defer pool.Send(sel("drain"))

			var savedPath string
			var loadErr error
			if errObj != 0 || urlObj == 0 {
				loadErr = errors.New("window: failed to load selected video")
			} else if srcPath := iosGoString(urlObj.Send(sel("path"))); srcPath == "" {
				loadErr = errors.New("window: selected video path is empty")
			} else if p, err := copyFileToTemp(srcPath, ".mp4"); err != nil {
				loadErr = err
			} else {
				savedPath = p
			}
			recordIOSFileDialogItem(savedPath, loadErr)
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

				iosFileDialog.mu.Lock()
				mode := iosFileDialog.curMode
				iosFileDialog.mu.Unlock()

				allowImage := mode == fileDialogMediaImages || mode == fileDialogMediaImagesAndVideos
				allowVideo := mode == fileDialogMediaVideos || mode == fileDialogMediaImagesAndVideos
				uiImageCls := objc.GetClass("UIImage")
				movieUTI := nsString("public.movie")

				type loadTask struct {
					provider objc.ID
					isVideo  bool
				}
				var tasks []loadTask
				for i := 0; i < count; i++ {
					res := results.Send(sel("objectAtIndex:"), uintptr(i))
					if res == 0 {
						continue
					}
					provider := res.Send(sel("itemProvider"))
					if provider == 0 {
						continue
					}
					if allowVideo && movieUTI != 0 && byte(provider.Send(sel("hasItemConformingToTypeIdentifier:"), movieUTI)) != 0 {
						tasks = append(tasks, loadTask{provider: provider, isVideo: true})
						continue
					}
					if allowImage && uiImageCls != 0 && byte(provider.Send(sel("canLoadObjectOfClass:"), uiImageCls)) != 0 {
						tasks = append(tasks, loadTask{provider: provider, isVideo: false})
					}
				}
				if len(tasks) == 0 {
					finishActiveIOSFileDialog(FileDialogResult{})
					return
				}
				iosFileDialog.mu.Lock()
				iosFileDialog.curRemaining = len(tasks)
				iosFileDialog.curPaths = make([]string, 0, len(tasks))
				iosFileDialog.curErr = nil
				iosFileDialog.mu.Unlock()

				for _, task := range tasks {
					if task.isVideo {
						task.provider.Send(sel("loadFileRepresentationForTypeIdentifier:completionHandler:"), movieUTI, iosFileDialog.loadVideoBlock)
					} else {
						task.provider.Send(sel("loadObjectOfClass:completionHandler:"), uiImageCls, iosFileDialog.loadImageBlock)
					}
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
	mode := fileDialogMediaKind(options)
	if mode == fileDialogMediaNone {
		go done(FileDialogResult{Err: ErrFileDialogUnsupported})
		return
	}
	iosFileDialog.mu.Lock()
	iosFileDialog.pending = append(iosFileDialog.pending, pendingIOSFileDialog{
		options: options,
		mode:    mode,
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

func iosPHPickerFilter(filterCls objc.Class, mode fileDialogMediaMode) objc.ID {
	switch mode {
	case fileDialogMediaImages:
		return objc.ID(filterCls).Send(sel("imagesFilter"))
	case fileDialogMediaVideos:
		return objc.ID(filterCls).Send(sel("videosFilter"))
	case fileDialogMediaImagesAndVideos:
		imgFilter := objc.ID(filterCls).Send(sel("imagesFilter"))
		vidFilter := objc.ID(filterCls).Send(sel("videosFilter"))
		if imgFilter == 0 {
			return vidFilter
		}
		if vidFilter == 0 {
			return imgFilter
		}
		nsArrCls := objc.GetClass("NSArray")
		if nsArrCls == 0 {
			return imgFilter
		}
		sub := [2]objc.ID{imgFilter, vidFilter}
		arr := objc.ID(nsArrCls).Send(sel("arrayWithObjects:count:"), uintptr(unsafe.Pointer(&sub[0])), uintptr(2))
		runtime.KeepAlive(sub)
		if arr == 0 {
			return imgFilter
		}
		return objc.ID(filterCls).Send(sel("anyFilterMatchingSubfilters:"), arr)
	default:
		return 0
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
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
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

		if f := iosPHPickerFilter(filterCls, req.mode); f != 0 {
			config.Send(sel("setFilter:"), f)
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
		iosFileDialog.curMode = req.mode
		iosFileDialog.curDone = req.done
		iosFileDialog.curRemaining = 0
		iosFileDialog.curPaths = nil
		iosFileDialog.curErr = nil
		iosFileDialog.mu.Unlock()

		presenter.Send(sel("presentViewController:animated:completion:"), picker, true, objc.ID(0))
	})
}
