package video

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dyike/keel/gio/gpu/headless"
	"github.com/dyike/keel/gio/op/paint"
	"github.com/dyike/keel/gio/widget/material"
	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/theme"
)

func TestTimeline(t *testing.T) {
	m := Movie{FPS: 30}
	for i, want := range map[int]time.Duration{0: 0, 1: 33333333, 29: 966666666, 30: time.Second, 108000: time.Hour} {
		if got := m.sample(i); got != (Frame{i, want}) {
			t.Errorf("frame %d: %v", i, got)
		}
	}
}

func requireGPU(t *testing.T) {
	t.Helper()
	w, err := headless.NewWindow(32, 32)
	if err != nil {
		t.Skip(err)
	}
	w.Release()
}

func TestRender(t *testing.T) {
	requireGPU(t)
	m := Movie{Width: 32, Height: 32, FPS: 25, Frames: 4}
	stop := errors.New("stop")
	count := 0
	err := m.Render(t.Context(), func(gtx core.C, f Frame) {
		if gtx.Now.UnixNano() != int64(count)*40000000 || gtx.Constraints.Max != image.Pt(32, 32) {
			t.Fatal("incorrect widget context")
		}
		if f.Index == 0 {
			paint.Fill(gtx.Ops, color.NRGBA{R: 255, A: 255})
		}
	}, func(f Frame, img *image.RGBA) error {
		want := color.RGBA{A: 255}
		if count == 0 {
			want.R = 255
		}
		if got := img.RGBAAt(8, 8); got != want || f.Index != count {
			t.Fatalf("frame %v pixel %v", f, got)
		}
		count++
		if count == 2 {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) || count != 2 {
		t.Fatalf("%d frames, %v", count, err)
	}
}

func TestMP4Failure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.mp4")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	scene := func(core.C, Frame) {}
	m := Movie{Width: 32, Height: 32, FPS: 24, Frames: 3}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := m.MP4(ctx, path, scene); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if err := m.MP4(t.Context(), path, scene); !errors.Is(err, exec.ErrNotFound) {
		t.Fatal(err)
	}
	m.Width++
	if err := m.MP4(t.Context(), path, scene); err == nil || errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("expected dimension error, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
		t.Fatal("output modified")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal("temporary file leaked")
	}
}

func TestMP4(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip(err)
	}
	enc, err := exec.Command("ffmpeg", "-encoders").Output()
	if err != nil || !strings.Contains(string(enc), " libx264 ") {
		t.Skip("libx264 unavailable")
	}
	requireGPU(t)
	path := filepath.Join(t.TempDir(), "test.mp4")
	m := Movie{Width: 32, Height: 32, FPS: 24, Frames: 3}
	if err := m.MP4(t.Context(), path, func(core.C, Frame) {}); err != nil {
		t.Fatal(err)
	}
	data, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", path).Output()
	if err != nil || strings.TrimSpace(string(data)) != "3" {
		t.Fatalf("decoded frames %q, %v", data, err)
	}
}

func TestStill(t *testing.T) {
	m := Movie{Width: 32, Height: 32, FPS: 30, Frames: 60}
	calls := 0
	scene := func(g core.C, f Frame) {
		calls++
		if f.Index != 30 || g.Now.UnixNano() != int64(time.Second) {
			t.Fatalf("wrong sample %v", f)
		}
		paint.Fill(g.Ops, color.NRGBA{G: 255, A: 255})
	}
	if _, err := m.Still(t.Context(), scene, 60); err == nil {
		t.Fatal("accepted past-end frame")
	}
	requireGPU(t)
	img, err := m.Still(t.Context(), scene, 30)
	if err != nil || calls != 1 || img.RGBAAt(1, 1).G != 255 {
		t.Fatalf("calls %d, err %v", calls, err)
	}
}

func TestMP4Audio(t *testing.T) {
	m := Movie{Width: 32, Height: 32, FPS: 10, Frames: 10}
	scene := func(core.C, Frame) {}
	path := filepath.Join(t.TempDir(), "mix.mp4")
	if err := m.MP4WithAudio(t.Context(), path, scene, []Track{{Path: "bad", Start: -1}}); err == nil {
		t.Fatal("accepted negative start")
	}
	enc, err := exec.Command("ffmpeg", "-encoders").Output()
	if err != nil || !strings.Contains(string(enc), " libx264 ") || !strings.Contains(string(enc), " aac ") {
		t.Skip("FFmpeg encoders unavailable")
	}
	requireGPU(t)
	tone := filepath.Join(t.TempDir(), "tone.wav")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=0.15", tone).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := m.MP4WithAudio(t.Context(), path, scene, []Track{{tone, 200 * time.Millisecond, 1}, {tone, 600 * time.Millisecond, .5}}); err != nil {
		t.Fatal(err)
	}
	pcm, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:a", "-ac", "1", "-ar", "8000", "-f", "s16le", "-").Output()
	if err != nil || len(pcm) < 15900 || len(pcm) > 16500 {
		t.Fatalf("audio bytes %d: %v", len(pcm), err)
	}
	peak := func(ms int) int {
		v := 0
		for i := ms * 16; i < (ms+60)*16; i += 2 {
			sample := int(int16(uint16(pcm[i]) | uint16(pcm[i+1])<<8))
			v = max(v, sample, -sample)
		}
		return v
	}
	if peak(30) > 50 || peak(430) > 50 || peak(850) > 50 || peak(230) < 1000 || peak(630) < 500 || peak(630)*3/2 > peak(230) {
		t.Error("incorrect track timing, padding or gain")
	}
}

// Adding glyphs after the first upload must refresh the cached GPU texture.
func TestChangingLabels(t *testing.T) {
	requireGPU(t)
	m := Movie{Width: 384, Height: 90, FPS: 30, Frames: 3}
	err := m.Render(t.Context(), func(g core.C, f Frame) {
		l := material.Label(theme.Material, 48, []string{"A", "BCDEFG", "HIJKLM"}[f.Index])
		l.Color = color.NRGBA{255, 255, 255, 255}
		l.Layout(g)
	}, func(f Frame, img *image.RGBA) error {
		ink := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 128 {
				ink++
			}
		}
		if f.Index > 0 && ink < 500 {
			t.Errorf("frame %d only contains %d white pixels", f.Index, ink)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
