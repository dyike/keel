// SPDX-License-Identifier: Unlicense OR MIT

//go:build (freebsd || android) && !novulkan

package vulkan

import (
	"github.com/dyike/keel/gio/internal/vk"
)

type ycbcrSampKey struct{}
type surfaceState struct{}
type ycbcrPipeDesc struct{}

func (b *Backend) initSurfaces()                     {}
func (b *Backend) releaseSurfaces()                  {}
func (b *Backend) activeGraphicsPipeline() *Pipeline { return b.pipe }
func (p *Pipeline) releaseYcbcrVariants(d vk.Device) {}
