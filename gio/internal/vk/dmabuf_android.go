// SPDX-License-Identifier: Unlicense OR MIT

//go:build android

package vk

func instanceAPIVersion() uint32 { return 1 << 22 }

func prepareDMABufDevice(pd vkPhysicalDevice, inf *vkDeviceCreateInfo, exts *[]string) (any, bool) {
	return nil, false
}

func registerDMABufDevice(d Device, enabled bool) {}
func unregisterDMABufDevice(d Device)             {}

func DMABufSupported(d Device) bool { return false }
