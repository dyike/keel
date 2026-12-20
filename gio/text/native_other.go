//go:build !darwin

// SPDX-License-Identifier: Unlicense OR MIT
package text

func newNativeFontShaper([]FontFace) nativeFontShaper { return nil }
