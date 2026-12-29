// SPDX-License-Identifier: Unlicense OR MIT

package app

import "testing"

func TestIOSKeyboardIMETransitions(t *testing.T) {
	if iosKeyboardShouldFlush(true, true) {
		t.Fatal("must not flush while marked text is active")
	}
	if iosKeyboardShouldFlush(false, false) {
		t.Fatal("must not flush empty text")
	}
	if !iosKeyboardShouldFlush(false, true) {
		t.Fatal("must flush committed unmarked text")
	}

	if iosKeyboardForwardDelete(true, true) {
		t.Fatal("must keep delete inside UITextView during composition")
	}
	if iosKeyboardForwardDelete(false, true) {
		t.Fatal("must keep delete inside UITextView while buffered text remains")
	}
	if !iosKeyboardForwardDelete(false, false) {
		t.Fatal("must forward delete to Gio when UITextView is empty and unmarked")
	}
}
