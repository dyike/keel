// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"testing"

	"github.com/dyike/keel/gio/io/key"
)

func TestAndroidBackspaceConnection(t *testing.T) {
	state := func(text string, caret int) editorState {
		var s editorState
		s.Selection.Range = key.Range{Start: caret, End: caret}
		s.Snippet = key.Snippet{Range: key.Range{Start: 4, End: 4 + len([]rune(text))}, Text: text}
		return s
	}
	old := state("中文🙂尾", 7)
	for _, next := range []editorState{state("中文尾", 6), state("中尾", 5), state("尾", 4)} {
		if androidRestartInput(old, next) {
			t.Fatal("backspace restarted keyboard")
		}
		old = next
	}
	if !androidRestartInput(state("中文🙂尾", 7), state("改尾", 5)) {
		t.Fatal("unrelated edit must reset IME")
	}
}
