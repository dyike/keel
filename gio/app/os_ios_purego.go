// SPDX-License-Identifier: Unlicense OR MIT

//go:build ios

package app

import (
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/dyike/keel/gio/io/key"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The UIKit binding of os_ios.go without cgo: os_ios.m's classes
// (_gioAppDelegate, GioViewController, GioView) registered at run time with
// the same names (ui/window/scene_ios.go looks them up by name), plus
// CADisplayLink, clipboard, touches and UIApplicationMain. Keel patch.

type uiEdgeInsets struct {
	_                        structs.HostLayout
	Top, Left, Bottom, Right float64
}

type iosDrawParams struct {
	dpi, sdpi                float64
	width, height            float64
	top, right, bottom, left float64
}

var (
	msgF64F64              func(id, sel uintptr, v float64) float64
	msgPointID             func(id, sel, view uintptr) nsPoint
	msgEdgeInsets          func(id, sel uintptr) uiEdgeInsets
	msgEdgeInsetsID        func(id, sel, arg uintptr) uiEdgeInsets
	msgSetEdgeInsets       func(id, sel uintptr, insets uiEdgeInsets)
	msgConvertRectFromView func(id, sel uintptr, r nsRect, view uintptr) nsRect
)

var iosRT struct {
	applicationMain uintptr
}

var (
	selView                            = sel("view")
	selSetView                         = sel("setView:")
	selSubviews                        = sel("subviews")
	selAddSubview                      = sel("addSubview:")
	selSetLayoutMargins                = sel("setLayoutMargins:")
	selLayoutMargins                   = sel("layoutMargins")
	selSafeAreaInsets                  = sel("safeAreaInsets")
	selRespondsToSelector              = sel("respondsToSelector:")
	selViewSafeAreaInsetsDidChange     = sel("viewSafeAreaInsetsDidChange")
	selSafeAreaLayoutRegionCornerAdapt = sel("safeAreaLayoutRegionWithCornerAdaptation:")
	selEdgeInsetsForLayoutRegion       = sel("edgeInsetsForLayoutRegion:")
	selReservedRegionsOfKind           = sel("reservedRegionsOfKind:")
	selOcclusionRegionKind             = sel("occlusionRegionKind")
	selIsActive                        = sel("isActive")
	selCurrentDevice                   = sel("currentDevice")
	selUserInterfaceIdiom              = sel("userInterfaceIdiom")
	selSetMultipleTouchEnabled         = sel("setMultipleTouchEnabled:")
	selSetPreservesSuperviewLayoutMarg = sel("setPreservesSuperviewLayoutMargins:")
	selSetNeedsLayout                  = sel("setNeedsLayout")
	selUserInfo                        = sel("userInfo")
	selCGRectValue                     = sel("CGRectValue")
	selConvertRectFromView             = sel("convertRect:fromView:")
	selConvertRectFromWindow           = sel("convertRect:fromWindow:")
	selContentScaleFactor              = sel("contentScaleFactor")
	selSetContentScaleFactor           = sel("setContentScaleFactor:")
	selNativeScale                     = sel("nativeScale")
	selWindowScene                     = sel("windowScene")
	selInstancesRespondToSel           = sel("instancesRespondToSelector:")
	selRemoveObserver                  = sel("removeObserver:")
	selRemoveObserverNameObject        = sel("removeObserver:name:object:")
	selIsFirstResponder                = sel("isFirstResponder")
	selEndEditing                      = sel("endEditing:")
	selAllObjects                      = sel("allObjects")
	selCoalescedTouchesForTouch        = sel("coalescedTouchesForTouch:")
	selLocationInView                  = sel("locationInView:")
	selPhase                           = sel("phase")
	selKeyCommandWithInput             = sel("keyCommandWithInput:modifierFlags:action:")
	selInitWithObjectsCount            = sel("initWithObjects:count:")
	selDefaultMetrics                  = sel("defaultMetrics")
	selScaledValueForValue             = sel("scaledValueForValue:")
	selSetString                       = sel("setString:")
	selSetWindow                       = sel("setWindow:")
	selInitWithNibName                 = sel("initWithNibName:bundle:")
	selSetRootViewController           = sel("setRootViewController:")
	selMakeKeyAndVisible               = sel("makeKeyAndVisible")
	selViewDidDisappear                = sel("viewDidDisappear:")
	selViewDidLayoutSubviews           = sel("viewDidLayoutSubviews")
	selDidReceiveMemoryWarning         = sel("didReceiveMemoryWarning")
	selKeyboardWillChange              = sel("keyboardWillChange:")
	selKeyboardWillHide                = sel("keyboardWillHide:")
	selAppDidEnterBackground           = sel("applicationDidEnterBackground:")
	selAppWillEnterForeground          = sel("applicationWillEnterForeground:")
	selOnSceneDidActivate              = sel("onSceneDidActivate:")
	selOnSceneWillDeactivate           = sel("onSceneWillDeactivate:")
	selOnWindowDidBecomeKey            = sel("onWindowDidBecomeKey:")
	selOnWindowDidResignKey            = sel("onWindowDidResignKey:")
	selOnUpArrow                       = sel("onUpArrow")
	selOnDownArrow                     = sel("onDownArrow")
	selOnLeftArrow                     = sel("onLeftArrow")
	selOnRightArrow                    = sel("onRightArrow")
	selOnFrameCallback                 = sel("onFrameCallback:")
	selLayerClass                      = sel("layerClass")
	selDisplayLinkWithTarget           = sel("displayLinkWithTarget:selector:")
	selSetPaused                       = sel("setPaused:")
	selMainRunLoop                     = sel("mainRunLoop")
	selCurrentMode                     = sel("currentMode")
	selAddToRunLoopForMode             = sel("addToRunLoop:forMode:")
	selInvalidate                      = sel("invalidate")
	selMarkedTextRange                 = sel("markedTextRange")
	selHasText                         = sel("hasText")
	selText                            = sel("text")
	selSetText                         = sel("setText:")
	selUnmarkText                      = sel("unmarkText")
	selDeleteBackward                  = sel("deleteBackward")
	selSetDelegate                     = sel("setDelegate:")
	selSetAlpha                        = sel("setAlpha:")
	selRemoveFromSuperview             = sel("removeFromSuperview")
	selSetAccessibilityElementsHidden  = sel("setAccessibilityElementsHidden:")
	selSetAutocorrectionType           = sel("setAutocorrectionType:")
	selSetAutocapitalizationType       = sel("setAutocapitalizationType:")
	selSetSmartQuotesType              = sel("setSmartQuotesType:")
	selSetSmartDashesType              = sel("setSmartDashesType:")
)

const (
	uiTextAutocorrectionTypeNo               = 1
	uiTextAutocapitalizationNone             = 0
	uiTextSmartQuotesTypeNo                  = 1
	uiTextSmartDashesTypeNo                  = 1
	uiViewLayoutRegionAdaptivityAxisVertical = 2
	uiUserInterfaceIdiomPad                  = 1
	ipadWindowControlsMinTopInset            = 34.0
)

var (
	classGioAppDelegate    uintptr
	classGioViewController uintptr
	classGioView           uintptr
	classGioKeyboardView   uintptr

	classUIView                   uintptr
	classUIWindow                 uintptr
	classUIScreen                 uintptr
	classUIDevice                 uintptr
	classUIPasteboard             uintptr
	classUIKeyCommand             uintptr
	classUIFontMetrics            uintptr
	classUIViewLayoutRegion       uintptr
	classUIViewReservedRegionKind uintptr
	classCADisplayLink            uintptr
	classNSRunLoop                uintptr

	// UIKit notification and key constants.
	uiKeyboardWillShowNotification        uintptr
	uiKeyboardDidShowNotification         uintptr
	uiKeyboardWillChangeFrameNotification uintptr
	uiKeyboardDidChangeFrameNotification  uintptr
	uiKeyboardWillHideNotification        uintptr
	uiKeyboardFrameEndUserInfoKey         uintptr
	uiAppDidEnterBackgroundNotification   uintptr
	uiAppWillEnterForegroundNotification  uintptr
	uiSceneDidActivateNotification        uintptr
	uiSceneWillDeactivateNotification     uintptr
	uiWindowDidBecomeKeyNotification      uintptr
	uiWindowDidResignKeyNotification      uintptr
	uiKeyInputUpArrow                     uintptr
	uiKeyInputDownArrow                   uintptr
	uiKeyInputLeftArrow                   uintptr
	uiKeyInputRightArrow                  uintptr

	iosKeyCommands uintptr
)

var iosViews struct {
	sync.Mutex
	m map[uintptr]*window
}

func setIOSView(view uintptr, w *window) {
	iosViews.Lock()
	if iosViews.m == nil {
		iosViews.m = make(map[uintptr]*window)
	}
	iosViews.m[view] = w
	iosViews.Unlock()
}

func deleteIOSView(view uintptr) {
	if view == 0 {
		return
	}
	iosViews.Lock()
	delete(iosViews.m, view)
	iosViews.Unlock()
}

func windowOf(view uintptr) *window {
	if view == 0 {
		return nil
	}
	iosViews.Lock()
	w := iosViews.m[view]
	iosViews.Unlock()
	return w
}

var iosKeyboardKey byte

func iosKeyboardAssocKey() uintptr {
	return uintptr(unsafe.Pointer(&iosKeyboardKey))
}

var iosKeyboardEditors struct {
	sync.Mutex
	m map[uintptr]uintptr
}

func setIOSKeyboardEditor(input, editor uintptr) {
	iosKeyboardEditors.Lock()
	if iosKeyboardEditors.m == nil {
		iosKeyboardEditors.m = make(map[uintptr]uintptr)
	}
	iosKeyboardEditors.m[input] = editor
	iosKeyboardEditors.Unlock()
}

func getIOSKeyboardEditor(input uintptr) uintptr {
	if input == 0 {
		return 0
	}
	iosKeyboardEditors.Lock()
	editor := iosKeyboardEditors.m[input]
	iosKeyboardEditors.Unlock()
	return editor
}

func deleteIOSKeyboardEditor(input uintptr) {
	if input == 0 {
		return
	}
	iosKeyboardEditors.Lock()
	delete(iosKeyboardEditors.m, input)
	iosKeyboardEditors.Unlock()
}

func isViewOrKeyboardFirstResponder(view uintptr) bool {
	if send(view, selIsFirstResponder)&0xff != 0 {
		return true
	}
	if input := associated(view, iosKeyboardAssocKey()); input != 0 {
		return send(input, selIsFirstResponder)&0xff != 0
	}
	return false
}

var iosControllers struct {
	sync.Mutex
	keyboardHeight map[uintptr]float64
}

func controllerKeyboardHeight(ctrl uintptr) float64 {
	iosControllers.Lock()
	h := iosControllers.keyboardHeight[ctrl]
	iosControllers.Unlock()
	return h
}

func setControllerKeyboardHeight(ctrl uintptr, h float64) {
	iosControllers.Lock()
	if iosControllers.keyboardHeight == nil {
		iosControllers.keyboardHeight = make(map[uintptr]float64)
	}
	iosControllers.keyboardHeight[ctrl] = h
	iosControllers.Unlock()
}

func deleteControllerState(ctrl uintptr) {
	iosControllers.Lock()
	delete(iosControllers.keyboardHeight, ctrl)
	iosControllers.Unlock()
}

var appDelegateWindows struct {
	sync.Mutex
	m map[uintptr]uintptr
}

func getAppDelegateWindow(del uintptr) uintptr {
	appDelegateWindows.Lock()
	w := appDelegateWindows.m[del]
	appDelegateWindows.Unlock()
	return w
}

func setAppDelegateWindow(del, win uintptr) {
	if win != 0 {
		retainObject(win)
	}
	appDelegateWindows.Lock()
	if appDelegateWindows.m == nil {
		appDelegateWindows.m = make(map[uintptr]uintptr)
	}
	old := appDelegateWindows.m[del]
	if win == 0 {
		delete(appDelegateWindows.m, del)
	} else {
		appDelegateWindows.m[del] = win
	}
	appDelegateWindows.Unlock()
	releaseObject(old)
}

func loadNSStringConst(lib uintptr, name string) uintptr {
	addr, err := purego.Dlsym(lib, name)
	if err != nil || addr == 0 {
		return 0
	}
	return **(**uintptr)(unsafe.Pointer(&addr))
}

func loadPlatformRuntime() error {
	uikit, err := purego.Dlopen("/System/Library/Frameworks/UIKit.framework/UIKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	iosRT.applicationMain, err = purego.Dlsym(uikit, "UIApplicationMain")
	if err != nil {
		return err
	}

	purego.RegisterFunc(&msgF64F64, rt.msg)
	purego.RegisterFunc(&msgPointID, rt.msg)
	purego.RegisterFunc(&msgSetEdgeInsets, rt.msg)
	purego.RegisterFunc(&msgEdgeInsets, rt.msgStret)
	purego.RegisterFunc(&msgEdgeInsetsID, rt.msgStret)
	purego.RegisterFunc(&msgConvertRectFromView, rt.msgStret)

	for _, c := range []struct {
		addr *uintptr
		name string
	}{
		{&classUIView, "UIView"},
		{&classUIWindow, "UIWindow"},
		{&classUIScreen, "UIScreen"},
		{&classUIDevice, "UIDevice"},
		{&classUIPasteboard, "UIPasteboard"},
		{&classUIKeyCommand, "UIKeyCommand"},
		{&classCADisplayLink, "CADisplayLink"},
		{&classNSRunLoop, "NSRunLoop"},
	} {
		*c.addr = class(c.name)
	}
	classUIFontMetrics = uintptr(objc.GetClass("UIFontMetrics"))
	classUIViewLayoutRegion = uintptr(objc.GetClass("UIViewLayoutRegion"))
	classUIViewReservedRegionKind = uintptr(objc.GetClass("UIViewReservedRegionKind"))

	for _, c := range []struct {
		addr *uintptr
		name string
	}{
		{&uiKeyboardWillShowNotification, "UIKeyboardWillShowNotification"},
		{&uiKeyboardDidShowNotification, "UIKeyboardDidShowNotification"},
		{&uiKeyboardWillChangeFrameNotification, "UIKeyboardWillChangeFrameNotification"},
		{&uiKeyboardDidChangeFrameNotification, "UIKeyboardDidChangeFrameNotification"},
		{&uiKeyboardWillHideNotification, "UIKeyboardWillHideNotification"},
		{&uiKeyboardFrameEndUserInfoKey, "UIKeyboardFrameEndUserInfoKey"},
		{&uiAppDidEnterBackgroundNotification, "UIApplicationDidEnterBackgroundNotification"},
		{&uiAppWillEnterForegroundNotification, "UIApplicationWillEnterForegroundNotification"},
		{&uiSceneDidActivateNotification, "UISceneDidActivateNotification"},
		{&uiSceneWillDeactivateNotification, "UISceneWillDeactivateNotification"},
		{&uiWindowDidBecomeKeyNotification, "UIWindowDidBecomeKeyNotification"},
		{&uiWindowDidResignKeyNotification, "UIWindowDidResignKeyNotification"},
		{&uiKeyInputUpArrow, "UIKeyInputUpArrow"},
		{&uiKeyInputDownArrow, "UIKeyInputDownArrow"},
		{&uiKeyInputLeftArrow, "UIKeyInputLeftArrow"},
		{&uiKeyInputRightArrow, "UIKeyInputRightArrow"},
	} {
		*c.addr = loadNSStringConst(uikit, c.name)
	}

	registerIOSClasses()
	return nil
}

func registerIOSClasses() {
	var err error
	var appDelProtocols []*objc.Protocol
	if p := objc.GetProtocol("UIApplicationDelegate"); p != nil {
		appDelProtocols = append(appDelProtocols, p)
	}
	classGioAppDelegate, err = registerClass("_gioAppDelegate", "UIResponder", appDelProtocols, iosAppDelegateMethods())
	if err == nil {
		classGioViewController, err = registerClass("GioViewController", "UIViewController", nil, iosViewControllerMethods())
	}
	if err == nil {
		var viewProtocols []*objc.Protocol
		if p := objc.GetProtocol("UIKeyInput"); p != nil {
			viewProtocols = append(viewProtocols, p)
		}
		classGioView, err = registerClass("GioView", "UIView", viewProtocols, iosViewMethods())
	}
	if err == nil {
		var kbProtocols []*objc.Protocol
		if p := objc.GetProtocol("UITextViewDelegate"); p != nil {
			kbProtocols = append(kbProtocols, p)
		}
		classGioKeyboardView, err = registerClass("GioKeyboardView", "UITextView", kbProtocols, iosKeyboardViewMethods())
	}
	if err != nil {
		panic(err)
	}
	addClassMethod(classGioView, selOnFrameCallback, func(_ objc.ID, _ objc.SEL, link uintptr) {
		onFrameCallback(link)
	}, "v@:@")
	addClassMethod(classGioView, selLayerClass, func(_ objc.ID, _ objc.SEL) uintptr {
		return gioLayerClass()
	}, "#:@:")
}

func iosAppDelegateMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: objc.SEL(selWindow), Fn: func(self objc.ID, _ objc.SEL) uintptr {
			return getAppDelegateWindow(uintptr(self))
		}},
		{Cmd: objc.SEL(selSetWindow), Fn: func(self objc.ID, _ objc.SEL, win uintptr) {
			setAppDelegateWindow(uintptr(self), win)
		}},
		{Cmd: objc.RegisterName("application:didFinishLaunchingWithOptions:"), Fn: func(self objc.ID, _ objc.SEL, _, _ uintptr) bool {
			bounds := msgRect(send(classUIScreen, selMainScreen), selBounds)
			win := msgInitRect(send(classUIWindow, selAlloc), selInitWithFrame, bounds)
			send(uintptr(self), selSetWindow, win)
			releaseObject(win)
			controller := send(send(classGioViewController, selAlloc), selInitWithNibName, 0, 0)
			send(win, selSetRootViewController, controller)
			releaseObject(controller)
			send(win, selMakeKeyAndVisible)
			return true
		}},
		{Cmd: objc.RegisterName("application:openURL:options:"), Fn: func(_ objc.ID, _ objc.SEL, _, url, _ uintptr) bool {
			if url != 0 {
				onOpenURI(nsstringToString(send(url, selAbsoluteString)))
			}
			return true
		}},
		{Cmd: objc.SEL(selDealloc), Fn: func(self objc.ID, _ objc.SEL) {
			setAppDelegateWindow(uintptr(self), 0)
			sendSuper(uintptr(self), classGioAppDelegate, selDealloc)
		}},
	}
}

func controllerDrawView(ctrl uintptr) uintptr {
	root := send(ctrl, selView)
	if root == 0 {
		return 0
	}
	subs := send(root, selSubviews)
	if subs == 0 || send(subs, selCount) == 0 {
		return 0
	}
	return send(subs, selObjectAtIndex, 0)
}

func iosViewControllerMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: objc.RegisterName("loadView"), Fn: func(self objc.ID, _ objc.SEL) {
			gioRunMain()

			zeroFrame := nsRect{}
			rootView := msgInitRect(send(classUIView, selAlloc), selInitWithFrame, zeroFrame)
			send(uintptr(self), selSetView, rootView)
			defer releaseObject(rootView)
			msgSetEdgeInsets(rootView, selSetLayoutMargins, uiEdgeInsets{})

			drawView := msgInitRect(send(classGioView, selAlloc), selInitWithFrame, zeroFrame)
			send(rootView, selAddSubview, drawView)
			defer releaseObject(drawView)
			send(drawView, selSetMultipleTouchEnabled, 1)
			send(drawView, selSetPreservesSuperviewLayoutMarg, 1)
			msgSetEdgeInsets(drawView, selSetLayoutMargins, uiEdgeInsets{})
			onCreate(drawView, uintptr(self))

			center := send(classNSNotificationCenter, selDefaultCenter)
			if uiKeyboardWillShowNotification != 0 {
				send(center, selAddObserver, uintptr(self), selKeyboardWillChange, uiKeyboardWillShowNotification, 0)
			}
			if uiKeyboardDidShowNotification != 0 {
				send(center, selAddObserver, uintptr(self), selKeyboardWillChange, uiKeyboardDidShowNotification, 0)
			}
			if uiKeyboardWillChangeFrameNotification != 0 {
				send(center, selAddObserver, uintptr(self), selKeyboardWillChange, uiKeyboardWillChangeFrameNotification, 0)
			}
			if uiKeyboardDidChangeFrameNotification != 0 {
				send(center, selAddObserver, uintptr(self), selKeyboardWillChange, uiKeyboardDidChangeFrameNotification, 0)
			}
			if uiKeyboardWillHideNotification != 0 {
				send(center, selAddObserver, uintptr(self), selKeyboardWillHide, uiKeyboardWillHideNotification, 0)
			}
			if uiAppDidEnterBackgroundNotification != 0 {
				send(center, selAddObserver, uintptr(self), selAppDidEnterBackground, uiAppDidEnterBackgroundNotification, 0)
			}
			if uiAppWillEnterForegroundNotification != 0 {
				send(center, selAddObserver, uintptr(self), selAppWillEnterForeground, uiAppWillEnterForegroundNotification, 0)
			}
		}},
		{Cmd: objc.SEL(selAppWillEnterForeground), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			if w := windowOf(controllerDrawView(uintptr(self))); w != nil {
				w.onStart()
			}
		}},
		{Cmd: objc.SEL(selAppDidEnterBackground), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			if w := windowOf(controllerDrawView(uintptr(self))); w != nil {
				w.onStop()
			}
		}},
		{Cmd: objc.SEL(selViewDidDisappear), Fn: func(self objc.ID, _ objc.SEL, animated bool) {
			sendSuper(uintptr(self), classGioViewController, selViewDidDisappear, boolArg(animated))
			if w := windowOf(controllerDrawView(uintptr(self))); w != nil {
				w.onDestroy()
			}
		}},
		{Cmd: objc.SEL(selViewDidLayoutSubviews), Fn: func(self objc.ID, _ objc.SEL) {
			sendSuper(uintptr(self), classGioViewController, selViewDidLayoutSubviews)
			view := controllerDrawView(uintptr(self))
			if view == 0 {
				return
			}
			frame := msgRect(send(uintptr(self), selView), selBounds)
			// Adjust view bounds to make room for the keyboard.
			kb := controllerKeyboardHeight(uintptr(self))
			if kb > frame.Size.Y {
				kb = frame.Size.Y
			}
			if kb > 0 {
				frame.Size.Y -= kb
			}
			msgSetRect(view, selSetFrame, frame)
			if w := windowOf(view); w != nil {
				w.draw(true)
			}
		}},
		{Cmd: objc.SEL(selViewSafeAreaInsetsDidChange), Fn: func(self objc.ID, _ objc.SEL) {
			sendSuper(uintptr(self), classGioViewController, selViewSafeAreaInsetsDidChange)
			if view := controllerDrawView(uintptr(self)); view != 0 {
				if w := windowOf(view); w != nil {
					w.draw(true)
				}
			}
		}},
		{Cmd: objc.SEL(selDidReceiveMemoryWarning), Fn: func(self objc.ID, _ objc.SEL) {
			onLowMemory()
			sendSuper(uintptr(self), classGioViewController, selDidReceiveMemoryWarning)
		}},
		{Cmd: objc.SEL(selKeyboardWillChange), Fn: func(self objc.ID, _ objc.SEL, note uintptr) {
			userInfo := send(note, selUserInfo)
			if userInfo == 0 || uiKeyboardFrameEndUserInfoKey == 0 {
				return
			}
			val := send(userInfo, selObjectForKey, uiKeyboardFrameEndUserInfoKey)
			if val == 0 {
				return
			}
			f := msgRect(val, selCGRectValue)
			rootView := send(uintptr(self), selView)
			height := f.Size.Y
			if rootView != 0 {
				bounds := msgRect(rootView, selBounds)
				if bounds.Size.Y > 0 {
					inWin := f
					if win := send(rootView, selWindow); win != 0 {
						inWin = msgConvertRectFromView(win, selConvertRectFromWindow, f, 0)
					}
					inView := msgConvertRectFromView(rootView, selConvertRectFromView, inWin, 0)
					height = iosKeyboardOverlap(
						bounds.Origin.X, bounds.Origin.Y, bounds.Size.X, bounds.Size.Y,
						inView.Origin.X, inView.Origin.Y, inView.Size.X, inView.Size.Y,
					)
				}
			}
			setControllerKeyboardHeight(uintptr(self), height)
			if rootView != 0 {
				send(rootView, selSetNeedsLayout)
			}
		}},
		{Cmd: objc.SEL(selKeyboardWillHide), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			setControllerKeyboardHeight(uintptr(self), 0)
			send(send(uintptr(self), selView), selSetNeedsLayout)
		}},
		{Cmd: objc.SEL(selDealloc), Fn: func(self objc.ID, _ objc.SEL) {
			send(send(classNSNotificationCenter, selDefaultCenter), selRemoveObserver, uintptr(self))
			deleteControllerState(uintptr(self))
			sendSuper(uintptr(self), classGioViewController, selDealloc)
		}},
	}
}

func registerSceneNotifications(view, newWindow uintptr) {
	center := send(classNSNotificationCenter, selDefaultCenter)
	if oldWin := send(view, selWindow); oldWin != 0 {
		oldScene := send(oldWin, selWindowScene)
		send(center, selRemoveObserverNameObject, view, uiSceneDidActivateNotification, oldScene)
		send(center, selRemoveObserverNameObject, view, uiSceneWillDeactivateNotification, oldScene)
	}
	var newScene uintptr
	if newWindow != 0 {
		newScene = send(newWindow, selWindowScene)
	}
	send(center, selAddObserver, view, selOnSceneDidActivate, uiSceneDidActivateNotification, newScene)
	send(center, selAddObserver, view, selOnSceneWillDeactivate, uiSceneWillDeactivateNotification, newScene)
}

func registerWindowNotifications(view, newWindow uintptr) {
	center := send(classNSNotificationCenter, selDefaultCenter)
	if oldWin := send(view, selWindow); oldWin != 0 {
		send(center, selRemoveObserverNameObject, view, uiWindowDidBecomeKeyNotification, oldWin)
		send(center, selRemoveObserverNameObject, view, uiWindowDidResignKeyNotification, oldWin)
	}
	send(center, selAddObserver, view, selOnWindowDidBecomeKey, uiWindowDidBecomeKeyNotification, newWindow)
	send(center, selAddObserver, view, selOnWindowDidResignKey, uiWindowDidResignKeyNotification, newWindow)
}

func handleTouches(last bool, view, touches, event uintptr) {
	w := windowOf(view)
	if w == nil {
		return
	}
	scale := msgF64(view, selContentScaleFactor)
	allTouches := send(touches, selAllObjects)
	n := send(allTouches, selCount)
	for i := uintptr(0); i < n; i++ {
		touch := send(allTouches, selObjectAtIndex, i)
		phase := int(send(touch, selPhase))
		coalesced := send(event, selCoalescedTouchesForTouch, touch)
		m := send(coalesced, selCount)
		for j := uintptr(0); j < m; j++ {
			ct := send(coalesced, selObjectAtIndex, j)
			loc := msgPointID(ct, selLocationInView, view)
			lastTouch := last && i+1 == n && j+1 == m
			w.onTouch(lastTouch, touch, phase, loc.X*scale, loc.Y*scale, msgF64(ct, selTimestamp))
		}
	}
}

func iosViewMethods() []objc.MethodDef {
	return []objc.MethodDef{
		// ui/window/scene_ios.go inspects view.handle before replaying initial focus.
		{Cmd: objc.RegisterName("handle"), Fn: func(self objc.ID, _ objc.SEL) uintptr {
			if windowOf(uintptr(self)) != nil {
				return uintptr(self)
			}
			return 0
		}},
		{Cmd: objc.RegisterName("willMoveToWindow:"), Fn: func(self objc.ID, _ objc.SEL, newWindow uintptr) {
			if newWindow != 0 {
				if scr := send(newWindow, selScreen); scr != 0 {
					msgSetF64(uintptr(self), selSetContentScaleFactor, msgF64(scr, selNativeScale))
				}
			}
			if uiSceneDidActivateNotification != 0 && send(classUIWindow, selInstancesRespondToSel, selWindowScene)&0xff != 0 {
				registerSceneNotifications(uintptr(self), newWindow)
			} else {
				registerWindowNotifications(uintptr(self), newWindow)
			}
		}},
		{Cmd: objc.SEL(selOnSceneDidActivate), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onFocus(true)
			}
		}},
		{Cmd: objc.SEL(selOnSceneWillDeactivate), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onFocus(false)
			}
		}},
		{Cmd: objc.SEL(selOnWindowDidBecomeKey), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			if isViewOrKeyboardFirstResponder(uintptr(self)) {
				if w := windowOf(uintptr(self)); w != nil {
					w.onFocus(true)
				}
			}
		}},
		{Cmd: objc.SEL(selOnWindowDidResignKey), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			if isViewOrKeyboardFirstResponder(uintptr(self)) {
				if w := windowOf(uintptr(self)); w != nil {
					w.onFocus(false)
				}
			}
		}},
		{Cmd: objc.RegisterName("touchesBegan:withEvent:"), Fn: func(self objc.ID, _ objc.SEL, touches, event uintptr) {
			handleTouches(false, uintptr(self), touches, event)
		}},
		{Cmd: objc.RegisterName("touchesMoved:withEvent:"), Fn: func(self objc.ID, _ objc.SEL, touches, event uintptr) {
			handleTouches(false, uintptr(self), touches, event)
		}},
		{Cmd: objc.RegisterName("touchesEnded:withEvent:"), Fn: func(self objc.ID, _ objc.SEL, touches, event uintptr) {
			handleTouches(true, uintptr(self), touches, event)
		}},
		{Cmd: objc.RegisterName("touchesCancelled:withEvent:"), Fn: func(self objc.ID, _ objc.SEL, touches, event uintptr) {
			handleTouches(true, uintptr(self), touches, event)
		}},
		{Cmd: objc.RegisterName("insertText:"), Fn: func(self objc.ID, _ objc.SEL, text uintptr) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onText(nsstringToString(text))
			}
		}},
		{Cmd: objc.RegisterName("canBecomeFirstResponder"), Fn: func(objc.ID, objc.SEL) bool {
			return true
		}},
		{Cmd: objc.RegisterName("hasText"), Fn: func(objc.ID, objc.SEL) bool {
			return true
		}},
		{Cmd: objc.RegisterName("deleteBackward"), Fn: func(self objc.ID, _ objc.SEL) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onKeyCommand(key.NameDeleteBackward)
			}
		}},
		{Cmd: objc.SEL(selOnUpArrow), Fn: func(self objc.ID, _ objc.SEL) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onKeyCommand(key.NameUpArrow)
			}
		}},
		{Cmd: objc.SEL(selOnDownArrow), Fn: func(self objc.ID, _ objc.SEL) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onKeyCommand(key.NameDownArrow)
			}
		}},
		{Cmd: objc.SEL(selOnLeftArrow), Fn: func(self objc.ID, _ objc.SEL) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onKeyCommand(key.NameLeftArrow)
			}
		}},
		{Cmd: objc.SEL(selOnRightArrow), Fn: func(self objc.ID, _ objc.SEL) {
			if w := windowOf(uintptr(self)); w != nil {
				w.onKeyCommand(key.NameRightArrow)
			}
		}},
		{Cmd: objc.RegisterName("keyCommands"), Fn: func(objc.ID, objc.SEL) uintptr {
			if iosKeyCommands == 0 && uiKeyInputUpArrow != 0 {
				cmds := [4]uintptr{
					send(classUIKeyCommand, selKeyCommandWithInput, uiKeyInputUpArrow, 0, selOnUpArrow),
					send(classUIKeyCommand, selKeyCommandWithInput, uiKeyInputDownArrow, 0, selOnDownArrow),
					send(classUIKeyCommand, selKeyCommandWithInput, uiKeyInputLeftArrow, 0, selOnLeftArrow),
					send(classUIKeyCommand, selKeyCommandWithInput, uiKeyInputRightArrow, 0, selOnRightArrow),
				}
				iosKeyCommands = send(send(classNSArray, selAlloc), selInitWithObjectsCount, uintptr(unsafe.Pointer(&cmds[0])), uintptr(len(cmds)))
				runtime.KeepAlive(cmds)
			}
			return iosKeyCommands
		}},
		{Cmd: objc.SEL(selDealloc), Fn: func(self objc.ID, _ objc.SEL) {
			if input := associated(uintptr(self), iosKeyboardAssocKey()); input != 0 {
				deleteIOSKeyboardEditor(input)
				send(input, selSetDelegate, 0)
			}
			send(send(classNSNotificationCenter, selDefaultCenter), selRemoveObserver, uintptr(self))
			deleteIOSView(uintptr(self))
			sendSuper(uintptr(self), classGioView, selDealloc)
		}},
	}
}

func flushIOSKeyboardCommit(view uintptr) {
	hasMarked := send(view, selMarkedTextRange) != 0
	hasText := send(view, selHasText)&0xff != 0
	if !iosKeyboardShouldFlush(hasMarked, hasText) {
		return
	}
	commit := nsstringToString(send(view, selText))
	empty := stringToNSString("")
	send(view, selSetText, empty)
	releaseObject(empty)
	if commit == "" {
		return
	}
	if w := windowOf(getIOSKeyboardEditor(view)); w != nil {
		w.onText(commit)
	}
}

// iosKeyboardViewMethods backs GioKeyboardView (a hidden UITextView). UIKit
// owns the marked composing text while Gio owns the document, selection, and
// undo stack; only committed text and empty-buffer backspaces cross to Gio.
func iosKeyboardViewMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: objc.RegisterName("textViewDidChange:"), Fn: func(self objc.ID, _ objc.SEL, _ uintptr) {
			flushIOSKeyboardCommit(uintptr(self))
		}},
		{Cmd: objc.SEL(selUnmarkText), Fn: func(self objc.ID, _ objc.SEL) {
			sendSuper(uintptr(self), classGioKeyboardView, selUnmarkText)
			flushIOSKeyboardCommit(uintptr(self))
		}},
		{Cmd: objc.SEL(selDeleteBackward), Fn: func(self objc.ID, _ objc.SEL) {
			hasMarked := send(uintptr(self), selMarkedTextRange) != 0
			hasText := send(uintptr(self), selHasText)&0xff != 0
			if iosKeyboardForwardDelete(hasMarked, hasText) {
				if w := windowOf(getIOSKeyboardEditor(uintptr(self))); w != nil {
					w.onKeyCommand(key.NameDeleteBackward)
				}
				return
			}
			sendSuper(uintptr(self), classGioKeyboardView, selDeleteBackward)
		}},
		{Cmd: objc.SEL(selDealloc), Fn: func(self objc.ID, _ objc.SEL) {
			deleteIOSKeyboardEditor(uintptr(self))
			sendSuper(uintptr(self), classGioKeyboardView, selDealloc)
		}},
	}
}

func isPadWindowed(view uintptr) bool {
	if classUIDevice == 0 {
		return false
	}
	dev := send(classUIDevice, selCurrentDevice)
	if dev == 0 || send(dev, selUserInterfaceIdiom) != uiUserInterfaceIdiomPad {
		return false
	}
	win := send(view, selWindow)
	if win == 0 {
		return false
	}
	scr := send(win, selScreen)
	if scr == 0 {
		return false
	}
	wb := msgRect(win, selBounds).Size
	sb := msgRect(scr, selBounds).Size
	if wb.X <= 0 || wb.Y <= 0 || sb.X <= 0 || sb.Y <= 0 {
		return false
	}
	wMin, wMax := min(wb.X, wb.Y), max(wb.X, wb.Y)
	sMin, sMax := min(sb.X, sb.Y), max(sb.X, sb.Y)
	return wMin < sMin-1 || wMax < sMax-1
}

func effectiveSafeAreaInsets(view uintptr) uiEdgeInsets {
	insets := msgEdgeInsets(view, selSafeAreaInsets)

	// iPadOS 26+: vertical corner adaptation clears window rounded corners and
	// floating windowing controls without shrinking horizontal content width.
	if classUIViewLayoutRegion != 0 && send(view, selRespondsToSelector, selEdgeInsetsForLayoutRegion)&0xff != 0 {
		if region := send(classUIViewLayoutRegion, selSafeAreaLayoutRegionCornerAdapt, uiViewLayoutRegionAdaptivityAxisVertical); region != 0 {
			adapted := msgEdgeInsetsID(view, selEdgeInsetsForLayoutRegion, region)
			if adapted.Top > insets.Top {
				insets.Top = adapted.Top
			}
			if adapted.Bottom > insets.Bottom {
				insets.Bottom = adapted.Bottom
			}
		}
	}

	// iPadOS 27.1+: active occlusion regions report the exact interactive bounds
	// (including margins) of floating window controls such as traffic lights.
	if classUIViewReservedRegionKind != 0 && send(view, selRespondsToSelector, selReservedRegionsOfKind)&0xff != 0 {
		if kind := send(classUIViewReservedRegionKind, selOcclusionRegionKind); kind != 0 {
			if regions := send(view, selReservedRegionsOfKind, kind); regions != 0 {
				n := send(regions, selCount)
				for i := uintptr(0); i < n; i++ {
					reg := send(regions, selObjectAtIndex, i)
					if reg == 0 || send(reg, selIsActive)&0xff == 0 {
						continue
					}
					f := msgRect(reg, selFrame)
					bottom := f.Origin.Y + f.Size.Y
					if f.Size.X > 0 && f.Size.Y > 0 && f.Origin.Y < 48 && bottom <= 96 && bottom > insets.Top {
						insets.Top = bottom
					}
				}
			}
		}
	}

	// Fallback for iPadOS 26.x windowed mode where safeAreaInsets.top is 0 and
	// corner adaptation alone may only account for window corner radius.
	if insets.Top < ipadWindowControlsMinTopInset && isPadWindowed(view) {
		insets.Top = ipadWindowControlsMinTopInset
	}

	return insets
}

func viewDrawParams(view uintptr) iosDrawParams {
	var p iosDrawParams
	withPool(func() {
		layer := send(view, selLayer)
		scale := msgF64(layer, selContentsScale)
		// Use 163 as the standard ppi on iOS.
		p.dpi = 163 * scale
		p.sdpi = p.dpi
		insets := msgEdgeInsets(view, selLayoutMargins)
		if classUIFontMetrics != 0 {
			if metrics := send(classUIFontMetrics, selDefaultMetrics); metrics != 0 {
				p.sdpi = msgF64F64(metrics, selScaledValueForValue, p.sdpi)
			}
			insets = effectiveSafeAreaInsets(view)
		}
		bounds := msgRect(view, selBounds)
		p.width = bounds.Size.X * scale
		p.height = bounds.Size.Y * scale
		p.top = insets.Top * scale
		p.right = insets.Right * scale
		p.bottom = insets.Bottom * scale
		p.left = insets.Left * scale
	})
	return p
}

func showTextInput(view uintptr) {
	withPool(func() {
		input := associated(view, iosKeyboardAssocKey())
		if input == 0 {
			input = msgInitRect(send(classGioKeyboardView, selAlloc), selInitWithFrame, nsRect{Size: nsPoint{X: 1, Y: 1}})
			setIOSKeyboardEditor(input, view)
			send(input, selSetDelegate, input)
			msgSetF64(input, selSetAlpha, 0.01)
			send(input, selSetAccessibilityElementsHidden, 1)
			send(input, selSetAutocorrectionType, uiTextAutocorrectionTypeNo)
			send(input, selSetAutocapitalizationType, uiTextAutocapitalizationNone)
			send(input, selSetSmartQuotesType, uiTextSmartQuotesTypeNo)
			send(input, selSetSmartDashesType, uiTextSmartDashesTypeNo)
			send(view, selAddSubview, input)
			setAssociated(view, iosKeyboardAssocKey(), input, objcAssociationRetainNonatomic)
			releaseObject(input)
		}
		if send(input, selBecomeFirstResponder)&0xff == 0 {
			send(view, selBecomeFirstResponder)
		}
	})
}

func hideTextInput(view uintptr) {
	withPool(func() {
		if input := associated(view, iosKeyboardAssocKey()); input != 0 {
			deleteIOSKeyboardEditor(input)
			send(input, selSetDelegate, 0)
			send(input, selResignFirstResponder)
			send(input, selRemoveFromSuperview)
			setAssociated(view, iosKeyboardAssocKey(), 0, objcAssociationRetainNonatomic)
		}
		if send(view, selIsFirstResponder)&0xff != 0 {
			send(view, selResignFirstResponder)
		}
		send(view, selEndEditing, 1)
		if win := send(view, selWindow); win != 0 {
			send(win, selEndEditing, 1)
		}
	})
}

func readClipboard() string {
	var content string
	withPool(func() {
		pb := send(classUIPasteboard, selGeneralPasteboard)
		content = nsstringToString(send(pb, selString))
	})
	return content
}

func writeClipboard(s string) {
	withPool(func() {
		ns := stringToNSString(s)
		defer releaseObject(ns)
		pb := send(classUIPasteboard, selGeneralPasteboard)
		send(pb, selSetString, ns)
	})
}

func iosApplicationMain(args []string) {
	withPool(func() {
		cArgs := make([][]byte, len(args))
		argv := make([]*byte, len(args))
		for i, arg := range args {
			cArgs[i] = append([]byte(arg), 0)
			argv[i] = &cArgs[i][0]
		}
		var argvPtr uintptr
		if len(argv) > 0 {
			argvPtr = uintptr(unsafe.Pointer(&argv[0]))
		}
		delegateName := stringToNSString("_gioAppDelegate")
		defer releaseObject(delegateName)
		purego.SyscallN(iosRT.applicationMain, uintptr(len(argv)), argvPtr, 0, delegateName)
		runtime.KeepAlive(cArgs)
		runtime.KeepAlive(argv)
	})
}

func createDisplayLink() uintptr {
	var dl uintptr
	withPool(func() {
		dl = retainObject(send(classCADisplayLink, selDisplayLinkWithTarget, classGioView, selOnFrameCallback))
		if dl == 0 {
			return
		}
		send(dl, selSetPaused, 1)
		runLoop := send(classNSRunLoop, selMainRunLoop)
		mode := send(runLoop, selCurrentMode)
		send(dl, selAddToRunLoopForMode, runLoop, mode)
	})
	return dl
}

func startDisplayLink(dl uintptr) {
	withPool(func() { send(dl, selSetPaused, 0) })
}

func stopDisplayLink(dl uintptr) {
	withPool(func() { send(dl, selSetPaused, 1) })
}

func releaseDisplayLink(dl uintptr) {
	withPool(func() {
		send(dl, selInvalidate)
		releaseObject(dl)
	})
}

func setDisplayLinkDisplay(dl uintptr, did uint64) {
	// Nothing to do on iOS.
}

func hideCursor()       {}
func showCursor()       {}
func setCursor(id uint) {}
