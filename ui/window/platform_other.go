//go:build !ios

package window

import "image"

func platformIsTablet() bool                               { return false }
func platformSyncLocalTimezone()                           {}
func platformSystemSymbol(string, int) (image.Image, bool) { return nil, false }
