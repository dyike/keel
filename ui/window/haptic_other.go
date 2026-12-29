//go:build !darwin && !ios

package window

func platformHapticSupported() bool     { return false }
func platformTriggerHaptic(HapticStyle) {}
