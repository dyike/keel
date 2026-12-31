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

func TestFileDialogMediaKind(t *testing.T) {
	cases := []struct {
		name string
		opts FileDialogOptions
		want fileDialogMediaMode
	}{
		{
			name: "images only",
			opts: FileDialogOptions{Filters: []FileDialogFilter{{Name: "Images", Extensions: []string{".PNG", "jpg", "webp"}}}},
			want: fileDialogMediaImages,
		},
		{
			name: "videos only",
			opts: FileDialogOptions{Filters: []FileDialogFilter{{Name: "Videos", Extensions: []string{"mp4", ".MOV", "webm"}}}},
			want: fileDialogMediaVideos,
		},
		{
			name: "images and videos",
			opts: FileDialogOptions{Filters: []FileDialogFilter{{Name: "Media", Extensions: []string{"png", "jpg", "mp4", "mov"}}}},
			want: fileDialogMediaImagesAndVideos,
		},
		{
			name: "mixed with document",
			opts: FileDialogOptions{Filters: []FileDialogFilter{{Name: "Mixed", Extensions: []string{"png", "mp4", "pdf"}}}},
			want: fileDialogMediaNone,
		},
		{
			name: "directory",
			opts: FileDialogOptions{Directory: true, Filters: []FileDialogFilter{{Name: "Videos", Extensions: []string{"mp4"}}}},
			want: fileDialogMediaNone,
		},
		{
			name: "empty filters",
			opts: FileDialogOptions{},
			want: fileDialogMediaNone,
		},
	}
	for _, tc := range cases {
		if got := fileDialogMediaKind(tc.opts); got != tc.want {
			t.Errorf("%s: fileDialogMediaKind = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFileDialogMIMETypes(t *testing.T) {
	got := fileDialogMIMETypes(FileDialogOptions{
		Filters: []FileDialogFilter{{Name: "Docs", Extensions: []string{".PDF", "txt", "mp4", "jpg", "jpeg"}}},
	})
	want := []string{"application/pdf", "text/plain", "video/mp4", "image/jpeg"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fileDialogMIMETypes = %v, want %v", got, want)
	}
	if unk := fileDialogMIMETypes(FileDialogOptions{
		Filters: []FileDialogFilter{{Name: "Custom", Extensions: []string{"pdf", "customext"}}},
	}); unk != nil {
		t.Fatalf("expected nil MIME types for unknown extension, got %v", unk)
	}
}
