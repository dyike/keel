// A small animated seascape drawn entirely with Keel's Gio operations.
package main

import (
	"context"
	"flag"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"os/signal"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/video"
)

func main() {
	out := flag.String("out", "sunset.mp4", "output MP4")
	fps := flag.Int("fps", 30, "frames per second")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	movie := video.Movie{Width: 1280, Height: 720, FPS: *fps, Frames: 8 * (*fps)}
	if err := movie.MP4(ctx, *out, sunset); err != nil {
		log.Fatal(err)
	}
}

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}
}
func pt(x, y float64) f32.Point { return f32.Pt(float32(x), float32(y)) }
func gradient(o *op.Ops, top, bottom int, a, b uint32) {
	defer clip.Rect(image.Rect(0, top, 1280, bottom)).Push(o).Pop()
	paint.LinearGradientOp{Stop1: pt(0, float64(top)), Stop2: pt(0, float64(bottom)), Color1: rgb(a), Color2: rgb(b)}.Add(o)
	paint.PaintOp{}.Add(o)
}

func sunset(gtx core.C, frame video.Frame) {
	o, t := gtx.Ops, frame.Time.Seconds()
	gradient(o, 0, 270, 0x453760, 0xe87569)
	gradient(o, 270, 410, 0xe87569, 0xffca80)
	// The sun sinks behind the distant islands.
	y := 245 + 14*t
	sun := op.Affine(f32.Affine2D{}.Offset(pt(845, y))).Push(o)
	for i := 12; i >= 0; i-- {
		r := 112 + i*8
		c := rgb(0xffedaa)
		if i > 0 {
			c.A = 9
		}
		paint.FillShape(o, c, clip.Ellipse(image.Rect(-r, -r, r, r)).Op(o))
	}
	sun.Pop()
	for i := 0; i < 16; i++ {
		x := math.Mod(437*float64(i)+t*float64(3+i%5), 1600) - 240
		h := 70 + float64(i*89%270)
		w := float64(90 + i*107%240)
		var p clip.Path
		p.Begin(o)
		p.MoveTo(pt(x, h))
		p.QuadTo(pt(x+w*.35, h-10), pt(x+w, h+1))
		p.Close()
		paint.FillShape(o, color.NRGBA{255, 203, 162, 65}, clip.Outline{Path: p.End()}.Op())
	}
	for j, c := range []uint32{0xbb5d65, 0x854360, 0x4c3254, 0x282542} {
		var p clip.Path
		p.Begin(o)
		p.MoveTo(pt(0, 410))
		for x := 0.; x <= 1280; x += 4 {
			u := x + float64(j)*263 + t*float64(j+1)*2
			v := math.Abs(x-845) / 845
			h := 44 + v*145 - float64(j)*43 + v*(64*math.Sin(u*.011)+24*math.Cos(u*.031)+9*math.Sin(u*.093)+4*math.Sin(u*.37))
			p.LineTo(pt(x, math.Min(410, 410-h)))
		}
		p.LineTo(pt(1280, 410))
		p.Close()
		paint.FillShape(o, rgb(c), clip.Outline{Path: p.End()}.Op())
	}
	gradient(o, 410, 535, 0xf69368, 0x924663)
	gradient(o, 535, 720, 0x924663, 0x221f40)
	// Broken sunlight and ripples grow wider towards the viewer.
	for i := 0; i < 110; i++ {
		k := float64(i)
		d := k * k / 38
		yy := 410 + d
		x := 845 + (10+d*.23)*math.Sin(k*57+t*2)
		w := (115 + d*.23) * (.63 + .36*math.Cos(k*27+t*3))
		c := color.NRGBA{255, 222, 135, uint8(245 - d*.6)}
		var p clip.Path
		p.Begin(o)
		p.MoveTo(pt(x-w, yy))
		p.LineTo(pt(x+w, yy))
		p.LineTo(pt(x, yy+1+d*.027))
		p.Close()
		paint.FillShape(o, c, clip.Outline{Path: p.End()}.Op())
	}
	for i := 0; i < 260; i++ {
		k := float64(i)
		d := math.Mod(37*k, 311)
		x := math.Mod(713*k, 1450) - 85 + 17*math.Sin(k+t*1.8)
		yy := 410 + d + 2*math.Sin(t*3+k)
		w := (12 + d*.24) * (1 + .6*math.Sin(k*19+t))
		var p clip.Path
		p.Begin(o)
		p.MoveTo(pt(x-w, yy))
		p.QuadTo(pt(x, yy-1-d*.027), pt(x+w, yy))
		p.Close()
		paint.FillShape(o, color.NRGBA{29, 24, 60, 85}, clip.Outline{Path: p.End()}.Op())
	}
	for i := 0; i < 7; i++ {
		k := float64(i)
		x := 180 + t*78 - k*54
		yy := 153 + 34*math.Sin(t*.8+k*.7) + k*10
		var p clip.Path
		p.Begin(o)
		for _, s := range []float64{-1, 1} {
			p.MoveTo(pt(x, yy))
			p.QuadTo(pt(x+s*5, yy-9), pt(x+s*16, yy-9*math.Sin(t*6+k*2)))
		}
		paint.FillShape(o, rgb(0x30213d), clip.Stroke{Path: p.End(), Width: 2.5}.Op())
	}
	boat(o, t)
}

func boat(o *op.Ops, t float64) {
	x, y := 280+59*t, 550+3*math.Sin(t*3)
	ink := rgb(0x171832)
	for i := 0; i < 22; i++ {
		k := float64(i)
		xx := x + 9*math.Sin(t*3+k*8)
		w := 68 - k*2.7
		paint.FillShape(o, color.NRGBA{19, 18, 48, uint8(190 - i*8)}, clip.Rect(image.Rect(int(xx-w), int(y+k*6), int(xx+w), int(y+k*6+4))).Op())
	}
	tr := f32.Affine2D{}.Rotate(f32.Point{}, float32(.04*math.Sin(t*3))).Offset(pt(x, y))
	defer op.Affine(tr).Push(o).Pop()
	paint.FillShape(o, ink, clip.Rect(image.Rect(-3, -198, 1, -12)).Op())
	var p clip.Path
	p.Begin(o)
	p.MoveTo(pt(-89, -25))
	p.QuadTo(pt(0, -12), pt(109, -36))
	p.LineTo(pt(70, -2))
	p.LineTo(pt(-64, 0))
	p.Close()
	paint.FillShape(o, ink, clip.Outline{Path: p.End()}.Op())
	p.Begin(o)
	p.MoveTo(pt(-8, -185))
	p.QuadTo(pt(-35, -90), pt(-90, -37))
	p.QuadTo(pt(-53, -48), pt(-8, -32))
	p.Close()
	paint.FillShape(o, rgb(0x35203d), clip.Outline{Path: p.End()}.Op())
	p.Begin(o)
	p.MoveTo(pt(6, -170))
	p.QuadTo(pt(38, -88), pt(88, -48))
	p.QuadTo(pt(54, -57), pt(6, -33))
	p.Close()
	paint.FillShape(o, rgb(0xffd18c), clip.Outline{Path: p.End()}.Op())
	p.Begin(o)
	p.MoveTo(pt(-3, -198))
	p.LineTo(pt(-42, -190+4*math.Sin(t*8)))
	p.LineTo(pt(-3, -184))
	p.Close()
	paint.FillShape(o, rgb(0xee4935), clip.Outline{Path: p.End()}.Op())
}
