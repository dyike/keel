// SPDX-License-Identifier: Unlicense OR MIT

//go:build freebsd

package vk

func DMABufSupported(d Device) bool { return false }
