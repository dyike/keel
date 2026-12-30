// SPDX-License-Identifier: Unlicense OR MIT

package opengl

import (
	"image"
	"math"

	"github.com/dyike/keel/gio/gpu/internal/driver"
	"github.com/dyike/keel/gio/internal/byteslice"
	"github.com/dyike/keel/gio/internal/gl"
)

const glassVertSrc = `
#ifdef GL_ES
precision highp float;
#endif
attribute vec2 pos;
uniform vec4 uTransform;
void main() {
	vec2 p = pos * uTransform.xy + uTransform.zw;
	gl_Position = vec4(p.x, -p.y, 0.0, 1.0);
}
`

const glassBlurFragSrc = `
#ifdef GL_ES
precision highp float;
#endif
uniform sampler2D uTex;
uniform vec4 uP0; // dirX, dirY, sigma, 0
uniform vec4 uP1; // capW, capH, texW, texH

void main() {
	vec2 dir = uP0.xy;
	float sigma = max(uP0.z, 0.5);
	vec2 capSize = uP1.xy;
	vec2 texSize = uP1.zw;
	vec2 p = gl_FragCoord.xy;
	int radius = int(min(ceil(sigma * 2.5), 18.0));
	float inv2s2 = 0.5 / (sigma * sigma);
	vec3 acc = vec3(0.0);
	float wsum = 0.0;
	for (int k = -18; k <= 18; k++) {
		if (k < -radius || k > radius) {
			continue;
		}
		float fk = float(k);
		float w = exp(-(fk * fk) * inv2s2);
		vec2 sp = clamp(p + dir * fk, vec2(0.5), capSize - vec2(0.5));
		acc += texture2D(uTex, sp / texSize).rgb * w;
		wsum += w;
	}
	gl_FragColor = vec4(acc / max(wsum, 1e-5), 1.0);
}
`

const glassFragSrc = `
#ifdef GL_ES
precision highp float;
#endif
uniform sampler2D uTex;
uniform vec4 uRect;  // x, y, w, h (top-down)
uniform vec4 uClip;  // minX, minY, maxX, maxY (top-down)
uniform vec4 uRadii; // NW, NE, SE, SW
uniform vec4 uP0;    // bezel, refraction, rim, rimWidth
uniform vec4 uP1;    // tint.rgba
uniform vec4 uP2;    // toneLow, toneHigh, toneCurve, saturation
uniform vec4 uP3;    // lightX, lightY, capOriginX, capOriginY
uniform vec4 uP4;    // capW, capH, texW, texH
uniform vec4 uP5;    // maskStart, maskEnd, viewportH, 0

float sdRoundRect(vec2 p, vec4 rect, vec4 radii) {
	vec2 h = rect.zw * 0.5;
	vec2 q = p - rect.xy - h;
	float r = q.x < 0.0 ? (q.y < 0.0 ? radii.x : radii.w) : (q.y < 0.0 ? radii.y : radii.z);
	r = min(r, min(h.x, h.y));
	vec2 a = abs(q) - (h - r);
	return length(max(a, vec2(0.0))) + min(max(a.x, a.y), 0.0) - r;
}

float glassLens(float t, float bezel) {
	if (bezel <= 0.0 || t >= bezel) {
		return 0.0;
	}
	float u = 1.0 - max(t, 0.0) / bezel;
	float v = 1.0 - u * u * u * u;
	float a = sqrt(v * sqrt(v));
	float b = u * u * u;
	float n = sqrt(a * a + b * b);
	float s = b / n;
	float c = a / n;
	float st = s / 1.5;
	float ct = sqrt(1.0 - st * st);
	return (s * ct - c * st) / (c * ct + s * st) / 1.1180340;
}

vec2 glassNormal(vec2 p, vec4 rect, vec4 radii) {
	vec2 h = rect.zw * 0.5;
	vec2 q = p - rect.xy - h;
	float r = q.x < 0.0 ? (q.y < 0.0 ? radii.x : radii.w) : (q.y < 0.0 ? radii.y : radii.z);
	r = min(r * 1.5, min(h.x, h.y));
	vec2 a = abs(q) - (h - r);
	if (a.x > 0.0 || a.y > 0.0) {
		vec2 m = max(a, vec2(0.0));
		return sign(q) * m / sqrt(m.x * m.x + m.y * m.y);
	}
	return a.x > a.y ? vec2(sign(q.x), 0.0) : vec2(0.0, sign(q.y));
}

vec3 linearToSRGB(vec3 c) {
	c = clamp(c, 0.0, 1.0);
	vec3 lo = c * 12.92;
	vec3 hi = 1.055 * pow(c, vec3(1.0 / 2.4)) - 0.055;
	return vec3(
		c.r <= 0.0031308 ? lo.r : hi.r,
		c.g <= 0.0031308 ? lo.g : hi.g,
		c.b <= 0.0031308 ? lo.b : hi.b
	);
}

vec3 srgbToLinear(vec3 c) {
	c = clamp(c, 0.0, 1.0);
	vec3 lo = c / 12.92;
	vec3 hi = pow((c + 0.055) / 1.055, vec3(2.4));
	return vec3(
		c.r <= 0.04045 ? lo.r : hi.r,
		c.g <= 0.04045 ? lo.g : hi.g,
		c.b <= 0.04045 ? lo.b : hi.b
	);
}

vec3 glassTone(vec3 c, vec4 tone) {
	float l = 0.2126 * c.r + 0.7152 * c.g + 0.0722 * c.b;
	float t = tone.x + (tone.y - tone.x) * (1.0 - pow(max(1.0 - l, 0.0), tone.z));
	float k = (tone.y - tone.x) * tone.w;
	return clamp(t + (c - l) * k, 0.0, 1.0);
}

void main() {
	vec2 p = vec2(gl_FragCoord.x, uP5.z - gl_FragCoord.y);
	if (p.x < uClip.x || p.y < uClip.y || p.x > uClip.z || p.y > uClip.w) {
		discard;
	}
	float d = sdRoundRect(p, uRect, uRadii);
	float alpha = clamp(0.5 - d, 0.0, 1.0);
	if (uP5.x != uP5.y) {
		float u = (p.y - uRect.y) / max(uRect.w, 1.0);
		float m = clamp((uP5.y - u) / (uP5.y - uP5.x), 0.0, 1.0);
		alpha *= m * m * (3.0 - 2.0 * m);
	}
	if (alpha <= 0.0) {
		discard;
	}
	float t = max(-d, 0.0);
	float bezel = uP0.x;
	float refraction = uP0.y;
	float rim = uP0.z;
	float rimWidth = max(uP0.w, 0.5);
	vec2 n = vec2(0.0);
	if (t < bezel || t < 3.0 * rimWidth) {
		n = glassNormal(p, uRect, uRadii);
	}
	vec2 q = p;
	if (t < bezel) {
		q -= n * (refraction * glassLens(t, bezel));
	}
	vec2 capOrigin = uP3.zw;
	vec2 capSize = uP4.xy;
	vec2 texSize = uP4.zw;
	// Map top-down pixel coordinate q into OpenGL bottom-up captured texture coordinates.
	vec2 sp = vec2(q.x - capOrigin.x, (capOrigin.y + capSize.y) - q.y);
	sp = clamp(sp, vec2(0.5), capSize - vec2(0.5));
	vec3 sampledLin = texture2D(uTex, sp / texSize).rgb;
	vec3 c = glassTone(linearToSRGB(sampledLin), uP2);
	vec4 tint = uP1;
	c += (tint.rgb - c) * tint.a;
	if (rim > 0.0 && t < 3.0 * rimWidth) {
		float r = t / rimWidth;
		float a = rim * exp(-r * r);
		float l = abs(n.x * uP3.x + n.y * uP3.y);
		c += (l - c) * a;
	}
	vec3 outLin = srgbToLinear(c);
	gl_FragColor = vec4(outLin * alpha, alpha);
}
`

type glassPass struct {
	failed    bool
	readyFlag bool
	quad      gl.Buffer
	blurProg  gl.Program
	glassProg gl.Program

	blurTransform gl.Uniform
	blurP0        gl.Uniform
	blurP1        gl.Uniform

	glassTransform gl.Uniform
	glassRect      gl.Uniform
	glassClip      gl.Uniform
	glassRadii     gl.Uniform
	glassP0        gl.Uniform
	glassP1        gl.Uniform
	glassP2        gl.Uniform
	glassP3        gl.Uniform
	glassP4        gl.Uniform
	glassP5        gl.Uniform

	texA *texture
	texB *texture
	texW int
	texH int
}

func (g *glassPass) trimScratch() {
	if g.texA != nil {
		g.texA.Release()
		g.texA = nil
	}
	if g.texB != nil {
		g.texB.Release()
		g.texB = nil
	}
	g.texW, g.texH = 0, 0
}

// TrimScratch frees rebuildable OpenGL scratch FBOs (Liquid Glass blur targets
// and emulated sRGB FBO) while keeping compiled shader programs alive.
// Calling Flush ensures mobile tile-based GPUs (Mali/Adreno) immediately
// release the deleted backing stores instead of holding GL mtrack until a
// future frame.
func (b *Backend) TrimScratch() {
	b.glass.trimScratch()
	if b.sRGBFBO != nil {
		b.sRGBFBO.Release()
		b.sRGBFBO = nil
	}
	if b.funcs != nil {
		b.funcs.Flush()
	}
}

func (g *glassPass) release(b *Backend) {
	if g.texA != nil {
		g.texA.Release()
		g.texA = nil
	}
	if g.texB != nil {
		g.texB.Release()
		g.texB = nil
	}
	if g.blurProg.Valid() {
		b.glstate.deleteProgram(b.funcs, g.blurProg)
	}
	if g.glassProg.Valid() {
		b.glstate.deleteProgram(b.funcs, g.glassProg)
	}
	if g.readyFlag {
		b.glstate.deleteBuffer(b.funcs, g.quad)
	}
	*g = glassPass{}
}

func (g *glassPass) ready(b *Backend) bool {
	if g.failed {
		return false
	}
	if g.readyFlag {
		return true
	}
	f := b.funcs
	blurProg, err := gl.CreateProgram(f, glassVertSrc, glassBlurFragSrc, []string{"pos"})
	if err != nil {
		g.failed = true
		return false
	}
	glassProg, err := gl.CreateProgram(f, glassVertSrc, glassFragSrc, []string{"pos"})
	if err != nil {
		b.glstate.deleteProgram(f, blurProg)
		g.failed = true
		return false
	}
	g.blurProg = blurProg
	g.glassProg = glassProg

	b.glstate.useProgram(f, blurProg)
	f.Uniform1i(f.GetUniformLocation(blurProg, "uTex"), 0)
	g.blurTransform = f.GetUniformLocation(blurProg, "uTransform")
	g.blurP0 = f.GetUniformLocation(blurProg, "uP0")
	g.blurP1 = f.GetUniformLocation(blurProg, "uP1")

	b.glstate.useProgram(f, glassProg)
	f.Uniform1i(f.GetUniformLocation(glassProg, "uTex"), 0)
	g.glassTransform = f.GetUniformLocation(glassProg, "uTransform")
	g.glassRect = f.GetUniformLocation(glassProg, "uRect")
	g.glassClip = f.GetUniformLocation(glassProg, "uClip")
	g.glassRadii = f.GetUniformLocation(glassProg, "uRadii")
	g.glassP0 = f.GetUniformLocation(glassProg, "uP0")
	g.glassP1 = f.GetUniformLocation(glassProg, "uP1")
	g.glassP2 = f.GetUniformLocation(glassProg, "uP2")
	g.glassP3 = f.GetUniformLocation(glassProg, "uP3")
	g.glassP4 = f.GetUniformLocation(glassProg, "uP4")
	g.glassP5 = f.GetUniformLocation(glassProg, "uP5")

	g.quad = f.CreateBuffer()
	b.glstate.bindBuffer(f, gl.ARRAY_BUFFER, g.quad)
	coords := byteslice.Slice([]float32{
		-1, -1,
		+1, -1,
		-1, +1,
		+1, +1,
	})
	f.BufferData(gl.ARRAY_BUFFER, len(coords), gl.STATIC_DRAW, coords)
	g.readyFlag = true
	return true
}

func (g *glassPass) ensureScratch(b *Backend, w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	reqW := (w + 63) &^ 63
	reqH := (h + 63) &^ 63
	if g.texA != nil && g.texB != nil && g.texW >= w && g.texH >= h {
		// Shrink oversized scratch FBOs (e.g. after a large glass modal closes
		// leaving only compact navigation pills) when retained area exceeds 4x
		// the active request.
		curArea := g.texW * g.texH
		reqArea := reqW * reqH
		if curArea <= 256*256 || curArea <= reqArea*4 {
			return true
		}
		nw, nh := reqW, reqH
		binding := driver.BufferBindingTexture | driver.BufferBindingFramebuffer
		tA, err := b.NewTexture(driver.TextureFormatSRGBA, nw, nh, driver.FilterLinear, driver.FilterLinear, binding)
		if err != nil {
			return true
		}
		tB, err := b.NewTexture(driver.TextureFormatSRGBA, nw, nh, driver.FilterLinear, driver.FilterLinear, binding)
		if err != nil {
			tA.Release()
			return true
		}
		g.texA.Release()
		g.texB.Release()
		g.texA = tA.(*texture)
		g.texB = tB.(*texture)
		g.texW, g.texH = nw, nh
		return true
	}
	nw := max(g.texW, reqW)
	nh := max(g.texH, reqH)
	binding := driver.BufferBindingTexture | driver.BufferBindingFramebuffer
	tA, err := b.NewTexture(driver.TextureFormatSRGBA, nw, nh, driver.FilterLinear, driver.FilterLinear, binding)
	if err != nil {
		return false
	}
	tB, err := b.NewTexture(driver.TextureFormatSRGBA, nw, nh, driver.FilterLinear, driver.FilterLinear, binding)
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
	g.texA = tA.(*texture)
	g.texB = tB.(*texture)
	g.texW, g.texH = nw, nh
	return true
}

func (g *glassPass) drawQuad(b *Backend) {
	f := b.funcs
	b.glstate.vertexAttribPointer(f, g.quad, 0, 2, gl.FLOAT, false, 2*4, 0)
	b.glstate.setVertexAttribArray(f, 0, true)
	for i := 1; i < len(b.glstate.vertAttribs); i++ {
		b.glstate.setVertexAttribArray(f, i, false)
	}
	f.DrawArrays(gl.TRIANGLE_STRIP, 0, 4)
}

// DrawBackdropGlass implements driver.BackdropGlassDevice for OpenGL / OpenGL ES.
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

	// Copy the padded backdrop region from target (OpenGL bottom-up coordinates) into texA.
	glSrcY := viewport.Y - capRect.Max.Y
	b.CopyTexture(g.texA, image.Point{}, target, image.Rect(capRect.Min.X, glSrcY, capRect.Max.X, glSrcY+capH))

	f := b.funcs
	// Two-pass separable Gaussian blur over the captured region.
	if p.Blur > 0.5 {
		sigma := p.Blur * 0.55
		b.glstate.set(f, gl.BLEND, false)
		b.glstate.useProgram(f, g.blurProg)
		f.Uniform4f(g.blurTransform, 1, 1, 0, 0)
		f.Uniform4f(g.blurP1, float32(capW), float32(capH), float32(g.texW), float32(g.texH))

		// Pass 1: horizontal (texA -> texB)
		b.BeginRenderPass(g.texB, driver.LoadDesc{Action: driver.LoadActionInvalidate})
		b.Viewport(0, 0, capW, capH)
		b.glstate.bindTexture(f, 0, g.texA.obj)
		f.Uniform4f(g.blurP0, 1, 0, sigma, 0)
		g.drawQuad(b)

		// Pass 2: vertical (texB -> texA)
		b.BeginRenderPass(g.texA, driver.LoadDesc{Action: driver.LoadActionInvalidate})
		b.Viewport(0, 0, capW, capH)
		b.glstate.bindTexture(f, 0, g.texB.obj)
		f.Uniform4f(g.blurP0, 0, 1, sigma, 0)
		g.drawQuad(b)
	}

	// Resume rendering on target preserving previously drawn pixels.
	b.BeginRenderPass(target, driver.LoadDesc{Action: driver.LoadActionKeep})
	b.Viewport(0, 0, viewport.X, viewport.Y)
	b.glstate.set(f, gl.BLEND, true)
	b.glstate.setBlendFuncSeparate(f, gl.ONE, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ONE_MINUS_SRC_ALPHA)
	b.glstate.useProgram(f, g.glassProg)
	b.glstate.bindTexture(f, 0, g.texA.obj)

	vx, vy := 2.0/float32(viewport.X), 2.0/float32(viewport.Y)
	rx, ry := float32(p.Rect.Min.X)*vx-1.0, float32(p.Rect.Min.Y)*vy-1.0
	rw, rh := float32(p.Rect.Dx())*vx, float32(p.Rect.Dy())*vy
	f.Uniform4f(g.glassTransform, rw*0.5, rh*0.5, rx+rw*0.5, ry+rh*0.5)
	f.Uniform4f(g.glassRect, float32(p.Rect.Min.X), float32(p.Rect.Min.Y), float32(p.Rect.Dx()), float32(p.Rect.Dy()))
	f.Uniform4f(g.glassClip, float32(p.Clip.Min.X), float32(p.Clip.Min.Y), float32(p.Clip.Max.X), float32(p.Clip.Max.Y))
	f.Uniform4f(g.glassRadii, p.Radii[0], p.Radii[1], p.Radii[2], p.Radii[3])
	f.Uniform4f(g.glassP0, p.Bezel, p.Refraction, p.Rim, p.RimWidth)
	f.Uniform4f(g.glassP1, p.Tint[0], p.Tint[1], p.Tint[2], p.Tint[3])
	f.Uniform4f(g.glassP2, p.ToneLow, p.ToneHigh, p.ToneCurve, p.Saturation)
	f.Uniform4f(g.glassP3, p.LightX, p.LightY, float32(capRect.Min.X), float32(capRect.Min.Y))
	f.Uniform4f(g.glassP4, float32(capW), float32(capH), float32(g.texW), float32(g.texH))
	f.Uniform4f(g.glassP5, p.MaskStart, p.MaskEnd, float32(viewport.Y), 0)
	g.drawQuad(b)

	// Invalidate cached pipeline so subsequent draws rebind their own program/blend state.
	b.state.pipeline = nil
}
