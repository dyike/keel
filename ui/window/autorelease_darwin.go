package window

import (
	"runtime"

	"github.com/ebitengine/purego/objc"
)

// withAutoreleasePool keeps the thread-local pool on its creating thread.
// Copy any borrowed data into Go memory before fn returns.
func withAutoreleasePool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	fn()
}
