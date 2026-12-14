package main

import (
	"fmt"
	"image"
	"math"

	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/theme"
	"github.com/dyike/keel/ui/video"
)

const (
	night = 0x15194a
	lemon = 0xffdb66
	mint  = 0x76ead1
	pink  = 0xff7088
)

var rounds = [...]struct{ start, finish float64 }{{12, 20}, {30, 38}, {45, 53}}

func (c canvas) box(x, y, w, h, r int, col uint32) {
	paint.FillShape(c.Ops, theme.RGB(col), clip.UniformRRect(image.Rect(x, y, x+w, y+h), r).Op(c.Ops))
}
func (c canvas) sparkle(x, y, size float64, col uint32) {
	d := size * .23
	c.shape(col, x, y-size, x+d, y-d, x+size, y, x+d, y+d, x, y+size, x-d, y+d, x-size, y, x-d, y-d)
}
func (c canvas) smile(x, y, s, t float64) {
	defer c.move(x, y, s, 0).Pop()
	h := 18
	if math.Mod(t, 4.3) < .19 {
		h = 4
	}
	for _, i := range []float64{-1, 1} {
		c.oval(night, 54*i, 0, 13, h)
		if h > 4 {
			c.oval(0xffffff, 54*i-3, -6, 4, 5)
		}
		c.oval(0xff8a90, 78*i, 26, 21, 11)
	}
	var path clip.Path
	path.Begin(c.Ops)
	path.MoveTo(p(-21, 18))
	path.QuadTo(p(0, 49), p(21, 18))
	paint.FillShape(c.Ops, theme.RGB(night), clip.Stroke{Path: path.End(), Width: 7}.Op())
}

func (l lesson) magic(g core.C, f video.Frame) {
	c := canvas{g}
	t := f.Time.Seconds()
	cover := g.Constraints.Max.Y == 1440
	sea := l.Art == "rainbow"
	base := uint32(0x493174)
	if sea {
		base = 0x125882
	}
	paint.LinearGradientOp{Stop1: p(0, 50), Stop2: p(0, 1330), Color1: theme.RGB(night), Color2: theme.RGB(base)}.Add(g.Ops)
	paint.PaintOp{}.Add(g.Ops)
	for i := 0.; i < 51; i++ {
		x, y := 38+math.Mod(379*i, 1000), 52+math.Mod(211*i, 1180)
		if y < 430 && x > 95 && x < 980 {
			continue
		}
		r := 4 + 3*math.Sin(i+t*2)
		if int(i)%4 == 0 {
			c.sparkle(x, y, r+6, 0xffdfa2)
		} else {
			c.oval(0x908bc9, x, y, int(r*.6)+1, int(r*.6)+1)
		}
	}
	c.box(335, 91, 410, 72, 36, 0x393c70)
	c.sparkle(374, 127, 18, lemon)
	c.label(fmt.Sprintf("指尖魔法铺   /   %02d", l.Number), 397, 103, 319, 36, cream, true, true)
	c.label(l.TitleLines[0], 50, 199, 980, 102, cream, true, true)
	round := 0
	if t >= 25 {
		round = 1
	}
	if t >= 42 {
		round = 2
	}
	cue := rounds[round]
	result := ease((t - cue.finish) / 1.15)
	scale := 1.
	if round == 1 {
		scale = .66
	}
	subtitle := l.TitleLines[1]
	if t >= 7 {
		subtitle = []string{"跟着光点画", "试试小一点", "这次自己来"}[round]
	}
	if result > 0 {
		subtitle = []string{"第一颗星，送给你", "第二颗星，收好啦", "三颗星，集齐啦"}[round]
	}
	if cover {
		result = 1
		t = 55
		round = 2
	}
	c.label(subtitle, 90, 349, 900, 48, lemon, true, true)
	cy, zoom := 850., 1.
	if cover {
		cy, zoom = 812, .94
	}
	stage := c.move(540, cy, zoom, 0)
	if sea {
		c.ocean(t, result, scale)
	} else {
		c.garden(t, result, scale)
	}
	if result < 1 {
		progress := ease((t - cue.start) / (cue.finish - cue.start))
		if round == 2 {
			progress = 0
		}
		c.trail(sea, progress, t, scale, 1-result)
	}
	if result > 0 && !cover {
		for j := 0.; j < 26; j++ {
			k := (t-cue.finish)*.48 - j*.009
			if k <= 0 || k >= 1 {
				continue
			}
			a := j * 2.4
			d := 135 + 340*k
			c.sparkle(math.Sin(a)*d, math.Cos(a)*d-30, 19*math.Sin(k*math.Pi), []uint32{lemon, mint, pink}[int(j)%3])
		}
	}
	stage.Pop()
	if cover {
		c.label("伸出小手  ·  隔空画一画", 60, 1280, 960, 44, cream, true, true)
		return
	}
	for i := 0; i < 3; i++ {
		x := float64(392 + 148*i)
		col := uint32(0x736895)
		r := 36.
		if t >= rounds[i].finish {
			col = lemon
			r += 13 * math.Sin(math.Pi*ease((t-rounds[i].finish)*1.4))
		}
		c.oval(night, x, 1411, 51, 51)
		c.star(col, x, 1411, r, 0)
	}
	c.box(76, 1526, 928, 172, 58, night)
	for _, cap := range l.Captions {
		if ms := f.Time.Milliseconds(); ms >= int64(cap.StartMs) && ms < int64(cap.EndMs) {
			c.label(cap.Text, 90, 1580, 900, 49, cream, true, true)
		}
	}
	if t >= 45.6 && t < 53 {
		c.label("慢慢画，我等你", 90, 1580, 900, 49, mint, true, true)
	}
	c.label("隔空画一画   ·   不用碰屏幕", 90, 1754, 900, 32, 0xc8d5ef, true, false)
}

// Both the guide dots and the moving light sample the same path.
func pointOnPath(sea bool, u, s float64) (float64, float64) {
	if sea {
		return -372 * s * math.Cos(math.Pi*u), 36 - 340*s*math.Sin(math.Pi*u)
	}
	return 276 * s * math.Sin(2*math.Pi*u), -26 - 276*s*math.Cos(2*math.Pi*u)
}
func (c canvas) trail(sea bool, u, t, s, opacity float64) {
	if opacity < 1 {
		defer paint.PushOpacity(c.Ops, float32(opacity)).Pop()
	}
	n := 36
	if sea {
		n = 25
	}
	for i := 0; i <= n; i++ {
		v := float64(i) / float64(n)
		if v <= u {
			continue
		}
		x, y := pointOnPath(sea, v, s)
		c.oval(night, x, y, 11, 11)
		c.oval(cream, x, y, 7, 7)
	}
	if u > 0 {
		var path clip.Path
		path.Begin(c.Ops)
		x, y := pointOnPath(sea, 0, s)
		path.MoveTo(p(x, y))
		for i := 1; i <= 100; i++ {
			x, y = pointOnPath(sea, u*float64(i)/100, s)
			path.LineTo(p(x, y))
		}
		paint.FillShape(c.Ops, theme.RGB(lemon), clip.Stroke{Path: path.End(), Width: 18}.Op())
	}
	x, y := pointOnPath(sea, u, s)
	tr := c.move(x, y, 1+.07*math.Sin(t*5), 0)
	for i := 6; i >= 1; i-- {
		col := theme.RGB(lemon)
		col.A = 23
		c.glow(col, 0, 0, 36+8*i)
	}
	c.oval(lemon, 0, 0, 38, 38)
	c.sparkle(0, 0, 31, 0xffffff)
	tr.Pop()
}

func (c canvas) flower(x, y, s, t float64, col uint32) {
	defer c.move(x, y, s, .075*math.Sin(t*1.8)).Pop()
	for j := 0.; j < 10; j++ {
		a := j * math.Pi / 5
		tr := c.move(0, 0, 1, a)
		c.oval(col, 0, -160, 73, 112)
		c.oval(0xffaf85, 0, -146, 20, 49)
		tr.Pop()
	}
	c.oval(0xf99046, 0, 10, 128, 128)
	c.oval(lemon, 0, 0, 125, 125)
	c.smile(0, -12, 1, t)
}
func (c canvas) garden(t, result, s float64) {
	c.line(0x40c297, 28, 0, -20, 0, 408)
	for _, d := range []float64{-1, 1} {
		leaf := c.move(0, 332, 1, d*.86)
		c.oval(mint, 0, -98, 57, 119)
		c.line(0x3da78a, 6, 0, 0, 0, -160)
		leaf.Pop()
	}
	for j := 0.; j < 13; j++ {
		x := -550 + j*92
		c.oval(0x1a746d, x, 452+25*math.Sin(j), 105, 111)
		c.oval(0x0e525e, x+35, 508+32*math.Cos(j), 97, 117)
	}
	if result < 1 {
		bud := c.move(0, -22+6*math.Sin(t*2), 1-.65*result, 0)
		c.oval(0xf75b80, 0, -15, 97, 103)
		for _, d := range []float64{-1, 1} {
			tr := c.move(42*d, -25, 1, d*.53)
			c.oval(pink, 0, 0, 56, 102)
			tr.Pop()
		}
		c.oval(0xff966f, 0, 42, 91, 58)
		c.line(night, 8, -49, 3, -23, 8)
		c.line(night, 8, 23, 8, 49, 3)
		c.oval(night, 0, 29, 9, 12)
		bud.Pop()
	}
	if result > 0 {
		c.flower(0, -26, s*result, t, pink)
		if t >= 53 {
			for i := 0; i < 4; i++ {
				x := []float64{-368, 364, -236, 239}[i]
				y := []float64{154, 165, 344, 355}[i]
				k := ease((t - 53.35 - float64(i)*.23) * 1.8)
				if k > 0 {
					c.flower(x, y, .45*k, t+float64(i), []uint32{0xb49aff, 0xffb348, 0xff7eb2, 0x8a9dfc}[i])
				}
			}
		}
	}
	// A tiny bee keeps watch outside the tracing path.
	bee := c.move(344+33*math.Cos(t*1.6), -205+35*math.Sin(t*2), 1, -.27)
	for _, d := range []float64{-1, 1} {
		c.oval(cream, 16*d, -29, 15, 22+int(7*math.Sin(t*19)))
	}
	c.oval(lemon, 0, 0, 46, 32)
	c.line(night, 12, 8, -31, 8, 31)
	c.line(night, 10, 29, -23, 29, 23)
	c.oval(night, -25, -3, 5, 6)
	bee.Pop()
}
func (c canvas) ocean(t, result, s float64) {
	for i := 0.; i < 15; i++ {
		y := 380 - math.Mod(71*i+t*49, 460)
		x := 410*math.Cos(i*3.14) + 26*math.Sin(i+t)
		c.oval(0x5dacc5, x, y, 13, 13)
		c.oval(0x21557e, x, y, 10, 10)
	}
	if result > 0 {
		for i, col := range []uint32{0xff6b87, 0xffa74f, lemon, mint, 0x66caff, 0xb69bff} {
			var path clip.Path
			path.Begin(c.Ops)
			for j := 0; j <= 72; j++ {
				x, y := pointOnPath(true, result*float64(j)/72, s*(1.13-.072*float64(i)))
				if j == 0 {
					path.MoveTo(p(x, y))
				} else {
					path.LineTo(p(x, y))
				}
			}
			paint.FillShape(c.Ops, theme.RGB(col), clip.Stroke{Path: path.End(), Width: float32(30 * s)}.Op())
		}
		for _, d := range []float64{-1, 1} {
			for i := -1.; i <= 1; i++ {
				c.oval(cream, d*362*s+i*48, 53+16*math.Abs(i), 54, 52)
			}
		}
	}
	whale := c.move(-37, 261+12*math.Sin(2*t), 1, .036*math.Sin(t*2))
	tail := c.move(215, -7, 1, .14*math.Sin(t*3))
	c.shape(0x53bdea, -75, -29, 41, -17, 115, -126, 107, 10, 46, 89, -87, 131)
	for _, d := range []float64{-1, 1} {
		fin := c.move(102, -86, 1, d*.95)
		c.oval(0x53bdea, 0, -49, 41, 83)
		fin.Pop()
	}
	tail.Pop()
	c.oval(0x53bdea, -14, 0, 221, 164)
	c.oval(0xb8eee8, -33, 72, 176, 86)
	c.oval(0x86daf2, -115, -93, 46, 15)
	c.smile(-67, -33, 1.05, t)
	fin := c.move(118, 35, 1, .9+.16*math.Sin(3*t))
	c.oval(0x3088c9, 0, 0, 42, 84)
	fin.Pop()
	if result > 0 {
		for j := 0.; j < 16; j++ {
			q := math.Mod(j*.17+t*.96, 1)
			d := 1.
			if int(j)%2 == 1 {
				d = -1
			}
			c.oval(0x89edff, 17+d*130*q, -157-130*math.Sin(q*math.Pi), 6, 11)
		}
	}
	whale.Pop()
	for j := 0.; j < 3; j++ {
		for i := -6.; i <= 6; i++ {
			c.oval([]uint32{0x57cbd4, 0x248ec2, 0x24559a}[int(j)], i*108+32*math.Sin(t+j), 445+42*j+17*math.Sin(i+t*2+j), 88, 87)
		}
	}
}
