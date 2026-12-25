// SPDX-License-Identifier: Unlicense OR MIT

package app

// iosKeyboardOverlap computes how many points the keyboard frame overlaps the
// bottom of the controller's root view, both expressed in the root view's
// coordinate space. Off-screen hiding frames and floating iPad keyboards that
// do not dock to the bottom edge return 0.
func iosKeyboardOverlap(viewX, viewY, viewW, viewH, kbX, kbY, kbW, kbH float64) float64 {
	if viewW <= 0 || viewH <= 0 || kbW <= 0 || kbH <= 0 {
		return 0
	}
	viewRight := viewX + viewW
	viewBottom := viewY + viewH
	kbRight := kbX + kbW
	kbBottom := kbY + kbH

	// Require horizontal overlap with the view.
	if kbRight <= viewX || kbX >= viewRight {
		return 0
	}
	// Off-screen below or above the view.
	if kbY >= viewBottom || kbBottom <= viewY {
		return 0
	}
	// Ignore floating iPad keyboards that hover above the bottom edge.
	if kbBottom < viewBottom-1 {
		return 0
	}
	top := kbY
	if top < viewY {
		top = viewY
	}
	overlap := viewBottom - top
	if overlap < 0 {
		return 0
	}
	if overlap > viewH {
		return viewH
	}
	return overlap
}
