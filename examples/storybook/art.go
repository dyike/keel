package main

import (
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/theme"
	"image"
	"image/color"
	"math"
)

func (c canvas) star(col uint32, x, y, r, a float64) {
	var xy [20]float64
	for i := 0; i < 10; i++ {
		angle := a + float64(i)*math.Pi/5
		d := r
		if i%2 == 1 {
			d *= .48
		}
		xy[2*i], xy[2*i+1] = x+d*math.Sin(angle), y-d*math.Cos(angle)
	}
	c.shape(col, xy[:]...)
}

func (l lesson) panel(c canvas, stage int, t, x, y, s, a float64) {
	defer c.move(x, y, s, a).Pop()
	wall, floor := uint32(0xe7dde6), uint32(0xdec3a7)
	if l.Art == "stars" {
		wall, floor = 0x353659, 0x65516d
	}
	if l.Art == "snow" {
		wall, floor = 0xb7d9dc, 0xd4ad90
	}
	c.shape(wall, 23, 26, 219, 17, 410, 29, 624, 19, 874, 29, 881, 240, 870, 460, 882, 718, 650, 730, 435, 718, 230, 731, 21, 719, 30, 477, 19, 248)
	c.shape(floor, 25, 570, 876, 550, 882, 719, 21, 720)
	c.line(0xad826f, 11, 28, 566, 874, 547)
	if l.Art != "stars" {
		c.shape(0xbb917c, 85, 191, 96, 112, 315, 107, 320, 262, 88, 269)
		c.shape(0xc7e2e7, 108, 128, 302, 123, 306, 246, 104, 253)
		c.oval(gold, 249, 157, 23, 23)
		c.shape(0x86ab9f, 105, 224, 163, 194, 207, 223, 261, 188, 305, 209, 306, 246, 104, 253)
		c.line(0xbb917c, 9, 199, 126, 202, 249)
		c.line(0xbb917c, 9, 105, 187, 304, 182)
	}
	handX, handY := 310., 526.
	switch l.Art {
	case "scarf":
		c.chair()
		if stage == 1 {
			u := ease((t - .4) / 2.2)
			handX, handY = 310+44*u, 526-95*u
		}
	case "stars":
		c.lamp(stage, t)
		if stage > 0 {
			u := ease((t - .25) / 1.7)
			handX, handY = 310+137*u, 526-35*u
		}
	case "snow":
		if stage > 0 {
			dx, dy, a := shakePose(stage, t)
			handX, handY = 591+dx-166*math.Cos(a)-112*math.Sin(a), 374+dy-166*math.Sin(a)+112*math.Cos(a)
		}
	}
	step := math.Max(0, handX-360)
	body := c.move(step, 0, 1, 0)
	c.rabbit(t, handX-step, handY)
	body.Pop()
	if l.Art == "scarf" {
		c.scarf(stage, t)
	}
	if l.Art == "snow" {
		c.globe(stage, t)
	}
}

func (c canvas) rabbit(t, hx, hy float64) {
	const red = 0xb95955
	c.oval(0x9e776f, 216, 627, 128, 17)
	c.line(cream, 29, 151, 571, 124, 610)
	c.line(cream, 29, 236, 572, 234, 612)
	c.oval(cream, 144, 611, 42, 14)
	c.oval(cream, 255, 611, 42, 14)
	c.shape(red, 105, 576, 114, 485, 155, 422, 233, 420, 271, 455, 289, 584)
	c.line(red, 34, 140, 469, 89, 515)
	c.oval(cream, 89, 519, 17, 17)
	c.line(red, 35, 249, 469, hx, hy)
	c.oval(cream, hx, hy, 18, 18)
	c.shape(gold, 131, 441, 246, 434, 254, 458, 137, 466)
	c.shape(gold, 224, 450, 245, 455, 231, 507, 208, 502)
	for _, y := range []float64{497, 535} {
		c.oval(0xf6b6a0, 180, y, 6, 6)
	}
	defer c.move(201, 358+3*math.Sin(t*2), 1, .038*math.Sin(t*1.5)).Pop()
	for _, i := range []float64{-1, 1} {
		ear := c.move(i*53, -55, 1, i*(.15+.043*math.Sin(t*2)))
		c.oval(cream, 0, -57, 33, 102)
		c.oval(0xe9aaa3, 0, -65, 16, 70)
		ear.Pop()
	}
	c.oval(cream, 0, 0, 104, 82)
	for _, i := range []float64{-1, 1} {
		h := 10
		if math.Mod(t+1, 3.7) < .14 {
			h = 2
		}
		c.oval(plum, 10+i*41, -6, 8, h)
		if h > 2 {
			c.oval(0xffffff, 12+i*41, -10, 2, 2)
		}
		c.oval(0xf2ada0, 6+i*68, 18, 16, 8)
	}
	c.shape(0xb86562, 0, 9, 22, 9, 11, 21)
	c.line(plum, 5, -7, 32, 11, 40)
	c.line(plum, 5, 11, 40, 29, 30)
}

func (c canvas) chair() {
	c.oval(0xcaac98, 528, 646, 165, 25)
	for _, x := range []float64{465, 591} {
		c.line(0x98695b, 22, x, 420, x+17, 623)
	}
	c.shape(0xc59576, 447, 419, 598, 412, 605, 486, 454, 495)
	for _, y := range []float64{440, 468} {
		c.line(0xae7f68, 5, 464, y, 583, y-6)
	}
	c.shape(0xdbad88, 450, 536, 592, 529, 624, 561, 427, 571)
	c.shape(0xae7f68, 427, 571, 624, 561, 622, 582, 430, 591)
	c.line(0x98695b, 22, 445, 592, 435, 649)
	c.line(0x98695b, 22, 607, 582, 609, 645)
	c.shape(0xc59576, 639, 299, 807, 295, 811, 329, 643, 334)
	for _, x := range []float64{671, 721, 773} {
		c.line(0x8c6470, 8, x, 320, x, 353)
		c.line(0x8c6470, 8, x, 353, x+14, 347)
	}
}
func (c canvas) scarf(stage int, t float64) {
	x, y, a := 517., 432., -.05
	if stage == 1 {
		u := ease((t - .4) / 2.2)
		x, y, a = 517-142*u, 432+10*u-42*math.Sin(math.Pi*u), -.26*u
		c.line(coral, 6, 595, 360, 682, 333)
		c.line(coral, 6, 667, 321, 683, 333)
		c.line(coral, 6, 683, 333, 667, 346)
	}
	if stage == 2 {
		x, y, a = 724, 333, .12+.15*math.Sin(t*5)*math.Exp(-t)
	}
	defer c.move(x, y, 1, a).Pop()
	const teal = 0x558490
	c.shape(teal, -31, 6, -13, -22, 11, -18, 35, 15, 46, 139, 11, 148, -1, 44, -20, 103, -56, 92)
	c.oval(teal, 0, 7, 32, 27)
	c.line(gold, 14, -50, 81, -17, 89)
	c.line(gold, 14, 12, 131, 44, 124)
	for i := 0.; i < 3; i++ {
		c.line(teal, 5, -49+i*11, 93+i*3, -54+i*11, 109+i*3)
		c.line(teal, 5, 15+i*12, 144-i*3, 17+i*12, 160-i*3)
	}
}

func (c canvas) lamp(stage int, t float64) {
	light := 0.
	if stage == 1 {
		light = ease((t - 2) / 1.1)
	}
	if stage == 2 {
		light = 1
	}
	c.oval(0x46334e, 599, 625, 218, 26)
	for _, x := range []float64{455, 750} {
		c.line(0xa86560, 25, x, 528, x, 627)
	}
	c.shape(0xe89469, 391, 501, 797, 494, 809, 532, 389, 544)
	if light > 0 {
		fade := paint.PushOpacity(c.Ops, float32(light))
		stars := [...][3]float64{{468, 150, 70}, {111, 108, 30}, {237, 86, 18}, {347, 155, 32}, {595, 85, 20}, {697, 165, 39}, {815, 93, 19}, {573, 224, 25}, {377, 284, 20}, {787, 294, 31}, {90, 271, 15}, {838, 408, 15}, {698, 62, 11}}
		for i, star := range stars {
			k := float64(i)
			x, y, r := star[0], star[1], star[2]
			if i > 0 {
				if stage == 1 {
					continue
				}
				r *= ease((t - .12*k) * 2)
				if r == 0 {
					continue
				}
			}
			c.star(gold, x, y+5*math.Sin(t+k), r*(1+.09*math.Sin(2*t+k)), .22*math.Sin(t+k))
		}
		for i := 0; i < 8; i++ {
			col := theme.RGB(gold)
			col.A = 15
			r := 210 - 12*i
			c.glow(col, 609, 381, r)
		}
		fade.Pop()
	}
	c.oval(0xa35a54, 608, 477, 110, 26)
	c.oval(0xef9466, 608, 397, 105, 98)
	c.shape(0xffb370, 502, 398, 713, 398, 720, 464, 495, 464)
	for i := 0.; i < 3; i++ {
		col := uint32(0x483253)
		if light > 0 {
			col = 0xfff7c0
		}
		c.star(col, 542+67*i, 398+22*math.Cos(i*math.Pi), 25, 0)
	}
	c.line(0x392c45, 7, 525, 486, 441, 486)
	c.oval(0xf77667, 445, 487, 22, 13)
}
func shakePose(stage int, t float64) (float64, float64, float64) {
	if stage != 1 {
		return 0, 0, 0
	}
	shake := ease(t) * (1 - ease((t-9)/5))
	return 21 * shake * math.Sin(t*6), 10 * shake * math.Cos(t*6), .115 * shake * math.Sin(t*6)
}
func (c canvas) globe(stage int, t float64) {
	snow, settle := 0., 0.
	if stage == 1 {
		snow = ease((t - .4) / 2)
	}
	if stage == 2 {
		snow = 1
		settle = ease(t / 8)
	}
	c.oval(0xae876e, 592, 631, 225, 26)
	dx, dy, angle := shakePose(stage, t)
	defer c.move(591+dx, 374+dy, 1, angle).Pop()
	c.oval(cream, 0, 0, 207, 207)
	c.oval(0x477795, 0, 0, 197, 197)
	c.oval(0x81b1bf, 0, 36, 148, 146)
	for _, x := range []float64{-113, 110} {
		c.shape(0x245861, x, -57, x-49, 72, x+49, 72)
		c.shape(0x397970, x, -96, x-38, 0, x+38, 0)
	}
	c.shape(0xfac278, -73, 4, 0, -66, 73, 4, 73, 120, -73, 120)
	c.shape(0xc74845, -98, 5, 0, -87, 98, 5, 77, 19, 0, -50, -77, 19)
	c.shape(0x814951, -25, 121, -25, 46, 25, 46, 25, 121)
	c.oval(gold, 12, 83, 5, 5)
	c.oval(0xe5f4f6, 0, 129, 132, 45)
	for i := 0.; i < 84; i++ {
		phase := t
		if stage == 2 {
			phase = 14 + 1 - math.Exp(-t)
		}
		a := i*2.39996 + phase*.32
		r := 180 * math.Sqrt((i+.5)/84)
		u := snow * (1 - ease((settle-.3*math.Mod(i*.37, 1))/.7))
		x := (1-u)*(math.Mod(i*63, 210)-105) + u*r*math.Cos(a)
		y := (1-u)*(118+16*math.Sin(i)) + u*r*math.Sin(a)
		c.oval(0xffffff, x, y, 4, 4)
	}
	if settle > 0 {
		for _, i := range []float64{-1, 1} {
			c.line(cream, 19*settle, 0, -88, 92*i, 0)
		}
	}
	c.oval(0xe1f8fb, -128, -101, 10, 20)
	c.shape(0xb85c48, -143, 157, 143, 157, 179, 248, -179, 248)
	c.line(gold, 9, -170, 229, 170, 229)
	c.star(gold, 0, 193, 25, 0)
}
func (c canvas) glow(col color.NRGBA, x, y, r int) {
	paint.FillShape(c.Ops, col, clip.Ellipse(image.Rect(x-r, y-r, x+r, y+r)).Op(c.Ops))
}
