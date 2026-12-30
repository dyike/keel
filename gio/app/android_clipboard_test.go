// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func TestAndroidMainQueueFIFOAndCoalescing(t *testing.T) {
	var wakes atomic.Int32
	var q androidMainQueue[int]
	q.wake = func() {
		wakes.Add(1)
	}

	q.enqueue(nil)
	if got := wakes.Load(); got != 0 {
		t.Fatalf("enqueue(nil) triggered %d wakeups, want 0", got)
	}

	var order []string
	q.enqueue(func(env int) {
		order = append(order, "write-1")
	})
	q.enqueue(func(env int) {
		order = append(order, "read-1")
		// Re-entrant enqueue must not run inline in the same drain pass and
		// must schedule a follow-up wakeup for the next Looper turn.
		q.enqueue(func(env int) {
			order = append(order, "reentrant")
		})
	})
	q.enqueue(func(env int) {
		order = append(order, "write-2")
	})

	if got := wakes.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced wakeup for 3 queued tasks, got %d", got)
	}

	var frames int
	q.drain(func(f func(int)) {
		frames++
		f(frames)
	})

	wantFirst := []string{"write-1", "read-1", "write-2"}
	if !slices.Equal(order, wantFirst) {
		t.Fatalf("first drain order = %v, want %v", order, wantFirst)
	}
	if got := wakes.Load(); got != 2 {
		t.Fatalf("re-entrant enqueue should trigger follow-up wakeup: got %d, want 2", got)
	}

	q.drain(func(f func(int)) {
		frames++
		f(frames)
	})
	wantAll := []string{"write-1", "read-1", "write-2", "reentrant"}
	if !slices.Equal(order, wantAll) {
		t.Fatalf("second drain order = %v, want %v", order, wantAll)
	}
}

func TestAndroidMainQueueConcurrentRace(t *testing.T) {
	const workers = 4
	const perWorker = 50
	const total = workers * perWorker

	wakeCh := make(chan struct{}, 1)
	var q androidMainQueue[struct{}]
	q.wake = func() {
		select {
		case wakeCh <- struct{}{}:
		default:
		}
	}

	var ran atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ran.Load() < total {
			<-wakeCh
			q.drain(func(f func(struct{})) {
				f(struct{}{})
			})
		}
	}()

	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for range perWorker {
				q.enqueue(func(struct{}) {
					ran.Add(1)
				})
			}
		}()
	}
	wg.Wait()
	<-done
	if got := ran.Load(); got != total {
		t.Fatalf("ran %d tasks, want %d", got, total)
	}
}

type fakeJNIEnv struct {
	t         *testing.T
	globalCtx uintptr
	nextLocal uintptr
	liveLocal map[uintptr]string
	strings   map[uintptr]string
}

func newFakeJNIEnv(t *testing.T) *fakeJNIEnv {
	t.Helper()
	return &fakeJNIEnv{
		t:         t,
		globalCtx: 0x1000,
		nextLocal: 1,
		liveLocal: make(map[uintptr]string),
		strings:   make(map[uintptr]string),
	}
}

func (f *fakeJNIEnv) allocLocal(kind string) uintptr {
	id := f.nextLocal
	f.nextLocal++
	f.liveLocal[id] = kind
	return id
}

func (f *fakeJNIEnv) deleteLocal(obj uintptr) {
	f.t.Helper()
	if obj == 0 {
		f.t.Fatal("DeleteLocalRef called with null reference")
	}
	if obj == f.globalCtx {
		f.t.Fatal("DeleteLocalRef called on global appCtx reference")
	}
	if _, ok := f.liveLocal[obj]; !ok {
		f.t.Fatalf("DeleteLocalRef called on unknown or already-deleted ref %#x", obj)
	}
	delete(f.liveLocal, obj)
}

func (f *fakeJNIEnv) assertNoLeaks() {
	f.t.Helper()
	if len(f.liveLocal) != 0 {
		f.t.Fatalf("leaked JNI local refs: %v", f.liveLocal)
	}
}

func TestAndroidClipboardLocalRefsWriteAndRead(t *testing.T) {
	t.Run("write with view context releases ctx and jstring", func(t *testing.T) {
		env := newFakeJNIEnv(t)
		var gotCtx uintptr
		var gotText string
		ops := androidClipboardJNI[uintptr]{
			hasView: func() bool { return true },
			getContext: func() (uintptr, error) {
				return env.allocLocal("viewCtx"), nil
			},
			appContext: func() uintptr { return env.globalCtx },
			isZero:     func(o uintptr) bool { return o == 0 },
			newString: func(s string) (uintptr, error) {
				id := env.allocLocal("jstr")
				env.strings[id] = s
				return id, nil
			},
			write: func(ctx, str uintptr) error {
				gotCtx = ctx
				gotText = env.strings[str]
				return nil
			},
			deleteRef: env.deleteLocal,
		}
		if err := androidWriteClipboard(ops, "hello 剪贴板"); err != nil {
			t.Fatalf("androidWriteClipboard error: %v", err)
		}
		if gotCtx == env.globalCtx || gotCtx == 0 {
			t.Fatalf("expected foreground view context, got %#x", gotCtx)
		}
		if gotText != "hello 剪贴板" {
			t.Fatalf("wrote %q, want %q", gotText, "hello 剪贴板")
		}
		env.assertNoLeaks()
	})

	t.Run("write falls back to global appCtx without deleting it", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			hasView bool
			ctxErr  error
		}{
			{"detached view", false, nil},
			{"getContext error", true, errors.New("view detached")},
			{"getContext null", true, nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				env := newFakeJNIEnv(t)
				var gotCtx uintptr
				ops := androidClipboardJNI[uintptr]{
					hasView:    func() bool { return tc.hasView },
					getContext: func() (uintptr, error) { return 0, tc.ctxErr },
					appContext: func() uintptr { return env.globalCtx },
					isZero:     func(o uintptr) bool { return o == 0 },
					newString: func(s string) (uintptr, error) {
						id := env.allocLocal("jstr")
						env.strings[id] = s
						return id, nil
					},
					write: func(ctx, str uintptr) error {
						gotCtx = ctx
						return nil
					},
					deleteRef: env.deleteLocal,
				}
				if err := androidWriteClipboard(ops, "fallback"); err != nil {
					t.Fatalf("androidWriteClipboard error: %v", err)
				}
				if gotCtx != env.globalCtx {
					t.Fatalf("ctx = %#x, want global appCtx %#x", gotCtx, env.globalCtx)
				}
				env.assertNoLeaks()
			})
		}
	})

	t.Run("write cleans up local ctx when newString fails", func(t *testing.T) {
		env := newFakeJNIEnv(t)
		writeCalled := false
		ops := androidClipboardJNI[uintptr]{
			hasView:    func() bool { return true },
			getContext: func() (uintptr, error) { return env.allocLocal("viewCtx"), nil },
			appContext: func() uintptr { return env.globalCtx },
			isZero:     func(o uintptr) bool { return o == 0 },
			newString:  func(string) (uintptr, error) { return 0, errors.New("OOM") },
			write: func(uintptr, uintptr) error {
				writeCalled = true
				return nil
			},
			deleteRef: env.deleteLocal,
		}
		if err := androidWriteClipboard(ops, "boom"); err == nil {
			t.Fatal("expected error from newString failure")
		}
		if writeCalled {
			t.Fatal("write must not run when newString failed")
		}
		env.assertNoLeaks()
	})

	t.Run("read with view context releases ctx and returned jstring", func(t *testing.T) {
		env := newFakeJNIEnv(t)
		ops := androidClipboardJNI[uintptr]{
			hasView:    func() bool { return true },
			getContext: func() (uintptr, error) { return env.allocLocal("viewCtx"), nil },
			appContext: func() uintptr { return env.globalCtx },
			isZero:     func(o uintptr) bool { return o == 0 },
			goString:   func(o uintptr) string { return env.strings[o] },
			read: func(ctx uintptr) (uintptr, error) {
				if ctx == env.globalCtx {
					t.Fatal("expected local view context, got appCtx")
				}
				id := env.allocLocal("readStr")
				env.strings[id] = "copied text"
				return id, nil
			},
			deleteRef: env.deleteLocal,
		}
		got, ok := androidReadClipboard(ops)
		if !ok || got != "copied text" {
			t.Fatalf("androidReadClipboard = (%q, %v), want (%q, true)", got, ok, "copied text")
		}
		env.assertNoLeaks()
	})

	t.Run("read null clipboard returns empty string without leaking ctx", func(t *testing.T) {
		env := newFakeJNIEnv(t)
		ops := androidClipboardJNI[uintptr]{
			hasView:    func() bool { return true },
			getContext: func() (uintptr, error) { return env.allocLocal("viewCtx"), nil },
			appContext: func() uintptr { return env.globalCtx },
			isZero:     func(o uintptr) bool { return o == 0 },
			goString:   func(o uintptr) string { t.Fatal("goString should not run on null jstring"); return "" },
			read:       func(uintptr) (uintptr, error) { return 0, nil },
			deleteRef:  env.deleteLocal,
		}
		got, ok := androidReadClipboard(ops)
		if !ok || got != "" {
			t.Fatalf("androidReadClipboard = (%q, %v), want (\"\", true)", got, ok)
		}
		env.assertNoLeaks()
	})

	t.Run("read error suppresses event and releases local ctx", func(t *testing.T) {
		env := newFakeJNIEnv(t)
		ops := androidClipboardJNI[uintptr]{
			hasView:    func() bool { return true },
			getContext: func() (uintptr, error) { return env.allocLocal("viewCtx"), nil },
			appContext: func() uintptr { return env.globalCtx },
			isZero:     func(o uintptr) bool { return o == 0 },
			read:       func(uintptr) (uintptr, error) { return 0, errors.New("SecurityException") },
			deleteRef:  env.deleteLocal,
		}
		got, ok := androidReadClipboard(ops)
		if ok || got != "" {
			t.Fatalf("androidReadClipboard = (%q, %v), want (\"\", false)", got, ok)
		}
		env.assertNoLeaks()
	})

	t.Run("read fallback to global appCtx keeps appCtx alive", func(t *testing.T) {
		env := newFakeJNIEnv(t)
		ops := androidClipboardJNI[uintptr]{
			hasView:    func() bool { return false },
			appContext: func() uintptr { return env.globalCtx },
			isZero:     func(o uintptr) bool { return o == 0 },
			goString:   func(o uintptr) string { return env.strings[o] },
			read: func(ctx uintptr) (uintptr, error) {
				if ctx != env.globalCtx {
					t.Fatalf("ctx = %#x, want global appCtx %#x", ctx, env.globalCtx)
				}
				id := env.allocLocal("readStr")
				env.strings[id] = "app fallback"
				return id, nil
			},
			deleteRef: env.deleteLocal,
		}
		got, ok := androidReadClipboard(ops)
		if !ok || got != "app fallback" {
			t.Fatalf("androidReadClipboard = (%q, %v), want (%q, true)", got, ok, "app fallback")
		}
		env.assertNoLeaks()
	})
}
