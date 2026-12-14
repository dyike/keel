package video

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
)

// Path maps normalized progress to a point in local pixels.
type Path func(float64) f32.Point

// ByLength samples a path once and returns a piecewise-linear path whose
// progress is proportional to distance traveled. Values clamp at both ends.
// More segments capture tighter bends. The minimum is one.
func (p Path) ByLength(segments int) Path {
	segments = max(1, segments)
	points := make([]f32.Point, segments+1)
	lengths := make([]float64, len(points))
	for i := range points {
		points[i] = p(float64(i) / float64(segments))
		if i > 0 {
			d := points[i].Sub(points[i-1])
			lengths[i] = lengths[i-1] + math.Hypot(float64(d.X), float64(d.Y))
		}
	}
	return func(u float64) f32.Point {
		if !(u > 0) || lengths[segments] == 0 {
			return points[0]
		}
		if u >= 1 {
			return points[segments]
		}
		dist := u * lengths[segments]
		i := sort.SearchFloat64s(lengths, dist)
		if i == 0 {
			return points[0]
		}
		v := float32((dist - lengths[i-1]) / (lengths[i] - lengths[i-1]))
		return points[i-1].Add(points[i].Sub(points[i-1]).Mul(v))
	}
}

// Trail visits evenly spaced historical samples, oldest first. Age is zero
// at the head and one at the tail. Samples before local time zero are omitted.
// No previous frame or history buffer is needed.
func (f Frame) Trail(span time.Duration, count int, visit func(at time.Duration, age float64)) {
	if span <= 0 || count <= 0 || f.Time < 0 {
		return
	}
	n := max(1, count-1)
	for i := count - 1; i >= 0; i-- {
		age := float64(i) / float64(n)
		delay := time.Duration(float64(span) * age)
		if i == n {
			delay = span
		}
		if delay <= f.Time {
			visit(f.Time-delay, age)
		}
	}
}

// Particle describes a ballistic trajectory in pixels and seconds. Start is
// local to the layer. Lifetime is exclusive. The index can select a sprite.
type Particle struct {
	Start, Lifetime                time.Duration
	Origin, Velocity, Acceleration f32.Point
}

// Particles is a read-only collection of trajectories.
type Particles struct{ items []Particle }

// NewParticles calls init once for each trajectory with a private seeded
// generator. Construct the collection outside the render loop.
func NewParticles(count int, seed uint64, init func(i int, r *rand.Rand) Particle) Particles {
	ps := make([]Particle, max(0, count))
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	for i := range ps {
		ps[i] = init(i, r)
	}
	return Particles{ps}
}

// Sample visits live particles in initialization order, with normalized age
// in [0,1). Position is evaluated analytically, independent of frame rate.
func (ps Particles) Sample(at time.Duration, visit func(i int, pos f32.Point, age float64)) {
	for i, p := range ps.items {
		if at < p.Start || p.Lifetime <= 0 {
			continue
		}
		dt := at - p.Start
		if dt < 0 || dt >= p.Lifetime {
			continue
		}
		t := float32(dt.Seconds())
		pos := p.Origin.Add(p.Velocity.Mul(t)).Add(p.Acceleration.Mul(.5 * t * t))
		visit(i, pos, float64(dt)/float64(p.Lifetime))
	}
}

// Glow is a reusable radial light sprite with a soft edge. It uses normal
// source-over compositing and respects Gio transforms, clipping and opacity.
type Glow struct{ brush paint.ImageOp }

// NewGlow precomputes a colored falloff texture. Reuse one per color.
func NewGlow(col color.NRGBA) Glow {
	const size = 256
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := (float64(x)+.5)/128-1, (float64(y)+.5)/128-1
			r2 := dx*dx + dy*dy
			if r2 >= 1 {
				continue
			}
			a := uint32(math.Round(float64(col.A) * (1 - r2) * (1 - r2) / (1 + 8*r2)))
			premul := func(v uint8) uint8 { return uint8((uint32(v)*a + 127) / 255) }
			img.SetRGBA(x, y, color.RGBA{R: premul(col.R), G: premul(col.G), B: premul(col.B), A: uint8(a)})
		}
	}
	return Glow{paint.NewImageOp(img)}
}

// Draw centers the light at pos with the given radius in local pixels.
func (g Glow) Draw(ops *op.Ops, pos f32.Point, radius float32) {
	if !(radius > 0) || g.brush.Size().X == 0 {
		return
	}
	scale := radius / 128
	tr := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(pos.Sub(f32.Pt(radius, radius)))
	defer op.Affine(tr).Push(ops).Pop()
	defer clip.Rect(image.Rectangle{Max: g.brush.Size()}).Push(ops).Pop()
	g.brush.Add(ops)
	paint.PaintOp{}.Add(ops)
}

// Perspective projects camera-space points to local pixels. The camera
// looks along positive Z, with X right and Y down. FocalLength is in pixels.
type Perspective struct {
	Center            f32.Point
	FocalLength, Near float32
}

// Project returns the screen point and pixels per world unit at depth z.
// Points at or behind the near plane have zero scale and should be skipped.
func (p Perspective) Project(x, y, z float32) (f32.Point, float32) {
	if !(z > max(0, p.Near)) || !(p.FocalLength > 0) {
		return f32.Point{}, 0
	}
	scale := p.FocalLength / z
	return p.Center.Add(f32.Pt(x, y).Mul(scale)), scale
}

// Trail draws a polyline through historical positions. Keep it across frames
// to reuse scratch space. Use it serially and do not reenter it from sample.
type Trail struct {
	Span    time.Duration
	Samples int
	Width   float32
	Color   color.NRGBA
	points  []f32.Point
}

// Draw calls sample oldest first (as in Frame.Trail). The callback may
// draw glows or other decorations before the connecting line is recorded.
func (t *Trail) Draw(ops *op.Ops, f Frame, sample func(time.Duration, float64) f32.Point) {
	t.points = t.points[:0]
	f.Trail(t.Span, t.Samples, func(at time.Duration, age float64) {
		t.points = append(t.points, sample(at, age))
	})
	if len(t.points) < 2 || t.Width <= 0 || t.Color.A == 0 {
		return
	}
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(t.points[0])
	for _, pt := range t.points[1:] {
		path.LineTo(pt)
	}
	paint.FillShape(ops, t.Color, clip.Stroke{Path: path.End(), Width: t.Width}.Op())
}
