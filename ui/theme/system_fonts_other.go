//go:build !linux || android

package theme

import "github.com/dyike/keel/gio/font"

func platformTypefaces() (font.Typeface, font.Typeface) { return Face, MonoFace }
