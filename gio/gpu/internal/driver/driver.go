// SPDX-License-Identifier: Unlicense OR MIT

package driver

import (
	"errors"
	"image"
	"time"

	"gioui.org/shader"
	"github.com/dyike/keel/gio/internal/f32color"
)

// Device represents the abstraction of underlying GPU
// APIs such as OpenGL, Direct3D useful for rendering Gio
// operations.
type Device interface {
	BeginFrame(target RenderTarget, clear bool, viewport image.Point) Texture
	EndFrame()
	Caps() Caps
	NewTimer() Timer
	// IsContinuousTime reports whether all timer measurements
	// are valid at the point of call.
	IsTimeContinuous() bool
	NewTexture(format TextureFormat, width, height int, minFilter, magFilter TextureFilter, bindings BufferBinding) (Texture, error)
	NewImmutableBuffer(typ BufferBinding, data []byte) (Buffer, error)
	NewBuffer(typ BufferBinding, size int) (Buffer, error)
	NewComputeProgram(shader shader.Sources) (Program, error)
	NewVertexShader(src shader.Sources) (VertexShader, error)
	NewFragmentShader(src shader.Sources) (FragmentShader, error)
	NewPipeline(desc PipelineDesc) (Pipeline, error)

	Viewport(x, y, width, height int)
	DrawArrays(off, count int)
	DrawElements(off, count int)

	BeginRenderPass(t Texture, desc LoadDesc)
	EndRenderPass()
	PrepareTexture(t Texture)
	BindProgram(p Program)
	BindPipeline(p Pipeline)
	BindTexture(unit int, t Texture)
	BindVertexBuffer(b Buffer, offset int)
	BindIndexBuffer(b Buffer)
	BindImageTexture(unit int, texture Texture)
	BindUniforms(buf Buffer)
	BindStorageBuffer(binding int, buf Buffer)

	BeginCompute()
	EndCompute()
	CopyTexture(dst Texture, dstOrigin image.Point, src Texture, srcRect image.Rectangle)
	DispatchCompute(x, y, z int)

	Release()
}

var ErrDeviceLost = errors.New("GPU device lost")

type LoadDesc struct {
	Action     LoadAction
	ClearColor f32color.RGBA
}

// SurfaceTextureDevice is implemented by devices that can sample a platform
// surface in place: on Apple platforms an IOSurface in 32-bit BGRA. The
// texture shares the surface's memory. Keel patch.
type SurfaceTextureDevice interface {
	NewSurfaceTexture(surface uintptr, width, height int, minFilter, magFilter TextureFilter) (Texture, error)
}

type Pipeline interface {
	Release()
}

type PipelineDesc struct {
	VertexShader   VertexShader
	FragmentShader FragmentShader
	VertexLayout   VertexLayout
	BlendDesc      BlendDesc
	PixelFormat    TextureFormat
	Topology       Topology
}

type VertexLayout struct {
	Inputs []InputDesc
	Stride int
}

// InputDesc describes a vertex attribute as laid out in a Buffer.
type InputDesc struct {
	Type shader.DataType
	Size int

	Offset int
}

type BlendDesc struct {
	SrcFactor, DstFactor BlendFactor
}

type BlendFactor uint8

type Topology uint8

type (
	TextureFilter uint8
	TextureFormat uint8
)

type BufferBinding uint8

type LoadAction uint8

type Features uint

type Caps struct {
	// BottomLeftOrigin is true if the driver has the origin in the lower left
	// corner. The OpenGL driver returns true.
	BottomLeftOrigin bool
	Features         Features
	MaxTextureSize   int
}

type VertexShader interface {
	Release()
}

type FragmentShader interface {
	Release()
}

type Program interface {
	Release()
}

type Buffer interface {
	Release()
	Upload(data []byte)
	Download(data []byte) error
}

type Timer interface {
	Begin()
	End()
	Duration() (time.Duration, bool)
	Release()
}

type Texture interface {
	RenderTarget
	Upload(offset, size image.Point, pixels []byte, stride int)
	ReadPixels(src image.Rectangle, pixels []byte, stride int) error
	Release()
}

// Quad is one quad for QuadBatcher: Gio's blit of the full-screen quad
// scaled and offset into clip space (Transform: scale x, y, offset x, y),
// with the UV affine transform's rows (UV0, UV1: xyz), the index of its
// texture in UV0[3] (-1 for a solid color), and a premultiplied color with
// the opacity applied (for a texture: the opacity in every channel). Keel
// patch.
type Quad struct {
	Transform, UV0, UV1, Color [4]float32
	// Cover maps unit UV to coverage UV; UV1[3] is its texture slot + 1, or 0.
	Cover [4]float32
}

// MaxQuadTextures is how many textures one QuadBatcher call may sample.
const MaxQuadTextures = 8

// QuadBatcher is implemented by devices that draw many quads in one call,
// in order, each a solid color or a sample of one of up to MaxQuadTextures
// textures, blended as Gio's blit pipelines blend, into the current render
// pass, which targets the output format. It reports false when it cannot,
// and draws nothing. Keel patch.
type QuadBatcher interface {
	DrawQuads(textures []Texture, quads []Quad) bool
}

// TintedQuadBatcher reserves instance storage and prepares the output pipeline
// before a render pass. Success guarantees DrawQuads for at most count total
// quads this frame, including per-quad linear color multiplication of textures.
type TintedQuadBatcher interface {
	QuadBatcher
	PrepareQuads(count int) bool
}

// CoveredQuadBatcher also supports coverage masks with the same absolute,
// clamped winding coverage as the portable cover shader.
type CoveredQuadBatcher interface {
	TintedQuadBatcher
	SupportsCoverageQuads() bool
}

// Volatile is implemented by textures whose memory the system may reclaim
// while their contents are not needed, as Metal's purgeable state allows.
// A volatile texture's contents are undefined until it is made non-volatile
// and drawn again.
//
// Keel patch.
type Volatile interface {
	SetVolatile(volatile bool)
}

const (
	BufferBindingIndices BufferBinding = 1 << iota
	BufferBindingVertices
	BufferBindingUniforms
	BufferBindingTexture
	BufferBindingFramebuffer
	BufferBindingShaderStorageRead
	BufferBindingShaderStorageWrite
)

const (
	TextureFormatSRGBA TextureFormat = iota
	TextureFormatFloat
	TextureFormatRGBA8
	// TextureFormatOutput denotes the format used by the output framebuffer.
	TextureFormatOutput
	TextureFormatAlpha8 // optional linear coverage, sampled as (a,a,a,a)
)

// MaskTextureDevice optionally stores a coverage brush in one channel. A
// failure falls back to the portable premultiplied RGBA upload path.
type MaskTextureDevice interface {
	NewMaskTexture(width, height int, min, mag TextureFilter) (Texture, error)
}

// BackdropGlassParams holds screen-space parameters for a GPU Liquid Glass pass.
type BackdropGlassParams struct {
	Rect       image.Rectangle // screen-space pixel bounds of the glass element
	Clip       image.Rectangle // screen-space clip rect
	Radii      [4]float32      // corner radii in pixels: NW, NE, SE, SW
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
	Tint       [4]float32 // sRGB normalized [0..1]
	MaskStart  float32
	MaskEnd    float32
}

// BackdropGlassDevice is optionally implemented by GPU backends that can
// sample, blur, and refract the live render target behind a Liquid Glass surface.
type BackdropGlassDevice interface {
	DrawBackdropGlass(target Texture, viewport image.Point, p BackdropGlassParams)
}

const (
	FilterNearest TextureFilter = iota
	FilterLinear
	FilterLinearMipmapLinear
)

const (
	FeatureTimers Features = 1 << iota
	FeatureFloatRenderTargets
	FeatureCompute
	FeatureSRGB
)

const (
	TopologyTriangleStrip Topology = iota
	TopologyTriangles
)

const (
	BlendFactorOne BlendFactor = iota
	BlendFactorOneMinusSrcAlpha
	BlendFactorZero
	BlendFactorDstColor
)

const (
	LoadActionKeep LoadAction = iota
	LoadActionClear
	LoadActionInvalidate
)

var ErrContentLost = errors.New("buffer content lost")

func (f Features) Has(feats Features) bool {
	return f&feats == feats
}

func (b BlendDesc) IsEnabled() bool {
	switch b.SrcFactor {
	case BlendFactorOne, BlendFactorZero, BlendFactorOneMinusSrcAlpha:
	default:
		return true
	}
	switch b.DstFactor {
	case BlendFactorZero:
	default:
		return true
	}
	return false
}

func DownloadImage(d Device, t Texture, img *image.RGBA) error {
	r := img.Bounds()
	if err := t.ReadPixels(r, img.Pix, img.Stride); err != nil {
		return err
	}
	if d.Caps().BottomLeftOrigin {
		// OpenGL origin is in the lower-left corner. Flip the image to
		// match.
		flipImageY(r.Dx()*4, r.Dy(), img.Pix)
	}
	return nil
}

func flipImageY(stride, height int, pixels []byte) {
	// Flip image in y-direction. OpenGL's origin is in the lower
	// left corner.
	row := make([]uint8, stride)
	for y := range height / 2 {
		y1 := height - y - 1
		dest := y1 * stride
		src := y * stride
		copy(row, pixels[dest:])
		copy(pixels[dest:], pixels[src:src+len(row)])
		copy(pixels[src:], row)
	}
}

func UploadImage(t Texture, offset image.Point, img *image.RGBA) {
	var pixels []byte
	size := img.Bounds().Size()
	min := img.Rect.Min
	start := img.PixOffset(min.X, min.Y)
	end := img.PixOffset(min.X+size.X, min.Y+size.Y-1)
	pixels = img.Pix[start:end]
	t.Upload(offset, size, pixels, img.Stride)
}
