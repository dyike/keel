package video

import (
	"fmt"
	"time"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/core"
)

// Progress maps the interval [start,end] to [0,1]. A collapsed or reversed
// interval is a step at start.
func (f Frame) Progress(start, end time.Duration) float64 {
	if f.Time < start {
		return 0
	}
	if f.Time >= end {
		return 1
	}
	return float64(uint64(f.Time)-uint64(start)) / float64(uint64(end)-uint64(start))
}

// Layer places a Scene on the movie timeline. Start and Frames count frames,
// with zero Frames extending to the end. Optional functions use local time.
// Transform defaults to identity, Opacity to one.
type Layer struct {
	Start, Frames int
	Scene         Scene
	Transform     func(Frame) f32.Affine2D
	Opacity       func(Frame) float32
}

// Compose draws active layers back to front in argument order. Every layer
// has its own zero-based Frame and matching gtx.Now. Overlapping layers can
// use opacity for transitions. Build the scene once, before rendering.
func (m Movie) Compose(layers ...Layer) (Scene, error) {
	if err := m.validateMovie(); err != nil {
		return nil, err
	}
	stack := append([]Layer(nil), layers...)
	for i := range stack {
		l := &stack[i]
		if l.Scene == nil || l.Start < 0 || l.Start >= m.Frames || l.Frames < 0 || l.Frames > m.Frames-l.Start {
			return nil, fmt.Errorf("video: invalid layer %d", i)
		}
		if l.Frames == 0 {
			l.Frames = m.Frames - l.Start
		}
	}
	return func(g core.C, f Frame) {
		for _, l := range stack {
			at := f.Index - l.Start
			if at < 0 || at >= l.Frames {
				continue
			}
			local := m.sample(at)
			g.Now = time.Unix(0, int64(local.Time)).UTC()
			l.draw(g, local)
		}
	}, nil
}

func (l Layer) draw(g core.C, f Frame) {
	if l.Opacity != nil {
		a := l.Opacity(f)
		if !(a > 0) {
			return
		}
		if a < 1 {
			defer paint.PushOpacity(g.Ops, a).Pop()
		}
	}
	if l.Transform != nil {
		defer op.Affine(l.Transform(f)).Push(g.Ops).Pop()
	}
	l.Scene(g, f)
}
