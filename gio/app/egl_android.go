// SPDX-License-Identifier: Unlicense OR MIT

//go:build !noopengl

package app

import (
	"time"
	"unsafe"

	"github.com/dyike/keel/gio/internal/egl"
)

type androidIdleState struct {
	idleDebounce
	timer *time.Timer
	gpu   gpuIdler
}

type androidContext struct {
	win     *window
	eglSurf egl.NativeWindowType
	idle    androidIdleState
	*egl.Context
}

func init() {
	newAndroidGLESContext = func(w *window) (context, error) {
		ctx, err := egl.NewContext(0)
		if err != nil {
			return nil, err
		}
		return &androidContext{win: w, Context: ctx}, nil
	}
}

func (c *androidContext) Idle(g gpuIdler) {
	c.idle.gpu = g
	c.idle.trims = true
	if wait, ok := c.idle.presented(time.Now()); ok {
		c.armIdle(wait)
	}
}

func (c *androidContext) armIdle(wait time.Duration) {
	if c.idle.timer == nil {
		c.idle.timer = time.AfterFunc(wait, func() {
			runOnAndroidMain(c.fireIdle)
		})
		return
	}
	c.idle.timer.Reset(wait)
}

func (c *androidContext) fireIdle() {
	if c.Context == nil || c.idle.gpu == nil || c.eglSurf != 0 || !c.win.visible {
		return
	}
	if c.idle.due.IsZero() {
		return
	}
	act, wait := c.idle.next(time.Now())
	switch act {
	case idleRelease:
		if err := c.Context.MakeCurrent(); err == nil {
			c.idle.gpu.Idle()
			c.Context.ReleaseCurrent()
		}
	case idleTrim:
		if err := c.Context.MakeCurrent(); err == nil {
			c.idle.gpu.Trim()
			c.Context.ReleaseCurrent()
		}
	}
	if wait > 0 {
		c.armIdle(wait)
	}
}

func (c *androidContext) stopIdle() {
	if c.idle.timer != nil {
		c.idle.timer.Stop()
	}
	c.idle = androidIdleState{}
}

func (c *androidContext) Release() {
	c.stopIdle()
	if c.Context != nil {
		c.Context.Release()
		c.Context = nil
	}
}

func (c *androidContext) ReleaseSurface() {
	c.stopIdle()
	c.eglSurf = 0
	if c.Context != nil {
		c.Context.ReleaseSurface()
	}
}

func (c *androidContext) Refresh() error {
	c.ReleaseSurface()
	win, _, _ := c.win.nativeWindow()
	if win == nil {
		return errOutOfDate
	}
	if err := c.win.setVisual(c.Context.VisualID()); err != nil {
		return err
	}
	c.eglSurf = egl.NativeWindowType(uintptr(unsafe.Pointer(win)))
	return nil
}

func (c *androidContext) Lock() error {
	c.idle.resume()
	// The Android emulator creates a broken surface if it is not
	// created on the same thread as the context is made current.
	if c.eglSurf != 0 {
		if err := c.Context.CreateSurface(c.eglSurf); err != nil {
			return err
		}
		c.eglSurf = 0
	}
	return c.Context.MakeCurrent()
}

func (c *androidContext) Unlock() {
	c.Context.ReleaseCurrent()
}
