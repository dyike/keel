package video

import (
	"bytes"
	"image"
	"image/color"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/ui/core"
)

func TestLayerClock(t *testing.T) {
	m := Movie{Width: 64, Height: 64, FPS: 30, Frames: 90}
	var order []int
	scene := func(g core.C, f Frame) {
		if g.Now.UnixNano() != int64(f.Time) {
			t.Errorf("clock %v, frame %v", g.Now, f)
		}
		order = append(order, f.Index)
	}
	stack := []Layer{{Scene: scene}, {Start: 1, Frames: 3, Scene: scene}, {Scene: scene, Opacity: func(Frame) float32 { return 0 }}}
	draw, err := m.Compose(stack...)
	if err != nil {
		t.Fatal(err)
	}
	stack[1].Scene = nil
	for _, i := range []int{0, 3, 4, 1} {
		draw(core.C{}, m.sample(i))
	}
	if !slices.Equal(order, []int{0, 3, 2, 4, 1, 0}) {
		t.Fatal(order)
	}
	for _, l := range []Layer{{}, {Start: -1, Scene: scene}, {Start: 90, Scene: scene}, {Start: 1, Frames: 90, Scene: scene}} {
		if _, err := m.Compose(l); err == nil {
			t.Fatalf("accepted %+v", l)
		}
	}
}

func TestEffectsSampling(t *testing.T) {
	f := Frame{Time: time.Second}
	if f.Progress(0, 2*time.Second) != .5 || f.Progress(time.Second, time.Second) != 1 || f.Progress(2*time.Second, 3*time.Second) != 0 {
		t.Fatal("progress")
	}
	p := Path(func(u float64) f32.Point { return f32.Pt(float32(max(0, u-.5)*10), 1) }).ByLength(16)
	if p(-1).X != 0 || p(.5).X != 2.5 || p(2).X != 5 {
		t.Fatal("arc length")
	}
	var times []time.Duration
	f.Trail(2*time.Second, 5, func(at time.Duration, age float64) { times = append(times, at) })
	if !slices.Equal(times, []time.Duration{0, time.Second / 2, time.Second}) {
		t.Fatal(times)
	}
	camera := Perspective{Center: f32.Pt(40, 20), FocalLength: 100, Near: 1}
	if _, k := camera.Project(0, 0, 1); k != 0 {
		t.Fatal("near plane")
	}
	if pos, k := camera.Project(3, 4, 50); k != 2 || pos != f32.Pt(46, 28) {
		t.Fatal(pos, k)
	}
}

func TestParticleClock(t *testing.T) {
	ps := NewParticles(1, 42, func(int, *rand.Rand) Particle {
		return Particle{Start: time.Second, Lifetime: 2 * time.Second, Velocity: f32.Pt(2, 0), Acceleration: f32.Pt(0, 10)}
	})
	var got []f32.Point
	for _, s := range []int{2, 0, 3, 1, 2} {
		ps.Sample(time.Duration(s)*time.Second, func(_ int, pos f32.Point, age float64) { got = append(got, pos) })
	}
	if !slices.Equal(got, []f32.Point{{X: 2, Y: 5}, {}, {X: 2, Y: 5}}) {
		t.Fatal(got)
	}
}

func TestEffectsSeek(t *testing.T) {
	requireGPU(t)
	m := Movie{Width: 96, Height: 64, FPS: 30, Frames: 8}
	glow := NewGlow(color.NRGBA{R: 255, A: 255})
	trail := Trail{Span: time.Second / 10, Samples: 6, Width: 2, Color: color.NRGBA{G: 255, A: 255}}
	scene, err := m.Compose(Layer{Start: 1, Transform: func(Frame) f32.Affine2D { return f32.Affine2D{}.Offset(f32.Pt(16, 0)) }, Opacity: func(Frame) float32 { return .5 }, Scene: func(g core.C, f Frame) {
		trail.Draw(g.Ops, f, func(at time.Duration, age float64) f32.Point {
			pos := f32.Pt(10+float32(at.Seconds()*180), 30)
			glow.Draw(g.Ops, pos, 16)
			return pos
		})
	}})
	if err != nil {
		t.Fatal(err)
	}
	still, err := m.Still(t.Context(), scene, 6)
	if err != nil {
		t.Fatal(err)
	}
	if still.RGBAAt(56, 34).R == 0 || still.RGBAAt(10, 30).R != 0 || still.RGBAAt(48, 30).G == 0 {
		t.Fatal("missing light, stroke or incorrect transform")
	}
	if err = m.Render(t.Context(), scene, func(f Frame, img *image.RGBA) error {
		if f.Index == 6 && !bytes.Equal(img.Pix, still.Pix) {
			t.Fatal("seeking changed pixels")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkEffects(b *testing.B) {
	ps := NewParticles(320, 1, func(_ int, r *rand.Rand) Particle {
		return Particle{Lifetime: time.Second, Velocity: f32.Pt(r.Float32(), r.Float32())}
	})
	glow := NewGlow(color.NRGBA{R: 255, A: 255})
	var ops op.Ops
	b.ReportAllocs()
	for b.Loop() {
		ops.Reset()
		ps.Sample(time.Second/2, func(_ int, p f32.Point, age float64) { glow.Draw(&ops, p, 10) })
	}
}
