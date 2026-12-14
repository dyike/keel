package video

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Track mixes a local audio file at a nonnegative offset. Gain is linear (1 is unity).
type Track struct {
	Path  string
	Start time.Duration
	Gain  float64
}

// MP4 streams frames to FFmpeg (libx264) and replaces path on success.
// Both dimensions must be even for YUV 4:2:0. Run outside the frame lock.
func (m Movie) MP4(ctx context.Context, path string, scene Scene) error {
	return m.MP4WithAudio(ctx, path, scene, nil)
}

// MP4WithAudio mixes tracks into stereo AAC. Silence fills gaps, and audio
// beyond the end of the video is trimmed. An empty list produces silent MP4.
func (m Movie) MP4WithAudio(ctx context.Context, path string, scene Scene, tracks []Track) error {
	if err := m.validate(scene); err != nil {
		return err
	}
	if path == "" || m.Width%2 != 0 || m.Height%2 != 0 {
		return fmt.Errorf("video: MP4 needs an output path and even dimensions")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".keel-*.mp4")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}

	args := []string{"-v", "error", "-y", "-f", "rawvideo", "-pixel_format", "rgba",
		"-video_size", fmt.Sprintf("%dx%d", m.Width, m.Height), "-framerate", strconv.Itoa(m.FPS), "-i", "pipe:0"}
	if len(tracks) > 0 {
		var filters, inputs strings.Builder
		for i, tr := range tracks {
			if tr.Path == "" || tr.Start < 0 || tr.Gain < 0 || math.IsNaN(tr.Gain) || math.IsInf(tr.Gain, 0) {
				return fmt.Errorf("video: invalid audio track %d", i)
			}
			file, err := filepath.Abs(tr.Path)
			if err != nil {
				return err
			}
			args = append(args, "-i", file)
			fmt.Fprintf(&filters, "[%d:a:0]aresample=48000,aformat=channel_layouts=stereo,asetpts=PTS-STARTPTS,volume=%f,adelay=%d:all=1[a%d];", i+1, tr.Gain, tr.Start.Milliseconds(), i)
			fmt.Fprintf(&inputs, "[a%d]", i)
		}
		fmt.Fprintf(&filters, "%samix=inputs=%d:normalize=0,apad,atrim=duration=%.9f[mix]", inputs.String(), len(tracks), float64(m.Frames)/float64(m.FPS))
		args = append(args, "-filter_complex", filters.String(), "-map", "0:v:0", "-map", "[mix]", "-c:a", "aac", "-b:a", "192k")
	}
	args = append(args, "-c:v", "libx264", "-crf", "17", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-f", "mp4", tmp.Name())
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("video: start ffmpeg: %w", err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			in.Close()
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	renderErr := m.Render(ctx, scene, func(_ Frame, img *image.RGBA) error {
		_, err := in.Write(img.Pix)
		return err
	})
	closeErr := in.Close()
	waitErr := cmd.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	if waitErr != nil {
		return fmt.Errorf("video: ffmpeg: %w: %s", waitErr, strings.TrimSpace(stderr.String()))
	}
	if renderErr != nil {
		return renderErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
