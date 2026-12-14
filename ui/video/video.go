// Package video renders Keel scenes offline on a fixed frame clock.
package video

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/dyike/keel/gio/gpu/headless"
	"github.com/dyike/keel/gio/io/input"
	"github.com/dyike/keel/gio/layout"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/internal/loop"
	"github.com/dyike/keel/ui/theme"
)

// Movie specifies the output pixel size, integer frame rate and exact frame count.
type Movie struct {
	Width, Height int
	FPS, Frames   int
}

// Frame is the zero-based sample on the movie timeline.
type Frame struct {
	Index int
	Time  time.Duration
}

// Scene draws on a black canvas under Keel's frame lock. Call widget.Layout(gtx)
// to include a widget. The clock starts at the Unix epoch.
type Scene func(gtx core.C, frame Frame)

func (m Movie) validate(scene Scene) error {
	if scene == nil {
		return errors.New("video: missing scene")
	}
	return m.validateMovie()
}

func (m Movie) validateMovie() error {
	if m.Width <= 0 || m.Height <= 0 || m.Width > int(^uint(0)>>1)/4/m.Height ||
		m.FPS <= 0 || m.FPS > 1e9 || m.Frames <= 0 {
		return errors.New("video: invalid dimensions, frame rate, frame count")
	}
	if int64(m.Frames/m.FPS) >= int64((1<<63-1)/time.Second) {
		return errors.New("video: timeline too long")
	}
	return nil
}

func (m Movie) sample(i int) Frame {
	return Frame{Index: i, Time: time.Duration(i/m.FPS)*time.Second + time.Duration(i%m.FPS)*time.Second/time.Duration(m.FPS)}
}

// Render calls consume synchronously outside the frame lock. Pixels are reused
// after consume returns. Start Render outside Layout and UI callbacks.
func (m Movie) Render(ctx context.Context, scene Scene, consume func(Frame, *image.RGBA) error) error {
	return m.render(ctx, scene, 0, m.Frames, consume)
}

// Still samples a self-contained scene directly at index without running
// preceding frames. The caller owns the returned image.
func (m Movie) Still(ctx context.Context, scene Scene, index int) (*image.RGBA, error) {
	if index < 0 || index >= m.Frames {
		return nil, errors.New("video: invalid frame index")
	}
	var result *image.RGBA
	err := m.render(ctx, scene, index, index+1, func(_ Frame, img *image.RGBA) error { result = img; return nil })
	return result, err
}

func (m Movie) render(ctx context.Context, scene Scene, start, end int, consume func(Frame, *image.RGBA) error) error {
	if err := m.validate(scene); err != nil {
		return err
	}
	if consume == nil {
		return errors.New("video: missing frame consumer")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	win, err := headless.NewWindow(m.Width, m.Height)
	if err != nil {
		return fmt.Errorf("video: create offscreen surface: %w", err)
	}
	defer win.Release()
	img := image.NewRGBA(image.Rectangle{Max: win.Size()})
	var ops op.Ops
	var router input.Router
	for i := start; i < end; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		f := m.sample(i)
		ops.Reset()
		func() {
			loop.Lock()
			defer loop.Unlock()
			// Raw Gio labels also need a new glyph atlas generation when a
			// scene does not contain an el root.
			theme.BeginTextFrame()
			paint.Fill(&ops, color.NRGBA{A: 255})
			scene(core.C{
				Ops: &ops, Now: time.Unix(0, int64(f.Time)).UTC(),
				Source: router.Source(), Constraints: layout.Exact(win.Size()),
				Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			}, f)
			router.Frame(&ops)
		}()
		if err := win.Frame(&ops); err != nil {
			return fmt.Errorf("video: draw frame %d: %w", i, err)
		}
		if err := win.Screenshot(img); err != nil {
			return fmt.Errorf("video: read frame %d: %w", i, err)
		}
		if err := consume(f, img); err != nil {
			return fmt.Errorf("video: consume frame %d: %w", i, err)
		}
	}
	return ctx.Err()
}
