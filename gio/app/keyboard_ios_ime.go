// SPDX-License-Identifier: Unlicense OR MIT

package app

// iosKeyboardShouldFlush reports whether the hidden UIKit UITextView backing
// iOS IME composition holds committed text ready to forward to Gio. While
// markedTextRange is non-nil (for example active Chinese pinyin composition),
// UIKit owns the composing text and Gio must not receive partial input.
func iosKeyboardShouldFlush(hasMarkedText, hasText bool) bool {
	return !hasMarkedText && hasText
}

// iosKeyboardForwardDelete reports whether deleteBackward should be forwarded
// to Gio instead of handled by the hidden UITextView. When UIKit still holds
// marked or buffered text, the text view consumes the backspace itself.
func iosKeyboardForwardDelete(hasMarkedText, hasText bool) bool {
	return !hasMarkedText && !hasText
}
