package window

import "testing"

func TestTriggerHapticNoPanic(t *testing.T) {
	for _, style := range []HapticStyle{HapticLight, HapticMedium, HapticHeavy, HapticSelection} {
		TriggerHaptic(style)
	}
	_ = HapticSupported()
}
