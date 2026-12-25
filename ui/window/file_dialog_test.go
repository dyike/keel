package window

import (
	"reflect"
	"testing"
)

func TestNormalizeFileExtensions(t *testing.T) {
	got := normalizeFileExtensions([]string{".png", "*.jpg", "webp", "png", "*", "", "  .md  "})
	want := []string{"png", "jpg", "webp", "md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeFileExtensions = %v, want %v", got, want)
	}
}

func TestChooseFilesNilCallbackIsNoop(t *testing.T) {
	ChooseFiles(FileDialogOptions{Title: "Ignored"}, nil)
}
