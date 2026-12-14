//go:build ios

package window

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
)

// iosAppearanceMode stores the requested native chrome appearance:
// 0 = System (UIUserInterfaceStyleUnspecified)
// 1 = Light  (UIUserInterfaceStyleLight)
// 2 = Dark   (UIUserInterfaceStyleDark)
var iosAppearanceMode atomic.Int32

var (
	iosAppearanceOnce    sync.Once
	iosAppearanceUpdater objc.ID
	iosAppearanceSels    struct {
		sharedApplication             objc.SEL
		connectedScenes               objc.SEL
		allObjects                    objc.SEL
		count                         objc.SEL
		objectAtIndex                 objc.SEL
		respondsToSelector            objc.SEL
		windows                       objc.SEL
		setOverrideUserInterfaceStyle objc.SEL
		rootViewController            objc.SEL
		setNeedsStatusBarUpdate       objc.SEL
		preferredStatusBarStyle       objc.SEL
		updateStatusBar               objc.SEL
		performOnMain                 objc.SEL
		newSel                        objc.SEL
		traitCollection               objc.SEL
		userInterfaceStyle            objc.SEL
	}
)

func initIOSAppearance() {
	iosAppearanceOnce.Do(func() {
		s := &iosAppearanceSels
		s.sharedApplication = objc.RegisterName("sharedApplication")
		s.connectedScenes = objc.RegisterName("connectedScenes")
		s.allObjects = objc.RegisterName("allObjects")
		s.count = objc.RegisterName("count")
		s.objectAtIndex = objc.RegisterName("objectAtIndex:")
		s.respondsToSelector = objc.RegisterName("respondsToSelector:")
		s.windows = objc.RegisterName("windows")
		s.setOverrideUserInterfaceStyle = objc.RegisterName("setOverrideUserInterfaceStyle:")
		s.rootViewController = objc.RegisterName("rootViewController")
		s.setNeedsStatusBarUpdate = objc.RegisterName("setNeedsStatusBarAppearanceUpdate")
		s.preferredStatusBarStyle = objc.RegisterName("preferredStatusBarStyle")
		s.updateStatusBar = objc.RegisterName("updateStatusBar")
		s.performOnMain = objc.RegisterName("performSelectorOnMainThread:withObject:waitUntilDone:")
		s.newSel = objc.RegisterName("new")
		s.traitCollection = objc.RegisterName("traitCollection")
		s.userInterfaceStyle = objc.RegisterName("userInterfaceStyle")

		if controller := objc.GetClass("GioViewController"); controller != 0 {
			_ = controller.AddMethod(s.preferredStatusBarStyle, objc.NewIMP(func(_ objc.ID, _ objc.SEL) uintptr {
				switch iosAppearanceMode.Load() {
				case 2:
					return 1 // UIStatusBarStyleLightContent
				case 1:
					return 3 // UIStatusBarStyleDarkContent
				default:
					return 0 // UIStatusBarStyleDefault
				}
			}), "q@:")
		}

		updater, err := objc.RegisterClass("KeelAppearanceUpdater", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: s.updateStatusBar, Fn: func(_ objc.ID, _ objc.SEL) {
				app := objc.ID(objc.GetClass("UIApplication")).Send(s.sharedApplication)
				if app == 0 {
					return
				}
				scenes := app.Send(s.connectedScenes).Send(s.allObjects)
				for i, count := uintptr(0), uintptr(scenes.Send(s.count)); i < count; i++ {
					scene := scenes.Send(s.objectAtIndex, i)
					if byte(scene.Send(s.respondsToSelector, s.windows)) == 0 {
						continue
					}
					windows := scene.Send(s.windows)
					style := uintptr(iosAppearanceMode.Load())
					for j, n := uintptr(0), uintptr(windows.Send(s.count)); j < n; j++ {
						w := windows.Send(s.objectAtIndex, j)
						if byte(w.Send(s.respondsToSelector, s.setOverrideUserInterfaceStyle)) != 0 {
							w.Send(s.setOverrideUserInterfaceStyle, style)
						}
						if rvc := w.Send(s.rootViewController); rvc != 0 {
							rvc.Send(s.setNeedsStatusBarUpdate)
						}
					}
				}
			}},
		})
		if err == nil && updater != 0 {
			iosAppearanceUpdater = objc.ID(updater).Send(s.newSel)
		}
	})
}

func platformSystemAppearance() Appearance {
	initIOSAppearance()
	s := &iosAppearanceSels
	if cls := objc.GetClass("UITraitCollection"); cls != 0 {
		sel := objc.RegisterName("currentTraitCollection")
		if tc := objc.ID(cls).Send(sel); tc != 0 {
			if uintptr(tc.Send(s.userInterfaceStyle)) == 2 {
				return AppearanceDark
			}
		}
	}
	return AppearanceLight
}

func platformNativeAppearanceSupported() bool { return true }

func platformSetNativeAppearance(value Appearance) {
	initIOSAppearance()
	switch value {
	case AppearanceLight:
		iosAppearanceMode.Store(1)
	case AppearanceDark:
		iosAppearanceMode.Store(2)
	default:
		iosAppearanceMode.Store(0)
	}
	if iosAppearanceUpdater != 0 {
		iosAppearanceUpdater.Send(iosAppearanceSels.performOnMain, iosAppearanceSels.updateStatusBar, objc.ID(0), false)
	}
}
