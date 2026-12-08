// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && !nometal

package app

import (
	"errors"
	"sync"

	"github.com/dyike/keel/gio/gpu"
	"github.com/ebitengine/purego"
)

// The shared Metal window context for macOS and iOS without cgo. Keel patch.

const mtlPixelFormatBGRA8UnormSRGB = 81

var (
	selSetDevice              = sel("setDevice:")
	selSetPixelFormat         = sel("setPixelFormat:")
	selSetAllowsTimeout       = sel("setAllowsNextDrawableTimeout:")
	selNextDrawable           = sel("nextDrawable")
	selTexture                = sel("texture")
	selCommandBuffer          = sel("commandBuffer")
	selCommit                 = sel("commit")
	selWaitUntilScheduled     = sel("waitUntilScheduled")
	selPresent                = sel("present")
	selNewCommandQueue        = sel("newCommandQueue")
	selSetDrawableSize        = sel("setDrawableSize:")
	selSetNeedsDisplayOnBound = sel("setNeedsDisplayOnBoundsChange:")
	selSetPresentsWithTrans   = sel("setPresentsWithTransaction:")
	selSetFramebufferOnly     = sel("setFramebufferOnly:")
)

type mtlSharedDev struct {
	dev   uintptr
	queue uintptr
	refs  int
}

var mtlSharedPool struct {
	mu     sync.Mutex
	active *mtlSharedDev
}

func retainMtlShared() *mtlSharedDev {
	mtlSharedPool.mu.Lock()
	defer mtlSharedPool.mu.Unlock()
	if mtlSharedPool.active == nil {
		return nil
	}
	mtlSharedPool.active.refs++
	return mtlSharedPool.active
}

func releaseMtlShared(s *mtlSharedDev) {
	if s == nil {
		return
	}
	mtlSharedPool.mu.Lock()
	s.refs--
	if s.refs > 0 {
		mtlSharedPool.mu.Unlock()
		return
	}
	if mtlSharedPool.active == s {
		mtlSharedPool.active = nil
	}
	mtlSharedPool.mu.Unlock()

	releaseObject(s.queue)
	releaseObject(s.dev)
}

type mtlContext struct {
	idle     metalIdleState
	shared   *mtlSharedDev
	dev      uintptr
	view     uintptr
	layer    uintptr
	queue    uintptr
	drawable uintptr
	texture  uintptr
}

var createMetalDevice uintptr

func newMtlContext(w *window) (*mtlContext, error) {
	if createMetalDevice == 0 {
		metal, err := purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return nil, err
		}
		if createMetalDevice, err = purego.Dlsym(metal, "MTLCreateSystemDefaultDevice"); err != nil {
			return nil, err
		}
	}
	c := &mtlContext{view: w.contextView()}
	var err error
	withPool(func() {
		if s := retainMtlShared(); s != nil {
			c.shared = s
			c.dev = s.dev
			c.queue = s.queue
		} else {
			// MTLCreateSystemDefaultDevice returns a retained device.
			dev, _, _ := purego.SyscallN(createMetalDevice)
			if dev == 0 {
				err = errors.New("metal: MTLCreateSystemDefaultDevice failed")
				return
			}
			queue := send(dev, selNewCommandQueue)
			if queue == 0 {
				releaseObject(dev)
				err = errors.New("metal: [MTLDevice newCommandQueue] failed")
				return
			}
			s = &mtlSharedDev{dev: dev, queue: queue, refs: 1}
			mtlSharedPool.mu.Lock()
			if mtlSharedPool.active == nil {
				mtlSharedPool.active = s
			}
			mtlSharedPool.mu.Unlock()
			c.shared = s
			c.dev = dev
			c.queue = queue
		}
		c.layer = getMetalLayer(c.view)
		if c.layer == 0 {
			releaseMtlShared(c.shared)
			c.shared = nil
			err = errors.New("metal: CAMetalLayer construction failed")
			return
		}
		send(c.layer, selSetDevice, c.dev)
		// Package gpu assumes an sRGB-encoded framebuffer.
		send(c.layer, selSetPixelFormat, mtlPixelFormatBGRA8UnormSRGB)
		// Never let nextDrawable time out and return nil.
		send(c.layer, selSetAllowsTimeout, 0)
		// Allow GPU backdrop reads (blit/sampling) from the live drawable.
		send(c.layer, selSetFramebufferOnly, 0)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (c *mtlContext) RenderTarget() (gpu.RenderTarget, error) {
	c.resumeIdle()
	if c.drawable != 0 || c.texture != 0 {
		return nil, errors.New("metal:a previous RenderTarget wasn't Presented")
	}
	withPool(func() {
		c.drawable = retainObject(send(c.layer, selNextDrawable))
		if c.drawable != 0 {
			c.texture = retainObject(send(c.drawable, selTexture))
		}
	})
	if c.drawable == 0 {
		return nil, errors.New("metal: [CAMetalLayer nextDrawable] failed")
	}
	if c.texture == 0 {
		return nil, errors.New("metal: CADrawable.texture is nil")
	}
	return gpu.MetalRenderTarget{
		Texture: c.texture,
	}, nil
}

func (c *mtlContext) API() gpu.API {
	return gpu.Metal{
		Device:      c.dev,
		Queue:       c.queue,
		PixelFormat: mtlPixelFormatBGRA8UnormSRGB,
	}
}

func (c *mtlContext) Release() {
	c.stopIdle()
	releaseObject(c.layer)
	releaseObject(c.drawable)
	releaseObject(c.texture)
	releaseMtlShared(c.shared)
	*c = mtlContext{}
}

func (c *mtlContext) Present() error {
	releaseObject(c.texture)
	c.texture = 0
	withPool(func() {
		cmdBuffer := send(c.queue, selCommandBuffer)
		send(cmdBuffer, selCommit)
		send(cmdBuffer, selWaitUntilScheduled)
		send(c.drawable, selPresent)
	})
	releaseObject(c.drawable)
	c.drawable = 0
	return nil
}

func (c *mtlContext) Lock() error {
	return nil
}

func (c *mtlContext) Unlock() {}

func (c *mtlContext) Refresh() error {
	resizeDrawable(c.view, c.layer)
	return nil
}

func (w *window) NewContext() (context, error) {
	return newMtlContext(w)
}
