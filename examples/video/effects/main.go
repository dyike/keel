// Command effects composes a procedural light study. No external assets.
package main

import (
	"context"
	"flag"
	"image/color"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"os/signal"
	"time"

	"github.com/dyike/keel/gio/f32"

	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/video"
)

const fps = 60

var center = f32.Pt(640, 360)

func compose(m video.Movie) (video.Scene, error) {
	camera := video.Perspective{Center: center, FocalLength: 850, Near: 1}
	colors := []color.NRGBA{{46, 241, 255, 255}, {255, 87, 140, 255}, {255, 185, 66, 255}}
	var lights []video.Glow
	for _, col := range colors {
		lights = append(lights, video.NewGlow(col))
	}
	white := video.NewGlow(color.NRGBA{255, 255, 255, 255})
	haze := video.NewGlow(color.NRGBA{32, 66, 145, 112})
	// A closed path is resampled once for constant travel speed.
	orbit := video.Path(func(u float64) f32.Point {
		a := u * math.Pi * 2
		return f32.Pt(float32(435*math.Cos(a)), float32(205*math.Sin(2*a)))
	}).ByLength(512)
	sparks := video.NewParticles(320, 42, func(i int, r *rand.Rand) video.Particle {
		a := r.Float64() * math.Pi * 2
		v := 60 + 420*r.Float64()
		return video.Particle{Origin: center, Velocity: f32.Pt(float32(math.Cos(a)*v), float32(math.Sin(a)*v)), Acceleration: f32.Pt(0, 120), Lifetime: time.Duration(650+r.IntN(1900)) * time.Millisecond}
	})
	background := func(g core.C, f video.Frame) {
		paint.Fill(g.Ops, color.NRGBA{4, 5, 19, 255})
		haze.Draw(g.Ops, center, 690)
		t := f.Time.Seconds()
		for i := 0.; i < 240; i++ {
			z := 1800 - math.Mod(i*79.7+120*t, 1600)
			pos, k := camera.Project(float32(875*math.Cos(i*73)), float32(460*math.Sin(i*41)), float32(z))
			if pos.X < 0 || pos.X > 1280 || pos.Y < 0 || pos.Y > 720 {
				continue
			}
			white.Draw(g.Ops, pos, k*2.6)
		}
	}
	trail := video.Trail{Span: 1450 * time.Millisecond, Samples: 160, Width: 1.6}
	ribbons := func(g core.C, f video.Frame) {
		// A rotating bundle of curves contracts into a single point at t=4.
		for i, light := range lights {
			for j := -3; j <= 3; j++ {
				trail.Color = colors[i]
				trail.Color.A = uint8(160 - 35*int(math.Abs(float64(j))))
				trail.Draw(g.Ops, f, func(at time.Duration, age float64) f32.Point {
					sec := at.Seconds()
					phase := sec*2.7 + float64(i)*math.Pi*2/3
					a := phase + float64(j)*.052
					pt := orbit(math.Mod(sec*.235+float64(i)/3, 1))
					depth := float32(930 + 235*math.Cos(a))
					radius := math.Min(1, math.Abs(sec-4)*1.75)
					blend := .5 - .5*math.Cos(sec*1.45)
					x := float64(pt.X)*(1-blend) + blend*385*math.Cos(a)
					y := float64(pt.Y)*(1-blend) + blend*235*math.Sin(2*a)
					x += float64(j) * 6 * math.Cos(a*3)
					y += float64(j) * 8 * math.Sin(a*2)
					pos, k := camera.Project(float32(radius*x), float32(radius*y), depth)

					if j == 0 {
						light.Draw(g.Ops, pos, k*float32(1-age)*35)
						if age == 0 {
							light.Draw(g.Ops, pos, 108*k)
							white.Draw(g.Ops, pos, 38*k)
						}
					}
					return pos
				})
			}
		}
	}
	burst := func(g core.C, f video.Frame) {
		sparks.Sample(f.Time, func(i int, pos f32.Point, age float64) {
			r := float32(1 - age)
			lights[i%3].Draw(g.Ops, pos, r*19)
			white.Draw(g.Ops, pos, r*6)
		})
	}
	return m.Compose(
		video.Layer{Scene: background},
		video.Layer{Scene: ribbons, Transform: func(f video.Frame) f32.Affine2D {
			return f32.Affine2D{}.Scale(center, f32.Pt(.84, .84)).Rotate(center, float32(.29*math.Sin(f.Time.Seconds()*1.7)))
		}},
		video.Layer{Scene: burst, Start: 4 * fps, Frames: 3 * fps, Opacity: func(f video.Frame) float32 { return 1 - float32(f.Progress(time.Second, 3*time.Second)) }})
}
func main() {
	out := flag.String("out", "effects.mp4", "output file")
	flag.Parse()
	m := video.Movie{Width: 1280, Height: 720, FPS: fps, Frames: 8 * fps}
	scene, err := compose(m)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := m.MP4(ctx, *out, scene); err != nil {
		log.Fatal(err)
	}
}
