// SPDX-License-Identifier: Unlicense OR MIT

//go:build linux && !android

package vk

import (
	"bytes"
	"errors"
	"fmt"
	"math/bits"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// SamplerYcbcrConversion is a VkSamplerYcbcrConversion handle.
type SamplerYcbcrConversion = uint64

// YcbcrModel selects the color matrix for hardware YCbCr sampling.
type YcbcrModel uint32

const (
	YCBCR_MODEL_709  YcbcrModel = 2 // VK_SAMPLER_YCBCR_MODEL_CONVERSION_YCBCR_709
	YCBCR_MODEL_601  YcbcrModel = 3 // VK_SAMPLER_YCBCR_MODEL_CONVERSION_YCBCR_601
	YCBCR_MODEL_2020 YcbcrModel = 4 // VK_SAMPLER_YCBCR_MODEL_CONVERSION_YCBCR_2020

	FORMAT_G8_B8_R8_3PLANE_420_UNORM              Format = 1000156002
	FORMAT_G8_B8R8_2PLANE_420_UNORM               Format = 1000156003
	FORMAT_G10X6_B10X6R10X6_2PLANE_420_UNORM_3P16 Format = 1000156019

	DRM_FORMAT_MOD_INVALID uint64 = 0x00ffffffffffffff
	DRM_FORMAT_MOD_LINEAR  uint64 = 0
)

// DMABufPlaneLayout describes one plane of a Linux DMA-BUF image.
type DMABufPlaneLayout struct {
	FD     int
	Offset uint32
	Pitch  uint32
}

const (
	_VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_FEATURES_2                         = 1000059000
	_VK_STRUCTURE_TYPE_FORMAT_PROPERTIES_2                                = 1000059002
	_VK_STRUCTURE_TYPE_EXTERNAL_MEMORY_IMAGE_CREATE_INFO                  = 1000072001
	_VK_STRUCTURE_TYPE_IMPORT_MEMORY_FD_INFO_KHR                          = 1000074000
	_VK_STRUCTURE_TYPE_MEMORY_FD_PROPERTIES_KHR                           = 1000074001
	_VK_STRUCTURE_TYPE_IMPORT_SEMAPHORE_FD_INFO_KHR                       = 1000079000
	_VK_STRUCTURE_TYPE_MEMORY_DEDICATED_ALLOCATE_INFO                     = 1000127001
	_VK_STRUCTURE_TYPE_IMAGE_MEMORY_REQUIREMENTS_INFO_2                   = 1000146001
	_VK_STRUCTURE_TYPE_MEMORY_REQUIREMENTS_2                              = 1000146003
	_VK_STRUCTURE_TYPE_SAMPLER_YCBCR_CONVERSION_CREATE_INFO               = 1000156000
	_VK_STRUCTURE_TYPE_SAMPLER_YCBCR_CONVERSION_INFO                      = 1000156001
	_VK_STRUCTURE_TYPE_BIND_IMAGE_PLANE_MEMORY_INFO                       = 1000156002
	_VK_STRUCTURE_TYPE_IMAGE_PLANE_MEMORY_REQUIREMENTS_INFO               = 1000156003
	_VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_SAMPLER_YCBCR_CONVERSION_FEATURES  = 1000156004
	_VK_STRUCTURE_TYPE_BIND_IMAGE_MEMORY_INFO                             = 1000157001
	_VK_STRUCTURE_TYPE_DRM_FORMAT_MODIFIER_PROPERTIES_LIST_EXT            = 1000158000
	_VK_STRUCTURE_TYPE_IMAGE_DRM_FORMAT_MODIFIER_EXPLICIT_CREATE_INFO_EXT = 1000158004

	_VK_IMAGE_CREATE_DISJOINT_BIT                   = 0x00000200
	_VK_IMAGE_TILING_DRM_FORMAT_MODIFIER_EXT        = 1000158000
	_VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF_BIT_EXT = 0x00000200
	_VK_SEMAPHORE_IMPORT_TEMPORARY_BIT              = 0x00000001
	_VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_SYNC_FD_BIT  = 0x00000010
	_VK_IMAGE_ASPECT_MEMORY_PLANE_0_BIT_EXT         = 0x00000080

	_DMA_BUF_SYNC_READ                                              = 1 << 0
	_DMA_BUF_IOCTL_EXPORT_SYNC_FILE                                 = 0xc0086202
	_VK_SAMPLER_YCBCR_RANGE_ITU_FULL                                = 0
	_VK_SAMPLER_YCBCR_RANGE_ITU_NARROW                              = 1
	_VK_CHROMA_LOCATION_COSITED_EVEN                                = 0
	_VK_CHROMA_LOCATION_MIDPOINT                                    = 1
	_VK_COMPONENT_SWIZZLE_ONE                                       = 2
	_VK_FORMAT_FEATURE_MIDPOINT_CHROMA_SAMPLES_BIT                  = 0x00020000
	_VK_FORMAT_FEATURE_SAMPLED_IMAGE_YCBCR_CONVERSION_LINEAR_FILTER = 0x00040000
	_VK_FORMAT_FEATURE_DISJOINT_BIT                                 = 0x00400000
	_VK_FORMAT_FEATURE_COSITED_CHROMA_SAMPLES_BIT                   = 0x00800000
)

type vkExtensionProperties struct {
	extensionName [256]byte
	specVersion   uint32
}

type vkPhysicalDeviceFeatures2 struct {
	sType    uint32
	_        [4]byte
	pNext    *byte
	features vkPhysicalDeviceFeatures
}

type vkPhysicalDeviceSamplerYcbcrConversionFeatures struct {
	sType                  uint32
	_                      [4]byte
	pNext                  *byte
	samplerYcbcrConversion uint32
	_                      [4]byte
}

type vkExternalMemoryImageCreateInfo struct {
	sType       uint32
	_           [4]byte
	pNext       *byte
	handleTypes uint32
	_           [4]byte
}

type vkSubresourceLayout struct {
	offset     uint64
	size       uint64
	rowPitch   uint64
	arrayPitch uint64
	depthPitch uint64
}

type vkImageDrmFormatModifierExplicitCreateInfoEXT struct {
	sType                       uint32
	_                           [4]byte
	pNext                       *byte
	drmFormatModifier           uint64
	drmFormatModifierPlaneCount uint32
	_                           [4]byte
	pPlaneLayouts               *vkSubresourceLayout
}

type vkImportMemoryFdInfoKHR struct {
	sType      uint32
	_          [4]byte
	pNext      *byte
	handleType uint32
	fd         int32
}

type vkImportSemaphoreFdInfoKHR struct {
	sType      uint32
	_          [4]byte
	pNext      *byte
	semaphore  uint64
	flags      uint32
	handleType uint32
	fd         int32
	_          [4]byte
}

type dmaBufExportSyncFile struct {
	flags uint32
	fd    int32
}

type vkMemoryDedicatedAllocateInfo struct {
	sType  uint32
	_      [4]byte
	pNext  *byte
	image  uint64
	buffer uint64
}

type vkMemoryFdPropertiesKHR struct {
	sType          uint32
	_              [4]byte
	pNext          *byte
	memoryTypeBits uint32
	_              [4]byte
}

type vkImageMemoryRequirementsInfo2 struct {
	sType uint32
	_     [4]byte
	pNext *byte
	image uint64
}

type vkImagePlaneMemoryRequirementsInfo struct {
	sType       uint32
	_           [4]byte
	pNext       *byte
	planeAspect uint32
	_           [4]byte
}

type vkMemoryRequirements2 struct {
	sType              uint32
	_                  [4]byte
	pNext              *byte
	memoryRequirements vkMemoryRequirements
}

type vkBindImageMemoryInfo struct {
	sType        uint32
	_            [4]byte
	pNext        *byte
	image        uint64
	memory       uint64
	memoryOffset uint64
}

type vkBindImagePlaneMemoryInfo struct {
	sType       uint32
	_           [4]byte
	pNext       *byte
	planeAspect uint32
	_           [4]byte
}

type vkSamplerYcbcrConversionCreateInfo struct {
	sType                       uint32
	_                           [4]byte
	pNext                       *byte
	format                      uint32
	ycbcrModel                  uint32
	ycbcrRange                  uint32
	components                  vkComponentMapping
	xChromaOffset               uint32
	yChromaOffset               uint32
	chromaFilter                uint32
	forceExplicitReconstruction uint32
}

type vkSamplerYcbcrConversionInfo struct {
	sType      uint32
	_          [4]byte
	pNext      *byte
	conversion uint64
}

type vkDrmFormatModifierPropertiesEXT struct {
	drmFormatModifier               uint64
	drmFormatModifierPlaneCount     uint32
	drmFormatModifierTilingFeatures uint32
}

type vkDrmFormatModifierPropertiesListEXT struct {
	sType                        uint32
	_                            [4]byte
	pNext                        *byte
	drmFormatModifierCount       uint32
	_                            [4]byte
	pDrmFormatModifierProperties *vkDrmFormatModifierPropertiesEXT
}

type vkFormatProperties2 struct {
	sType            uint32
	_                [4]byte
	pNext            *byte
	formatProperties vkFormatProperties
	_                [4]byte
}

var dmaFuncs struct {
	vkEnumerateInstanceVersion           uintptr
	vkEnumerateDeviceExtensionProperties uintptr
	vkGetDeviceProcAddr                  uintptr
	vkGetPhysicalDeviceFeatures2         uintptr
	vkGetPhysicalDeviceFormatProperties2 uintptr
	vkGetImageMemoryRequirements2        uintptr
	vkBindImageMemory2                   uintptr
	vkCreateSamplerYcbcrConversion       uintptr
	vkDestroySamplerYcbcrConversion      uintptr
}

type dmaDevEntry struct {
	getMemoryFdPropertiesKHR uintptr
	importSemaphoreFdKHR     uintptr
}

var dmaDevices = struct {
	sync.RWMutex
	m map[Device]dmaDevEntry
}{m: make(map[Device]dmaDevEntry)}

func init() {
	loadFuncs = append(loadFuncs, func(dlopen func(name string) uintptr) {
		dmaFuncs.vkEnumerateInstanceVersion = dlopen("vkEnumerateInstanceVersion")
		dmaFuncs.vkEnumerateDeviceExtensionProperties = dlopen("vkEnumerateDeviceExtensionProperties")
		dmaFuncs.vkGetDeviceProcAddr = dlopen("vkGetDeviceProcAddr")
		dmaFuncs.vkGetPhysicalDeviceFeatures2 = dlopen("vkGetPhysicalDeviceFeatures2")
		dmaFuncs.vkGetPhysicalDeviceFormatProperties2 = dlopen("vkGetPhysicalDeviceFormatProperties2")
		dmaFuncs.vkGetImageMemoryRequirements2 = dlopen("vkGetImageMemoryRequirements2")
		dmaFuncs.vkBindImageMemory2 = dlopen("vkBindImageMemory2")
		dmaFuncs.vkCreateSamplerYcbcrConversion = dlopen("vkCreateSamplerYcbcrConversion")
		dmaFuncs.vkDestroySamplerYcbcrConversion = dlopen("vkDestroySamplerYcbcrConversion")
	})
}

func makeAPIVersion(variant, major, minor, patch uint32) uint32 {
	return (variant << 29) | (major << 22) | (minor << 12) | patch
}

func instanceAPIVersion() uint32 {
	v10 := makeAPIVersion(0, 1, 0, 0)
	v11 := makeAPIVersion(0, 1, 1, 0)
	if dmaFuncs.vkEnumerateInstanceVersion == 0 {
		return v10
	}
	var ver uint32
	if vkResult(int32(vkCall(dmaFuncs.vkEnumerateInstanceVersion, uintptr(unsafe.Pointer(&ver))))) == _VK_SUCCESS && ver >= v11 {
		return v11
	}
	return v10
}

func requiredDMABufExts() []string {
	return []string{
		"VK_KHR_external_memory_fd",
		"VK_EXT_external_memory_dma_buf",
		"VK_EXT_image_drm_format_modifier",
		"VK_KHR_image_format_list",
	}
}

func prepareDMABufDevice(pd vkPhysicalDevice, inf *vkDeviceCreateInfo, exts *[]string) (*vkPhysicalDeviceSamplerYcbcrConversionFeatures, bool) {
	if dmaFuncs.vkEnumerateDeviceExtensionProperties == 0 ||
		dmaFuncs.vkGetDeviceProcAddr == 0 ||
		dmaFuncs.vkGetPhysicalDeviceFeatures2 == 0 ||
		dmaFuncs.vkGetPhysicalDeviceFormatProperties2 == 0 ||
		dmaFuncs.vkGetImageMemoryRequirements2 == 0 ||
		dmaFuncs.vkBindImageMemory2 == 0 ||
		dmaFuncs.vkCreateSamplerYcbcrConversion == 0 ||
		dmaFuncs.vkDestroySamplerYcbcrConversion == 0 {
		return nil, false
	}
	var props vkPhysicalDeviceProperties
	vkGetPhysicalDeviceProperties(funcs.vkGetPhysicalDeviceProperties, pd, &props)
	if props.apiVersion < makeAPIVersion(0, 1, 1, 0) {
		return nil, false
	}
	var count uint32
	if vkResult(int32(vkCall(dmaFuncs.vkEnumerateDeviceExtensionProperties, uintptr(pd), 0, uintptr(unsafe.Pointer(&count)), 0))) != _VK_SUCCESS || count == 0 {
		return nil, false
	}
	extProps := make([]vkExtensionProperties, count)
	if vkResult(int32(vkCall(dmaFuncs.vkEnumerateDeviceExtensionProperties, uintptr(pd), 0, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&extProps[0]))))) != _VK_SUCCESS {
		return nil, false
	}
	have := make(map[string]bool, count)
	for i := range extProps {
		raw := extProps[i].extensionName[:]
		if nul := bytes.IndexByte(raw, 0); nul >= 0 {
			raw = raw[:nul]
		}
		have[string(raw)] = true
	}
	req := requiredDMABufExts()
	for _, name := range req {
		if !have[name] {
			return nil, false
		}
	}
	ycbcr := &vkPhysicalDeviceSamplerYcbcrConversionFeatures{
		sType: _VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_SAMPLER_YCBCR_CONVERSION_FEATURES,
	}
	feats2 := vkPhysicalDeviceFeatures2{
		sType: _VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_FEATURES_2,
		pNext: (*byte)(unsafe.Pointer(ycbcr)),
	}
	vkCall(dmaFuncs.vkGetPhysicalDeviceFeatures2, uintptr(pd), uintptr(unsafe.Pointer(&feats2)))
	runtime.KeepAlive(ycbcr)
	if ycbcr.samplerYcbcrConversion == 0 {
		return nil, false
	}
	// Deduplicate against caller-supplied extensions.
	existing := make(map[string]bool, len(*exts))
	for _, e := range *exts {
		existing[e] = true
	}
	for _, name := range req {
		if !existing[name] {
			*exts = append(*exts, name)
		}
	}
	if have["VK_KHR_external_semaphore_fd"] && !existing["VK_KHR_external_semaphore_fd"] {
		*exts = append(*exts, "VK_KHR_external_semaphore_fd")
	}
	ycbcr.pNext = inf.pNext
	inf.pNext = (*byte)(unsafe.Pointer(ycbcr))
	return ycbcr, true
}

func registerDMABufDevice(d Device, enabled bool) {
	if !enabled {
		return
	}
	name := cString("vkGetMemoryFdPropertiesKHR")
	defer cFree(unsafe.Pointer(name))
	fn := vkCall(dmaFuncs.vkGetDeviceProcAddr, uintptr(d), uintptr(unsafe.Pointer(name)))
	if fn == 0 {
		return
	}
	semName := cString("vkImportSemaphoreFdKHR")
	defer cFree(unsafe.Pointer(semName))
	semFn := vkCall(dmaFuncs.vkGetDeviceProcAddr, uintptr(d), uintptr(unsafe.Pointer(semName)))
	dmaDevices.Lock()
	dmaDevices.m[d] = dmaDevEntry{
		getMemoryFdPropertiesKHR: fn,
		importSemaphoreFdKHR:     semFn,
	}
	dmaDevices.Unlock()
}

func unregisterDMABufDevice(d Device) {
	dmaDevices.Lock()
	delete(dmaDevices.m, d)
	dmaDevices.Unlock()
}

// DMABufSupported reports whether d was created with the Linux DMA-BUF and
// YCbCr conversion extensions required for zero-copy import.
func DMABufSupported(d Device) bool {
	dmaDevices.RLock()
	_, ok := dmaDevices.m[d]
	dmaDevices.RUnlock()
	return ok
}

// CreateSamplerYcbcrConversion creates a hardware YCbCr conversion object for
// sampling multi-planar video textures.
func CreateSamplerYcbcrConversion(pd PhysicalDevice, d Device, format Format, model YcbcrModel, fullRange bool) (SamplerYcbcrConversion, error) {
	if dmaFuncs.vkCreateSamplerYcbcrConversion == 0 {
		return 0, errors.New("vulkan: vkCreateSamplerYcbcrConversion unavailable")
	}
	feats := GetPhysicalDeviceFormatProperties(pd, format)
	chromaFilter := uint32(FILTER_NEAREST)
	if feats&_VK_FORMAT_FEATURE_SAMPLED_IMAGE_YCBCR_CONVERSION_LINEAR_FILTER != 0 {
		chromaFilter = uint32(FILTER_LINEAR)
	}
	chromaLoc := uint32(_VK_CHROMA_LOCATION_COSITED_EVEN)
	if feats&_VK_FORMAT_FEATURE_COSITED_CHROMA_SAMPLES_BIT == 0 && feats&_VK_FORMAT_FEATURE_MIDPOINT_CHROMA_SAMPLES_BIT != 0 {
		chromaLoc = _VK_CHROMA_LOCATION_MIDPOINT
	}
	yrange := uint32(_VK_SAMPLER_YCBCR_RANGE_ITU_NARROW)
	if fullRange {
		yrange = _VK_SAMPLER_YCBCR_RANGE_ITU_FULL
	}
	inf := vkSamplerYcbcrConversionCreateInfo{
		sType:         _VK_STRUCTURE_TYPE_SAMPLER_YCBCR_CONVERSION_CREATE_INFO,
		format:        uint32(format),
		ycbcrModel:    uint32(model),
		ycbcrRange:    yrange,
		xChromaOffset: chromaLoc,
		yChromaOffset: chromaLoc,
		chromaFilter:  chromaFilter,
	}
	var conv SamplerYcbcrConversion
	err := vkErr(vkResult(int32(vkCall(dmaFuncs.vkCreateSamplerYcbcrConversion, uintptr(d), uintptr(unsafe.Pointer(&inf)), 0, uintptr(unsafe.Pointer(&conv))))))
	runtime.KeepAlive(&inf)
	if err != nil {
		return 0, fmt.Errorf("vulkan: vkCreateSamplerYcbcrConversion: %w", err)
	}
	return conv, nil
}

// DestroySamplerYcbcrConversion destroys a conversion created by CreateSamplerYcbcrConversion.
func DestroySamplerYcbcrConversion(d Device, conv SamplerYcbcrConversion) {
	if conv != 0 && dmaFuncs.vkDestroySamplerYcbcrConversion != 0 {
		vkCall(dmaFuncs.vkDestroySamplerYcbcrConversion, uintptr(d), uintptr(conv), 0)
	}
}

// CreateYcbcrSampler creates an immutable sampler bound to conv.
func CreateYcbcrSampler(d Device, conv SamplerYcbcrConversion, minFilter, magFilter Filter) (Sampler, error) {
	ycbcrInfo := vkSamplerYcbcrConversionInfo{
		sType:      _VK_STRUCTURE_TYPE_SAMPLER_YCBCR_CONVERSION_INFO,
		conversion: conv,
	}
	inf := vkSamplerCreateInfo{
		sType:        _VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO,
		pNext:        (*byte)(unsafe.Pointer(&ycbcrInfo)),
		magFilter:    uint32(magFilter),
		minFilter:    uint32(minFilter),
		addressModeU: _VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,
		addressModeV: _VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,
		addressModeW: _VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,
		mipmapMode:   _VK_SAMPLER_MIPMAP_MODE_NEAREST,
	}
	var samp Sampler
	err := vkErr(vkCreateSampler(funcs.vkCreateSampler, d, &inf, nil, &samp))
	runtime.KeepAlive(&ycbcrInfo)
	if err != nil {
		return nilSampler, fmt.Errorf("vulkan: vkCreateSampler(ycbcr): %w", err)
	}
	return samp, nil
}

func queryModifierProps(pd PhysicalDevice, format Format, modifier uint64) (vkDrmFormatModifierPropertiesEXT, bool) {
	list := vkDrmFormatModifierPropertiesListEXT{
		sType: _VK_STRUCTURE_TYPE_DRM_FORMAT_MODIFIER_PROPERTIES_LIST_EXT,
	}
	fp2 := vkFormatProperties2{
		sType: _VK_STRUCTURE_TYPE_FORMAT_PROPERTIES_2,
		pNext: (*byte)(unsafe.Pointer(&list)),
	}
	vkCall(dmaFuncs.vkGetPhysicalDeviceFormatProperties2, uintptr(pd), uintptr(format), uintptr(unsafe.Pointer(&fp2)))
	if list.drmFormatModifierCount == 0 {
		return vkDrmFormatModifierPropertiesEXT{}, false
	}
	mods := make([]vkDrmFormatModifierPropertiesEXT, list.drmFormatModifierCount)
	list.pDrmFormatModifierProperties = &mods[0]
	vkCall(dmaFuncs.vkGetPhysicalDeviceFormatProperties2, uintptr(pd), uintptr(format), uintptr(unsafe.Pointer(&fp2)))
	runtime.KeepAlive(&list)
	for _, m := range mods {
		if m.drmFormatModifier == modifier {
			return m, true
		}
	}
	return vkDrmFormatModifierPropertiesEXT{}, false
}

// ImportDMABufImage imports a Linux DMA-BUF into a sampled Vulkan image and
// image view without copying pixels. The caller's file descriptors remain owned
// by the caller (duplicated before transfer to Vulkan).
func ImportDMABufImage(pd PhysicalDevice, d Device, format Format, width, height int, planes []DMABufPlaneLayout, modifier uint64, ycbcr SamplerYcbcrConversion, alphaOne bool) (Image, []DeviceMemory, ImageView, error) {
	dmaDevices.RLock()
	entry, ok := dmaDevices.m[d]
	dmaDevices.RUnlock()
	if !ok {
		return 0, nil, 0, errors.New("vulkan: DMA-BUF import not enabled on device")
	}
	if width <= 0 || height <= 0 || len(planes) < 1 || len(planes) > 4 {
		return 0, nil, 0, errors.New("vulkan: invalid DMA-BUF dimensions or plane count")
	}

	effMod := modifier
	if effMod == DRM_FORMAT_MOD_INVALID {
		effMod = DRM_FORMAT_MOD_LINEAR
	}
	modProps, modOK := queryModifierProps(pd, format, effMod)
	if !modOK || modProps.drmFormatModifierTilingFeatures&uint32(FORMAT_FEATURE_SAMPLED_IMAGE_BIT) == 0 {
		return 0, nil, 0, fmt.Errorf("vulkan: unsupported DMA-BUF format=%d modifier=%#x", format, effMod)
	}

	sameFD := true
	for i := 1; i < len(planes); i++ {
		if planes[i].FD != planes[0].FD {
			sameFD = false
			break
		}
	}
	disjoint := !sameFD && len(planes) > 1
	if disjoint && modProps.drmFormatModifierTilingFeatures&_VK_FORMAT_FEATURE_DISJOINT_BIT == 0 {
		return 0, nil, 0, fmt.Errorf("vulkan: disjoint DMA-BUF unsupported for format=%d modifier=%#x", format, effMod)
	}

	planeLayouts := make([]vkSubresourceLayout, len(planes))
	for i, p := range planes {
		planeLayouts[i] = vkSubresourceLayout{
			offset:   uint64(p.Offset),
			rowPitch: uint64(p.Pitch),
		}
	}
	extMem := vkExternalMemoryImageCreateInfo{
		sType:       _VK_STRUCTURE_TYPE_EXTERNAL_MEMORY_IMAGE_CREATE_INFO,
		handleTypes: _VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF_BIT_EXT,
	}
	modInfo := vkImageDrmFormatModifierExplicitCreateInfoEXT{
		sType:                       _VK_STRUCTURE_TYPE_IMAGE_DRM_FORMAT_MODIFIER_EXPLICIT_CREATE_INFO_EXT,
		pNext:                       (*byte)(unsafe.Pointer(&extMem)),
		drmFormatModifier:           effMod,
		drmFormatModifierPlaneCount: uint32(len(planeLayouts)),
		pPlaneLayouts:               &planeLayouts[0],
	}
	var flags uint32
	if disjoint {
		flags = _VK_IMAGE_CREATE_DISJOINT_BIT
	}
	imgInf := vkImageCreateInfo{
		sType:         _VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO,
		pNext:         (*byte)(unsafe.Pointer(&modInfo)),
		flags:         flags,
		imageType:     _VK_IMAGE_TYPE_2D,
		format:        uint32(format),
		extent:        vkExtent3D{width: uint32(width), height: uint32(height), depth: 1},
		mipLevels:     1,
		arrayLayers:   1,
		samples:       _VK_SAMPLE_COUNT_1_BIT,
		tiling:        _VK_IMAGE_TILING_DRM_FORMAT_MODIFIER_EXT,
		usage:         uint32(IMAGE_USAGE_SAMPLED_BIT),
		sharingMode:   _VK_SHARING_MODE_EXCLUSIVE,
		initialLayout: uint32(IMAGE_LAYOUT_UNDEFINED),
	}
	var img Image
	err := vkErr(vkCreateImage(funcs.vkCreateImage, d, &imgInf, nil, &img))
	runtime.KeepAlive(&modInfo)
	runtime.KeepAlive(&extMem)
	runtime.KeepAlive(planeLayouts)
	if err != nil {
		return 0, nil, 0, fmt.Errorf("vulkan: vkCreateImage(dmabuf): %w", err)
	}

	memCount := 1
	if disjoint {
		memCount = len(planes)
	}
	mems := make([]DeviceMemory, 0, memCount)
	cleanup := func() {
		for _, m := range mems {
			FreeMemory(d, m)
		}
		DestroyImage(d, img)
	}

	bindInfos := make([]vkBindImageMemoryInfo, memCount)
	planeBinds := make([]vkBindImagePlaneMemoryInfo, memCount)
	for i := 0; i < memCount; i++ {
		reqInfo := vkImageMemoryRequirementsInfo2{
			sType: _VK_STRUCTURE_TYPE_IMAGE_MEMORY_REQUIREMENTS_INFO_2,
			image: img,
		}
		var planeReq vkImagePlaneMemoryRequirementsInfo
		if disjoint {
			planeReq = vkImagePlaneMemoryRequirementsInfo{
				sType:       _VK_STRUCTURE_TYPE_IMAGE_PLANE_MEMORY_REQUIREMENTS_INFO,
				planeAspect: _VK_IMAGE_ASPECT_MEMORY_PLANE_0_BIT_EXT << uint(i),
			}
			reqInfo.pNext = (*byte)(unsafe.Pointer(&planeReq))
		}
		reqs2 := vkMemoryRequirements2{
			sType: _VK_STRUCTURE_TYPE_MEMORY_REQUIREMENTS_2,
		}
		vkCall(dmaFuncs.vkGetImageMemoryRequirements2, uintptr(d), uintptr(unsafe.Pointer(&reqInfo)), uintptr(unsafe.Pointer(&reqs2)))
		runtime.KeepAlive(&planeReq)
		runtime.KeepAlive(&reqInfo)

		fdProps := vkMemoryFdPropertiesKHR{
			sType: _VK_STRUCTURE_TYPE_MEMORY_FD_PROPERTIES_KHR,
		}
		if err := vkErr(vkResult(int32(vkCall(entry.getMemoryFdPropertiesKHR, uintptr(d), _VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF_BIT_EXT, uintptr(int32(planes[i].FD)), uintptr(unsafe.Pointer(&fdProps)))))); err != nil {
			cleanup()
			return 0, nil, 0, fmt.Errorf("vulkan: vkGetMemoryFdPropertiesKHR: %w", err)
		}
		typeBits := reqs2.memoryRequirements.memoryTypeBits & fdProps.memoryTypeBits
		if typeBits == 0 {
			cleanup()
			return 0, nil, 0, errors.New("vulkan: no compatible memory type for DMA-BUF")
		}
		memTypeIdx := uint32(bits.TrailingZeros32(typeBits))

		dupFD, err := syscall.Dup(planes[i].FD)
		if err != nil {
			cleanup()
			return 0, nil, 0, fmt.Errorf("vulkan: dup dmabuf fd: %w", err)
		}
		ded := vkMemoryDedicatedAllocateInfo{
			sType: _VK_STRUCTURE_TYPE_MEMORY_DEDICATED_ALLOCATE_INFO,
			image: img,
		}
		imp := vkImportMemoryFdInfoKHR{
			sType:      _VK_STRUCTURE_TYPE_IMPORT_MEMORY_FD_INFO_KHR,
			pNext:      (*byte)(unsafe.Pointer(&ded)),
			handleType: _VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF_BIT_EXT,
			fd:         int32(dupFD),
		}
		allocInf := vkMemoryAllocateInfo{
			sType:           _VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO,
			pNext:           (*byte)(unsafe.Pointer(&imp)),
			allocationSize:  reqs2.memoryRequirements.size,
			memoryTypeIndex: memTypeIdx,
		}
		var mem DeviceMemory
		err = vkErr(vkAllocateMemory(funcs.vkAllocateMemory, d, &allocInf, nil, &mem))
		runtime.KeepAlive(&imp)
		runtime.KeepAlive(&ded)
		if err != nil {
			syscall.Close(dupFD)
			cleanup()
			return 0, nil, 0, fmt.Errorf("vulkan: vkAllocateMemory(dmabuf): %w", err)
		}
		// Vulkan took ownership of dupFD on success.
		mems = append(mems, mem)
		bindInfos[i] = vkBindImageMemoryInfo{
			sType:  _VK_STRUCTURE_TYPE_BIND_IMAGE_MEMORY_INFO,
			image:  img,
			memory: mem,
		}
		if disjoint {
			planeBinds[i] = vkBindImagePlaneMemoryInfo{
				sType:       _VK_STRUCTURE_TYPE_BIND_IMAGE_PLANE_MEMORY_INFO,
				planeAspect: _VK_IMAGE_ASPECT_MEMORY_PLANE_0_BIT_EXT << uint(i),
			}
			bindInfos[i].pNext = (*byte)(unsafe.Pointer(&planeBinds[i]))
		}
	}

	err = vkErr(vkResult(int32(vkCall(dmaFuncs.vkBindImageMemory2, uintptr(d), uintptr(len(bindInfos)), uintptr(unsafe.Pointer(&bindInfos[0]))))))
	runtime.KeepAlive(planeBinds)
	runtime.KeepAlive(bindInfos)
	if err != nil {
		cleanup()
		return 0, nil, 0, fmt.Errorf("vulkan: vkBindImageMemory2(dmabuf): %w", err)
	}

	viewInf := vkImageViewCreateInfo{
		sType:    _VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO,
		image:    img,
		viewType: _VK_IMAGE_VIEW_TYPE_2D,
		format:   uint32(format),
		subresourceRange: vkImageSubresourceRange{
			aspectMask:     _VK_IMAGE_ASPECT_COLOR_BIT,
			baseMipLevel:   0,
			levelCount:     1,
			baseArrayLayer: 0,
			layerCount:     1,
		},
	}
	if alphaOne {
		viewInf.components.a = _VK_COMPONENT_SWIZZLE_ONE
	}
	var ycbcrInfo vkSamplerYcbcrConversionInfo
	if ycbcr != 0 {
		ycbcrInfo = vkSamplerYcbcrConversionInfo{
			sType:      _VK_STRUCTURE_TYPE_SAMPLER_YCBCR_CONVERSION_INFO,
			conversion: ycbcr,
		}
		viewInf.pNext = (*byte)(unsafe.Pointer(&ycbcrInfo))
	}
	var view ImageView
	err = vkErr(vkCreateImageView(funcs.vkCreateImageView, d, &viewInf, nil, &view))
	runtime.KeepAlive(&ycbcrInfo)
	if err != nil {
		cleanup()
		return 0, nil, 0, fmt.Errorf("vulkan: vkCreateImageView(dmabuf): %w", err)
	}
	return img, mems, view, nil
}

func exportDMABufSyncFile(dmaBufFD int) (int, error) {
	arg := dmaBufExportSyncFile{
		flags: _DMA_BUF_SYNC_READ,
		fd:    -1,
	}
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(dmaBufFD), _DMA_BUF_IOCTL_EXPORT_SYNC_FILE, uintptr(unsafe.Pointer(&arg)))
		if errno == 0 {
			return int(arg.fd), nil
		}
		if errno != syscall.EINTR {
			return -1, errno
		}
	}
}

func pollDMABufRead(dmaBufFD int) error {
	fds := []unix.PollFd{{
		Fd:     int32(dmaBufFD),
		Events: unix.POLLIN,
	}}
	for {
		_, err := unix.Poll(fds, 5000)
		if err == syscall.EINTR {
			continue
		}
		return err
	}
}

// ExportDMABufReadSemaphore exports the DMA-BUF's implicit write fences into a
// Vulkan wait semaphore using DMA_BUF_IOCTL_EXPORT_SYNC_FILE and
// VK_KHR_external_semaphore_fd (SYNC_FD_BIT + TEMPORARY) so the GPU waits
// without blocking the CPU. When the kernel or driver lacks sync_file export or
// external semaphore import, it falls back to poll(POLLIN) on dmaBufFD and
// returns a zero Semaphore.
func ExportDMABufReadSemaphore(d Device, dmaBufFD int) (Semaphore, error) {
	dmaDevices.RLock()
	entry := dmaDevices.m[d]
	dmaDevices.RUnlock()

	if entry.importSemaphoreFdKHR != 0 {
		if syncFD, err := exportDMABufSyncFile(dmaBufFD); err == nil && syncFD >= 0 {
			sem, err := CreateSemaphore(d)
			if err == nil {
				info := vkImportSemaphoreFdInfoKHR{
					sType:      _VK_STRUCTURE_TYPE_IMPORT_SEMAPHORE_FD_INFO_KHR,
					semaphore:  uint64(sem),
					flags:      _VK_SEMAPHORE_IMPORT_TEMPORARY_BIT,
					handleType: _VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_SYNC_FD_BIT,
					fd:         int32(syncFD),
				}
				res := vkResult(int32(vkCall(entry.importSemaphoreFdKHR, uintptr(d), uintptr(unsafe.Pointer(&info)))))
				runtime.KeepAlive(&info)
				if res == _VK_SUCCESS {
					// On success Vulkan takes ownership of syncFD.
					return sem, nil
				}
				DestroySemaphore(d, sem)
			}
			_ = syscall.Close(syncFD)
		}
	}
	if err := pollDMABufRead(dmaBufFD); err != nil {
		return 0, fmt.Errorf("vulkan: poll dmabuf read fence: %w", err)
	}
	return 0, nil
}
