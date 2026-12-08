// SPDX-License-Identifier: Unlicense OR MIT

package metal

import (
	"image"
	"math"
	"unsafe"

	"github.com/dyike/keel/gio/gpu/internal/driver"
)

const glassSource = `
#include <metal_stdlib>
using namespace metal;

struct GlassUniform {
	float4 transform; // clip-space scale.xy, offset.zw
	float4 rect;      // screen pixel rect: x, y, w, h
	float4 clip;      // screen pixel clip: minX, minY, maxX, maxY
	float4 radii;     // corner radii in pixels: NW, NE, SE, SW
	float4 p0;        // glass: bezel, refraction, rim, rimWidth | blur: dirX, dirY, sigma, 0
	float4 p1;        // glass: tint.rgba
	float4 p2;        // glass: toneLow, toneHigh, toneCurve, saturation
	float4 p3;        // glass: lightX, lightY, capOriginX, capOriginY
	float4 p4;        // capW, capH, texW, texH
	float4 p5;        // maskStart, maskEnd, 0, 0
};

struct GlassVaryings {
	float4 pos       [[position]];
	float4 rect      [[flat]];
	float4 clip      [[flat]];
	float4 radii     [[flat]];
	float4 p0        [[flat]];
	float4 p1        [[flat]];
	float4 p2        [[flat]];
	float4 p3        [[flat]];
	float4 p4        [[flat]];
	float4 p5        [[flat]];
};

constant float2 gCorners[4] = {float2(-1, -1), float2(1, -1), float2(-1, 1), float2(1, 1)};

vertex GlassVaryings quad_vert(uint vid [[vertex_id]], uint iid [[instance_id]], const device GlassUniform *u [[buffer(0)]]) {
	GlassUniform g = u[iid];
	float2 p = gCorners[vid] * g.transform.xy + g.transform.zw;
	GlassVaryings out;
	out.pos = float4(p.x, -p.y, 0.0f, 1.0f);
	out.rect = g.rect;
	out.clip = g.clip;
	out.radii = g.radii;
	out.p0 = g.p0;
	out.p1 = g.p1;
	out.p2 = g.p2;
	out.p3 = g.p3;
	out.p4 = g.p4;
	out.p5 = g.p5;
	return out;
}

float sdRoundRect(float2 p, float4 rect, float4 radii) {
	float2 h = rect.zw * 0.5f;
	float2 q = p - rect.xy - h;
	float r = q.x < 0.0f ? (q.y < 0.0f ? radii.x : radii.w) : (q.y < 0.0f ? radii.y : radii.z);
	r = min(r, min(h.x, h.y));
	float2 a = abs(q) - (h - r);
	return length(max(a, float2(0.0f))) + min(max(a.x, a.y), 0.0f) - r;
}

// Snell's law refraction displacement profile across a convex glass bezel (IOR 1.5).
float glassLens(float t, float bezel) {
	if (bezel <= 0.0f || t >= bezel) {
		return 0.0f;
	}
	float u = 1.0f - max(t, 0.0f) / bezel;
	float v = 1.0f - u * u * u * u;
	float a = sqrt(v * sqrt(v));
	float b = u * u * u;
	float n = sqrt(a * a + b * b);
	float s = b / n;
	float c = a / n;
	float st = s / 1.5f;
	float ct = sqrt(1.0f - st * st);
	return (s * ct - c * st) / (c * ct + s * st) / 1.1180340f;
}

float2 glassNormal(float2 p, float4 rect, float4 radii) {
	float2 h = rect.zw * 0.5f;
	float2 q = p - rect.xy - h;
	float r = q.x < 0.0f ? (q.y < 0.0f ? radii.x : radii.w) : (q.y < 0.0f ? radii.y : radii.z);
	r = min(r * 1.5f, min(h.x, h.y));
	float2 a = abs(q) - (h - r);
	if (a.x > 0.0f || a.y > 0.0f) {
		float2 m = max(a, float2(0.0f));
		return sign(q) * m / sqrt(m.x * m.x + m.y * m.y);
	}
	return a.x > a.y ? float2(sign(q.x), 0.0f) : float2(0.0f, sign(q.y));
}

float3 linearToSRGB(float3 c) {
	c = clamp(c, 0.0f, 1.0f);
	float3 lo = c * 12.92f;
	float3 hi = 1.055f * pow(c, float3(1.0f / 2.4f)) - 0.055f;
	return select(hi, lo, c <= 0.0031308f);
}

float3 srgbToLinear(float3 c) {
	c = clamp(c, 0.0f, 1.0f);
	float3 lo = c / 12.92f;
	float3 hi = pow((c + 0.055f) / 1.055f, float3(2.4f));
	return select(hi, lo, c <= 0.04045f);
}

float3 glassTone(float3 c, float4 tone) {
	float l = 0.2126f * c.r + 0.7152f * c.g + 0.0722f * c.b;
	float t = tone.x + (tone.y - tone.x) * (1.0f - pow(max(1.0f - l, 0.0f), tone.z));
	float k = (tone.y - tone.x) * tone.w;
	return clamp(t + (c - l) * k, 0.0f, 1.0f);
}

fragment float4 blur_frag(GlassVaryings in [[stage_in]], array<texture2d<float>, 1> texs [[texture(0)]], array<sampler, 1> smps [[sampler(0)]]) {
	float2 dir = in.p0.xy;
	float sigma = max(in.p0.z, 0.5f);
	float2 capSize = in.p4.xy;
	float2 texSize = in.p4.zw;
	float2 p = in.pos.xy;
	int radius = min(int(ceil(sigma * 2.5f)), 18);
	float inv2s2 = 0.5f / (sigma * sigma);
	float3 acc = float3(0.0f);
	float wsum = 0.0f;
	for (int k = -radius; k <= radius; k++) {
		float w = exp(-float(k * k) * inv2s2);
		float2 sp = clamp(p + dir * float(k), float2(0.5f), capSize - float2(0.5f));
		acc += texs[0].sample(smps[0], sp / texSize).rgb * w;
		wsum += w;
	}
	return float4(acc / max(wsum, 1e-5f), 1.0f);
}

fragment float4 glass_frag(GlassVaryings in [[stage_in]], array<texture2d<float>, 1> texs [[texture(0)]], array<sampler, 1> smps [[sampler(0)]]) {
	float2 p = in.pos.xy;
	if (p.x < in.clip.x || p.y < in.clip.y || p.x > in.clip.z || p.y > in.clip.w) {
		discard_fragment();
	}
	float d = sdRoundRect(p, in.rect, in.radii);
	float alpha = clamp(0.5f - d, 0.0f, 1.0f);
	if (in.p5.x != in.p5.y) {
		float u = (p.y - in.rect.y) / max(in.rect.w, 1.0f);
		float m = clamp((in.p5.y - u) / (in.p5.y - in.p5.x), 0.0f, 1.0f);
		alpha *= m * m * (3.0f - 2.0f * m);
	}
	if (alpha <= 0.0f) {
		discard_fragment();
	}
	float t = max(-d, 0.0f);
	float bezel = in.p0.x;
	float refraction = in.p0.y;
	float rim = in.p0.z;
	float rimWidth = max(in.p0.w, 0.5f);
	float2 n = float2(0.0f);
	if (t < bezel || t < 3.0f * rimWidth) {
		n = glassNormal(p, in.rect, in.radii);
	}
	float2 q = p;
	if (t < bezel) {
		q -= n * (refraction * glassLens(t, bezel));
	}
	float2 capOrigin = in.p3.zw;
	float2 capSize = in.p4.xy;
	float2 texSize = in.p4.zw;
	float2 sp = clamp(q - capOrigin, float2(0.5f), capSize - float2(0.5f));
	float3 sampledLin = texs[0].sample(smps[0], sp / texSize).rgb;
	float3 c = glassTone(linearToSRGB(sampledLin), in.p2);
	float4 tint = in.p1;
	c += (tint.rgb - c) * tint.a;
	if (rim > 0.0f && t < 3.0f * rimWidth) {
		float r = t / rimWidth;
		float a = rim * exp(-r * r);
		float l = abs(n.x * in.p3.x + n.y * in.p3.y);
		c += (l - c) * a;
	}
	float3 outLin = srgbToLinear(c);
	return float4(outLin * alpha, alpha);
}
`

type glassUniform struct {
	transform [4]float32
	rect      [4]float32
	clip      [4]float32
	radii     [4]float32
	p0        [4]float32
	p1        [4]float32
	p2        [4]float32
	p3        [4]float32
	p4        [4]float32
	p5        [4]float32
}

const glassUniformSize = int(unsafe.Sizeof(glassUniform{}))

type glassPass struct {
	failed    bool
	lib       uintptr
	blurPipe  uintptr
	glassPipe uintptr
	format    uintptr
	buf       uintptr
	off       int
	texA      *Texture
	texB      *Texture
	texW      int
	texH      int
}

func (g *glassPass) frameStarted() { g.off = 0 }

func (g *glassPass) release() {
	if g.texA != nil {
		g.texA.Release()
		g.texA = nil
	}
	if g.texB != nil {
		g.texB.Release()
		g.texB = nil
	}
	for _, r := range []uintptr{g.lib, g.blurPipe, g.glassPipe, g.buf} {
		if r != 0 {
			cfRelease(r)
		}
	}
	*g = glassPass{}
}

func (g *glassPass) ready(b *Backend) bool {
	if g.failed {
		return false
	}
	if g.blurPipe != 0 && g.glassPipe != 0 && g.format == b.pixelFmt {
		return true
	}
	if g.lib == 0 {
		g.lib = quadLibrary(b.dev, glassSource)
		if g.lib == 0 {
			g.failed = true
			return false
		}
	}
	if g.blurPipe != 0 {
		cfRelease(g.blurPipe)
	}
	if g.glassPipe != 0 {
		cfRelease(g.glassPipe)
	}
	g.blurPipe = quadPipeline(b.dev, g.lib, "blur_frag", b.pixelFmt)
	g.glassPipe = quadPipeline(b.dev, g.lib, "glass_frag", b.pixelFmt)
	g.format = b.pixelFmt
	if g.blurPipe == 0 || g.glassPipe == 0 {
		g.failed = true
		return false
	}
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

func (g *glassPass) writeUniform(b *Backend, u glassUniform) (uintptr, bool) {
	if g.buf == 0 || g.off+glassUniformSize > len(bufferStore(g.buf)) {
		if g.buf != 0 {
			cfRelease(g.buf)
		}
		size := max(16<<10, 2*(g.off+glassUniformSize))
		g.buf = quadNewBuffer(b.dev, uintptr(size))
		g.off = 0
		if g.buf == 0 {
			g.failed = true
			return 0, false
		}
	}
	off := g.off
	copy(bufferStore(g.buf)[off:], unsafe.Slice((*byte)(unsafe.Pointer(&u)), glassUniformSize))
	g.off += glassUniformSize
	return uintptr(off), true
}

// DrawBackdropGlass implements driver.BackdropGlassDevice for Metal.
func (b *Backend) DrawBackdropGlass(target driver.Texture, viewport image.Point, p driver.BackdropGlassParams) {
	g := &b.glass
	if target == nil || viewport.X <= 0 || viewport.Y <= 0 || p.Rect.Empty() || p.Clip.Empty() {
		return
	}
	if !g.ready(b) {
		return
	}
	pad := int(math.Ceil(float64(p.Blur*2.0 + p.Refraction + 4.0)))
	if pad < 4 {
		pad = 4
	}
	capRect := p.Rect.Inset(-pad).Intersect(image.Rectangle{Max: viewport})
	if capRect.Empty() {
		return
	}
	capW, capH := capRect.Dx(), capRect.Dy()
	if !g.ensureScratch(b, capW, capH) {
		return
	}

	// Finish the active render pass so the blit encoder can read target.
	b.EndRenderPass()

	// Copy the padded backdrop region from target into texA.
	b.CopyTexture(g.texA, image.Point{}, target, capRect)

	// Two-pass separable Gaussian blur over the captured region.
	if p.Blur > 0.5 {
		sigma := p.Blur * 0.55
		// Pass 1: horizontal (texA -> texB)
		uH := glassUniform{
			transform: [4]float32{1, 1, 0, 0},
			p0:        [4]float32{1, 0, sigma, 0},
			p4:        [4]float32{float32(capW), float32(capH), float32(g.texW), float32(g.texH)},
		}
		if offH, ok := g.writeUniform(b, uH); ok {
			b.BeginRenderPass(g.texB, driver.LoadDesc{Action: driver.LoadActionInvalidate})
			b.Viewport(0, 0, capW, capH)
			quadDraw(b.renderEnc, g.blurPipe, g.buf, offH, 1, []uintptr{g.texA.texture}, []uintptr{g.texA.sampler})
			b.EndRenderPass()
		}
		// Pass 2: vertical (texB -> texA)
		uV := glassUniform{
			transform: [4]float32{1, 1, 0, 0},
			p0:        [4]float32{0, 1, sigma, 0},
			p4:        [4]float32{float32(capW), float32(capH), float32(g.texW), float32(g.texH)},
		}
		if offV, ok := g.writeUniform(b, uV); ok {
			b.BeginRenderPass(g.texA, driver.LoadDesc{Action: driver.LoadActionInvalidate})
			b.Viewport(0, 0, capW, capH)
			quadDraw(b.renderEnc, g.blurPipe, g.buf, offV, 1, []uintptr{g.texB.texture}, []uintptr{g.texB.sampler})
			b.EndRenderPass()
		}
	}

	// Resume rendering on target preserving previously drawn pixels.
	b.BeginRenderPass(target, driver.LoadDesc{Action: driver.LoadActionKeep})
	b.Viewport(0, 0, viewport.X, viewport.Y)

	// Compute clip-space quad transform covering p.Rect.
	vx, vy := 2.0/float32(viewport.X), 2.0/float32(viewport.Y)
	rx, ry := float32(p.Rect.Min.X)*vx-1.0, float32(p.Rect.Min.Y)*vy-1.0
	rw, rh := float32(p.Rect.Dx())*vx, float32(p.Rect.Dy())*vy
	uGlass := glassUniform{
		transform: [4]float32{rw * 0.5, rh * 0.5, rx + rw*0.5, ry + rh*0.5},
		rect:      [4]float32{float32(p.Rect.Min.X), float32(p.Rect.Min.Y), float32(p.Rect.Dx()), float32(p.Rect.Dy())},
		clip:      [4]float32{float32(p.Clip.Min.X), float32(p.Clip.Min.Y), float32(p.Clip.Max.X), float32(p.Clip.Max.Y)},
		radii:     p.Radii,
		p0:        [4]float32{p.Bezel, p.Refraction, p.Rim, p.RimWidth},
		p1:        p.Tint,
		p2:        [4]float32{p.ToneLow, p.ToneHigh, p.ToneCurve, p.Saturation},
		p3:        [4]float32{p.LightX, p.LightY, float32(capRect.Min.X), float32(capRect.Min.Y)},
		p4:        [4]float32{float32(capW), float32(capH), float32(g.texW), float32(g.texH)},
		p5:        [4]float32{p.MaskStart, p.MaskEnd, 0, 0},
	}
	if offG, ok := g.writeUniform(b, uGlass); ok {
		quadDraw(b.renderEnc, g.glassPipe, g.buf, offG, 1, []uintptr{g.texA.texture}, []uintptr{g.texA.sampler})
	}
}
