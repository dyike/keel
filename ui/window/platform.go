package window

import "image"

// IsTablet reports whether the current device is a tablet (for example an iPad).
func IsTablet() bool {
	return platformIsTablet()
}

// SyncLocalTimezone synchronizes Go's time.Local with the host OS timezone on
// platforms where the sandbox restricts /etc/localtime lookups (such as iOS).
func SyncLocalTimezone() {
	platformSyncLocalTimezone()
}

// SystemSymbol renders a native platform symbol (such as an Apple SF Symbol on
// iOS/iPadOS) at roughly the requested pixel size into a square alpha image.
// Returns (nil, false) if unsupported or if the symbol name does not exist.
func SystemSymbol(name string, pixels int) (image.Image, bool) {
	if name == "" || pixels <= 0 {
		return nil, false
	}
	return platformSystemSymbol(name, pixels)
}
