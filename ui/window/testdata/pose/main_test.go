package main

import (
	"testing"

	"github.com/dyike/keel/ui/internal/uitest"
)

func TestWarmupIsSeparateFromMeasuredFrames(t *testing.T) {
	p := newProbe(false)
	p.RetainFrames()
	h := uitest.New(p)
	select {
	case <-p.ready:
		t.Fatal("warmup started phase timing")
	default:
	}
	if p.frames.Load() != 0 || p.renders.Load() != 0 {
		t.Fatal("warmup counted as a measured frame")
	}
	if at, ok := h.Router.WakeupTime(); !ok || !at.IsZero() {
		t.Fatal("warmup did not request the initial frame")
	}
	h.Frame()
	select {
	case <-p.ready:
	default:
		t.Fatal("initial frame did not start phase timing")
	}
	if p.frames.Load() != 1 || p.renders.Load() != 1 {
		t.Fatal("expected one initial layout and render")
	}
}
