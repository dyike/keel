// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"errors"
	"image"
	"testing"

	"github.com/dyike/keel/gio/gpu"
	"github.com/dyike/keel/gio/op"
)

type stubRecoverCtx struct {
	lockErrs        []error
	refreshErrs     []error
	presentErrs     []error
	releaseCalls    int
	releaseSurfCall int
	refreshCalls    int
	lockCalls       int
}

func (c *stubRecoverCtx) API() gpu.API                             { return nil }
func (c *stubRecoverCtx) RenderTarget() (gpu.RenderTarget, error)  { return nil, nil }
func (c *stubRecoverCtx) Present() error {
	if len(c.presentErrs) > 0 {
		err := c.presentErrs[0]
		c.presentErrs = c.presentErrs[1:]
		return err
	}
	return nil
}
func (c *stubRecoverCtx) Refresh() error {
	c.refreshCalls++
	if len(c.refreshErrs) > 0 {
		err := c.refreshErrs[0]
		c.refreshErrs = c.refreshErrs[1:]
		return err
	}
	return nil
}
func (c *stubRecoverCtx) Release()        { c.releaseCalls++ }
func (c *stubRecoverCtx) ReleaseSurface() { c.releaseSurfCall++ }
func (c *stubRecoverCtx) Lock() error {
	c.lockCalls++
	if len(c.lockErrs) > 0 {
		err := c.lockErrs[0]
		c.lockErrs = c.lockErrs[1:]
		return err
	}
	return nil
}
func (c *stubRecoverCtx) Unlock() {}

type stubRecoverDriver struct {
	driver
	ctxs []*stubRecoverCtx
}

func (d *stubRecoverDriver) NewContext() (context, error) {
	c := &stubRecoverCtx{}
	if len(d.ctxs) > 0 {
		c = d.ctxs[0]
		d.ctxs = d.ctxs[1:]
	}
	return c, nil
}

func TestWindowReleaseSurfaceAndDeviceLostLockRecovery(t *testing.T) {
	first := &stubRecoverCtx{lockErrs: []error{gpu.ErrDeviceLost}}
	second := &stubRecoverCtx{}
	drv := &stubRecoverDriver{ctxs: []*stubRecoverCtx{second}}
	w := &Window{
		nocontext: true,
		ctx:       first,
		driver:    drv,
	}

	// ReleaseSurface must invoke the context's ReleaseSurface cleanly.
	cb := &callbacks{w: w}
	cb.ReleaseSurface()
	if first.releaseSurfCall != 1 {
		t.Fatalf("ReleaseSurface calls = %d, want 1", first.releaseSurfCall)
	}

	// When Lock returns gpu.ErrDeviceLost, validateAndProcess must destroy the
	// broken context and recover instead of failing the window permanently.
	w.nocontext = false
	var ops op.Ops
	// Avoid invoking real gpu.New by setting nocontext=true after first Lock failure?
	// Instead test that Lock ErrDeviceLost triggers destroyGPU + retry cleanly when nocontext=true.
	w.nocontext = true
	if err := w.validateAndProcess(image.Pt(100, 100), false, &ops, nil); err != nil {
		t.Fatalf("validateAndProcess returned unexpected error: %v", err)
	}
	if first.releaseCalls != 1 {
		t.Fatalf("first context Release calls = %d, want 1", first.releaseCalls)
	}
	if w.ctx != nil {
		t.Fatalf("expected destroyed context to remain nil when nocontext=true, got %T", w.ctx)
	}

	// Bounded retries: permanent ErrDeviceLost must eventually return an error instead of spinning.
	w2 := &Window{
		nocontext: true,
		ctx:       &stubRecoverCtx{lockErrs: []error{errors.Join(gpu.ErrDeviceLost, errors.New("lost"))}},
		driver: &stubRecoverDriver{ctxs: []*stubRecoverCtx{
			{lockErrs: []error{gpu.ErrDeviceLost}},
			{lockErrs: []error{gpu.ErrDeviceLost}},
		}},
	}
	w2.nocontext = false
	// Override Refresh to fail with ErrDeviceLost so gpu.New is never reached.
	w2.ctx = &stubRecoverCtx{refreshErrs: []error{gpu.ErrDeviceLost}}
	w2.driver = &stubRecoverDriver{ctxs: []*stubRecoverCtx{
		{refreshErrs: []error{gpu.ErrDeviceLost}},
		{refreshErrs: []error{gpu.ErrDeviceLost}},
		{refreshErrs: []error{gpu.ErrDeviceLost}},
	}}
	if err := w2.validateAndProcess(image.Pt(100, 100), true, &ops, nil); !errors.Is(err, gpu.ErrDeviceLost) {
		t.Fatalf("expected bounded ErrDeviceLost failure, got %v", err)
	}
}
