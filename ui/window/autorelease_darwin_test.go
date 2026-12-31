package window

import (
	"runtime"
	"sync"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestAutoreleasePoolConcurrent(t *testing.T) {
	thread := objc.ID(objc.GetClass("NSThread"))
	current := objc.RegisterName("currentThread")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				withAutoreleasePool(func() {
					before := thread.Send(current)
					runtime.Gosched()
					if after := thread.Send(current); before == 0 || before != after {
						t.Errorf("NSThread changed from %x to %x", before, after)
					}
				})
			}
		})
	}
	wg.Wait()
}

func TestAutoreleasePoolDrain(t *testing.T) {
	s := objc.RegisterName
	// An outer pool models a caller that already pinned its thread. The weak
	// slot must clear before that outer pool drains, even during unwinding.
	withAutoreleasePool(func() {
		weak := objc.ID(objc.GetClass("NSPointerArray")).Send(s("weakObjectsPointerArray"))
		for i, unwind := range []bool{false, true} {
			func() {
				defer func() {
					if got := recover(); unwind && got != "probe" || !unwind && got != nil {
						t.Fatalf("unwind=%t: recovered %v", unwind, got)
					}
				}()
				withAutoreleasePool(func() {
					obj := objc.ID(objc.GetClass("NSObject")).Send(s("new")).Send(s("autorelease"))
					weak.Send(s("addPointer:"), obj)
					if obj == 0 || weak.Send(s("pointerAtIndex:"), uintptr(i)) != obj {
						t.Fatal("failed to store weak probe")
					}
					if !unwind {
						return
					}
					panic("probe")
				})
			}()
			if weak.Send(s("pointerAtIndex:"), uintptr(i)) != 0 {
				t.Fatalf("unwind=%t: object survived inner pool", unwind)
			}
		}
	})
}
