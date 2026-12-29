//go:build ios

package window

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"sync"
	"time"
	_ "time/tzdata"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	uiUserInterfaceIdiomPad    = 1
	uiImageSymbolWeightRegular = 4
)

var (
	iosPlatformOnce     sync.Once
	iosUIImagePNGFn     func(img uintptr) uintptr
	iosUIImageJPEGFn    func(img uintptr, quality float64) uintptr
	iosMsgConfigPtWtFn  func(cls, s uintptr, pointSize float64, weight int64) uintptr
	iosMsgScaleF64Fn    func(id, s uintptr) float64
)

func initIOSPlatformFuncs() {
	iosPlatformOnce.Do(func() {
		uikit, err := purego.Dlopen("/System/Library/Frameworks/UIKit.framework/UIKit", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err == nil && uikit != 0 {
			if p, err := purego.Dlsym(uikit, "UIImagePNGRepresentation"); err == nil && p != 0 {
				purego.RegisterFunc(&iosUIImagePNGFn, p)
			}
			if p, err := purego.Dlsym(uikit, "UIImageJPEGRepresentation"); err == nil && p != 0 {
				purego.RegisterFunc(&iosUIImageJPEGFn, p)
			}
		}
		if msgSend := symbol("objc_msgSend"); msgSend != 0 {
			purego.RegisterFunc(&iosMsgConfigPtWtFn, msgSend)
			purego.RegisterFunc(&iosMsgScaleF64Fn, msgSend)
		}
	})
}

func iosGoString(nsStr objc.ID) string {
	if nsStr == 0 {
		return ""
	}
	cstr := uintptr(nsStr.Send(sel("UTF8String")))
	if cstr == 0 {
		return ""
	}
	var buf []byte
	for i := uintptr(0); ; i++ {
		b := *(*byte)(unsafe.Pointer(cstr + i))
		if b == 0 {
			break
		}
		buf = append(buf, b)
	}
	return string(buf)
}

func iosNSDataBytes(data objc.ID) []byte {
	if data == 0 {
		return nil
	}
	n := int(data.Send(sel("length")))
	if n <= 0 {
		return nil
	}
	ptr := uintptr(data.Send(sel("bytes")))
	if ptr == 0 {
		return nil
	}
	src := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n)
	out := make([]byte, n)
	copy(out, src)
	return out
}

func iosUIImagePNG(img objc.ID) []byte {
	initIOSPlatformFuncs()
	if img == 0 || iosUIImagePNGFn == nil {
		return nil
	}
	return iosNSDataBytes(objc.ID(iosUIImagePNGFn(uintptr(img))))
}

func iosUIImageJPEG(img objc.ID, quality float64) []byte {
	initIOSPlatformFuncs()
	if img == 0 || iosUIImageJPEGFn == nil {
		return nil
	}
	return iosNSDataBytes(objc.ID(iosUIImageJPEGFn(uintptr(img), quality)))
}

func platformIsTablet() bool {
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	cls := objc.GetClass("UIDevice")
	if cls == 0 {
		return false
	}
	dev := objc.ID(cls).Send(sel("currentDevice"))
	if dev == 0 {
		return false
	}
	return int64(dev.Send(sel("userInterfaceIdiom"))) == uiUserInterfaceIdiomPad
}

func platformSyncLocalTimezone() {
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	cls := objc.GetClass("NSTimeZone")
	if cls == 0 {
		return
	}
	tz := objc.ID(cls).Send(sel("localTimeZone"))
	if tz == 0 {
		return
	}
	name := iosGoString(tz.Send(sel("name")))
	offset := int(int64(tz.Send(sel("secondsFromGMT"))))
	loc, err := time.LoadLocation(name)
	if name == "" || err != nil {
		loc = time.FixedZone(name, offset)
	}
	time.Local = loc
}

func platformSystemSymbol(name string, pixels int) (image.Image, bool) {
	initIOSPlatformFuncs()
	if iosMsgConfigPtWtFn == nil || iosUIImagePNGFn == nil {
		return nil, false
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))

	cfgCls := objc.GetClass("UIImageSymbolConfiguration")
	imgCls := objc.GetClass("UIImage")
	if cfgCls == 0 || imgCls == 0 {
		return nil, false
	}

	scale := float64(2)
	if scrCls := objc.GetClass("UIScreen"); scrCls != 0 && iosMsgScaleF64Fn != nil {
		if scr := objc.ID(scrCls).Send(sel("mainScreen")); scr != 0 {
			if s := iosMsgScaleF64Fn(uintptr(scr), uintptr(sel("scale"))); s >= 1 {
				scale = s
			}
		}
	}
	ptSize := float64(pixels) / scale
	if ptSize < 8 {
		ptSize = 8
	}

	cfg := objc.ID(iosMsgConfigPtWtFn(uintptr(cfgCls), uintptr(sel("configurationWithPointSize:weight:")), ptSize, uiImageSymbolWeightRegular))
	if cfg == 0 {
		return nil, false
	}
	sym := objc.ID(imgCls).Send(sel("systemImageNamed:withConfiguration:"), nsString(name), cfg)
	if sym == 0 {
		return nil, false
	}
	raw := iosUIImagePNG(sym)
	if len(raw) == 0 {
		return nil, false
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, false
	}
	// Center inside a square canvas so aspect ratios stay uniform in icon slots.
	side := max(w, h)
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	offX, offY := (side-w)/2, (side-h)/2
	draw.Draw(dst, image.Rect(offX, offY, offX+w, offY+h), src, b.Min, draw.Src)
	return dst, true
}
