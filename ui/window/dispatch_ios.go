//go:build ios

package window

import (
	"sync"

	"github.com/ebitengine/purego"
)

var (
	iosDispatchOnce sync.Once
	iosDispatchFn   uintptr
	iosMainQueue    uintptr
	iosCallback     uintptr
	iosPendingMu    sync.Mutex
	iosNextToken    uintptr
	iosPending      = map[uintptr]func(){}
)

func iosMainAsync(fn func()) {
	iosDispatchOnce.Do(func() {
		iosDispatchFn, _ = purego.Dlsym(purego.RTLD_DEFAULT, "dispatch_async_f")
		iosMainQueue, _ = purego.Dlsym(purego.RTLD_DEFAULT, "_dispatch_main_q")
		iosCallback = purego.NewCallback(func(token uintptr) {
			iosPendingMu.Lock()
			cb := iosPending[token]
			delete(iosPending, token)
			iosPendingMu.Unlock()
			if cb != nil {
				cb()
			}
		})
	})
	if iosDispatchFn == 0 || iosMainQueue == 0 {
		return
	}
	iosPendingMu.Lock()
	iosNextToken++
	token := iosNextToken
	iosPending[token] = fn
	iosPendingMu.Unlock()
	purego.SyscallN(iosDispatchFn, iosMainQueue, token, iosCallback)
}
