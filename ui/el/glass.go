package el

import (
	"image"
	"image/color"
	"runtime"

	"github.com/dyike/keel/gio/f32"
	"github.com/dyike/keel/gio/op/clip"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/theme"
)

// GlassStyle selects the optical treatment of a Liquid Glass element surface.
type GlassStyle uint8

const (
	GlassNone GlassStyle = iota
	GlassRegular
	GlassClear
	GlassProminent
	GlassBackdropBlur
	GlassScrollEdgeSoft
	GlassScrollEdgeHard
)

// GlassSurface configures a control-level Liquid Glass material drawn over
// the window backdrop or underlying UI content.
type GlassSurface struct {
	Style      GlassStyle
	Tint       color.NRGBA
	Boost      float32 // 0 normal, >0 hover/active specular lift
	Clarity    float32 // 0..1 clarity on large panes (>100dp, full effect at 200dp)
	BlurRadius float32 // backdrop blur radius in dp (for GlassBackdropBlur)
	MaskStart  float32 // vertical fade mask start 0..1 (equal to MaskEnd disables mask)
	MaskEnd    float32 // vertical fade mask end 0..1
	Spacing    float32 // merge proximity in dp for native NSGlassEffectContainerView (0 = default)
	HasSpec    bool    // true when SpecX/SpecY carry a pointer/touch highlight focus
	SpecX      float32 // normalized 0..1 within the element
	SpecY      float32
}

func (e *engine) nativeGlassWindow() core.NativeGlassControls {
	if e.opaqueBackdrop {
		return nil
	}
	w, ok := core.CurrentWindow().(core.NativeGlassControls)
	if !ok || !w.NativeGlassEnabled() {
		return nil
	}
	return w
}

func (e *engine) paintGlassShadow(st Style, rect image.Rectangle, radius corners) {
	style := st.glassStyle()
	if rect.Empty() || style == GlassNone ||
		style == GlassBackdropBlur || style == GlassScrollEdgeSoft || style == GlassScrollEdgeHard ||
		runtime.GOOS == "darwin" || runtime.GOOS == "ios" || runtime.GOOS == "android" || runtime.GOOS == "linux" {
		return
	}
	shadowAlpha := uint8(24)
	if isDarkSurface() {
		shadowAlpha = 56
	}
	e.paintShadow(theme.Elevation{Blur: 10, Offset: 3}, color.NRGBA{R: 15, G: 23, B: 42, A: shadowAlpha}, 4, rect, radius)
}

func isDarkSurface() bool {
	bg := theme.Bg
	// Perceived luminance (Rec. 601).
	return int(bg.R)*299+int(bg.G)*587+int(bg.B)*114 < 128*1000
}

func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func (e *engine) paintGlass(st Style, rect image.Rectangle, radius corners, interactive, pressed bool) {
	if rect.Empty() || st.glassStyle() == GlassNone {
		return
	}
	ops := e.gtx.Ops
	g := st.extra.glass
	dark := isDarkSurface()
	boost := g.Boost
	if boost < 0 {
		boost = 0
	} else if boost > 1 {
		boost = 1
	}
	if pressed && boost < 0.85 {
		boost = 0.85
	}

	// Native macOS 26+ NSGlassEffectView + NSGlassEffectContainerView path:
	// register the control's visible window-space rect so AppKit renders the
	// genuine Liquid Glass lens behind the transparent Gio Metal layer.
	if g.Style != GlassBackdropBlur && g.Style != GlassScrollEdgeSoft && g.Style != GlassScrollEdgeHard {
		if nw := e.nativeGlassWindow(); nw != nil {
			abs := image.Rectangle{Min: e.origin, Max: e.origin.Add(rect.Size())}.Intersect(e.visible)
			if !abs.Empty() {
				scale := e.gtx.Metric.PxPerDp
				if scale <= 0 {
					scale = 1
				}
				regStyle := core.GlassRegionRegular
				if g.Style == GlassClear {
					regStyle = core.GlassRegionClear
				}
				tint := g.Tint
				if g.Style == GlassProminent && tint.A == 0 {
					tint = theme.Primary
				}
				nw.AddGlassRegion(core.GlassRegion{
					X:            float32(abs.Min.X) / scale,
					Y:            float32(abs.Min.Y) / scale,
					Width:        float32(abs.Dx()) / scale,
					Height:       float32(abs.Dy()) / scale,
					CornerRadius: float32(radius.max()) / scale,
					Style:        regStyle,
					Tint:         tint,
					Interactive:  interactive,
					Spacing:      g.Spacing,
				})
			}
			// Subtle hover/active specular lift over the native glass so interactive
			// state remains crisp on both macOS 26 and macOS 27.
			if boost > 0 {
				bodyClip := radius.rrect(rect).Push(ops)
				liftA := clampByte(int(boost * 26))
				paint.ColorOp{Color: color.NRGBA{R: 255, G: 255, B: 255, A: liftA}}.Add(ops)
				paint.PaintOp{}.Add(ops)
				bodyClip.Pop()
			}
			return
		}
	}

	// GPU backdrop-refracting Liquid Glass pass on Metal (macOS / iOS / iPadOS)
	// and Vulkan (Android / Linux).
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" || runtime.GOOS == "android" || runtime.GOOS == "linux" {
		scale := e.gtx.Metric.PxPerDp
		if scale <= 0 {
			scale = 1
		}
		radii := [4]float32{
			float32(radius[0]),
			float32(radius[1]),
			float32(radius[2]),
			float32(radius[3]),
		}

		// Backdrop blur and scroll edge modes (no refractive bezel or rim).
		switch g.Style {
		case GlassBackdropBlur:
			blurDp := g.BlurRadius
			if blurDp <= 0 {
				blurDp = 8
			}
			paint.GlassOp{
				Rect:       rect,
				Radii:      radii,
				Blur:       blurDp * scale,
				ToneLow:    0,
				ToneHigh:   1,
				ToneCurve:  1,
				Saturation: 1,
				Tint:       g.Tint,
				MaskStart:  g.MaskStart,
				MaskEnd:    g.MaskEnd,
			}.Add(ops)
			return
		case GlassScrollEdgeSoft:
			scrim := color.NRGBA{R: 255, G: 255, B: 255, A: 140}
			if dark {
				scrim = color.NRGBA{R: 11, G: 16, B: 32, A: 165}
			}
			if g.Tint.A > 0 {
				scrim = g.Tint
			}
			paint.GlassOp{
				Rect:       rect,
				Radii:      radii,
				Blur:       5.5 * scale,
				ToneLow:    0,
				ToneHigh:   1,
				ToneCurve:  1,
				Saturation: 1,
				Tint:       scrim,
				MaskStart:  0.0,
				MaskEnd:    1.0,
			}.Add(ops)
			return
		case GlassScrollEdgeHard:
			scrim := color.NRGBA{R: 255, G: 255, B: 255, A: 120}
			if dark {
				scrim = color.NRGBA{R: 11, G: 16, B: 32, A: 145}
			}
			if g.Tint.A > 0 {
				scrim = g.Tint
			}
			paint.GlassOp{
				Rect:       rect,
				Radii:      radii,
				Blur:       8.0 * scale,
				ToneLow:    0,
				ToneHigh:   1,
				ToneCurve:  1,
				Saturation: 1,
				Tint:       scrim,
			}.Add(ops)
			return
		}

		drawRect := rect
		if interactive && pressed {
			gx := int(2.6*scale + 0.5)
			gy := int(1.6*scale + 0.5)
			drawRect = image.Rect(rect.Min.X-gx, rect.Min.Y-gy, rect.Max.X+gx, rect.Max.Y+gy)
		}
		minDimPx := float32(min(drawRect.Dx(), drawRect.Dy()))
		minDimDp := minDimPx / scale
		bezelDp := min(float32(36.0), minDimDp*0.5)
		blurDp := min(max(minDimDp*0.035, 1.0), 10.0)
		clarity := min(max(g.Clarity, 0), 1)
		clarityW := float32(0)
		if clarity > 0 && minDimDp > 100 {
			clarityW = min((minDimDp-100)/100.0, 1.0) * clarity
		}
		gop := paint.GlassOp{
			Rect:       drawRect,
			Radii:      radii,
			Bezel:      bezelDp * scale,
			Refraction: 1.6 * bezelDp * scale,
			Rim:        min(0.35+0.24*boost, 1.0),
			RimWidth:   1.0, // crisp 1-pixel specular hairline
			LightX:     0.0,
			LightY:     1.0,
		}
		switch g.Style {
		case GlassProminent:
			tint := g.Tint
			if tint.A == 0 {
				tint = theme.Primary
			}
			// Preserve subtle glass refraction and specular rim through the tint.
			a := float32(tint.A) / 255.0 * 0.88 * (1.0 + 0.1*boost)
			if a > 1 {
				a = 1
			}
			tint.A = clampByte(int(a*255.0 + 0.5))
			gop.Blur = blurDp * scale
			if dark {
				gop.ToneLow, gop.ToneHigh, gop.ToneCurve, gop.Saturation = 0.15, 0.51, 2.0, 2.2
			} else {
				gop.ToneLow, gop.ToneHigh, gop.ToneCurve, gop.Saturation = 0.541, 1.0, 1.2, 1.0
			}
			gop.Tint = tint
		case GlassClear:
			gop.Blur = 1.0 * scale
			gop.ToneLow, gop.ToneHigh, gop.ToneCurve, gop.Saturation = 0.125, 1.082, 1.0, 1.0
			gop.Tint = g.Tint
		default: // GlassRegular
			effBlur := blurDp*(1.0-0.88*clarityW) + 0.6*clarityW
			gop.Blur = effBlur * scale
			var tLow, tHigh, tCurve, tSat float32
			if dark {
				tLow = min(0.15+0.025*boost, 1.0)
				tHigh = min(0.51+0.025*boost, 1.0)
				tCurve = 2.0
				tSat = 2.2
			} else {
				tLow = min(0.541+0.025*boost, 1.0)
				tHigh = 1.0
				tCurve = 1.2
				tSat = 1.0
			}
			if clarityW > 0 {
				tLow = tLow*(1.0-clarityW) + 0.125*clarityW
				tHigh = tHigh*(1.0-clarityW) + 1.082*clarityW
				tCurve = tCurve*(1.0-clarityW) + 1.0*clarityW
				tSat = tSat*(1.0-clarityW) + 1.0*clarityW
			}
			gop.ToneLow, gop.ToneHigh, gop.ToneCurve, gop.Saturation = tLow, tHigh, tCurve, tSat
			if g.Tint.A > 0 {
				tint := g.Tint
				a := float32(tint.A) / 255.0 * 0.88 * (1.0 + 0.1*boost)
				if a > 1 {
					a = 1
				}
				tint.A = clampByte(int(a*255.0 + 0.5))
				gop.Tint = tint
			}
		}
		gop.Add(ops)
		return
	}

	w, h := float32(rect.Dx()), float32(rect.Dy())
	topPt := f32.Pt(float32(rect.Min.X), float32(rect.Min.Y))
	botPt := f32.Pt(float32(rect.Min.X), float32(rect.Max.Y))

	// Non-Metal fallback for backdrop blur and scroll-edge scrims: draw a clean
	// fade without card borders, specular sheen, or elevation shadows.
	switch g.Style {
	case GlassScrollEdgeSoft, GlassScrollEdgeHard, GlassBackdropBlur:
		bodyClip := radius.rrect(rect).Push(ops)
		base := g.Tint
		if base.A == 0 {
			base = theme.Bg
			switch g.Style {
			case GlassScrollEdgeSoft:
				base.A = 230
			case GlassScrollEdgeHard:
				base.A = 210
			default:
				base.A = 180
			}
		}
		if g.Style == GlassScrollEdgeSoft {
			fade := base
			fade.A = 0
			paint.LinearGradientOp{Stop1: topPt, Stop2: botPt, Color1: base, Color2: fade}.Add(ops)
			paint.PaintOp{}.Add(ops)
		} else if g.Style == GlassBackdropBlur && g.MaskStart != g.MaskEnd {
			startPt := f32.Pt(float32(rect.Min.X), float32(rect.Min.Y)+h*g.MaskStart)
			endPt := f32.Pt(float32(rect.Min.X), float32(rect.Min.Y)+h*g.MaskEnd)
			fade := base
			fade.A = 0
			paint.LinearGradientOp{Stop1: startPt, Stop2: endPt, Color1: base, Color2: fade}.Add(ops)
			paint.PaintOp{}.Add(ops)
		} else {
			paint.ColorOp{Color: base}.Add(ops)
			paint.PaintOp{}.Add(ops)
		}
		bodyClip.Pop()
		return
	}

	// 2. Translucent glass body gradient.
	bodyClip := radius.rrect(rect).Push(ops)
	darkTint := g.Style != GlassProminent && g.Tint.A > 0 &&
		int(g.Tint.R)*299+int(g.Tint.G)*587+int(g.Tint.B)*114 < 128*1000
	var cTop, cBot color.NRGBA
	switch {
	case g.Style == GlassProminent:
		tint := g.Tint
		if tint.A == 0 {
			tint = theme.Primary
		}
		lift := int(boost * 24)
		cTop = color.NRGBA{
			R: clampByte(int(tint.R) + 22 + lift),
			G: clampByte(int(tint.G) + 22 + lift),
			B: clampByte(int(tint.B) + 22 + lift),
			A: clampByte(218 + int(boost*22)),
		}
		cBot = color.NRGBA{
			R: clampByte(int(tint.R) - 10 + lift/2),
			G: clampByte(int(tint.G) - 10 + lift/2),
			B: clampByte(int(tint.B) - 10 + lift/2),
			A: clampByte(192 + int(boost*24)),
		}
	case darkTint:
		lift := int(boost * 18)
		cTop = color.NRGBA{
			R: clampByte(int(g.Tint.R) + 12 + lift),
			G: clampByte(int(g.Tint.G) + 12 + lift),
			B: clampByte(int(g.Tint.B) + 14 + lift),
			A: clampByte(int(g.Tint.A) + int(boost*20)),
		}
		cBot = color.NRGBA{
			R: clampByte(int(g.Tint.R) + lift/2),
			G: clampByte(int(g.Tint.G) + lift/2),
			B: clampByte(int(g.Tint.B) + lift/2),
			A: clampByte(int(g.Tint.A) - 12 + int(boost*16)),
		}
	case g.Style == GlassClear:
		if dark {
			cTop = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(22 + int(boost*24))}
			cBot = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(10 + int(boost*14))}
		} else {
			cTop = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(108 + int(boost*45))}
			cBot = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(48 + int(boost*32))}
		}
	default: // GlassRegular
		if dark {
			cTop = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(26 + int(boost*22))}
			cBot = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(14 + int(boost*14))}
		} else {
			cTop = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(176 + int(boost*40))}
			cBot = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(108 + int(boost*34))}
		}
	}
	paint.LinearGradientOp{Stop1: topPt, Stop2: botPt, Color1: cTop, Color2: cBot}.Add(ops)
	paint.PaintOp{}.Add(ops)

	// Optional translucent tint wash on Regular/Clear glass (skipped when darkTint already rendered it).
	if g.Style != GlassProminent && !darkTint && g.Tint.A > 0 {
		wash := g.Tint
		maxA := uint8(72)
		if dark {
			maxA = 36
		}
		if wash.A > maxA {
			wash.A = maxA
		}
		paint.ColorOp{Color: wash}.Add(ops)
		paint.PaintOp{}.Add(ops)
	}

	// 3. Upper-lens curved specular sheen.
	sheenAlpha := 82 + int(boost*44)
	if dark || darkTint {
		sheenAlpha = 18 + int(boost*22)
	}
	if g.Style == GlassProminent {
		sheenAlpha = 76 + int(boost*40)
	}
	sheenEnd := f32.Pt(float32(rect.Min.X), float32(rect.Min.Y)+h*0.48)
	paint.LinearGradientOp{
		Stop1:  topPt,
		Stop2:  sheenEnd,
		Color1: color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(sheenAlpha)},
		Color2: color.NRGBA{R: 255, G: 255, B: 255, A: 0},
	}.Add(ops)
	paint.PaintOp{}.Add(ops)

	// Interactive pointer glow spot when cursor/touch moves over the glass.
	if g.HasSpec && boost > 0 {
		sx := float32(rect.Min.X) + g.SpecX*w
		sy := float32(rect.Min.Y) + g.SpecY*h
		ex := float32(rect.Min.X) + (1-g.SpecX)*w
		ey := float32(rect.Min.Y) + (1-g.SpecY)*h
		glowA := clampByte(int(boost * 48))
		paint.LinearGradientOp{
			Stop1:  f32.Pt(sx, sy),
			Stop2:  f32.Pt(ex, ey),
			Color1: color.NRGBA{R: 255, G: 255, B: 255, A: glowA},
			Color2: color.NRGBA{R: 255, G: 255, B: 255, A: 0},
		}.Add(ops)
		paint.PaintOp{}.Add(ops)
	}
	bodyClip.Pop()

	// 4. Directional optical specular rim stroke.
	rimW := max(e.dp(1), 1)
	half := rimW / 2
	insetRect := image.Rectangle{
		Min: rect.Min.Add(image.Pt(half, half)),
		Max: rect.Max.Sub(image.Pt(rimW-half, rimW-half)),
	}
	if insetRect.Empty() {
		return
	}
	rimPath := radius.inset(half).rrect(insetRect).Path(ops)
	rimClip := clip.Stroke{Path: rimPath, Width: float32(rimW)}.Op().Push(ops)

	var rimStart, rimEnd f32.Point
	if g.HasSpec {
		rimStart = f32.Pt(float32(rect.Min.X)+g.SpecX*w, float32(rect.Min.Y)+g.SpecY*h)
		rimEnd = f32.Pt(float32(rect.Min.X)+(1-g.SpecX)*w, float32(rect.Min.Y)+(1-g.SpecY)*h)
	} else {
		rimStart = f32.Pt(float32(rect.Min.X)+w*0.15, float32(rect.Min.Y))
		rimEnd = f32.Pt(float32(rect.Min.X)+w*0.85, float32(rect.Max.Y))
	}
	var rimC1, rimC2 color.NRGBA
	switch {
	case g.Style == GlassProminent:
		rimC1 = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(196 + int(boost*45))}
		rimC2 = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(44 + int(boost*24))}
	case dark || darkTint:
		rimC1 = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(64 + int(boost*36))}
		rimC2 = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(16 + int(boost*16))}
	default:
		rimC1 = color.NRGBA{R: 255, G: 255, B: 255, A: clampByte(238 + int(boost*17))}
		rimC2 = color.NRGBA{R: 15, G: 23, B: 42, A: clampByte(34 + int(boost*14))}
	}
	paint.LinearGradientOp{Stop1: rimStart, Stop2: rimEnd, Color1: rimC1, Color2: rimC2}.Add(ops)
	paint.PaintOp{}.Add(ops)
	rimClip.Pop()
}
