package window

// HapticStyle selects the tactile feedback intensity or semantics for
// TriggerHaptic.
type HapticStyle int

const (
	// HapticLight triggers a subtle impact tap.
	HapticLight HapticStyle = iota
	// HapticMedium triggers a standard impact tap.
	HapticMedium
	// HapticHeavy triggers a strong impact tap.
	HapticHeavy
	// HapticSelection triggers a selection-change tick.
	HapticSelection
)

// HapticSupported reports whether TriggerHaptic produces tactile feedback on
// the current platform.
func HapticSupported() bool { return platformHapticSupported() }

// TriggerHaptic plays a short native tactile feedback pulse when supported.
// On unsupported platforms or headless test runs it is a no-op.
func TriggerHaptic(style HapticStyle) {
	if !offScreen() {
		platformTriggerHaptic(style)
	}
}
