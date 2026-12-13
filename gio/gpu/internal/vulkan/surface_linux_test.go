// SPDX-License-Identifier: Unlicense OR MIT

//go:build linux && !android && !novulkan

package vulkan

import (
	"os"
	"syscall"
	"testing"
	"unsafe"

	"gioui.org/shader/gio"
	"github.com/dyike/keel/gio/gpu/internal/driver"
	"github.com/dyike/keel/gio/internal/surface"
	"github.com/dyike/keel/gio/internal/vk"
	"github.com/ebitengine/purego"
)

func openTestVulkanBackend(t *testing.T) (*Backend, func()) {
	t.Helper()
	inst, err := vk.CreateInstance()
	if err != nil {
		t.Skipf("vulkan instance unavailable: %v", err)
	}
	physDev, qFam, err := vk.ChoosePhysicalDevice(inst, 0)
	if err != nil {
		vk.DestroyInstance(inst)
		t.Skipf("vulkan physical device unavailable: %v", err)
	}
	dev, err := vk.CreateDeviceAndQueue(physDev, qFam)
	if err != nil {
		vk.DestroyInstance(inst)
		t.Skipf("vulkan device unavailable: %v", err)
	}
	b, err := newVulkanDevice(driver.Vulkan{
		PhysDevice:  unsafe.Pointer(physDev),
		Device:      unsafe.Pointer(dev),
		QueueFamily: qFam,
		QueueIndex:  0,
		Format:      int(vk.FORMAT_B8G8R8A8_SRGB),
	})
	if err != nil {
		vk.DestroyDevice(dev)
		vk.DestroyInstance(inst)
		t.Fatalf("newVulkanDevice: %v", err)
	}
	return b.(*Backend), func() {
		b.Release()
		vk.DestroyDevice(dev)
		vk.DestroyInstance(inst)
	}
}

func TestGlassScratchUsesOutputFormat(t *testing.T) {
	b, cleanup := openTestVulkanBackend(t)
	defer cleanup()
	for _, size := range []int{32, 128} {
		if !b.glass.ensureScratch(b, size, size) {
			t.Fatalf("failed to allocate %dpx glass scratch textures", size)
		}
		if b.glass.texA.format != b.outFormat || b.glass.texB.format != b.outFormat {
			t.Fatal("glass textures must match the output render pass")
		}
	}
}

func TestVulkanDMABufSupportAndYcbcrPipeline(t *testing.T) {
	b, cleanup := openTestVulkanBackend(t)
	defer cleanup()

	if !vk.DMABufSupported(b.dev) {
		t.Skip("host Vulkan driver does not expose DMA-BUF extensions")
	}
	if !surface.DMABufSupported() {
		t.Fatal("surface.DMABufSupported() is false despite Vulkan DMA-BUF device")
	}

	// Verify SPIR-V sRGB patcher on Gio's real textured fragment shader (variant 2 = texture).
	fragSrc := gio.Shader_cover_frag[2]
	patched, ok := patchSPIRVSampleSRGB([]byte(fragSrc.SPIRV))
	if !ok || len(patched) <= len(fragSrc.SPIRV) {
		t.Fatalf("patchSPIRVSampleSRGB failed: ok=%v len=%d", ok, len(patched))
	}

	// Verify real Vulkan driver accepts the YCbCr conversion, immutable sampler,
	// and patched sRGB-decoding graphics pipeline.
	vsh, err := b.NewVertexShader(gio.Shader_cover_vert)
	if err != nil {
		t.Fatalf("NewVertexShader: %v", err)
	}
	defer vsh.Release()
	fsh, err := b.NewFragmentShader(fragSrc)
	if err != nil {
		t.Fatalf("NewFragmentShader: %v", err)
	}
	defer fsh.Release()

	pipe, err := b.NewPipeline(driver.PipelineDesc{
		VertexShader:   vsh,
		FragmentShader: fsh,
		VertexLayout: driver.VertexLayout{
			Inputs: []driver.InputDesc{
				{Type: 0, Size: 2, Offset: 0},
				{Type: 0, Size: 2, Offset: 8},
			},
			Stride: 16,
		},
		PixelFormat: driver.TextureFormatOutput,
		Topology:    driver.TopologyTriangles,
	})
	if err != nil {
		t.Fatalf("NewPipeline: %v", err)
	}
	defer pipe.Release()

	p := pipe.(*Pipeline)
	if p.ycbcrDesc == nil {
		t.Fatal("expected ycbcrDesc on textured pipeline")
	}
	p.ycbcrPipes = make(map[ycbcrSampKey]*Pipeline)
	for _, tc := range []struct {
		name   string
		format vk.Format
	}{
		{"NV12", vk.FORMAT_G8_B8R8_2PLANE_420_UNORM},
		{"YU12", vk.FORMAT_G8_B8_R8_3PLANE_420_UNORM},
	} {
		key := ycbcrSampKey{
			conv: ycbcrConvKey{
				format:    tc.format,
				model:     vk.YCBCR_MODEL_709,
				fullRange: false,
			},
			minFilter: vk.FILTER_LINEAR,
			magFilter: vk.FILTER_LINEAR,
		}
		_, samp, err := b.ycbcrResources(key)
		if err != nil {
			t.Fatalf("ycbcrResources(%s): %v", tc.name, err)
		}
		yp, err := b.newYcbcrPipeline(p.ycbcrDesc, samp)
		if err != nil {
			t.Fatalf("newYcbcrPipeline(%s): %v", tc.name, err)
		}
		// Allocate a full batch of descriptor sets from the immutable-sampler
		// pool to verify multi-planar combinedImageSamplerDescriptorCount
		// headroom does not hit VK_ERROR_OUT_OF_POOL_MEMORY.
		yp.desc.grow(b)
		if len(yp.desc.sets) == 0 {
			t.Fatalf("descPool.grow(%s) allocated 0 sets", tc.name)
		}
		p.ycbcrPipes[key] = yp
		b.allPipes = append(b.allPipes, yp)
	}
}

func TestVulkanRealGBMDMABufImport(t *testing.T) {
	b, cleanup := openTestVulkanBackend(t)
	defer cleanup()
	if !vk.DMABufSupported(b.dev) {
		t.Skip("host Vulkan driver does not expose DMA-BUF extensions")
	}

	drmFile, err := os.OpenFile("/dev/dri/renderD128", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no DRM render node: %v", err)
	}
	defer drmFile.Close()

	gbmLib, err := purego.Dlopen("libgbm.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Skipf("libgbm.so.1 unavailable: %v", err)
	}
	var (
		createDevice     func(int32) uintptr
		destroyDevice    func(uintptr)
		boCreate         func(uintptr, uint32, uint32, uint32, uint32) uintptr
		boDestroy        func(uintptr)
		boGetFD          func(uintptr) int32
		boGetPlaneCount  func(uintptr) int32
		boGetStridePlane func(uintptr, int32) uint32
		boGetOffset      func(uintptr, int32) uint32
		boGetModifier    func(uintptr) uint64
	)
	purego.RegisterLibFunc(&createDevice, gbmLib, "gbm_create_device")
	purego.RegisterLibFunc(&destroyDevice, gbmLib, "gbm_device_destroy")
	purego.RegisterLibFunc(&boCreate, gbmLib, "gbm_bo_create")
	purego.RegisterLibFunc(&boDestroy, gbmLib, "gbm_bo_destroy")
	purego.RegisterLibFunc(&boGetFD, gbmLib, "gbm_bo_get_fd")
	purego.RegisterLibFunc(&boGetPlaneCount, gbmLib, "gbm_bo_get_plane_count")
	purego.RegisterLibFunc(&boGetStridePlane, gbmLib, "gbm_bo_get_stride_for_plane")
	purego.RegisterLibFunc(&boGetOffset, gbmLib, "gbm_bo_get_offset")
	purego.RegisterLibFunc(&boGetModifier, gbmLib, "gbm_bo_get_modifier")

	gbmDev := createDevice(int32(drmFile.Fd()))
	if gbmDev == 0 {
		t.Skip("gbm_create_device failed")
	}
	defer destroyDevice(gbmDev)

	t.Run("XRGB8888", func(t *testing.T) {
		bo := boCreate(gbmDev, 64, 64, 0x34325258, 1 /* GBM_BO_USE_SCANOUT */ |4 /* GBM_BO_USE_RENDERING */)
		if bo == 0 {
			t.Skip("gbm_bo_create(XRGB8888) unsupported on host")
		}
		defer boDestroy(bo)
		fd := int(boGetFD(bo))
		if fd < 0 {
			t.Fatal("gbm_bo_get_fd failed")
		}
		defer syscall.Close(fd)
		nplanes := max(1, int(boGetPlaneCount(bo)))
		mod := boGetModifier(bo)
		planes := make([]surface.DMABufPlane, nplanes)
		for i := range planes {
			planes[i] = surface.DMABufPlane{
				FD:       fd,
				Offset:   boGetOffset(bo, int32(i)),
				Pitch:    boGetStridePlane(bo, int32(i)),
				Modifier: mod,
			}
		}
		released := false
		handle, err := surface.RegisterDMABuf(surface.DMABuf{Width: 64, Height: 64, FourCC: 0x34325258, Planes: planes}, func() {
			released = true
		})
		if err != nil {
			t.Fatalf("RegisterDMABuf: %v", err)
		}
		tex, err := b.NewSurfaceTexture(handle, 64, 64, driver.FilterLinear, driver.FilterLinear)
		surface.ReleaseDMABuf(handle)
		if err != nil {
			t.Fatalf("NewSurfaceTexture(XRGB8888): %v", err)
		}
		b.PrepareTexture(tex)
		tex.Release()
		b.EndFrame()
		b.BeginFrame(nil, false, struct{ X, Y int }{})
		if !released {
			t.Fatal("XRGB8888 DMA-BUF release callback did not fire after fence completion")
		}
	})

	t.Run("NV12_linear_2plane", func(t *testing.T) {
		// Allocate a contiguous linear DMA-BUF via GBM (64x96 XRGB8888 = 256 B/row * 96 rows)
		// and import it as a 64x64 2-plane linear NV12 image (Y at 0, UV at 64*stride).
		bo := boCreate(gbmDev, 64, 96, 0x34325258, 1<<4 /* GBM_BO_USE_LINEAR */)
		if bo == 0 {
			t.Skip("gbm_bo_create(LINEAR) unsupported on host")
		}
		defer boDestroy(bo)

		fd := int(boGetFD(bo))
		if fd < 0 {
			t.Fatal("gbm_bo_get_fd failed")
		}
		defer syscall.Close(fd)

		stride := boGetStridePlane(bo, 0)
		planes := []surface.DMABufPlane{
			{FD: fd, Offset: 0, Pitch: stride, Modifier: vk.DRM_FORMAT_MOD_LINEAR},
			{FD: fd, Offset: stride * 64, Pitch: stride, Modifier: vk.DRM_FORMAT_MOD_LINEAR},
		}
		released := false
		handle, err := surface.RegisterDMABuf(surface.DMABuf{
			Width:      64,
			Height:     64,
			FourCC:     0x3231564e, // NV12
			Planes:     planes,
			ColorSpace: 709,
		}, func() {
			released = true
		})
		if err != nil {
			t.Fatalf("RegisterDMABuf(NV12): %v", err)
		}
		tex, err := b.NewSurfaceTexture(handle, 64, 64, driver.FilterLinear, driver.FilterLinear)
		surface.ReleaseDMABuf(handle)
		if err != nil {
			t.Fatalf("NewSurfaceTexture(NV12 linear): %v", err)
		}
		if released {
			t.Fatal("NV12 DMA-BUF released while texture is still live")
		}
		vkTex := tex.(*Texture)
		hadSyncSem := len(vkTex.dmaWaitSems) > 0
		t.Logf("DMA-BUF sync_file semaphore active: %v (sems=%d)", hadSyncSem, len(vkTex.dmaWaitSems))
		b.PrepareTexture(tex)
		if len(vkTex.dmaWaitSems) != 0 {
			t.Fatal("PrepareTexture did not drain dmaWaitSems")
		}
		if hadSyncSem && len(b.waitSems) == 0 {
			t.Fatal("PrepareTexture did not enqueue DMA-BUF read wait semaphore")
		}
		tex.Release()
		b.EndFrame()
		b.BeginFrame(nil, false, struct{ X, Y int }{})
		if !released {
			t.Fatal("NV12 DMA-BUF release callback did not fire after fence completion")
		}
	})
}
