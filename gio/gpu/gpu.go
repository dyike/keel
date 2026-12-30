// SPDX-License-Identifier: Unlicense OR MIT

/*
Package gpu implements the rendering of Gio drawing operations. It
is used by package app and package gpu/headless and is otherwise not
useful except for integrating with external window implementations.
*/
package gpu

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/maphash"
	"image"
	"image/color"
	"math"
	"slices"
	"time"
	"unsafe"

	"gioui.org/shader"
	"gioui.org/shader/gio"
	"github.com/dyike/keel/gio/gpu/internal/driver"
	"github.com/dyike/keel/gio/internal/byteslice"
	"github.com/dyike/keel/gio/internal/dirty"
	"github.com/dyike/keel/gio/internal/f32"
	"github.com/dyike/keel/gio/internal/f32color"
	"github.com/dyike/keel/gio/internal/ops"
	"github.com/dyike/keel/gio/internal/scene"
	"github.com/dyike/keel/gio/internal/stroke"
	"github.com/dyike/keel/gio/internal/surface"
	"github.com/dyike/keel/gio/layout"
	"github.com/dyike/keel/gio/op"

	// Register backends.
	_ "github.com/dyike/keel/gio/gpu/internal/d3d11"
	_ "github.com/dyike/keel/gio/gpu/internal/metal"
	_ "github.com/dyike/keel/gio/gpu/internal/vulkan"
)

type GPU interface {
	// Release non-Go resources. The GPU is no longer valid after Release.
	Release()
	// Clear sets the clear color for the next Frame.
	Clear(color color.NRGBA)
	// Frame draws the graphics operations from op into a viewport of target.
	Frame(frame *op.Ops, target RenderTarget, viewport image.Point) error
}

type gpu struct {
	cache *textureCache

	profile                                string
	timers                                 *timers
	frameStart                             time.Time
	stencilTimer, coverTimer, cleanupTimer *timer
	drawOps                                drawOps
	ctx                                    driver.Device
	renderer                               *renderer
}

type renderer struct {
	stencilPlaces map[stencilMaskKey]placement
	ctx           driver.Device
	blitter       *blitter
	pather        *pather
	packer        packer
	intersections packer
	layers        packer
	layerFBOs     fboSet
	// Keel patch: drawn for a surface the device cannot show.
	blank driver.Texture

	// Keel patch: runs of quads drawn with one call, see drawOps.
	quads    []driver.Quad
	quadOps  []int
	quadTexs []driver.Texture
	noQuads  bool
}

type drawOps struct {
	reader        ops.Reader
	states        []f32.Affine2D
	transStack    []f32.Affine2D
	layers        []opacityLayer
	opacityStack  []int
	vertCache     []byte
	viewport      image.Point
	clear         bool
	clearColor    f32color.RGBA
	imageOps      []imageOp
	pathOps       []*pathOp
	pathOpCache   []pathOp
	qs            quadSplitter
	pathCache     *opCache
	strokeCache   strokeCache
	strokeScratch stroke.Scratch
}

type opacityLayer struct {
	opacity float32
	parent  int
	// depth of the opacity stack. Layers of equal depth are
	// independent and may be packed into one atlas.
	depth int
	// opStart and opEnd denote the range of drawOps.imageOps
	// that belong to the layer.
	opStart, opEnd int
	// clip of the layer operations.
	clip  image.Rectangle
	place placement
}

type drawState struct {
	t     f32.Affine2D
	cpath *pathOp

	matType materialType
	// Current paint.ImageOp
	image imageOpData
	// Current paint.ColorOp, if any.
	color color.NRGBA

	// Current paint.LinearGradientOp.
	stop1  f32.Point
	stop2  f32.Point
	color1 color.NRGBA
	color2 color.NRGBA
}

type pathOp struct {
	interior image.Rectangle
	off      f32.Point
	// rect tracks whether the clip stack can be represented by a
	// pixel-aligned rectangle.
	rect bool
	// clip is the union of all
	// later clip rectangles.
	clip   image.Rectangle
	bounds f32.Rectangle
	// intersect is the intersection of bounds and all
	// previous clip bounds.
	intersect f32.Rectangle
	pathKey   opKey
	path      bool
	pathVerts []byte
	parent    *pathOp
	place     placement
}

type imageOp struct {
	path     *pathOp
	clip     image.Rectangle
	material material
	clipType clipType
	// place is either a placement in the path fbos or intersection fbos,
	// depending on clipType.
	place placement
	// layerOps is the number of operations this
	// operation replaces.
	layerOps int
	// inLayer requires the offscreen fallback, whose shader cannot apply tint.
	inLayer bool
	// glass describes a GPU backdrop-refracting Liquid Glass pass.
	glass *driver.BackdropGlassParams
}

func decodeStrokeOp(data []byte) float32 {
	_ = data[4]
	bo := binary.LittleEndian
	return math.Float32frombits(bo.Uint32(data[1:]))
}

type quadsOp struct {
	key opKey
	aux []byte
}

type opKey struct {
	outline        bool
	strokeWidth    float32
	sx, hx, sy, hy float32
	ops.Key
	// content is a hash of a clip path's data, set instead of ops.Key (Keel
	// patch): see pathContentKey.
	content uint64
}

var pathSeed = maphash.MakeSeed()

// pathContentKey keys a clip path by its data instead of the ops that
// recorded it. Keel patch: an ops.Key changes whenever its Ops are reset, so
// a UI that records its frame anew (as Keel does) never reused a path, and
// re-tessellated and re-uploaded every border and rounded shape each frame.
// The offset is not part of the key, so content that moves, as when
// scrolling, reuses its paths too.
func pathContentKey(k opKey, data []byte) opKey {
	k.Key = ops.Key{}
	k.content = maphash.Bytes(pathSeed, data)
	return k
}

type material struct {
	material materialType
	opaque   bool
	// For materialTypeColor.
	color f32color.RGBA
	// For materialTypeLinearGradient.
	color1  f32color.RGBA
	color2  f32color.RGBA
	opacity float32
	// For materialTypeTexture.
	data    imageOpData
	tex     driver.Texture
	uvTrans f32.Affine2D
}

const (
	filterLinear         = 0
	filterNearest        = 1
	filterLinearNoMipmap = 2 // Keel patch: paint.FilterLinearNoMipmap.
)

// imageOpData is the shadow of paint.ImageOp.
type imageOpData struct {
	tint   color.NRGBA
	src    *image.RGBA
	mask   *image.Alpha
	handle any
	filter byte
	// A surface (paint.NewSurfaceOp) and its picture when the op was read.
	surface     *surface.Surface
	surfaceRef  uintptr
	surfaceSize image.Point
	surfaceGen  uint64
}

type linearGradientOpData struct {
	stop1  f32.Point
	color1 color.NRGBA
	stop2  f32.Point
	color2 color.NRGBA
}

func decodeImageOp(data []byte, refs []any) imageOpData {
	handle := refs[1]
	if handle == nil {
		return imageOpData{}
	}
	d := imageOpData{
		handle: handle,
		filter: data[1],
		tint:   color.NRGBA{R: data[2], G: data[3], B: data[4], A: data[5]},
	}
	switch src := refs[0].(type) {
	case *image.RGBA:
		d.src = src
	case *image.Alpha:
		d.mask = src
	case *surface.Surface:
		d.surface = src
		d.surfaceRef, d.surfaceSize, d.surfaceGen = src.Current()
	}
	return d
}

func (d imageOpData) size() image.Point {
	if d.surface != nil {
		return d.surfaceSize
	}
	if d.mask != nil {
		return d.mask.Rect.Size()
	}
	return d.src.Rect.Size()
}

func decodeColorOp(data []byte) color.NRGBA {
	data = data[:ops.TypeColorLen]
	return color.NRGBA{
		R: data[1],
		G: data[2],
		B: data[3],
		A: data[4],
	}
}

func decodeLinearGradientOp(data []byte) linearGradientOpData {
	data = data[:ops.TypeLinearGradientLen]
	bo := binary.LittleEndian
	return linearGradientOpData{
		stop1: f32.Point{
			X: math.Float32frombits(bo.Uint32(data[1:])),
			Y: math.Float32frombits(bo.Uint32(data[5:])),
		},
		stop2: f32.Point{
			X: math.Float32frombits(bo.Uint32(data[9:])),
			Y: math.Float32frombits(bo.Uint32(data[13:])),
		},
		color1: color.NRGBA{
			R: data[17+0],
			G: data[17+1],
			B: data[17+2],
			A: data[17+3],
		},
		color2: color.NRGBA{
			R: data[21+0],
			G: data[21+1],
			B: data[21+2],
			A: data[21+3],
		},
	}
}

type resource interface {
	release()
}

type texture struct {
	src  *image.RGBA
	mask *image.Alpha
	tex  driver.Texture
	// version of a mutable image (paint.NewMutableImageOp) that tex holds.
	version uint64
}

type blitter struct {
	ctx                    driver.Device
	viewport               image.Point
	pipelines              [2][3]*pipeline
	colUniforms            *blitColUniforms
	texUniforms            *blitTexUniforms
	linearGradientUniforms *blitLinearGradientUniforms
	quadVerts              driver.Buffer
}

type blitColUniforms struct {
	blitUniforms
	_ [128 - unsafe.Sizeof(blitUniforms{}) - unsafe.Sizeof(colorUniforms{})]byte // Padding to 128 bytes.
	colorUniforms
}

type blitTexUniforms struct {
	blitUniforms
}

type blitLinearGradientUniforms struct {
	blitUniforms
	_ [128 - unsafe.Sizeof(blitUniforms{}) - unsafe.Sizeof(gradientUniforms{})]byte // Padding to 128 bytes.
	gradientUniforms
}

type uniformBuffer struct {
	buf driver.Buffer
	ptr []byte
}

type pipeline struct {
	load     func() (driver.Pipeline, *uniformBuffer)
	pipeline driver.Pipeline
	uniforms *uniformBuffer
}

type blitUniforms struct {
	transform     [4]float32
	uvTransformR1 [4]float32
	uvTransformR2 [4]float32
	opacity       float32
	fbo           float32
	_             [2]float32
}

type colorUniforms struct {
	color f32color.RGBA
}

type gradientUniforms struct {
	color1 f32color.RGBA
	color2 f32color.RGBA
}

type clipType uint8

const (
	clipTypeNone clipType = iota
	clipTypePath
	clipTypeIntersection
)

type materialType uint8

const (
	materialColor materialType = iota
	materialLinearGradient
	materialTexture
)

// New creates a GPU for the given API.
func New(api API) (GPU, error) {
	d, err := driver.NewDevice(api)
	if err != nil {
		return nil, err
	}
	return NewWithDevice(d)
}

// NewWithDevice creates a GPU with a pre-existing device.
//
// Note: for internal use only.
func NewWithDevice(d driver.Device) (GPU, error) {
	d.BeginFrame(nil, false, image.Point{})
	defer d.EndFrame()
	feats := d.Caps().Features
	switch {
	case feats.Has(driver.FeatureFloatRenderTargets) && feats.Has(driver.FeatureSRGB):
		return newGPU(d), nil
	}
	return nil, errors.New("no available GPU driver")
}

func newGPU(ctx driver.Device) *gpu {
	g := &gpu{
		cache: newTextureCache(),
	}
	g.ctx = ctx
	g.drawOps.pathCache = newOpCache()
	g.renderer = newRenderer(ctx)
	return g
}

func (g *gpu) Clear(col color.NRGBA) {
	g.drawOps.clear = true
	g.drawOps.clearColor = f32color.LinearFromSRGB(col)
}

func (g *gpu) Release() {
	g.renderer.release()
	g.drawOps.pathCache.release()
	g.drawOps.strokeCache = strokeCache{}
	g.drawOps.strokeScratch = stroke.Scratch{}
	g.cache.release()
	if g.timers != nil {
		g.timers.Release()
	}
	g.ctx.Release()
}

func (g *gpu) Frame(frameOps *op.Ops, target RenderTarget, viewport image.Point) error {
	g.collect(viewport, frameOps)
	return g.frame(target)
}

// Idle tells the renderer its window drew its last frame for now: no frame
// is due soon. Coverage textures, redrawn every frame before use, become
// reclaimable by the system until the next frame, and the driver releases
// what it kept for reuse. Keel patch; app.Window calls it.
func (g *gpu) Idle() {
	g.renderer.pather.stenciler.fbos.setVolatile(true)
	g.renderer.pather.stenciler.intersections.setVolatile(true)
	if t, ok := g.ctx.(interface{ Trim() }); ok {
		t.Trim()
	}
}

// Trim discards rebuildable frame data after sustained idle, while keeping
// shader pipelines compiled for a prompt next frame. Keel patch.
func (g *gpu) Trim() {
	g.cache.release()
	g.cache = newTextureCache()
	g.drawOps.pathCache.release()
	g.drawOps = drawOps{pathCache: newOpCache()}
	r := g.renderer
	r.stencilPlaces = nil
	r.quads, r.quadOps, r.quadTexs = nil, nil, nil
	r.pather.stenciler.fbos.delete(g.ctx, 0)
	r.pather.stenciler.intersections.delete(g.ctx, 0)
	r.layerFBOs.delete(g.ctx, 0)
	if t, ok := g.ctx.(interface{ Trim() }); ok {
		t.Trim()
	}
	if t, ok := g.ctx.(interface{ TrimScratch() }); ok {
		t.TrimScratch()
	}
}

func (g *gpu) collect(viewport image.Point, frameOps *op.Ops) {
	g.renderer.blitter.viewport = viewport
	g.renderer.pather.viewport = viewport
	g.drawOps.reset(viewport)
	g.drawOps.collect(frameOps, viewport)
	if false && g.timers == nil && g.ctx.Caps().Features.Has(driver.FeatureTimers) {
		g.frameStart = time.Now()
		g.timers = newTimers(g.ctx)
		g.stencilTimer = g.timers.newTimer()
		g.coverTimer = g.timers.newTimer()
		g.cleanupTimer = g.timers.newTimer()
	}
}

func (g *gpu) frame(target RenderTarget) error {
	viewport := g.renderer.blitter.viewport
	defFBO := g.ctx.BeginFrame(target, g.drawOps.clear, viewport)
	defer g.ctx.EndFrame()
	g.drawOps.buildPaths(g.ctx)
	for _, img := range g.drawOps.imageOps {
		expandPathOp(img.path, img.clip)
	}
	g.stencilTimer.begin()
	g.renderer.packStencils(&g.drawOps.pathOps)
	g.renderer.stencilClips(g.drawOps.pathCache, g.drawOps.pathOps)
	g.renderer.packIntersections(g.drawOps.imageOps)
	g.renderer.prepareIntersections(g.drawOps.imageOps)
	g.renderer.intersect(g.drawOps.imageOps)
	g.stencilTimer.end()
	g.coverTimer.begin()
	g.renderer.uploadImages(g.cache, g.drawOps.imageOps)
	g.renderer.prepareDrawOps(g.drawOps.imageOps)
	g.drawOps.layers = g.renderer.packLayers(g.drawOps.layers)
	g.renderer.drawLayers(g.drawOps.layers, g.drawOps.imageOps)
	d := driver.LoadDesc{
		ClearColor: g.drawOps.clearColor,
	}
	if g.drawOps.clear {
		g.drawOps.clear = false
		d.Action = driver.LoadActionClear
	}
	g.ctx.BeginRenderPass(defFBO, d)
	g.ctx.Viewport(0, 0, viewport.X, viewport.Y)
	g.renderer.drawOps(defFBO, false, image.Point{}, g.renderer.blitter.viewport, g.drawOps.imageOps)
	g.coverTimer.end()
	g.ctx.EndRenderPass()
	g.cleanupTimer.begin()
	g.cache.frame()
	g.drawOps.pathCache.frame()
	g.drawOps.strokeCache.frame()
	g.cleanupTimer.end()
	if false && g.timers.ready() {
		st, covt, cleant := g.stencilTimer.Elapsed, g.coverTimer.Elapsed, g.cleanupTimer.Elapsed
		ft := st + covt + cleant
		q := 100 * time.Microsecond
		st, covt = st.Round(q), covt.Round(q)
		frameDur := time.Since(g.frameStart).Round(q)
		ft = ft.Round(q)
		g.profile = fmt.Sprintf("draw:%7s gpu:%7s st:%7s cov:%7s", frameDur, ft, st, covt)
	}
	return nil
}

func (g *gpu) Profile() string {
	return g.profile
}

func (r *renderer) texHandle(cache *textureCache, data imageOpData) driver.Texture {
	key := textureCacheKey{
		tint:   data.tint,
		filter: data.filter,
		handle: data.handle,
	}

	var tex *texture
	t, exists := cache.get(key)
	if !exists {
		t = &texture{
			src:  data.src,
			mask: data.mask,
		}
		cache.put(key, t)
	}
	tex = t.(*texture)
	if data.surface != nil {
		return r.surfaceTexture(tex, data)
	}
	tracker, mutable := data.handle.(*dirty.Tracker)
	if tex.tex != nil {
		if mutable {
			r.updateTexture(tex, tracker, data)
		}
		return tex.tex
	}
	if mutable {
		if tracker.Pixels != nil {
			tracker.Pixels.Lock()
			defer tracker.Pixels.Unlock()
		}
		// Read before uploading: a change recorded during the upload is
		// uploaded again next frame rather than lost.
		tex.version = tracker.Version()
	}

	var minFilter, magFilter driver.TextureFilter
	switch data.filter {
	case filterLinear:
		minFilter, magFilter = driver.FilterLinearMipmapLinear, driver.FilterLinear
	case filterNearest:
		minFilter, magFilter = driver.FilterNearest, driver.FilterNearest
	case filterLinearNoMipmap:
		minFilter, magFilter = driver.FilterLinear, driver.FilterLinear
	}

	size := data.size()
	if data.mask != nil && data.tint == whiteTint {
		if dev, ok := r.ctx.(driver.MaskTextureDevice); ok {
			if handle, err := dev.NewMaskTexture(size.X, size.Y, minFilter, magFilter); err == nil {
				src := data.mask
				handle.Upload(image.Point{}, size, src.Pix[src.PixOffset(src.Rect.Min.X, src.Rect.Min.Y):], src.Stride)
				tex.tex = handle
				return handle
			}
		}
	}
	handle, err := r.ctx.NewTexture(driver.TextureFormatSRGBA,
		size.X, size.Y,
		minFilter, magFilter,
		driver.BufferBindingTexture,
	)
	if err != nil {
		panic(err)
	}
	src := data.src
	if data.mask != nil {
		src = expandMask(data.mask)
	}
	if data.tint != whiteTint {
		src = tintImage(src, data.tint)
	}
	driver.UploadImage(handle, image.Pt(0, 0), src)
	tex.tex = handle
	return tex.tex
}

// surfaceTexture wraps the surface's current picture in a texture, again
// only when the picture changed. Wrapping copies nothing, so a new picture
// costs no upload. Devices without surface support get no texture, and the
// image draws nothing. Keel patch.
func (r *renderer) surfaceTexture(tex *texture, data imageOpData) driver.Texture {
	if tex.tex != nil && tex.version == data.surfaceGen {
		return tex.tex
	}
	dev, ok := r.ctx.(driver.SurfaceTextureDevice)
	if !ok || data.surfaceRef == 0 || data.surfaceSize.X <= 0 || data.surfaceSize.Y <= 0 {
		return r.blankTexture()
	}
	// No mipmaps: a surface changes too often to rebuild them.
	minFilter, magFilter := driver.FilterLinear, driver.FilterLinear
	if data.filter == filterNearest {
		minFilter, magFilter = driver.FilterNearest, driver.FilterNearest
	}
	handle, err := dev.NewSurfaceTexture(data.surfaceRef, data.surfaceSize.X, data.surfaceSize.Y, minFilter, magFilter)
	if err != nil {
		return r.blankTexture()
	}
	if tex.tex != nil {
		tex.tex.Release() // the GPU keeps what in-flight frames still use
	}
	tex.tex, tex.version = handle, data.surfaceGen
	return handle
}

// blankTexture is a transparent pixel, drawn for a surface the device
// cannot show.
func (r *renderer) blankTexture() driver.Texture {
	if r.blank == nil {
		t, err := r.ctx.NewTexture(driver.TextureFormatSRGBA, 1, 1, driver.FilterNearest, driver.FilterNearest, driver.BufferBindingTexture)
		if err != nil {
			panic(err)
		}
		t.Upload(image.Point{}, image.Pt(1, 1), make([]byte, 4), 4)
		r.blank = t
	}
	return r.blank
}

// updateTexture uploads the areas of a mutable image that changed since tex
// was last updated, instead of creating a new texture. Keel patch.
func (r *renderer) updateTexture(tex *texture, tracker *dirty.Tracker, data imageOpData) {
	if tracker.Pixels != nil {
		if tracker.Version() == tex.version {
			return // unchanged: do not wait for the owner's lock
		}
		tracker.Pixels.Lock()
		defer tracker.Pixels.Unlock()
	}
	changed, version, ok := tracker.Since(tex.version)
	if version == tex.version {
		return
	}
	bounds := image.Rectangle{Max: data.src.Rect.Size()}
	if !ok {
		changed = bounds
	}
	changed = changed.Intersect(bounds)
	tex.version = version
	if changed.Empty() {
		return
	}
	src := data.src.SubImage(changed.Add(data.src.Rect.Min)).(*image.RGBA)
	if data.tint != whiteTint {
		src = tintImage(src, data.tint)
	}
	driver.UploadImage(tex.tex, changed.Min, src)
}

func (t *texture) release() {
	if t.tex != nil {
		t.tex.Release()
	}
}

func newRenderer(ctx driver.Device) *renderer {
	r := &renderer{
		ctx:     ctx,
		blitter: newBlitter(ctx),
		pather:  newPather(ctx),
	}

	maxDim := ctx.Caps().MaxTextureSize
	// Large atlas textures cause artifacts due to precision loss in
	// shaders.
	if cap := 8192; maxDim > cap {
		maxDim = cap
	}
	d := image.Pt(maxDim, maxDim)

	r.packer.maxDims = d
	r.intersections.maxDims = d
	r.layers.maxDims = d
	return r
}

func (r *renderer) release() {
	if r.blank != nil {
		r.blank.Release()
	}
	r.pather.release()
	r.blitter.release()
	r.layerFBOs.delete(r.ctx, 0)
}

func newBlitter(ctx driver.Device) *blitter {
	quadVerts, err := ctx.NewImmutableBuffer(driver.BufferBindingVertices,
		byteslice.Slice([]float32{
			-1, -1, 0, 0,
			+1, -1, 1, 0,
			-1, +1, 0, 1,
			+1, +1, 1, 1,
		}),
	)
	if err != nil {
		panic(err)
	}
	b := &blitter{
		ctx:       ctx,
		quadVerts: quadVerts,
	}
	b.colUniforms = new(blitColUniforms)
	b.texUniforms = new(blitTexUniforms)
	b.linearGradientUniforms = new(blitLinearGradientUniforms)
	pipelines, err := createColorPrograms(ctx, gio.Shader_blit_vert, gio.Shader_blit_frag,
		[...][]byte{
			byteslice.View(b.colUniforms),
			byteslice.View(b.linearGradientUniforms),
			byteslice.View(b.texUniforms),
		},
	)
	if err != nil {
		panic(err)
	}
	b.pipelines = pipelines
	return b
}

func (b *blitter) release() {
	b.quadVerts.Release()
	for _, p := range b.pipelines {
		for _, p := range p {
			p.Release()
		}
	}
}

func createColorPrograms(b driver.Device, vsSrc shader.Sources, fsSrc [3]shader.Sources, uniforms [3][]byte) (pipelines [2][3]*pipeline, err error) {
	// Color, texture and gradient variants for both framebuffer formats are
	// optional. Quad-only frames need none of these fallback pipelines.
	for i, format := range []driver.TextureFormat{driver.TextureFormatOutput, driver.TextureFormatSRGBA} {
		for mat := range fsSrc {
			format, src, u := format, fsSrc[mat], uniforms[mat]
			pipelines[i][mat] = &pipeline{load: func() (driver.Pipeline, *uniformBuffer) {
				vsh, fsh, err := newShaders(b, vsSrc, src)
				if err != nil {
					panic(err)
				}
				defer vsh.Release()
				defer fsh.Release()
				pipe, err := b.NewPipeline(driver.PipelineDesc{
					VertexShader: vsh, FragmentShader: fsh,
					BlendDesc:    driver.BlendDesc{SrcFactor: driver.BlendFactorOne, DstFactor: driver.BlendFactorOneMinusSrcAlpha},
					VertexLayout: driver.VertexLayout{Inputs: []driver.InputDesc{{Type: shader.DataTypeFloat, Size: 2, Offset: 0}, {Type: shader.DataTypeFloat, Size: 2, Offset: 8}}, Stride: 16},
					PixelFormat:  format, Topology: driver.TopologyTriangleStrip,
				})
				if err != nil {
					panic(err)
				}
				var buf *uniformBuffer
				if u != nil {
					buf = newUniformBuffer(b, u)
				}
				return pipe, buf
			}}
		}
	}
	return pipelines, nil
}

func (p *pipeline) ensure() {
	if p.load != nil {
		p.pipeline, p.uniforms = p.load()
		p.load = nil
	}
}

func (p *pipeline) bind(ctx driver.Device) { p.ensure(); ctx.BindPipeline(p.pipeline) }

func (r *renderer) stencilClips(pathCache *opCache, ops []*pathOp) {
	if len(r.packer.sizes) == 0 {
		return
	}
	fbo := -1
	r.pather.stenciler.ensure()
	r.pather.begin(r.packer.sizes)
	for _, p := range ops {
		if fbo != p.place.Idx {
			if fbo != -1 {
				r.ctx.EndRenderPass()
			}
			fbo = p.place.Idx
			f := r.pather.stenciler.cover(fbo)
			r.ctx.BeginRenderPass(f.tex, driver.LoadDesc{Action: driver.LoadActionClear})
			r.ctx.BindPipeline(r.pather.stenciler.pipeline.pipeline.pipeline)
			r.ctx.BindIndexBuffer(r.pather.stenciler.indexBuf)
		}
		v, _ := pathCache.get(p.pathKey)
		r.pather.stencilPath(p.clip, p.off, p.place.Pos, v.data)
	}
	if fbo != -1 {
		r.ctx.EndRenderPass()
	}
}

func (r *renderer) prepareIntersections(ops []imageOp) {
	for _, img := range ops {
		if img.clipType != clipTypeIntersection {
			continue
		}
		fbo := r.pather.stenciler.cover(img.path.place.Idx)
		r.ctx.PrepareTexture(fbo.tex)
	}
}

func (r *renderer) intersect(ops []imageOp) {
	if len(r.intersections.sizes) == 0 {
		return
	}
	r.pather.stenciler.ensure()
	fbo := -1
	r.pather.stenciler.beginIntersect(r.intersections.sizes)
	for _, img := range ops {
		if img.clipType != clipTypeIntersection {
			continue
		}
		if fbo != img.place.Idx {
			if fbo != -1 {
				r.ctx.EndRenderPass()
			}
			fbo = img.place.Idx
			f := r.pather.stenciler.intersections.fbos[fbo]
			d := driver.LoadDesc{Action: driver.LoadActionClear}
			d.ClearColor.R = 1.0
			r.ctx.BeginRenderPass(f.tex, d)
			r.ctx.BindPipeline(r.pather.stenciler.ipipeline.pipeline.pipeline)
			r.ctx.BindVertexBuffer(r.blitter.quadVerts, 0)
		}
		r.ctx.Viewport(img.place.Pos.X, img.place.Pos.Y, img.clip.Dx(), img.clip.Dy())
		r.intersectPath(img.path, img.clip)
	}
	if fbo != -1 {
		r.ctx.EndRenderPass()
	}
}

func (r *renderer) intersectPath(p *pathOp, clip image.Rectangle) {
	if p.parent != nil {
		r.intersectPath(p.parent, clip)
	}
	if !p.path {
		return
	}
	uv := image.Rectangle{
		Min: p.place.Pos,
		Max: p.place.Pos.Add(p.clip.Size()),
	}
	o := clip.Min.Sub(p.clip.Min)
	sub := image.Rectangle{
		Min: o,
		Max: o.Add(clip.Size()),
	}
	fbo := r.pather.stenciler.cover(p.place.Idx)
	r.ctx.BindTexture(0, fbo.tex)
	coverScale, coverOff := texSpaceTransform(f32.FRect(uv), fbo.size)
	subScale, subOff := texSpaceTransform(f32.FRect(sub), p.clip.Size())
	r.pather.stenciler.ipipeline.uniforms.vert.uvTransform = [4]float32{coverScale.X, coverScale.Y, coverOff.X, coverOff.Y}
	r.pather.stenciler.ipipeline.uniforms.vert.subUVTransform = [4]float32{subScale.X, subScale.Y, subOff.X, subOff.Y}
	r.pather.stenciler.ipipeline.pipeline.UploadUniforms(r.ctx)
	r.ctx.DrawArrays(0, 4)
}

func (r *renderer) packIntersections(ops []imageOp) {
	r.intersections.clear()
	for i, img := range ops {
		var npaths int
		var onePath *pathOp
		for p := img.path; p != nil; p = p.parent {
			if p.path {
				onePath = p
				npaths++
			}
		}
		switch npaths {
		case 0:
		case 1:
			place := onePath.place
			place.Pos = place.Pos.Sub(onePath.clip.Min).Add(img.clip.Min)
			ops[i].place = place
			ops[i].clipType = clipTypePath
		default:
			sz := image.Point{X: img.clip.Dx(), Y: img.clip.Dy()}
			place, ok := r.intersections.add(sz)
			if !ok {
				panic("internal error: if the intersection fit, the intersection should fit as well")
			}
			ops[i].clipType = clipTypeIntersection
			ops[i].place = place
		}
	}
}

// stencilMaskKey includes the absolute transform inputs so sharing preserves
// the stencil shader's floating-point evaluation exactly. Parent clips are
// combined later by the intersection pass, not when rasterizing this mask.
type stencilMaskKey struct {
	path opKey
	clip image.Rectangle
	off  f32.Point
}

func (r *renderer) packStencils(pops *[]*pathOp) {
	r.packer.clear()
	if r.stencilPlaces == nil {
		r.stencilPlaces = make(map[stencilMaskKey]placement)
	}
	clear(r.stencilPlaces)
	paths := *pops
	unique := paths[:0]
	for _, p := range paths {
		if p.clip.Empty() {
			continue
		}
		key := stencilMaskKey{p.pathKey, p.clip, p.off}
		if place, ok := r.stencilPlaces[key]; ok {
			p.place = place
			continue
		}
		place, ok := r.packer.add(p.clip.Size())
		if !ok {
			panic(fmt.Errorf("clip area %v is larger than maximum texture size %v", p.clip, r.packer.maxDims))
		}
		p.place = place
		r.stencilPlaces[key] = place
		unique = append(unique, p)
	}
	clear(paths[len(unique):])
	*pops = unique
}

func (r *renderer) packLayers(layers []opacityLayer) []opacityLayer {
	// Make every layer bounds contain nested layers; cull empty layers.
	for i, l := range slices.Backward(layers) {

		if l.parent != -1 {
			b := layers[l.parent].clip
			layers[l.parent].clip = b.Union(l.clip)
		}
		if l.clip.Empty() {
			layers = slices.Delete(layers, i, i+1)
		}
	}
	// Pack layers.
	r.layers.clear()
	depth := 0
	for i := range layers {
		l := &layers[i]
		// Only layers of the same depth may be packed together.
		if l.depth != depth {
			r.layers.newPage()
		}
		place, ok := r.layers.add(l.clip.Size())
		if !ok {
			// The layer area is at most the entire screen. Hopefully no
			// screen is larger than GL_MAX_TEXTURE_SIZE.
			panic(fmt.Errorf("layer size %v is larger than maximum texture size %v", l.clip.Size(), r.layers.maxDims))
		}
		l.place = place
	}
	return layers
}

func (r *renderer) drawLayers(layers []opacityLayer, ops []imageOp) {
	if len(r.layers.sizes) == 0 {
		return
	}
	fbo := -1
	r.layerFBOs.resize(r.ctx, driver.TextureFormatSRGBA, r.layers.sizes)
	for _, l := range slices.Backward(layers) {

		if fbo != l.place.Idx {
			if fbo != -1 {
				r.ctx.EndRenderPass()
				r.ctx.PrepareTexture(r.layerFBOs.fbos[fbo].tex)
			}
			fbo = l.place.Idx
			f := r.layerFBOs.fbos[fbo]
			r.ctx.BeginRenderPass(f.tex, driver.LoadDesc{Action: driver.LoadActionClear})
		}
		v := image.Rectangle{
			Min: l.place.Pos,
			Max: l.place.Pos.Add(l.clip.Size()),
		}
		r.ctx.Viewport(v.Min.X, v.Min.Y, v.Dx(), v.Dy())
		f := r.layerFBOs.fbos[fbo]
		r.drawOps(f.tex, true, l.clip.Min.Mul(-1), l.clip.Size(), ops[l.opStart:l.opEnd])
		sr := f32.FRect(v)
		uvScale, uvOffset := texSpaceTransform(sr, f.size)
		uvTrans := f32.AffineId().Scale(f32.Point{}, uvScale).Offset(uvOffset)
		// Replace layer ops with one textured op.
		ops[l.opStart] = imageOp{
			clip: l.clip,
			material: material{
				material: materialTexture,
				tex:      f.tex,
				uvTrans:  uvTrans,
				color:    f32color.RGBA{R: 1, G: 1, B: 1, A: 1},
				opacity:  l.opacity,
			},
			layerOps: l.opEnd - l.opStart - 1,
		}
	}
	if fbo != -1 {
		r.ctx.EndRenderPass()
		r.ctx.PrepareTexture(r.layerFBOs.fbos[fbo].tex)
	}
}

func (d *drawOps) reset(viewport image.Point) {
	d.viewport = viewport
	d.imageOps = d.imageOps[:0]
	d.pathOps = d.pathOps[:0]
	d.pathOpCache = d.pathOpCache[:0]
	d.vertCache = d.vertCache[:0]
	d.transStack = d.transStack[:0]
	d.layers = d.layers[:0]
	d.opacityStack = d.opacityStack[:0]
}

func (d *drawOps) collect(root *op.Ops, viewport image.Point) {
	viewf := f32.Rectangle{
		Max: f32.Point{X: float32(viewport.X), Y: float32(viewport.Y)},
	}
	var ops *ops.Ops
	if root != nil {
		ops = &root.Internal
	}
	d.reader.Reset(ops)
	d.collectOps(&d.reader, viewf)
}

func (d *drawOps) buildPaths(ctx driver.Device) {
	for _, p := range d.pathOps {
		if v, exists := d.pathCache.get(p.pathKey); !exists || v.data.data == nil {
			data := buildPath(ctx, p.pathVerts)
			d.pathCache.put(p.pathKey, opCacheValue{
				data:   data,
				bounds: p.bounds,
			})
		}
		p.pathVerts = nil
	}
}

func (d *drawOps) newPathOp() *pathOp {
	d.pathOpCache = append(d.pathOpCache, pathOp{})
	return &d.pathOpCache[len(d.pathOpCache)-1]
}

func (d *drawOps) addClipPath(state *drawState, aux []byte, auxKey opKey, bounds f32.Rectangle, off f32.Point) {
	npath := d.newPathOp()
	*npath = pathOp{
		parent:    state.cpath,
		bounds:    bounds,
		off:       off,
		intersect: bounds.Add(off),
		rect:      true,
	}
	if npath.parent != nil {
		npath.rect = npath.parent.rect
		npath.intersect = npath.parent.intersect.Intersect(npath.intersect)
	}
	if len(aux) > 0 {
		npath.rect = false
		npath.pathKey = auxKey
		npath.path = true
		npath.pathVerts = aux
		d.pathOps = append(d.pathOps, npath)
	}
	state.cpath = npath
}

func (d *drawOps) save(id int, state f32.Affine2D) {
	if extra := id - len(d.states) + 1; extra > 0 {
		for range extra {
			d.states = append(d.states, f32.AffineId())
		}
	}
	d.states[id] = state
}

func (k opKey) SetTransform(t f32.Affine2D) opKey {
	sx, hx, _, hy, sy, _ := t.Elems()
	k.sx = sx
	k.hx = hx
	k.hy = hy
	k.sy = sy
	return k
}

func (d *drawOps) collectOps(r *ops.Reader, viewport f32.Rectangle) {
	var quads quadsOp
	state := drawState{
		t: f32.AffineId(),
	}
	reset := func() {
		state = drawState{
			t:     f32.AffineId(),
			color: color.NRGBA{A: 0xff},
		}
	}
	reset()
loop:
	for encOp, ok := r.Decode(); ok; encOp, ok = r.Decode() {
		switch ops.OpType(encOp.Data[0]) {
		case ops.TypeTransform:
			dop, push := ops.DecodeTransform(encOp.Data)
			if push {
				d.transStack = append(d.transStack, state.t)
			}
			state.t = state.t.Mul(dop)
		case ops.TypePopTransform:
			n := len(d.transStack)
			state.t = d.transStack[n-1]
			d.transStack = d.transStack[:n-1]

		case ops.TypePushOpacity:
			opacity := ops.DecodeOpacity(encOp.Data)
			parent := -1
			depth := len(d.opacityStack)
			if depth > 0 {
				parent = d.opacityStack[depth-1]
			}
			lidx := len(d.layers)
			d.layers = append(d.layers, opacityLayer{
				opacity: opacity,
				parent:  parent,
				depth:   depth,
				opStart: len(d.imageOps),
			})
			d.opacityStack = append(d.opacityStack, lidx)
		case ops.TypePopOpacity:
			n := len(d.opacityStack)
			idx := d.opacityStack[n-1]
			d.layers[idx].opEnd = len(d.imageOps)
			d.opacityStack = d.opacityStack[:n-1]

		case ops.TypeStroke:
			quads.key.strokeWidth = decodeStrokeOp(encOp.Data)

		case ops.TypePath:
			encOp, ok = r.Decode()
			if !ok {
				break loop
			}
			quads.aux = encOp.Data[ops.TypeAuxLen:]
			quads.key.Key = encOp.Key

		case ops.TypeClip:
			var op ops.ClipOp
			op.Decode(encOp.Data)
			quads.key.outline = op.Outline
			bounds := f32.FRect(op.Bounds)
			trans, off := transformOffset(state.t)
			if len(quads.aux) > 0 {
				// There is a clipping path, build the gpu data and update the
				// cache key such that it will be equal only if the transform is the
				// same also. Use cached data if we have it.
				quads.key = pathContentKey(quads.key, quads.aux)
				quads.key = quads.key.SetTransform(trans)
				if v, ok := d.pathCache.get(quads.key); ok {
					// Since the GPU data exists in the cache aux will not be used.
					// Why is this not used for the offset shapes?
					bounds = v.bounds
				} else {
					var pathData []byte
					pathData, bounds = d.buildVerts(
						quads.aux, trans, quads.key.outline, quads.key.strokeWidth,
					)
					quads.aux = pathData
					// add it to the cache, without GPU data, so the transform can be
					// reused.
					d.pathCache.put(quads.key, opCacheValue{bounds: bounds})
				}
			} else {
				quads.aux, bounds, _ = d.boundsForTransformedRect(bounds, trans)
				quads.key = opKey{Key: encOp.Key}
				quads.key = quads.key.SetTransform(trans)
			}
			d.addClipPath(&state, quads.aux, quads.key, bounds, off)
			if !op.Interior.Empty() && op.Outline {
				sx, hx, _, hy, sy, _ := trans.Elems()
				if hx == 0 && hy == 0 && sx > 0 && sy > 0 {
					inner := f32.FRect(op.Interior)
					inner.Min = f32.Pt(inner.Min.X*sx, inner.Min.Y*sy).Add(off)
					inner.Max = f32.Pt(inner.Max.X*sx, inner.Max.Y*sy).Add(off)
					// Keep the full pixel footprint away from the antialiased boundary.
					state.cpath.interior = image.Rect(int(math.Ceil(float64(inner.Min.X)))+1, int(math.Ceil(float64(inner.Min.Y)))+1, int(math.Floor(float64(inner.Max.X)))-1, int(math.Floor(float64(inner.Max.Y)))-1)
				}
			}
			quads = quadsOp{}
		case ops.TypePopClip:
			state.cpath = state.cpath.parent

		case ops.TypeColor:
			state.matType = materialColor
			state.color = decodeColorOp(encOp.Data)
		case ops.TypeLinearGradient:
			state.matType = materialLinearGradient
			op := decodeLinearGradientOp(encOp.Data)
			state.stop1 = op.stop1
			state.stop2 = op.stop2
			state.color1 = op.color1
			state.color2 = op.color2
		case ops.TypeImage:
			state.matType = materialTexture
			state.image = decodeImageOp(encOp.Data, encOp.Refs)
		case ops.TypePaint:
			d.paint(&state, viewport, pathKeyer{key: encOp.Key})
		case ops.TypeImageQuads:
			img := decodeImageOp(encOp.Data, encOp.Refs)
			key := encOp.Key
			encOp, ok = r.Decode()
			if !ok {
				break loop
			}
			state.matType = materialTexture
			state.image = img
			d.imageQuads(&state, viewport, encOp.Data[ops.TypeAuxLen:], key)
			// As the clip operations the quads replace would.
			quads = quadsOp{}
		case ops.TypeGlass:
			if gd, ok := encOp.Refs[0].(*ops.GlassData); ok && gd != nil {
				d.glass(&state, viewport, gd)
			}
		case ops.TypeSave:
			id := ops.DecodeSave(encOp.Data)
			d.save(id, state.t)
		case ops.TypeLoad:
			reset()
			id := ops.DecodeLoad(encOp.Data)
			state.t = d.states[id]
		}
	}
}

func (d *drawOps) glass(state *drawState, viewport f32.Rectangle, gd *ops.GlassData) {
	p0 := state.t.Transform(f32.Pt(float32(gd.Rect.Min.X), float32(gd.Rect.Min.Y)))
	p1 := state.t.Transform(f32.Pt(float32(gd.Rect.Max.X), float32(gd.Rect.Max.Y)))
	rectF := f32.Rect(min(p0.X, p1.X), min(p0.Y, p1.Y), max(p0.X, p1.X), max(p0.Y, p1.Y))
	cl := viewport.Intersect(rectF)
	if state.cpath != nil {
		cl = state.cpath.intersect.Intersect(cl)
	}
	if cl.Empty() {
		return
	}
	rect := rectF.Round()
	clipRect := cl.Round()
	if rect.Empty() || clipRect.Empty() {
		return
	}
	params := &driver.BackdropGlassParams{
		Rect:       rect,
		Clip:       clipRect,
		Radii:      gd.Radii,
		Blur:       gd.Blur,
		Bezel:      gd.Bezel,
		Refraction: gd.Refraction,
		Rim:        gd.Rim,
		RimWidth:   gd.RimWidth,
		ToneLow:    gd.ToneLow,
		ToneHigh:   gd.ToneHigh,
		ToneCurve:  gd.ToneCurve,
		Saturation: gd.Saturation,
		LightX:     gd.LightX,
		LightY:     gd.LightY,
		Tint: [4]float32{
			float32(gd.Tint.R) / 255.0,
			float32(gd.Tint.G) / 255.0,
			float32(gd.Tint.B) / 255.0,
			float32(gd.Tint.A) / 255.0,
		},
		MaskStart: gd.MaskStart,
		MaskEnd:   gd.MaskEnd,
	}
	d.imageOps = append(d.imageOps, imageOp{
		clip:  clipRect,
		glass: params,
	})
}

// pathKeyer keys the clip paths of transformed rectangles: by the operation
// that drew them, or by their content for operations drawing several.
type pathKeyer struct {
	key     ops.Key
	content bool
}

func (k pathKeyer) of(aux []byte, t f32.Affine2D) opKey {
	key := opKey{Key: k.key}
	if k.content && len(aux) > 0 {
		key = pathContentKey(key, aux)
	}
	return key.SetTransform(t)
}

// paint fills the current clip with the current material.
func (d *drawOps) paint(state *drawState, viewport f32.Rectangle, key pathKeyer) {
	// Transform (if needed) the painting rectangle and if so generate a clip path,
	// for those cases also compute a partialTrans that maps texture coordinates between
	// the new bounding rectangle and the transformed original paint rectangle.
	t, off := transformOffset(state.t)
	// Fill the clip area, unless the material is a (bounded) image.
	// TODO: Find a tighter bound.
	inf := float32(1e6)
	dst := f32.Rect(-inf, -inf, inf, inf)
	if state.matType == materialTexture {
		sz := state.image.size()
		dst = f32.Rectangle{Max: layout.FPt(sz)}
	}
	clipData, bnd, partialTrans := d.boundsForTransformedRect(dst, t)
	cl := viewport.Intersect(bnd.Add(off))
	if state.cpath != nil {
		cl = state.cpath.intersect.Intersect(cl)
	}
	if cl.Empty() {
		return
	}

	if clipData != nil {
		// The paint operation is sheared or rotated, add a clip path representing
		// this transformed rectangle.
		k := key.of(clipData, t)
		d.addClipPath(state, clipData, k, bnd, off)
	}

	bounds := cl.Round()
	mat := state.materialFor(bnd, off, partialTrans, bounds)

	rect := state.cpath == nil || state.cpath.rect
	if bounds.Min == (image.Point{}) && bounds.Max == d.viewport && rect && mat.opaque && (mat.material == materialColor) && len(d.opacityStack) == 0 {
		// The image is a uniform opaque color and takes up the whole screen.
		// Scrap images up to and including this image and set clear color.
		d.imageOps = d.imageOps[:0]
		// Completed layers refer to the discarded image indexes. Keeping
		// them would composite unrelated operations from the new scene.
		d.layers = d.layers[:0]
		d.clearColor = mat.color.Opaque()
		d.clear = true
		return
	}
	paintPath := state.cpath
	if clipContainsPaint(paintPath, bounds) {
		paintPath = nil
	}
	img := imageOp{
		path:     paintPath,
		clip:     bounds,
		material: mat,
		inLayer:  len(d.opacityStack) > 0,
	}
	if n := len(d.opacityStack); n > 0 {
		idx := d.opacityStack[n-1]
		lb := d.layers[idx].clip
		if lb.Empty() {
			d.layers[idx].clip = img.clip
		} else {
			d.layers[idx].clip = lb.Union(img.clip)
		}
	}

	d.imageOps = append(d.imageOps, img)
	if clipData != nil {
		// we added a clip path that should not remain
		state.cpath = state.cpath.parent
	}
}

// imageQuads paints the current image once per quad, as the operations
// listed by paint.ImageOp.PaintQuads would: an offset, a rectangle clip and a
// paint each. Under an integer translation, the common case of text, every
// quad becomes an image operation directly. Other transforms replay those
// operations, keying their clip paths by content since the quads share one
// operation key.
func (d *drawOps) imageQuads(state *drawState, viewport f32.Rectangle, data []byte, key ops.Key) {
	bo := binary.LittleEndian
	quad := func(b []byte) (image.Point, f32.Rectangle) {
		at := func(i int) int { return int(int32(bo.Uint32(b[i:]))) }
		return image.Pt(at(0), at(4)), f32.FRect(image.Rect(at(8), at(12), at(16), at(20)))
	}
	base := state.t
	sx, hx, ox, hy, sy, oy := base.Elems()
	if sx != 1 || sy != 1 || hx != 0 || hy != 0 || ox != float32(math.Trunc(float64(ox))) || oy != float32(math.Trunc(float64(oy))) {
		parent := state.cpath
		keys := pathKeyer{key: key, content: true}
		for ; len(data) >= ops.ImageQuadLen; data = data[ops.ImageQuadLen:] {
			qoff, clipRect := quad(data)
			state.t = base.Mul(f32.AffineId().Offset(layout.FPt(qoff)))
			trans, off := transformOffset(state.t)
			aux, bounds, _ := d.boundsForTransformedRect(clipRect, trans)
			d.addClipPath(state, aux, keys.of(aux, trans), bounds, off)
			d.paint(state, viewport, keys)
			state.cpath = parent
		}
		state.t = base
		return
	}
	sz := state.image.size()
	imgRect := f32.Rectangle{Max: layout.FPt(sz)}
	parent := state.cpath
	for ; len(data) >= ops.ImageQuadLen; data = data[ops.ImageQuadLen:] {
		qoff, clipRect := quad(data)
		off := f32.Pt(ox+float32(qoff.X), oy+float32(qoff.Y))
		// The quad's clip, as addClipPath would intersect it.
		intersect := clipRect.Add(off)
		if parent != nil {
			intersect = parent.intersect.Intersect(intersect)
		}
		cl := viewport.Intersect(imgRect.Add(off))
		cl = intersect.Intersect(cl)
		if cl.Empty() {
			continue
		}
		bounds := cl.Round()
		img := imageOp{
			clip:     bounds,
			material: state.materialFor(imgRect, off, f32.AffineId(), bounds),
			inLayer:  len(d.opacityStack) > 0,
		}
		// A rectangle clip never needs coverage itself; its ancestors might.
		if !clipContainsPaint(parent, bounds) {
			d.addClipPath(state, nil, opKey{}, clipRect, off)
			img.path = state.cpath
			state.cpath = parent
		}
		if n := len(d.opacityStack); n > 0 {
			idx := d.opacityStack[n-1]
			lb := d.layers[idx].clip
			if lb.Empty() {
				d.layers[idx].clip = img.clip
			} else {
				d.layers[idx].clip = lb.Union(img.clip)
			}
		}
		d.imageOps = append(d.imageOps, img)
	}
}

// All rounded-path ancestors must contain the entire painted pixel rectangle.
// Unknown paths, strokes and transformed curves retain normal coverage.
func clipContainsPaint(path *pathOp, bounds image.Rectangle) bool {
	for p := path; p != nil; p = p.parent {
		if p.path && (p.interior.Empty() || !bounds.In(p.interior)) {
			return false
		}
	}
	return true
}

func expandPathOp(p *pathOp, clip image.Rectangle) {
	for p != nil {
		pclip := p.clip
		if !pclip.Empty() {
			clip = clip.Union(pclip)
		}
		p.clip = clip
		p = p.parent
	}
}

func (d *drawState) materialFor(rect f32.Rectangle, off f32.Point, partTrans f32.Affine2D, clip image.Rectangle) material {
	m := material{
		opacity: 1.,
		uvTrans: f32.AffineId(),
	}
	switch d.matType {
	case materialColor:
		m.material = materialColor
		m.color = f32color.LinearFromSRGB(d.color)
		m.opaque = m.color.A == 1.0
	case materialLinearGradient:
		m.material = materialLinearGradient

		m.color1 = f32color.LinearFromSRGB(d.color1)
		m.color2 = f32color.LinearFromSRGB(d.color2)
		m.opaque = m.color1.A == 1.0 && m.color2.A == 1.0

		m.uvTrans = gradientSpaceTransform(clip, d.t, d.stop1, d.stop2)
	case materialTexture:
		m.material = materialTexture
		dr := rect.Add(off).Round()
		sz := d.image.size()
		sr := f32.Rectangle{
			Max: f32.Point{
				X: float32(sz.X),
				Y: float32(sz.Y),
			},
		}
		dx := float32(dr.Dx())
		sdx := sr.Dx()
		sr.Min.X += float32(clip.Min.X-dr.Min.X) * sdx / dx
		sr.Max.X -= float32(dr.Max.X-clip.Max.X) * sdx / dx
		dy := float32(dr.Dy())
		sdy := sr.Dy()
		sr.Min.Y += float32(clip.Min.Y-dr.Min.Y) * sdy / dy
		sr.Max.Y -= float32(dr.Max.Y-clip.Max.Y) * sdy / dy
		uvScale, uvOffset := texSpaceTransform(sr, sz)
		m.uvTrans = partTrans.Mul(f32.AffineId().Scale(f32.Point{}, uvScale).Offset(uvOffset))
		m.data = d.image
	}
	return m
}

var whiteTint = color.NRGBA{R: 255, G: 255, B: 255, A: 255}

func (r *renderer) uploadImages(cache *textureCache, ops []imageOp) {
	// Reserve all instance storage before choosing shared tinted textures. A
	// successful preparation guarantees that DrawQuads cannot fall back midway.
	tintedQuads := false
	coveredQuads := false
	if b, ok := r.ctx.(driver.CoveredQuadBatcher); ok {
		coveredQuads = b.SupportsCoverageQuads()
	}
	if !r.noQuads {
		for _, img := range ops {
			if img.material.material == materialTexture && img.material.data.tint != whiteTint && (img.clipType == clipTypeNone || coveredQuads) && !img.inLayer {
				if b, ok := r.ctx.(driver.TintedQuadBatcher); ok {
					tintedQuads = b.PrepareQuads(len(ops))
				}
				break
			}
		}
	}
	for i := range ops {
		img := &ops[i]
		m := &img.material
		if m.material != materialTexture {
			continue
		}
		data := m.data
		m.color = f32color.RGBA{R: 1, G: 1, B: 1, A: 1}
		if tintedQuads && (img.clipType == clipTypeNone || coveredQuads) && !img.inLayer {
			m.color = f32color.LinearFromSRGB(data.tint)
			data.tint = whiteTint
		}
		m.tex = r.texHandle(cache, data)
	}
}

// The portable fallback bakes tint into an independently cached texture.
// This also handles path clips and opacity layers, whose existing shaders
// have no tint uniform. Never modify the image held by the caller.
func tintImage(src *image.RGBA, tint color.NRGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	c := f32color.LinearFromSRGB(tint)
	var lut [256][3]byte
	for i := range lut {
		v := f32color.LinearFromSRGB(color.NRGBA{R: byte(i), G: byte(i), B: byte(i), A: 255})
		out := (f32color.RGBA{R: v.R * c.R, G: v.G * c.G, B: v.B * c.B, A: 1}).SRGB()
		lut[i] = [3]byte{out.R, out.G, out.B}
	}
	for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
		for x := src.Rect.Min.X; x < src.Rect.Max.X; x++ {
			i, j := src.PixOffset(x, y), dst.PixOffset(x, y)
			dst.Pix[j], dst.Pix[j+1], dst.Pix[j+2] = lut[src.Pix[i]][0], lut[src.Pix[i+1]][1], lut[src.Pix[i+2]][2]
			dst.Pix[j+3] = byte((uint32(src.Pix[i+3])*uint32(tint.A) + 127) / 255)
		}
	}
	return dst
}

func (r *renderer) prepareDrawOps(ops []imageOp) {
	for _, img := range ops {
		m := img.material
		switch m.material {
		case materialTexture:
			r.ctx.PrepareTexture(m.tex)
		}

		var fbo FBO
		switch img.clipType {
		case clipTypeNone:
			continue
		case clipTypePath:
			fbo = r.pather.stenciler.cover(img.place.Idx)
		case clipTypeIntersection:
			fbo = r.pather.stenciler.intersections.fbos[img.place.Idx]
		}
		r.ctx.PrepareTexture(fbo.tex)
	}
}

// drawOps draws ops in order. Keel patch: consecutive ops clipped to a plain
// rectangle (or a coverage mask when supported) and filled with a solid
// color or a texture go to the device as
// one batch when it implements driver.QuadBatcher, up to
// driver.MaxQuadTextures textures a batch, instead of a draw call each
// (thousands a frame for a screen of text from a glyph atlas's pages).
func (r *renderer) drawOps(target driver.Texture, isFBO bool, opOff, viewport image.Point, ops []imageOp) {
	batcher, ok := r.ctx.(driver.QuadBatcher)
	coveredQuads := false
	if b, ok := r.ctx.(driver.CoveredQuadBatcher); ok {
		coveredQuads = b.SupportsCoverageQuads()
	}
	if !ok || isFBO || r.noQuads {
		r.drawEachOp(target, isFBO, opOff, viewport, ops, nil)
		return
	}
	flush := func() {
		if len(r.quadOps) == 0 {
			return
		}
		if !batcher.DrawQuads(r.quadTexs, r.quads) {
			// The device cannot batch: draw these one by one, and stop trying.
			r.noQuads = true
			r.drawEachOp(target, isFBO, opOff, viewport, ops, r.quadOps)
		}
		clear(r.quadTexs)
		r.quads, r.quadOps, r.quadTexs = r.quads[:0], r.quadOps[:0], r.quadTexs[:0]
	}
	for i := 0; i < len(ops); i++ {
		img := ops[i]
		next := i + img.layerOps
		if img.glass != nil {
			flush()
			if bg, ok := r.ctx.(driver.BackdropGlassDevice); ok && target != nil {
				p := *img.glass
				p.Rect = p.Rect.Add(opOff)
				p.Clip = p.Clip.Add(opOff)
				bg.DrawBackdropGlass(target, viewport, p)
				r.ctx.Viewport(0, 0, viewport.X, viewport.Y)
			}
			i = next
			continue
		}
		m := img.material
		if img.clipType != clipTypeNone && !coveredQuads || m.material != materialColor && m.material != materialTexture {
			flush()
			r.drawEachOp(target, isFBO, opOff, viewport, ops[i:next+1], nil)
			i = next
			continue
		}
		var cover FBO
		switch img.clipType {
		case clipTypePath:
			cover = r.pather.stenciler.cover(img.place.Idx)
		case clipTypeIntersection:
			cover = r.pather.stenciler.intersections.fbos[img.place.Idx]
		}
		needed := 0
		for _, tex := range []driver.Texture{m.tex, cover.tex} {
			if tex != nil && !slices.Contains(r.quadTexs, tex) {
				needed++
			}
		}
		if len(r.quadTexs)+needed > driver.MaxQuadTextures {
			flush()
		}
		addTexture := func(tex driver.Texture) int {
			if tex == nil {
				return -1
			}
			if i := slices.Index(r.quadTexs, tex); i >= 0 {
				return i
			}
			i := len(r.quadTexs)
			r.quadTexs = append(r.quadTexs, tex)
			return i
		}
		slot := -1
		if m.material == materialTexture {
			slot = addTexture(m.tex)
		}
		coverSlot := addTexture(cover.tex)
		scale, off := clipSpaceTransform(img.clip.Add(opOff), viewport)
		q := driver.Quad{Transform: [4]float32{scale.X, scale.Y, off.X, off.Y}}
		if m.material == materialColor {
			q.UV0[3] = -1
			c := m.color
			q.Color = [4]float32{c.R * m.opacity, c.G * m.opacity, c.B * m.opacity, c.A * m.opacity}
		} else {
			t1, t2, t3, t4, t5, t6 := m.uvTrans.Elems()
			q.UV0, q.UV1 = [4]float32{t1, t2, t3, float32(slot)}, [4]float32{t4, t5, t6, 0}
			q.Color = [4]float32{m.color.R * m.opacity, m.color.G * m.opacity, m.color.B * m.opacity, m.color.A * m.opacity}
		}
		if coverSlot >= 0 {
			uv := image.Rectangle{Min: img.place.Pos, Max: img.place.Pos.Add(img.clip.Size())}
			cs, co := texSpaceTransform(f32.FRect(uv), cover.size)
			q.UV1[3] = float32(coverSlot + 1)
			q.Cover = [4]float32{cs.X, cs.Y, co.X, co.Y}
		}
		r.quads = append(r.quads, q)
		r.quadOps = append(r.quadOps, i)
		i = next
	}
	flush()
}

// drawEachOp draws ops one draw call each: those listed in only, or all.
func (r *renderer) drawEachOp(target driver.Texture, isFBO bool, opOff, viewport image.Point, ops []imageOp, only []int) {
	var coverTex driver.Texture
	for k := 0; ; k++ {
		var i int
		if only != nil {
			if k == len(only) {
				break
			}
			i = only[k]
		} else {
			if k >= len(ops) {
				break
			}
			i = k
		}
		img := ops[i]
		if only == nil {
			k += img.layerOps
		}
		if img.glass != nil {
			if bg, ok := r.ctx.(driver.BackdropGlassDevice); ok && target != nil {
				p := *img.glass
				p.Rect = p.Rect.Add(opOff)
				p.Clip = p.Clip.Add(opOff)
				bg.DrawBackdropGlass(target, viewport, p)
				r.ctx.Viewport(0, 0, viewport.X, viewport.Y)
			}
			continue
		}
		m := img.material
		switch m.material {
		case materialTexture:
			r.ctx.BindTexture(0, m.tex)
		}
		drc := img.clip.Add(opOff)

		scale, off := clipSpaceTransform(drc, viewport)
		var fbo FBO
		fboIdx := 0
		if isFBO {
			fboIdx = 1
		}
		switch img.clipType {
		case clipTypeNone:
			p := r.blitter.pipelines[fboIdx][m.material]
			p.bind(r.ctx)
			r.ctx.BindVertexBuffer(r.blitter.quadVerts, 0)
			r.blitter.blit(m.material, isFBO, m.color, m.color1, m.color2, scale, off, m.opacity, m.uvTrans)
			continue
		case clipTypePath:
			fbo = r.pather.stenciler.cover(img.place.Idx)
		case clipTypeIntersection:
			fbo = r.pather.stenciler.intersections.fbos[img.place.Idx]
		}
		if coverTex != fbo.tex {
			coverTex = fbo.tex
			r.ctx.BindTexture(1, coverTex)
		}
		uv := image.Rectangle{
			Min: img.place.Pos,
			Max: img.place.Pos.Add(drc.Size()),
		}
		coverScale, coverOff := texSpaceTransform(f32.FRect(uv), fbo.size)
		p := r.pather.coverer.pipelines[fboIdx][m.material]
		p.bind(r.ctx)
		r.ctx.BindVertexBuffer(r.blitter.quadVerts, 0)
		r.pather.cover(m.material, isFBO, m.color, m.color1, m.color2, scale, off, m.uvTrans, coverScale, coverOff)
	}
}

func (b *blitter) blit(mat materialType, fbo bool, col f32color.RGBA, col1, col2 f32color.RGBA, scale, off f32.Point, opacity float32, uvTrans f32.Affine2D) {
	fboIdx := 0
	if fbo {
		fboIdx = 1
	}
	p := b.pipelines[fboIdx][mat]
	p.bind(b.ctx)
	var uniforms *blitUniforms
	switch mat {
	case materialColor:
		b.colUniforms.color = col
		uniforms = &b.colUniforms.blitUniforms
	case materialTexture:
		t1, t2, t3, t4, t5, t6 := uvTrans.Elems()
		uniforms = &b.texUniforms.blitUniforms
		uniforms.uvTransformR1 = [4]float32{t1, t2, t3, 0}
		uniforms.uvTransformR2 = [4]float32{t4, t5, t6, 0}
	case materialLinearGradient:
		b.linearGradientUniforms.color1 = col1
		b.linearGradientUniforms.color2 = col2

		t1, t2, t3, t4, t5, t6 := uvTrans.Elems()
		uniforms = &b.linearGradientUniforms.blitUniforms
		uniforms.uvTransformR1 = [4]float32{t1, t2, t3, 0}
		uniforms.uvTransformR2 = [4]float32{t4, t5, t6, 0}
	}
	uniforms.fbo = 0
	if fbo {
		uniforms.fbo = 1
	}
	uniforms.opacity = opacity
	uniforms.transform = [4]float32{scale.X, scale.Y, off.X, off.Y}
	p.UploadUniforms(b.ctx)
	b.ctx.DrawArrays(0, 4)
}

// newUniformBuffer creates a new GPU uniform buffer backed by the
// structure uniformBlock points to.
func newUniformBuffer(b driver.Device, uniforms []byte) *uniformBuffer {
	ubuf, err := b.NewBuffer(driver.BufferBindingUniforms, len(uniforms))
	if err != nil {
		panic(err)
	}
	return &uniformBuffer{buf: ubuf, ptr: uniforms}
}

func (u *uniformBuffer) Upload() {
	u.buf.Upload(u.ptr)
}

func (u *uniformBuffer) Release() {
	u.buf.Release()
	u.buf = nil
}

func (p *pipeline) UploadUniforms(ctx driver.Device) {
	p.ensure()
	if p.uniforms != nil {
		p.uniforms.Upload()
		ctx.BindUniforms(p.uniforms.buf)
	}
}

func (p *pipeline) Release() {
	p.load = nil
	if p.pipeline != nil {
		p.pipeline.Release()
	}
	if p.uniforms != nil {
		p.uniforms.Release()
	}
	*p = pipeline{}
}

// texSpaceTransform return the scale and offset that transforms the given subimage
// into quad texture coordinates.
func texSpaceTransform(r f32.Rectangle, bounds image.Point) (f32.Point, f32.Point) {
	size := f32.Point{X: float32(bounds.X), Y: float32(bounds.Y)}
	scale := f32.Point{X: r.Dx() / size.X, Y: r.Dy() / size.Y}
	offset := f32.Point{X: r.Min.X / size.X, Y: r.Min.Y / size.Y}
	return scale, offset
}

// gradientSpaceTransform maps normalized quad coordinates through the inverse
// paint transform into the local gradient. Texture bounding-box transforms do
// not apply to gradients: scaling or shearing the infinite paint rectangle
// otherwise changes the stops' positions and produces a color jump.
func gradientSpaceTransform(clip image.Rectangle, transform f32.Affine2D, stop1, stop2 f32.Point) f32.Affine2D {
	a, b, x, c, e, y := transform.Invert().Elems()
	dx, dy := float64(stop2.X-stop1.X), float64(stop2.Y-stop1.Y)
	length2 := dx*dx + dy*dy
	if length2 == 0 {
		return f32.NewAffine2D(0, 0, 0, 0, 0, 0)
	}
	// Build coefficients directly, avoiding reciprocal-scale Affine2D values
	// close to zero (its diagonal is represented relative to one).
	px := float64(a)*float64(clip.Min.X) + float64(b)*float64(clip.Min.Y) + float64(x-stop1.X)
	py := float64(c)*float64(clip.Min.X) + float64(e)*float64(clip.Min.Y) + float64(y-stop1.Y)
	w, h := float64(clip.Dx()), float64(clip.Dy())
	return f32.NewAffine2D(
		float32((dx*float64(a)+dy*float64(c))*w/length2), float32((dx*float64(b)+dy*float64(e))*h/length2), float32((dx*px+dy*py)/length2),
		float32((-dy*float64(a)+dx*float64(c))*w/length2), float32((-dy*float64(b)+dx*float64(e))*h/length2), float32((-dy*px+dx*py)/length2),
	)
}

// clipSpaceTransform returns the scale and offset that transforms the given
// rectangle from a viewport into GPU driver device coordinates.
func clipSpaceTransform(r image.Rectangle, viewport image.Point) (f32.Point, f32.Point) {
	// First, transform UI coordinates to device coordinates:
	//
	//	[(-1, -1) (+1, -1)]
	//	[(-1, +1) (+1, +1)]
	//
	x, y := float32(r.Min.X), float32(r.Min.Y)
	w, h := float32(r.Dx()), float32(r.Dy())
	vx, vy := 2/float32(viewport.X), 2/float32(viewport.Y)
	x = x*vx - 1
	y = y*vy - 1
	w *= vx
	h *= vy

	// Then, compute the transformation from the fullscreen quad to
	// the rectangle at (x, y) and dimensions (w, h).
	scale := f32.Point{X: w * .5, Y: h * .5}
	offset := f32.Point{X: x + w*.5, Y: y + h*.5}

	return scale, offset
}

// Fill in maximal Y coordinates of the NW and NE corners.
func fillMaxY(verts []byte) {
	contour := 0
	bo := binary.LittleEndian
	for len(verts) > 0 {
		maxy := float32(math.Inf(-1))
		i := 0
		for ; i+vertStride*4 <= len(verts); i += vertStride * 4 {
			vert := verts[i : i+vertStride]
			// MaxY contains the integer contour index.
			pathContour := int(bo.Uint32(vert[int(unsafe.Offsetof(((*vertex)(nil)).MaxY)):]))
			if contour != pathContour {
				contour = pathContour
				break
			}
			fromy := math.Float32frombits(bo.Uint32(vert[int(unsafe.Offsetof(((*vertex)(nil)).FromY)):]))
			ctrly := math.Float32frombits(bo.Uint32(vert[int(unsafe.Offsetof(((*vertex)(nil)).CtrlY)):]))
			toy := math.Float32frombits(bo.Uint32(vert[int(unsafe.Offsetof(((*vertex)(nil)).ToY)):]))
			if fromy > maxy {
				maxy = fromy
			}
			if ctrly > maxy {
				maxy = ctrly
			}
			if toy > maxy {
				maxy = toy
			}
		}
		fillContourMaxY(maxy, verts[:i])
		verts = verts[i:]
	}
}

func fillContourMaxY(maxy float32, verts []byte) {
	bo := binary.LittleEndian
	for i := 0; i < len(verts); i += vertStride {
		off := int(unsafe.Offsetof(((*vertex)(nil)).MaxY))
		bo.PutUint32(verts[i+off:], math.Float32bits(maxy))
	}
}

func (d *drawOps) writeVertCache(n int) []byte {
	d.vertCache = append(d.vertCache, make([]byte, n)...)
	return d.vertCache[len(d.vertCache)-n:]
}

// transform, split paths as needed, calculate maxY, bounds and create GPU vertices.
func (d *drawOps) buildVerts(pathData []byte, tr f32.Affine2D, outline bool, strWidth float32) (verts []byte, bounds f32.Rectangle) {
	inf := float32(math.Inf(+1))
	d.qs.bounds = f32.Rectangle{
		Min: f32.Point{X: inf, Y: inf},
		Max: f32.Point{X: -inf, Y: -inf},
	}
	d.qs.d = d
	startLength := len(d.vertCache)

	switch {
	case strWidth > 0:
		// Stroke path.
		ss := stroke.StrokeStyle{
			Width: strWidth,
		}
		// Stroke in path coordinates once; the existing transform and splitter
		// still run per raster transform, including nonuniform scale and shear.
		quads, ok := d.strokeCache.get(pathData, strWidth)
		if !ok {
			quads = d.strokeScratch.Commands(ss, pathData)
			if d.strokeCache.admit(pathData, strWidth) {
				d.strokeCache.put(pathData, strWidth, quads)
			}
		}
		for _, quad := range quads {
			d.qs.contour = quad.Contour
			quad.Quad = quad.Quad.Transform(tr)

			d.qs.splitAndEncode(quad.Quad)
		}
		d.strokeScratch.Trim()

	case outline:
		decodeToOutlineQuads(&d.qs, tr, pathData)
	}

	fillMaxY(d.vertCache[startLength:])
	return d.vertCache[startLength:], d.qs.bounds
}

// decodeOutlineQuads decodes scene commands, splits them into quadratic béziers
// as needed and feeds them to the supplied splitter.
func decodeToOutlineQuads(qs *quadSplitter, tr f32.Affine2D, pathData []byte) {
	for len(pathData) >= scene.CommandSize+4 {
		qs.contour = binary.LittleEndian.Uint32(pathData)
		cmd := ops.DecodeCommand(pathData[4:])
		switch cmd.Op() {
		case scene.OpLine:
			var q stroke.QuadSegment
			q.From, q.To = scene.DecodeLine(cmd)
			q.Ctrl = q.From.Add(q.To).Mul(.5)
			q = q.Transform(tr)
			qs.splitAndEncode(q)
		case scene.OpGap:
			var q stroke.QuadSegment
			q.From, q.To = scene.DecodeGap(cmd)
			q.Ctrl = q.From.Add(q.To).Mul(.5)
			q = q.Transform(tr)
			qs.splitAndEncode(q)
		case scene.OpQuad:
			var q stroke.QuadSegment
			q.From, q.Ctrl, q.To = scene.DecodeQuad(cmd)
			q = q.Transform(tr)
			qs.splitAndEncode(q)
		case scene.OpCubic:
			from, ctrl0, ctrl1, to := scene.DecodeCubic(cmd)
			qs.scratch = stroke.SplitCubic(from, ctrl0, ctrl1, to, qs.scratch[:0])
			for _, q := range qs.scratch {
				q = q.Transform(tr)
				qs.splitAndEncode(q)
			}
		default:
			panic("unsupported scene command")
		}
		pathData = pathData[scene.CommandSize+4:]
	}
}

// create GPU vertices for transformed r, find the bounds and establish texture transform.
func (d *drawOps) boundsForTransformedRect(r f32.Rectangle, tr f32.Affine2D) (aux []byte, bnd f32.Rectangle, ptr f32.Affine2D) {
	ptr = f32.AffineId()
	if tr == f32.AffineId() {
		// fast-path to allow blitting of pure rectangles.
		bnd = r
		return
	}

	// transform all corners, find new bounds
	corners := [4]f32.Point{
		tr.Transform(r.Min), tr.Transform(f32.Pt(r.Max.X, r.Min.Y)),
		tr.Transform(r.Max), tr.Transform(f32.Pt(r.Min.X, r.Max.Y)),
	}
	bnd.Min = f32.Pt(math.MaxFloat32, math.MaxFloat32)
	bnd.Max = f32.Pt(-math.MaxFloat32, -math.MaxFloat32)
	for _, c := range corners {
		if c.X < bnd.Min.X {
			bnd.Min.X = c.X
		}
		if c.Y < bnd.Min.Y {
			bnd.Min.Y = c.Y
		}
		if c.X > bnd.Max.X {
			bnd.Max.X = c.X
		}
		if c.Y > bnd.Max.Y {
			bnd.Max.Y = c.Y
		}
	}

	// build the GPU vertices
	l := len(d.vertCache)
	d.vertCache = append(d.vertCache, make([]byte, vertStride*4*4)...)
	aux = d.vertCache[l:]
	encodeQuadTo(aux, 0, corners[0], corners[0].Add(corners[1]).Mul(0.5), corners[1])
	encodeQuadTo(aux[vertStride*4:], 0, corners[1], corners[1].Add(corners[2]).Mul(0.5), corners[2])
	encodeQuadTo(aux[vertStride*4*2:], 0, corners[2], corners[2].Add(corners[3]).Mul(0.5), corners[3])
	encodeQuadTo(aux[vertStride*4*3:], 0, corners[3], corners[3].Add(corners[0]).Mul(0.5), corners[0])
	fillMaxY(aux)

	// establish the transform mapping from bounds rectangle to transformed corners
	var P1, P2, P3 f32.Point
	P1.X = (corners[1].X - bnd.Min.X) / (bnd.Max.X - bnd.Min.X)
	P1.Y = (corners[1].Y - bnd.Min.Y) / (bnd.Max.Y - bnd.Min.Y)
	P2.X = (corners[2].X - bnd.Min.X) / (bnd.Max.X - bnd.Min.X)
	P2.Y = (corners[2].Y - bnd.Min.Y) / (bnd.Max.Y - bnd.Min.Y)
	P3.X = (corners[3].X - bnd.Min.X) / (bnd.Max.X - bnd.Min.X)
	P3.Y = (corners[3].Y - bnd.Min.Y) / (bnd.Max.Y - bnd.Min.Y)
	sx, sy := P2.X-P3.X, P2.Y-P3.Y
	ptr = f32.NewAffine2D(sx, P2.X-P1.X, P1.X-sx, sy, P2.Y-P1.Y, P1.Y-sy).Invert()

	return aux, bnd, ptr
}

// transformOffset a transform into two parts, one which is pure integer offset
// and the other representing the scaling, shearing and rotation and fractional
// offset.
func transformOffset(t f32.Affine2D) (f32.Affine2D, f32.Point) {
	sx, hx, ox, hy, sy, oy := t.Elems()
	iox, fox := math.Modf(float64(ox))
	ioy, foy := math.Modf(float64(oy))
	ft := f32.NewAffine2D(sx, hx, float32(fox), hy, sy, float32(foy))
	ip := f32.Pt(float32(iox), float32(ioy))
	return ft, ip
}

func newShaders(ctx driver.Device, vsrc, fsrc shader.Sources) (vert driver.VertexShader, frag driver.FragmentShader, err error) {
	vert, err = ctx.NewVertexShader(vsrc)
	if err != nil {
		return
	}
	frag, err = ctx.NewFragmentShader(fsrc)
	if err != nil {
		vert.Release()
	}
	return
}
