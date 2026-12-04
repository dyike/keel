// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland && !novulkan

package app

import (
	"errors"
	"os"
	"testing"

	"github.com/dyike/keel/gio/gpu"
	"github.com/dyike/keel/gio/io/system"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/unit"
)

type stubWaylandContext struct {
	name string
}

func (s *stubWaylandContext) API() gpu.API                            { return nil }
func (s *stubWaylandContext) RenderTarget() (gpu.RenderTarget, error) { return nil, nil }
func (s *stubWaylandContext) Present() error                          { return nil }
func (s *stubWaylandContext) Refresh() error                          { return nil }
func (s *stubWaylandContext) Release()                                {}
func (s *stubWaylandContext) Lock() error                             { return nil }
func (s *stubWaylandContext) Unlock()                                 {}

func TestWaylandNewContextPrefersVulkanAndFallsBackToEGL(t *testing.T) {
	var w window

	t.Run("prefers primary", func(t *testing.T) {
		fallbackCalled := false
		c, err := w.newContext(
			func(*window) (context, error) { return &stubWaylandContext{name: "vulkan"}, nil },
			func(*window) (context, error) {
				fallbackCalled = true
				return &stubWaylandContext{name: "egl"}, nil
			},
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fallbackCalled {
			t.Fatal("fallback should not be called when primary succeeds")
		}
		if got := c.(*stubWaylandContext).name; got != "vulkan" {
			t.Fatalf("got backend %q, want vulkan", got)
		}
	})

	t.Run("falls back when primary fails", func(t *testing.T) {
		c, err := w.newContext(
			func(*window) (context, error) { return nil, errors.New("no vulkan") },
			func(*window) (context, error) { return &stubWaylandContext{name: "egl"}, nil },
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := c.(*stubWaylandContext).name; got != "egl" {
			t.Fatalf("got backend %q, want egl", got)
		}
	})

	t.Run("falls back when primary is nil", func(t *testing.T) {
		c, err := w.newContext(
			nil,
			func(*window) (context, error) { return &stubWaylandContext{name: "egl"}, nil },
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := c.(*stubWaylandContext).name; got != "egl" {
			t.Fatalf("got backend %q, want egl", got)
		}
	})

	t.Run("returns primary error when both fail", func(t *testing.T) {
		errPrimary := errors.New("vulkan failed")
		errFallback := errors.New("egl failed")
		_, err := w.newContext(
			func(*window) (context, error) { return nil, errPrimary },
			func(*window) (context, error) { return nil, errFallback },
		)
		if !errors.Is(err, errPrimary) {
			t.Fatalf("got error %v, want %v", err, errPrimary)
		}
	})

	t.Run("errors when no backend registered", func(t *testing.T) {
		if _, err := w.newContext(nil, nil); err == nil {
			t.Fatal("expected error when both backends are nil")
		}
	})
}

func TestWaylandSharedVkPoolDeviceLost(t *testing.T) {
	wlSharedVkPool.mu.Lock()
	prev := wlSharedVkPool.active
	s := &wlSharedVk{refs: 1}
	wlSharedVkPool.active = s
	wlSharedVkPool.mu.Unlock()
	defer func() {
		wlSharedVkPool.mu.Lock()
		wlSharedVkPool.active = prev
		wlSharedVkPool.mu.Unlock()
	}()

	got := retainWaylandSharedVk()
	if got != s || s.refs != 2 {
		t.Fatalf("retain returned %v (refs=%d), want active shared device with refs=2", got, s.refs)
	}
	markWaylandSharedVkLost(s)
	if !s.lost {
		t.Fatal("expected shared device to be marked lost")
	}
	if retainWaylandSharedVk() != nil {
		t.Fatal("lost shared device should not be retained")
	}
}

func TestWaylandSharedVulkanDeviceRealWindows(t *testing.T) {
	if os.Getenv("KEEL_DESKTOP") != "1" || os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("requires a Wayland desktop")
	}

	openAndRender := func(title string) (*Window, *wlSharedVk, chan struct{}, chan struct{}) {
		w := new(Window)
		w.Option(Title(title), Size(unit.Dp(320), unit.Dp(200)))
		ready := make(chan *wlSharedVk, 1)
		closeReq := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			var ops op.Ops
			sent := false
			for {
				switch e := w.Event().(type) {
				case FrameEvent:
					e.Frame(&ops)
					if !sent {
						sent = true
						vkCtx, ok := w.ctx.(*wlVkContext)
						if !ok {
							ready <- nil
						} else {
							ready <- vkCtx.shared
						}
					}
				case DestroyEvent:
					return
				}
			}
		}()
		shared := <-ready
		if shared == nil {
			w.Perform(system.ActionClose)
			<-done
			t.Skip("Wayland window did not select Vulkan backend")
		}
		go func() {
			<-closeReq
			w.Perform(system.ActionClose)
		}()
		return w, shared, closeReq, done
	}

	w1, s1, close1, done1 := openAndRender("Keel Shared VK 1")
	w2, s2, close2, done2 := openAndRender("Keel Shared VK 2")
	defer func() {
		select {
		case <-done1:
		default:
			close(close1)
			<-done1
		}
		select {
		case <-done2:
		default:
			close(close2)
			<-done2
		}
	}()

	if s1 != s2 || s1.dev != s2.dev || s1.inst != s2.inst {
		t.Fatalf("expected two Wayland windows to share Vulkan instance/device, got %p vs %p", s1, s2)
	}
	_ = w1

	// Close first window and verify the second window keeps rendering cleanly.
	close(close1)
	<-done1
	w2.Invalidate()

	close(close2)
	<-done2

	wlSharedVkPool.mu.Lock()
	active := wlSharedVkPool.active
	wlSharedVkPool.mu.Unlock()
	if active != nil {
		t.Fatalf("expected shared Vulkan pool to release after all windows closed, still active: %p (refs=%d)", active, active.refs)
	}
}
