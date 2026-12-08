package paint

import (
	"image"
	"image/color"

	"github.com/dyike/keel/gio/internal/ops"
	"github.com/dyike/keel/gio/op"
)

// GlassOp draws a Liquid Glass surface over Rect by sampling, blurring, and
// refracting the framebuffer pixels already rendered behind it.
type GlassOp struct {
	Rect       image.Rectangle // local pixel bounds of the glass surface
	Radii      [4]float32      // corner radii in pixels: NW, NE, SE, SW
	Blur       float32         // backdrop blur radius in pixels
	Bezel      float32         // refractive bezel width in pixels
	Refraction float32         // maximum lens displacement in pixels
	Rim        float32         // directional specular rim strength (0..1)
	RimWidth   float32         // rim falloff width in pixels
	ToneLow    float32         // luminance remap floor
	ToneHigh   float32         // luminance remap ceiling
	ToneCurve  float32         // tone curve exponent
	Saturation float32         // chroma boost factor
	LightX     float32         // normalized rim light direction X
	LightY     float32         // normalized rim light direction Y
	Tint       color.NRGBA     // optional glass tint (A=0 for untinted)
	MaskStart  float32         // optional vertical fade mask start (0..1); equal to MaskEnd disables mask
	MaskEnd    float32         // optional vertical fade mask end (0..1)
}

// Add records the glass operation into o.
func (g GlassOp) Add(o *op.Ops) {
	if g.Rect.Empty() {
		return
	}
	gd := &ops.GlassData{
		Rect:       g.Rect,
		Radii:      g.Radii,
		Blur:       g.Blur,
		Bezel:      g.Bezel,
		Refraction: g.Refraction,
		Rim:        g.Rim,
		RimWidth:   g.RimWidth,
		ToneLow:    g.ToneLow,
		ToneHigh:   g.ToneHigh,
		ToneCurve:  g.ToneCurve,
		Saturation: g.Saturation,
		LightX:     g.LightX,
		LightY:     g.LightY,
		Tint:       g.Tint,
		MaskStart:  g.MaskStart,
		MaskEnd:    g.MaskEnd,
	}
	data := ops.Write1(&o.Internal, ops.TypeGlassLen, gd)
	data[0] = byte(ops.TypeGlass)
}
