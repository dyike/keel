//go:build ios

package window

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
)

var (
	iosHapticOnce   sync.Once
	iosHapticPlayer objc.ID
	iosHapticStyle  atomic.Int32
	iosHapticSels   struct {
		alloc            objc.SEL
		initWithStyle    objc.SEL
		impactOccurred   objc.SEL
		selectionChanged objc.SEL
		newSel           objc.SEL
		release          objc.SEL
		play             objc.SEL
		performOnMain    objc.SEL
	}
)

func initIOSHaptics() {
	iosHapticOnce.Do(func() {
		s := &iosHapticSels
		s.alloc = objc.RegisterName("alloc")
		s.initWithStyle = objc.RegisterName("initWithStyle:")
		s.impactOccurred = objc.RegisterName("impactOccurred")
		s.selectionChanged = objc.RegisterName("selectionChanged")
		s.newSel = objc.RegisterName("new")
		s.release = objc.RegisterName("release")
		s.play = objc.RegisterName("playHaptic")
		s.performOnMain = objc.RegisterName("performSelectorOnMainThread:withObject:waitUntilDone:")

		class, err := objc.RegisterClass("KeelHaptics", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: s.play, Fn: func(_ objc.ID, _ objc.SEL) {
				style := HapticStyle(iosHapticStyle.Load())
				if style == HapticSelection {
					cls := objc.GetClass("UISelectionFeedbackGenerator")
					if cls == 0 {
						return
					}
					gen := objc.ID(cls).Send(s.newSel)
					if gen == 0 {
						return
					}
					gen.Send(s.selectionChanged)
					gen.Send(s.release)
					return
				}
				cls := objc.GetClass("UIImpactFeedbackGenerator")
				if cls == 0 {
					return
				}
				var uiStyle uintptr = 1 // UIImpactFeedbackStyleMedium
				switch style {
				case HapticLight:
					uiStyle = 0 // UIImpactFeedbackStyleLight
				case HapticHeavy:
					uiStyle = 2 // UIImpactFeedbackStyleHeavy
				}
				gen := objc.ID(cls).Send(s.alloc).Send(s.initWithStyle, uiStyle)
				if gen == 0 {
					return
				}
				gen.Send(s.impactOccurred)
				gen.Send(s.release)
			}},
		})
		if err == nil && class != 0 {
			iosHapticPlayer = objc.ID(class).Send(s.newSel)
		}
	})
}

func platformHapticSupported() bool { return true }

func platformTriggerHaptic(style HapticStyle) {
	initIOSHaptics()
	iosHapticStyle.Store(int32(style))
	if iosHapticPlayer != 0 {
		iosHapticPlayer.Send(iosHapticSels.performOnMain, iosHapticSels.play, objc.ID(0), false)
	}
}
