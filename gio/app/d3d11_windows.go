// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/dyike/keel/gio/gpu"
	"github.com/dyike/keel/gio/internal/d3d11"
)

type d3d11SharedDev struct {
	dev  *d3d11.Device
	ctx  *d3d11.DeviceContext
	mu   sync.Mutex
	refs int
	lost bool
}

var d3d11SharedPool struct {
	mu     sync.Mutex
	active *d3d11SharedDev
}

func retainD3D11Shared() *d3d11SharedDev {
	d3d11SharedPool.mu.Lock()
	defer d3d11SharedPool.mu.Unlock()
	s := d3d11SharedPool.active
	if s == nil || s.lost {
		return nil
	}
	s.refs++
	return s
}

func markD3D11SharedLost(s *d3d11SharedDev) {
	if s == nil {
		return
	}
	d3d11SharedPool.mu.Lock()
	s.lost = true
	if d3d11SharedPool.active == s {
		d3d11SharedPool.active = nil
	}
	d3d11SharedPool.mu.Unlock()
}

func releaseD3D11Shared(s *d3d11SharedDev) {
	if s == nil {
		return
	}
	d3d11SharedPool.mu.Lock()
	s.refs--
	if s.refs > 0 {
		d3d11SharedPool.mu.Unlock()
		return
	}
	if d3d11SharedPool.active == s {
		d3d11SharedPool.active = nil
	}
	d3d11SharedPool.mu.Unlock()

	if s.ctx != nil {
		d3d11.IUnknownRelease(unsafe.Pointer(s.ctx), s.ctx.Vtbl.Release)
	}
	if s.dev != nil {
		d3d11.IUnknownRelease(unsafe.Pointer(s.dev), s.dev.Vtbl.Release)
	}
	if debugDirectX {
		d3d11.ReportLiveObjects()
	}
}

type d3d11Context struct {
	win    *window
	shared *d3d11SharedDev
	dev    *d3d11.Device
	ctx    *d3d11.DeviceContext

	swchain       *d3d11.IDXGISwapChain
	renderTarget  *d3d11.RenderTargetView
	width, height int
}

const debugDirectX = false

func init() {
	drivers = append(drivers, gpuAPI{
		priority: 1,
		initializer: func(w *window) (context, error) {
			hwnd, _, _ := w.HWND()
			if s := retainD3D11Shared(); s != nil {
				s.mu.Lock()
				swchain, err := d3d11.CreateSwapChain(s.dev, hwnd)
				s.mu.Unlock()
				if err == nil {
					return &d3d11Context{win: w, shared: s, dev: s.dev, ctx: s.ctx, swchain: swchain}, nil
				}
				releaseD3D11Shared(s)
			}
			var flags uint32
			if debugDirectX {
				flags |= d3d11.CREATE_DEVICE_DEBUG
			}
			dev, ctx, _, err := d3d11.CreateDevice(
				d3d11.DRIVER_TYPE_HARDWARE,
				flags,
			)
			if err != nil {
				return nil, fmt.Errorf("NewContext: %v", err)
			}
			swchain, err := d3d11.CreateSwapChain(dev, hwnd)
			if err != nil {
				d3d11.IUnknownRelease(unsafe.Pointer(ctx), ctx.Vtbl.Release)
				d3d11.IUnknownRelease(unsafe.Pointer(dev), dev.Vtbl.Release)
				return nil, err
			}
			s := &d3d11SharedDev{dev: dev, ctx: ctx, refs: 1}
			d3d11SharedPool.mu.Lock()
			if d3d11SharedPool.active == nil {
				d3d11SharedPool.active = s
			}
			d3d11SharedPool.mu.Unlock()
			return &d3d11Context{win: w, shared: s, dev: dev, ctx: ctx, swchain: swchain}, nil
		},
	})
}

func (c *d3d11Context) API() gpu.API {
	return gpu.Direct3D11{Device: unsafe.Pointer(c.dev)}
}

func (c *d3d11Context) RenderTarget() (gpu.RenderTarget, error) {
	return gpu.Direct3D11RenderTarget{
		RenderTarget: unsafe.Pointer(c.renderTarget),
	}, nil
}

func (c *d3d11Context) Present() error {
	err := wrapErr(c.swchain.Present(1, 0))
	if err == gpu.ErrDeviceLost {
		markD3D11SharedLost(c.shared)
	}
	return err
}

func wrapErr(err error) error {
	if err, ok := err.(d3d11.ErrorCode); ok {
		switch err.Code {
		case d3d11.DXGI_STATUS_OCCLUDED:
			// Ignore
			return nil
		case d3d11.DXGI_ERROR_DEVICE_RESET, d3d11.DXGI_ERROR_DEVICE_REMOVED, d3d11.D3DDDIERR_DEVICEREMOVED:
			return gpu.ErrDeviceLost
		}
	}
	return err
}

func (c *d3d11Context) Refresh() error {
	c.shared.mu.Lock()
	defer c.shared.mu.Unlock()
	var width, height int
	_, width, height = c.win.HWND()
	if c.renderTarget != nil && width == c.width && height == c.height {
		return nil
	}
	c.releaseFBO()
	if err := c.swchain.ResizeBuffers(0, 0, 0, d3d11.DXGI_FORMAT_UNKNOWN, 0); err != nil {
		err = wrapErr(err)
		if err == gpu.ErrDeviceLost {
			markD3D11SharedLost(c.shared)
		}
		return err
	}
	c.width = width
	c.height = height

	backBuffer, err := c.swchain.GetBuffer(0, &d3d11.IID_Texture2D)
	if err != nil {
		return err
	}
	texture := (*d3d11.Resource)(unsafe.Pointer(backBuffer))
	renderTarget, err := c.dev.CreateRenderTargetView(texture)
	d3d11.IUnknownRelease(unsafe.Pointer(backBuffer), backBuffer.Vtbl.Release)
	if err != nil {
		return err
	}
	c.renderTarget = renderTarget
	return nil
}

func (c *d3d11Context) Lock() error {
	c.shared.mu.Lock()
	c.ctx.OMSetRenderTargets(c.renderTarget, nil)
	return nil
}

func (c *d3d11Context) Unlock() {
	c.shared.mu.Unlock()
}

func (c *d3d11Context) Release() {
	if c.shared != nil {
		c.shared.mu.Lock()
	}
	c.releaseFBO()
	if c.swchain != nil {
		d3d11.IUnknownRelease(unsafe.Pointer(c.swchain), c.swchain.Vtbl.Release)
	}
	if c.shared != nil {
		c.shared.mu.Unlock()
		releaseD3D11Shared(c.shared)
	}
	*c = d3d11Context{}
}

func (c *d3d11Context) releaseFBO() {
	if c.renderTarget != nil {
		d3d11.IUnknownRelease(unsafe.Pointer(c.renderTarget), c.renderTarget.Vtbl.Release)
		c.renderTarget = nil
	}
}
