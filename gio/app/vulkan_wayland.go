// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland && !novulkan

package app

import (
	"sync"
	"unsafe"

	"github.com/dyike/keel/gio/gpu"
	"github.com/dyike/keel/gio/internal/vk"
)

type wlSharedVk struct {
	inst    vk.Instance
	physDev vk.PhysicalDevice
	dev     vk.Device
	qFam    int
	queueMu sync.Mutex
	refs    int
	lost    bool
}

var wlSharedVkPool struct {
	mu     sync.Mutex
	active *wlSharedVk
}

func retainWaylandSharedVk() *wlSharedVk {
	wlSharedVkPool.mu.Lock()
	defer wlSharedVkPool.mu.Unlock()
	s := wlSharedVkPool.active
	if s == nil || s.lost {
		return nil
	}
	s.refs++
	return s
}

func markWaylandSharedVkLost(s *wlSharedVk) {
	if s == nil {
		return
	}
	wlSharedVkPool.mu.Lock()
	s.lost = true
	if wlSharedVkPool.active == s {
		wlSharedVkPool.active = nil
	}
	wlSharedVkPool.mu.Unlock()
}

func releaseWaylandSharedVk(s *wlSharedVk) {
	if s == nil {
		return
	}
	wlSharedVkPool.mu.Lock()
	s.refs--
	if s.refs > 0 {
		wlSharedVkPool.mu.Unlock()
		return
	}
	if wlSharedVkPool.active == s {
		wlSharedVkPool.active = nil
	}
	wlSharedVkPool.mu.Unlock()

	vk.DestroyDevice(s.dev)
	vk.DestroyInstance(s.inst)
}

type wlVkContext struct {
	win    *window
	shared *wlSharedVk
	surf   vk.Surface
	ctx    *vkContext
}

func init() {
	newWaylandVulkanContext = func(w *window) (context, error) {
		disp := w.display()
		wlSurf, _, _ := w.surface()

		// Reuse the active shared Vulkan instance and logical device when the
		// cached queue family can present to the new Wayland surface.
		if s := retainWaylandSharedVk(); s != nil {
			surf, err := vk.CreateWaylandSurface(s.inst, unsafe.Pointer(disp), unsafe.Pointer(wlSurf))
			if err == nil {
				supported, suppErr := vk.PhysicalDeviceSurfaceSupported(s.physDev, s.qFam, surf)
				if suppErr == nil && supported {
					ctx, ctxErr := newSharedVulkanContext(s.inst, s.physDev, s.dev, s.qFam, &s.queueMu, func() {
						markWaylandSharedVkLost(s)
					})
					if ctxErr == nil {
						return &wlVkContext{
							win:    w,
							shared: s,
							surf:   surf,
							ctx:    ctx,
						}, nil
					}
					vk.DestroySurface(s.inst, surf)
					releaseWaylandSharedVk(s)
					return nil, ctxErr
				}
				vk.DestroySurface(s.inst, surf)
			}
			releaseWaylandSharedVk(s)
		}

		inst, err := vk.CreateInstance("VK_KHR_surface", "VK_KHR_wayland_surface")
		if err != nil {
			return nil, err
		}
		surf, err := vk.CreateWaylandSurface(inst, unsafe.Pointer(disp), unsafe.Pointer(wlSurf))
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
		s := &wlSharedVk{
			inst:    inst,
			physDev: physDev,
			dev:     dev,
			qFam:    qFam,
			refs:    1,
		}
		ctx, err := newSharedVulkanContext(s.inst, s.physDev, s.dev, s.qFam, &s.queueMu, func() {
			markWaylandSharedVkLost(s)
		})
		if err != nil {
			vk.DestroyDevice(dev)
			vk.DestroySurface(inst, surf)
			vk.DestroyInstance(inst)
			return nil, err
		}
		wlSharedVkPool.mu.Lock()
		if wlSharedVkPool.active == nil {
			wlSharedVkPool.active = s
		}
		wlSharedVkPool.mu.Unlock()
		return &wlVkContext{
			win:    w,
			shared: s,
			surf:   surf,
			ctx:    ctx,
		}, nil
	}
}

func (c *wlVkContext) RenderTarget() (gpu.RenderTarget, error) {
	return c.ctx.RenderTarget()
}

func (c *wlVkContext) API() gpu.API {
	return c.ctx.api()
}

func (c *wlVkContext) Release() {
	c.ctx.release()
	vk.DestroySurface(c.shared.inst, c.surf)
	releaseWaylandSharedVk(c.shared)
	*c = wlVkContext{}
}

func (c *wlVkContext) Present() error {
	return c.ctx.present()
}

func (c *wlVkContext) Lock() error {
	c.shared.queueMu.Lock()
	return nil
}

func (c *wlVkContext) Unlock() {
	c.shared.queueMu.Unlock()
}

func (c *wlVkContext) Refresh() error {
	_, w, h := c.win.surface()
	return c.ctx.refresh(c.surf, w, h)
}
