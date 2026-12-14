package main

import (
	"fmt"
	"image"
	"math"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/font"
	"github.com/dyike/keel/gio/op"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/gio/text"
	"github.com/dyike/keel/gio/unit"
	"github.com/dyike/keel/gio/widget/material"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/theme"
	"github.com/dyike/keel/ui/video"
)

const (
	plum  = 0x493a4e
	coral = 0xb75b4c
	sage  = 0x507174
	cream = 0xfff6e5
	gold  = 0xf9c665
)

type canvas struct{ core.C }

func p(x, y float64) f32.Point { return f32.Pt(float32(x), float32(y)) }
func (c canvas) move(x, y, s, a float64) op.TransformStack {
	return op.Affine(f32.Affine2D{}.Scale(p(0, 0), p(s, s)).Rotate(p(0, 0), float32(a)).Offset(p(x, y))).Push(c.Ops)
}
func (c canvas) shape(col uint32, xy ...float64) {
	var path clip.Path
	path.Begin(c.Ops)
	path.MoveTo(p(xy[0], xy[1]))
	for i := 2; i < len(xy); i += 2 {
		path.LineTo(p(xy[i], xy[i+1]))
	}
	path.Close()
	paint.FillShape(c.Ops, theme.RGB(col), clip.Outline{Path: path.End()}.Op())
}
func (c canvas) oval(col uint32, x, y float64, w, h int) {
	defer c.move(x, y, 1, 0).Pop()
	paint.FillShape(c.Ops, theme.RGB(col), clip.Ellipse(image.Rect(-w, -h, w, h)).Op(c.Ops))
}
func (c canvas) line(col uint32, w, x, y, u, v float64) {
	var path clip.Path
	path.Begin(c.Ops)
	path.MoveTo(p(x, y))
	path.LineTo(p(u, v))
	paint.FillShape(c.Ops, theme.RGB(col), clip.Stroke{Path: path.End(), Width: float32(w)}.Op())
}
func (c canvas) label(s string, x, y, w, size int, col uint32, center, bold bool) {
	defer op.Offset(image.Pt(x, y)).Push(c.Ops).Pop()
	g := c.C
	g.Constraints.Min = image.Pt(w, 0)
	g.Constraints.Max = image.Pt(w, 190)
	l := material.Label(theme.Material, unit.Sp(size), s)
	l.Color = theme.RGB(col)
	if bold {
		l.Font.Weight = font.Bold
	}
	if size >= 70 {
		l.Font.Typeface = "Songti SC, " + theme.Face
		l.Font.Weight = font.Black
	}
	if center {
		l.Alignment = text.Middle
	}
	l.Layout(g)
}
func ease(t float64) float64 { t = math.Max(0, math.Min(1, t)); return t * t * (3 - 2*t) }
func (l lesson) draw(g core.C, f video.Frame) {
	c := canvas{g}
	h := g.Constraints.Max.Y
	cover := h == 1440
	t := f.Time.Seconds()
	paint.Fill(g.Ops, theme.RGB(0xe9e3f1))
	bottom := float64(h - 46)
	c.shape(0xf8f1e3, 46, 46, 258, 52, 520, 46, 790, 53, 1033, 46, 1044, 445, 1039, 900, 1044, bottom, 780, bottom-8, 524, bottom, 280, bottom-6, 36, bottom, 41, 940, 36, 476)
	c.label(fmt.Sprintf("看 图 说 一 说  ·  第 %d 集", l.Number), 88, 108, 900, 29, sage, false, true)
	c.label(l.TitleLines[0], 85, 190, 920, 91, plum, false, true)
	if cover {
		c.label(l.TitleLines[1], 87, 304, 920, 74, coral, false, true)
		stage := 1
		if l.Art == "stars" {
			stage = 2
		}
		l.panel(c, stage, 8, 76, 434, 1.03, -.032)
		tag := c.move(580, 462, 1, .048)
		c.shape(cream, 0, 0, 391, 0, 391, 82, 0, 82)
		c.label(l.Hook, 0, 18, 391, 34, plum, true, true)
		tag.Pop()
		for i, s := range []string{"① 找线索", "② 想办法", "③ 讲故事"} {
			c.label(s, 70+i*320, 1214, 295, 38, sage, true, true)
		}
		c.label("彩纸拼贴绘本  ·  亲子表达练习", 90, 1312, 900, 30, plum, true, false)
		return
	}
	stage := 0
	start := 0.
	sub, headline, hint := l.TitleLines[1], l.Hook, "看一看  ·  猜一猜  ·  讲一讲"
	starts := [3]float64{6, 18, 32}
	for i, v := range starts {
		if t >= v {
			stage, start = i, v
			sub = []string{"第一幅  ·  找线索", "第二幅  ·  想办法", "第三幅  ·  看结果"}[i]
			headline, hint = l.Panels[i], l.Prompts[i]
		}
		col := uint32(0xd9cfc4)
		if t >= v {
			col = coral
		}
		c.line(col, 6, float64(90+i*300), 1793, float64(380+i*300), 1793)
	}
	if t >= 44 {
		sub = "把三幅画，讲成一个故事"
		for i, s := range []string{"先", "再", "最后"} {
			row := c.move(92, float64(454+306*i), 1, []float64{.014, -.014, .014}[i])
			c.shape(0xebe0d2, 5, 7, 901, 7, 901, 285, 5, 285)
			c.shape(0xfcf6e9, 0, 0, 896, 0, 896, 278, 0, 278)
			l.panel(c, i, 10, 4, 0, .36, 0)
			c.label(s, 360, 75, 500, 30, coral, false, true)
			c.label(l.Panels[i], 360, 134, 525, 43, plum, false, true)
			row.Pop()
		}
		c.label("先观察，再用自己的话讲一讲", 90, 1402, 900, 37, sage, true, false)
	} else {
		a := .017
		if t < 6 {
			a = -.034
		}
		l.panel(c, stage, t-start, 74, 478+15*(1-ease((t-start)*2)), 1.035, a)
		c.label(headline, 85, 1284, 910, 51, plum, true, true)
		c.label(hint, 90, 1397, 900, 35, sage, true, false)
	}
	c.label(sub, 89, 337, 912, 39, coral, false, false)
	ms := f.Time.Milliseconds()
	for _, cap := range l.Captions {
		if ms >= int64(cap.StartMs) && ms < int64(cap.EndMs) {
			c.line(0xded3c9, 2, 90, 1550, 970, 1550)
			c.label(cap.Text, 90, 1584, 880, 41, plum, true, true)
			break
		}
	}
}
