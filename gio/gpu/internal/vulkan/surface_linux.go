// SPDX-License-Identifier: Unlicense OR MIT

//go:build linux && !android && !novulkan

package vulkan

import (
	"errors"
	"fmt"

	"gioui.org/shader"
	"github.com/dyike/keel/gio/gpu/internal/driver"
	"github.com/dyike/keel/gio/internal/surface"
	"github.com/dyike/keel/gio/internal/vk"
)

type ycbcrConvKey struct {
	format    vk.Format
	model     vk.YcbcrModel
	fullRange bool
}

type ycbcrSampKey struct {
	conv      ycbcrConvKey
	minFilter vk.Filter
	magFilter vk.Filter
}

type surfaceState struct {
	enabled       bool
	disable       func()
	ycbcrConvs    map[ycbcrConvKey]vk.SamplerYcbcrConversion
	ycbcrSamplers map[ycbcrSampKey]vk.Sampler
}

type ycbcrPipeDesc struct {
	vsSPIRV    string
	fsSPIRV    string
	fsSrc      shader.Sources
	blend      driver.BlendDesc
	top        vk.PrimitiveTopology
	binds      []vk.VertexInputBindingDescription
	attrs      []vk.VertexInputAttributeDescription
	fmt        vk.Format
	pushRanges []vk.PushConstantRange
	ninputs    int
}

func (b *Backend) initSurfaces() {
	if !vk.DMABufSupported(b.dev) {
		return
	}
	b.surfaces = surfaceState{
		enabled:       true,
		disable:       surface.EnableDMABuf(),
		ycbcrConvs:    make(map[ycbcrConvKey]vk.SamplerYcbcrConversion),
		ycbcrSamplers: make(map[ycbcrSampKey]vk.Sampler),
	}
}

func (b *Backend) releaseSurfaces() {
	if b.surfaces.disable != nil {
		b.surfaces.disable()
		b.surfaces.disable = nil
	}
	for _, s := range b.surfaces.ycbcrSamplers {
		vk.DestroySampler(b.dev, s)
	}
	for _, c := range b.surfaces.ycbcrConvs {
		vk.DestroySamplerYcbcrConversion(b.dev, c)
	}
	b.surfaces.ycbcrSamplers = nil
	b.surfaces.ycbcrConvs = nil
	b.surfaces.enabled = false
}

func (b *Backend) ycbcrResources(key ycbcrSampKey) (vk.SamplerYcbcrConversion, vk.Sampler, error) {
	conv, ok := b.surfaces.ycbcrConvs[key.conv]
	if !ok {
		var err error
		conv, err = vk.CreateSamplerYcbcrConversion(b.physDev, b.dev, key.conv.format, key.conv.model, key.conv.fullRange)
		if err != nil {
			return 0, 0, err
		}
		b.surfaces.ycbcrConvs[key.conv] = conv
	}
	samp, ok := b.surfaces.ycbcrSamplers[key]
	if !ok {
		var err error
		samp, err = vk.CreateYcbcrSampler(b.dev, conv, key.minFilter, key.magFilter)
		if err != nil {
			return 0, 0, err
		}
		b.surfaces.ycbcrSamplers[key] = samp
	}
	return conv, samp, nil
}

func dmaFormatFor(fourcc uint32) (format vk.Format, isYCbCr bool, alphaOne bool, ok bool) {
	switch fourcc {
	case 0x3231564e: // NV12
		return vk.FORMAT_G8_B8R8_2PLANE_420_UNORM, true, false, true
	case 0x30313050: // P010
		return vk.FORMAT_G10X6_B10X6R10X6_2PLANE_420_UNORM_3P16, true, false, true
	case 0x32315559: // YU12 / I420
		return vk.FORMAT_G8_B8_R8_3PLANE_420_UNORM, true, false, true
	case 0x34325241: // AR24 (ARGB8888 -> BGRA in little-endian memory)
		return vk.FORMAT_B8G8R8A8_SRGB, false, false, true
	case 0x34325258: // XR24 (XRGB8888 -> BGRX in little-endian memory)
		return vk.FORMAT_B8G8R8A8_SRGB, false, true, true
	case 0x34324241: // AB24 (ABGR8888 -> RGBA in little-endian memory)
		return vk.FORMAT_R8G8B8A8_SRGB, false, false, true
	case 0x34324258: // XB24 (XBGR8888 -> RGBX in little-endian memory)
		return vk.FORMAT_R8G8B8A8_SRGB, false, true, true
	default:
		return 0, false, false, false
	}
}

func ycbcrModelFor(colorSpace uint32) vk.YcbcrModel {
	switch colorSpace {
	case 709:
		return vk.YCBCR_MODEL_709
	case 2020:
		return vk.YCBCR_MODEL_2020
	default:
		return vk.YCBCR_MODEL_601
	}
}

func vkFilterFor(f driver.TextureFilter) vk.Filter {
	switch f {
	case driver.FilterLinear, driver.FilterLinearMipmapLinear:
		return vk.FILTER_LINEAR
	default:
		return vk.FILTER_NEAREST
	}
}

// NewSurfaceTexture imports a Linux DMA-BUF into a Vulkan texture without
// copying pixels. Multi-planar YUV formats (NV12, P010, I420) use hardware
// VkSamplerYcbcrConversion and sRGB-decoded pipeline variants.
func (b *Backend) NewSurfaceTexture(handle uintptr, width, height int, minFilter, magFilter driver.TextureFilter) (driver.Texture, error) {
	img, release, ok := surface.AcquireDMABuf(handle)
	if !ok {
		return nil, errors.New("vulkan: expired DMA-BUF")
	}
	fail := func(err error) (driver.Texture, error) {
		if img.OnError != nil {
			img.OnError(err)
		}
		release()
		return nil, err
	}
	if !b.surfaces.enabled || width != img.Width || height != img.Height {
		return fail(errors.New("vulkan: DMA-BUF import unavailable or size mismatch"))
	}
	format, isYCbCr, alphaOne, ok := dmaFormatFor(img.FourCC)
	if !ok {
		return fail(fmt.Errorf("vulkan: unsupported DMA-BUF fourcc=%#x", img.FourCC))
	}
	minF, magF := vkFilterFor(minFilter), vkFilterFor(magFilter)

	var (
		conv          vk.SamplerYcbcrConversion
		sampler       vk.Sampler
		yKey          ycbcrSampKey
		sharedSampler bool
		err           error
	)
	if isYCbCr {
		yKey = ycbcrSampKey{
			conv: ycbcrConvKey{
				format:    format,
				model:     ycbcrModelFor(img.ColorSpace),
				fullRange: img.FullRange,
			},
			minFilter: minF,
			magFilter: magF,
		}
		conv, sampler, err = b.ycbcrResources(yKey)
		if err != nil {
			return fail(err)
		}
		sharedSampler = true
	} else {
		sampler, err = vk.CreateSampler(b.dev, minF, magF, 1)
		if err != nil {
			return fail(mapErr(err))
		}
	}

	var dmaWaitSems []vk.Semaphore
	destroyWaitSems := func() {
		for _, sem := range dmaWaitSems {
			vk.DestroySemaphore(b.dev, sem)
		}
	}
	planes := make([]vk.DMABufPlaneLayout, len(img.Planes))
	for i, p := range img.Planes {
		planes[i] = vk.DMABufPlaneLayout{
			FD:     p.FD,
			Offset: p.Offset,
			Pitch:  p.Pitch,
		}
		dupFD := false
		for j := 0; j < i; j++ {
			if img.Planes[j].FD == p.FD {
				dupFD = true
				break
			}
		}
		if !dupFD {
			sem, err := vk.ExportDMABufReadSemaphore(b.dev, p.FD)
			if err != nil {
				destroyWaitSems()
				if !sharedSampler {
					vk.DestroySampler(b.dev, sampler)
				}
				return fail(err)
			}
			if sem != 0 {
				dmaWaitSems = append(dmaWaitSems, sem)
			}
		}
	}
	vkImg, mems, view, err := vk.ImportDMABufImage(b.physDev, b.dev, format, width, height, planes, img.Planes[0].Modifier, conv, alphaOne)
	if err != nil {
		destroyWaitSems()
		if !sharedSampler {
			vk.DestroySampler(b.dev, sampler)
		}
		return fail(err)
	}
	t := &Texture{
		backend:        b,
		img:            vkImg,
		mem:            mems[0],
		extraMems:      mems[1:],
		view:           view,
		sampler:        sampler,
		sharedSampler:  sharedSampler,
		ycbcrKey:       yKey,
		format:         format,
		mipmaps:        1,
		layout:         vk.IMAGE_LAYOUT_UNDEFINED,
		passLayout:     vk.IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL,
		width:          width,
		height:         height,
		dmaWaitSems:    dmaWaitSems,
		surfaceRelease: release,
	}
	return t, nil
}

func (b *Backend) activeGraphicsPipeline() *Pipeline {
	p := b.pipe
	if p == nil || p.ycbcrDesc == nil || len(p.desc.texBinds) == 0 {
		return p
	}
	tex := b.desc.texBinds[p.desc.texBinds[0]]
	if tex == nil || tex.ycbcrKey == (ycbcrSampKey{}) {
		return p
	}
	if p.ycbcrPipes == nil {
		p.ycbcrPipes = make(map[ycbcrSampKey]*Pipeline)
	}
	if vp, ok := p.ycbcrPipes[tex.ycbcrKey]; ok {
		return vp
	}
	vp, err := b.newYcbcrPipeline(p.ycbcrDesc, tex.sampler)
	if err != nil {
		return p
	}
	p.ycbcrPipes[tex.ycbcrKey] = vp
	b.allPipes = append(b.allPipes, vp)
	return vp
}

func (b *Backend) newYcbcrPipeline(d *ycbcrPipeDesc, immutableSampler vk.Sampler) (*Pipeline, error) {
	vsMod, err := vk.CreateShaderModule(b.dev, d.vsSPIRV)
	if err != nil {
		return nil, err
	}
	defer vk.DestroyShaderModule(b.dev, vsMod)

	fsCode := d.fsSPIRV
	if patched, ok := patchSPIRVSampleSRGB([]byte(fsCode)); ok {
		fsCode = string(patched)
	}
	fsMod, err := vk.CreateShaderModule(b.dev, fsCode)
	if err != nil {
		return nil, err
	}
	defer vk.DestroyShaderModule(b.dev, fsMod)

	descPool, err := createPipelineLayoutWithSampler(b.dev, d.fsSrc, d.pushRanges, immutableSampler)
	if err != nil {
		return nil, err
	}
	pass, err := vk.CreateRenderPass(b.dev, d.fmt, vk.ATTACHMENT_LOAD_OP_DONT_CARE,
		vk.IMAGE_LAYOUT_UNDEFINED, vk.IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL, nil)
	if err != nil {
		descPool.release(b.dev)
		return nil, err
	}
	defer vk.DestroyRenderPass(b.dev, pass)

	factorFor := func(f driver.BlendFactor) vk.BlendFactor {
		switch f {
		case driver.BlendFactorZero:
			return vk.BLEND_FACTOR_ZERO
		case driver.BlendFactorOne:
			return vk.BLEND_FACTOR_ONE
		case driver.BlendFactorOneMinusSrcAlpha:
			return vk.BLEND_FACTOR_ONE_MINUS_SRC_ALPHA
		case driver.BlendFactorDstColor:
			return vk.BLEND_FACTOR_DST_COLOR
		default:
			panic("unknown blend factor")
		}
	}
	pipe, err := vk.CreateGraphicsPipeline(b.dev, pass, vsMod, fsMod, d.blend.IsEnabled(), factorFor(d.blend.SrcFactor), factorFor(d.blend.DstFactor), d.top, d.binds, d.attrs, descPool.layout)
	if err != nil {
		descPool.release(b.dev)
		return nil, err
	}
	return &Pipeline{
		backend:    b,
		pipe:       pipe,
		desc:       descPool,
		pushRanges: d.pushRanges,
		ninputs:    d.ninputs,
	}, nil
}

func (p *Pipeline) releaseYcbcrVariants(d vk.Device) {
	for _, vp := range p.ycbcrPipes {
		vp.desc.release(d)
		vk.DestroyPipeline(d, vp.pipe)
		vp.pipe = 0
	}
	p.ycbcrPipes = nil
}

func (p *Pipeline) initYcbcrDesc(vs, fs *Shader, blend driver.BlendDesc, top vk.PrimitiveTopology, binds []vk.VertexInputBindingDescription, attrs []vk.VertexInputAttributeDescription, fmt vk.Format) {
	if p.backend.surfaces.enabled && len(fs.src.Textures) > 0 {
		p.ycbcrDesc = &ycbcrPipeDesc{
			vsSPIRV:    vs.src.SPIRV,
			fsSPIRV:    fs.src.SPIRV,
			fsSrc:      fs.src,
			blend:      blend,
			top:        top,
			binds:      binds,
			attrs:      attrs,
			fmt:        fmt,
			pushRanges: p.pushRanges,
			ninputs:    p.ninputs,
		}
	}
}
