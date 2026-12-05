// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nox11 && !novulkan

package app

import (
	"sync"
	"unsafe"

	"github.com/dyike/keel/gio/gpu"
	"github.com/dyike/keel/gio/internal/vk"
)

type x11SharedVk struct {
	inst    vk.Instance
	physDev vk.PhysicalDevice
	dev     vk.Device
	qFam    int
	queueMu sync.Mutex
	refs    int
	lost    bool
}

var x11SharedVkPool struct {
	mu     sync.Mutex
	active *x11SharedVk
}

func retainX11SharedVk() *x11SharedVk {
	x11SharedVkPool.mu.Lock()
	defer x11SharedVkPool.mu.Unlock()
	s := x11SharedVkPool.active
	if s == nil || s.lost {
		return nil
	}
	s.refs++
	return s
}

func markX11SharedVkLost(s *x11SharedVk) {
	if s == nil {
		return
	}
	x11SharedVkPool.mu.Lock()
	s.lost = true
	if x11SharedVkPool.active == s {
		x11SharedVkPool.active = nil
	}
	x11SharedVkPool.mu.Unlock()
}

func releaseX11SharedVk(s *x11SharedVk) {
	if s == nil {
		return
	}
	x11SharedVkPool.mu.Lock()
	s.refs--
	if s.refs > 0 {
		x11SharedVkPool.mu.Unlock()
		return
	}
	if x11SharedVkPool.active == s {
		x11SharedVkPool.active = nil
	}
	x11SharedVkPool.mu.Unlock()

	vk.DestroyDevice(s.dev)
	vk.DestroyInstance(s.inst)
}

type x11VkContext struct {
	win    *x11Window
	shared *x11SharedVk
	surf   vk.Surface
	ctx    *vkContext
}

func init() {
	newX11VulkanContext = func(w *x11Window) (context, error) {
		disp := w.display()
		window, _, _ := w.window()

		if s := retainX11SharedVk(); s != nil {
			surf, err := vk.CreateXlibSurface(s.inst, unsafe.Pointer(disp), uintptr(window))
			if err == nil {
				supported, suppErr := vk.PhysicalDeviceSurfaceSupported(s.physDev, s.qFam, surf)
				if suppErr == nil && supported {
					ctx, ctxErr := newSharedVulkanContext(s.inst, s.physDev, s.dev, s.qFam, &s.queueMu, func() {
						markX11SharedVkLost(s)
					})
					if ctxErr == nil {
						return &x11VkContext{
							win:    w,
							shared: s,
							surf:   surf,
							ctx:    ctx,
						}, nil
					}
					vk.DestroySurface(s.inst, surf)
					releaseX11SharedVk(s)
					return nil, ctxErr
				}
				vk.DestroySurface(s.inst, surf)
			}
			releaseX11SharedVk(s)
		}

		inst, err := vk.CreateInstance("VK_KHR_surface", "VK_KHR_xlib_surface")
		if err != nil {
			return nil, err
		}
		surf, err := vk.CreateXlibSurface(inst, unsafe.Pointer(disp), uintptr(window))
		if err != nil {
			vk.DestroyInstance(inst)
			return nil, err
		}
		physDev, qFam, err := vk.ChoosePhysicalDevice(inst, surf)
		if err != nil {
			vk.DestroySurface(inst, surf)
			vk.DestroyInstance(inst)
			return nil, err
		}
		dev, err := vk.CreateDeviceAndQueue(physDev, qFam, "VK_KHR_swapchain")
		if err != nil {
			vk.DestroySurface(inst, surf)
			vk.DestroyInstance(inst)
			return nil, err
		}
		s := &x11SharedVk{
			inst:    inst,
			physDev: physDev,
			dev:     dev,
			qFam:    qFam,
			refs:    1,
		}
		ctx, err := newSharedVulkanContext(s.inst, s.physDev, s.dev, s.qFam, &s.queueMu, func() {
			markX11SharedVkLost(s)
		})
		if err != nil {
			vk.DestroyDevice(dev)
			vk.DestroySurface(inst, surf)
			vk.DestroyInstance(inst)
			return nil, err
		}
		x11SharedVkPool.mu.Lock()
		if x11SharedVkPool.active == nil {
			x11SharedVkPool.active = s
		}
		x11SharedVkPool.mu.Unlock()
		return &x11VkContext{
			win:    w,
			shared: s,
			surf:   surf,
			ctx:    ctx,
		}, nil
	}
}

func (c *x11VkContext) RenderTarget() (gpu.RenderTarget, error) {
	return c.ctx.RenderTarget()
}

func (c *x11VkContext) API() gpu.API {
	return c.ctx.api()
}

func (c *x11VkContext) Release() {
	c.ctx.release()
	vk.DestroySurface(c.shared.inst, c.surf)
	releaseX11SharedVk(c.shared)
	*c = x11VkContext{}
}

func (c *x11VkContext) Present() error {
	return c.ctx.present()
}

func (c *x11VkContext) Lock() error {
	c.shared.queueMu.Lock()
	return nil
}

func (c *x11VkContext) Unlock() {
	c.shared.queueMu.Unlock()
}

func (c *x11VkContext) Refresh() error {
	_, w, h := c.win.window()
	return c.ctx.refresh(c.surf, w, h)
}
