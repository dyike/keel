// SPDX-License-Identifier: Unlicense OR MIT

//go:build (freebsd || android) && !novulkan

package vulkan

import (
	"testing"

	"gioui.org/shader/gio"
	"github.com/dyike/keel/gio/gpu/internal/driver"
	"github.com/dyike/keel/gio/internal/vk"
)

func TestTexturedPipelineWithoutDMABuf(t *testing.T) {
	p := &Pipeline{backend: new(Backend)}
	p.backend.pipe = p
	p.initYcbcrDesc(&Shader{src: gio.Shader_cover_vert}, &Shader{src: gio.Shader_cover_frag[2]}, driver.BlendDesc{}, vk.PRIMITIVE_TOPOLOGY_TRIANGLE_LIST, nil, nil, vk.FORMAT_B8G8R8A8_SRGB)
	if p.ycbcrDesc != nil || p.backend.activeGraphicsPipeline() != p {
		t.Fatal("expected the ordinary textured pipeline on a device without DMA-BUF import")
	}
}
