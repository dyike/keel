// SPDX-License-Identifier: Unlicense OR MIT

//go:build (linux || freebsd) && !novulkan

package vulkan

import (
	"image"
	"math"
	"unsafe"

	"gioui.org/shader"
	"github.com/dyike/keel/gio/gpu/internal/driver"
)

type blurUniform struct {
	transform [4]float32
	p0        [4]float32 // dirX, dirY, sigma, 0
	p1        [4]float32 // capW, capH, texW, texH
}

type glassUniform struct {
	transform [4]float32
	rect      [4]float32 // x, y, w, h
	clip      [4]float32 // minX, minY, maxX, maxY
	radii     [4]float32 // NW, NE, SE, SW
	p0        [4]float32 // bezel, refraction, rim, rimWidth
	p2        [4]float32 // toneLow, toneHigh, toneCurve, saturation
	p3        [4]float32 // lightX, lightY, packU16(capOriginX, capOriginY), packU16(capW, capH)
	p4        [4]float32 // maskStart, maskEnd, packUnorm4x8(tint), packU16(texW, texH)
}

const (
	blurUniformSize  = int(unsafe.Sizeof(blurUniform{}))
	glassUniformSize = int(unsafe.Sizeof(glassUniform{}))
)

type glassPass struct {
	failed    bool
	blurPipe  *Pipeline
	glassPipe *Pipeline
	uBuf      *Buffer
	texA      *Texture
	texB      *Texture
	texW      int
	texH      int
}

func (g *glassPass) release() {
	if g.texA != nil {
		g.texA.Release()
		g.texA = nil
	}
	if g.texB != nil {
		g.texB.Release()
		g.texB = nil
	}
	if g.blurPipe != nil {
		g.blurPipe.Release()
		g.blurPipe = nil
	}
	if g.glassPipe != nil {
		g.glassPipe.Release()
		g.glassPipe = nil
	}
	if g.uBuf != nil {
		g.uBuf.Release()
		g.uBuf = nil
	}
	*g = glassPass{}
}

func (g *glassPass) ready(b *Backend) bool {
	if g.failed {
		return false
	}
	if g.blurPipe != nil && g.glassPipe != nil && g.uBuf != nil {
		return true
	}
	vsSrc := shader.Sources{
		Name:  "glass_quad",
		SPIRV: glassQuadVertSPIRV,
		Uniforms: shader.UniformsReflection{
			Size: 16,
			Locations: []shader.UniformLocation{
				{Name: "transform", Offset: 0, Size: 16},
			},
		},
	}
	blurFSSrc := shader.Sources{
		Name:  "glass_blur",
		SPIRV: glassBlurFragSPIRV,
		Textures: []shader.TextureBinding{
			{Name: "tex", Binding: 0},
		},
		Uniforms: shader.UniformsReflection{
			Size: 32,
			Locations: []shader.UniformLocation{
				{Name: "p0", Offset: 16, Size: 16},
				{Name: "p1", Offset: 32, Size: 16},
			},
		},
	}
	glassFSSrc := shader.Sources{
		Name:  "glass",
		SPIRV: glassFragSPIRV,
		Textures: []shader.TextureBinding{
			{Name: "tex", Binding: 0},
		},
		Uniforms: shader.UniformsReflection{
			Size: 112,
			Locations: []shader.UniformLocation{
				{Name: "rect", Offset: 16, Size: 16},
				{Name: "clip", Offset: 32, Size: 16},
				{Name: "radii", Offset: 48, Size: 16},
				{Name: "p0", Offset: 64, Size: 16},
				{Name: "p2", Offset: 80, Size: 16},
				{Name: "p3", Offset: 96, Size: 16},
				{Name: "p4", Offset: 112, Size: 16},
			},
		},
	}
	vs, err := b.NewVertexShader(vsSrc)
	if err != nil {
		g.failed = true
		return false
	}
	defer vs.Release()
	blurFS, err := b.NewFragmentShader(blurFSSrc)
	if err != nil {
		g.failed = true
		return false
	}
	defer blurFS.Release()
	glassFS, err := b.NewFragmentShader(glassFSSrc)
	if err != nil {
		g.failed = true
		return false
	}
	defer glassFS.Release()

	blurPipe, err := b.NewPipeline(driver.PipelineDesc{
		VertexShader:   vs,
		FragmentShader: blurFS,
		Topology:       driver.TopologyTriangleStrip,
		PixelFormat:    driver.TextureFormatOutput,
	})
	if err != nil {
		g.failed = true
		return false
	}
	glassPipe, err := b.NewPipeline(driver.PipelineDesc{
		VertexShader:   vs,
		FragmentShader: glassFS,
		Topology:       driver.TopologyTriangleStrip,
		PixelFormat:    driver.TextureFormatOutput,
		BlendDesc: driver.BlendDesc{
			SrcFactor: driver.BlendFactorOne,
			DstFactor: driver.BlendFactorOneMinusSrcAlpha,
		},
	})
	if err != nil {
		blurPipe.Release()
		g.failed = true
		return false
	}
	uBuf, err := b.NewBuffer(driver.BufferBindingUniforms, glassUniformSize)
	if err != nil {
		blurPipe.Release()
		glassPipe.Release()
		g.failed = true
		return false
	}
	g.blurPipe = blurPipe.(*Pipeline)
	g.glassPipe = glassPipe.(*Pipeline)
	g.uBuf = uBuf.(*Buffer)
	return true
}

func (g *glassPass) ensureScratch(b *Backend, w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	if g.texA != nil && g.texB != nil && g.texW >= w && g.texH >= h {
		return true
	}
	nw := max(g.texW, w)
	nh := max(g.texH, h)
	// Round up to 64px to avoid frequent reallocation while resizing.
	nw = (nw + 63) &^ 63
	nh = (nh + 63) &^ 63
	binding := driver.BufferBindingTexture | driver.BufferBindingFramebuffer
	tA, err := b.NewTexture(driver.TextureFormatOutput, nw, nh, driver.FilterLinear, driver.FilterLinear, binding)
	if err != nil {
		return false
	}
	tB, err := b.NewTexture(driver.TextureFormatOutput, nw, nh, driver.FilterLinear, driver.FilterLinear, binding)
	if err != nil {
		tA.Release()
		return false
	}
	if g.texA != nil {
		g.texA.Release()
	}
	if g.texB != nil {
		g.texB.Release()
	}
	g.texA = tA.(*Texture)
	g.texB = tB.(*Texture)
	g.texW, g.texH = nw, nh
	return true
}

func packU16(lo, hi int) float32 {
	if lo < 0 {
		lo = 0
	} else if lo > 0xFFFF {
		lo = 0xFFFF
	}
	if hi < 0 {
		hi = 0
	} else if hi > 0xFFFF {
		hi = 0xFFFF
	}
	return math.Float32frombits(uint32(lo) | (uint32(hi) << 16))
}

func packUnorm4x8(c [4]float32) float32 {
	clampU8 := func(v float32) uint32 {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint32(v*255.0 + 0.5)
	}
	u := clampU8(c[0]) | (clampU8(c[1]) << 8) | (clampU8(c[2]) << 16) | (clampU8(c[3]) << 24)
	return math.Float32frombits(u)
}

// DrawBackdropGlass implements driver.BackdropGlassDevice for Vulkan.
func (b *Backend) DrawBackdropGlass(target driver.Texture, viewport image.Point, p driver.BackdropGlassParams) {
	g := &b.glass
	if target == nil || viewport.X <= 0 || viewport.Y <= 0 || p.Rect.Empty() || p.Clip.Empty() {
		return
	}
	tgt, ok := target.(*Texture)
	if !ok || tgt.format != b.outFormat {
		return
	}
	if !g.ready(b) {
		return
	}
	pad := int(math.Ceil(float64(p.Blur*2.0 + p.Refraction + 4.0)))
	if pad < 4 {
		pad = 4
	}
	bounds := image.Rectangle{Max: viewport}.Intersect(image.Rectangle{Max: image.Pt(tgt.width, tgt.height)})
	capRect := p.Rect.Inset(-pad).Intersect(bounds)
	if capRect.Empty() {
		return
	}
	capW, capH := capRect.Dx(), capRect.Dy()
	if !g.ensureScratch(b, capW, capH) {
		return
	}

	// Finish the active render pass so CmdCopyImage can read target.
	b.EndRenderPass()

	// Copy the padded backdrop region from target into texA.
	b.CopyTexture(g.texA, image.Point{}, target, capRect)

	// Two-pass separable Gaussian blur over the captured region.
	if p.Blur > 0.5 {
		sigma := p.Blur * 0.55
		// Pass 1: horizontal (texA -> texB)
		uH := blurUniform{
			transform: [4]float32{1, 1, 0, 0},
			p0:        [4]float32{1, 0, sigma, 0},
			p1:        [4]float32{float32(capW), float32(capH), float32(g.texW), float32(g.texH)},
		}
		g.uBuf.Upload(unsafe.Slice((*byte)(unsafe.Pointer(&uH)), blurUniformSize))
		b.BeginRenderPass(g.texB, driver.LoadDesc{Action: driver.LoadActionInvalidate})
		b.Viewport(0, 0, capW, capH)
		b.BindPipeline(g.blurPipe)
		b.BindTexture(0, g.texA)
		b.BindUniforms(g.uBuf)
		b.DrawArrays(0, 4)
		b.EndRenderPass()

		// Pass 2: vertical (texB -> texA)
		uV := blurUniform{
			transform: [4]float32{1, 1, 0, 0},
			p0:        [4]float32{0, 1, sigma, 0},
			p1:        [4]float32{float32(capW), float32(capH), float32(g.texW), float32(g.texH)},
		}
		g.uBuf.Upload(unsafe.Slice((*byte)(unsafe.Pointer(&uV)), blurUniformSize))
		b.BeginRenderPass(g.texA, driver.LoadDesc{Action: driver.LoadActionInvalidate})
		b.Viewport(0, 0, capW, capH)
		b.BindPipeline(g.blurPipe)
		b.BindTexture(0, g.texB)
		b.BindUniforms(g.uBuf)
		b.DrawArrays(0, 4)
		b.EndRenderPass()
	}

	// Resume rendering on target preserving previously drawn pixels.
	b.BeginRenderPass(target, driver.LoadDesc{Action: driver.LoadActionKeep})
	b.Viewport(0, 0, viewport.X, viewport.Y)

	// Compute Vulkan NDC quad transform covering p.Rect (y=-1 top, y=+1 bottom).
	vx, vy := 2.0/float32(viewport.X), 2.0/float32(viewport.Y)
	rx, ry := float32(p.Rect.Min.X)*vx-1.0, float32(p.Rect.Min.Y)*vy-1.0
	rw, rh := float32(p.Rect.Dx())*vx, float32(p.Rect.Dy())*vy
	uGlass := glassUniform{
		transform: [4]float32{rw * 0.5, rh * 0.5, rx + rw*0.5, ry + rh*0.5},
		rect:      [4]float32{float32(p.Rect.Min.X), float32(p.Rect.Min.Y), float32(p.Rect.Dx()), float32(p.Rect.Dy())},
		clip:      [4]float32{float32(p.Clip.Min.X), float32(p.Clip.Min.Y), float32(p.Clip.Max.X), float32(p.Clip.Max.Y)},
		radii:     p.Radii,
		p0:        [4]float32{p.Bezel, p.Refraction, p.Rim, p.RimWidth},
		p2:        [4]float32{p.ToneLow, p.ToneHigh, p.ToneCurve, p.Saturation},
		p3:        [4]float32{p.LightX, p.LightY, packU16(capRect.Min.X, capRect.Min.Y), packU16(capW, capH)},
		p4:        [4]float32{p.MaskStart, p.MaskEnd, packUnorm4x8(p.Tint), packU16(g.texW, g.texH)},
	}
	g.uBuf.Upload(unsafe.Slice((*byte)(unsafe.Pointer(&uGlass)), glassUniformSize))
	b.BindPipeline(g.glassPipe)
	b.BindTexture(0, g.texA)
	b.BindUniforms(g.uBuf)
	b.DrawArrays(0, 4)
}
