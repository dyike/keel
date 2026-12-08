package ops

import (
	"image"
	"image/color"
)

// GlassData carries parameters for a TypeGlass operation between op/paint and gpu.
type GlassData struct {
	Rect       image.Rectangle
	Radii      [4]float32
	Blur       float32
	Bezel      float32
	Refraction float32
	Rim        float32
	RimWidth   float32
	ToneLow    float32
	ToneHigh   float32
	ToneCurve  float32
	Saturation float32
	LightX     float32
	LightY     float32
	Tint       color.NRGBA
	MaskStart  float32
	MaskEnd    float32
}
