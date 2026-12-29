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

func TestIsImageOnlyFileDialog(t *testing.T) {
	if !isImageOnlyFileDialog(FileDialogOptions{
		Filters: []FileDialogFilter{{Name: "Images", Extensions: []string{".PNG", "jpg", "webp"}}},
	}) {
		t.Fatal("expected image-only filter to return true")
	}
	if isImageOnlyFileDialog(FileDialogOptions{
		Directory: true,
		Filters:   []FileDialogFilter{{Name: "Images", Extensions: []string{"png"}}},
	}) {
		t.Fatal("expected directory dialog to return false")
	}
	if isImageOnlyFileDialog(FileDialogOptions{
		Filters: []FileDialogFilter{{Name: "Mixed", Extensions: []string{"png", "pdf"}}},
	}) {
		t.Fatal("expected mixed filter to return false")
	}
	if isImageOnlyFileDialog(FileDialogOptions{}) {
		t.Fatal("expected unfiltered dialog to return false")
	}
}
