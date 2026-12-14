// Command storybook draws picture stories and guided gestures on a fixed 60-second timeline.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dyike/keel/ui/video"
)

type caption struct {
	Text, Voice          string
	StartMs, EndMs, Rate int
}
type lesson struct {
	Series                      string
	Number, DurationSeconds     int
	TitleLines, Panels, Prompts []string
	Art, Hook                   string
	Captions                    []caption
	Audio                       struct {
		Music, Voiceover             string
		MusicVolume, VoiceoverVolume float64
	}
}

func (l lesson) validate() error {
	if l.DurationSeconds != 60 || len(l.TitleLines) != 2 || len(l.Captions) == 0 || l.Number <= 0 {
		return fmt.Errorf("expected 60s, two titles, captions and episode number")
	}
	switch l.Series {
	case "magic":
		if l.Art != "flower" && l.Art != "rainbow" {
			return fmt.Errorf("unknown magic art %q", l.Art)
		}
	case "":
		if len(l.Panels) != 3 || len(l.Prompts) != 3 || l.Hook == "" {
			return fmt.Errorf("expected three panels, prompts and hook")
		}
		if l.Art != "stars" && l.Art != "scarf" && l.Art != "snow" {
			return fmt.Errorf("unknown art %q", l.Art)
		}
	default:
		return fmt.Errorf("unknown series %q", l.Series)
	}
	for _, s := range l.TitleLines {
		if len([]rune(s)) > 14 || s == "" {
			return fmt.Errorf("invalid title %q", s)
		}
	}
	last := 0
	for _, c := range l.Captions {
		if c.StartMs < last || c.EndMs <= c.StartMs || c.EndMs > 60000 || utf8.RuneCountInString(c.Text) > 40 || c.Text == "" {
			return fmt.Errorf("invalid caption %q", c.Text)
		}
		last = c.EndMs
	}
	return nil
}

func (l lesson) tracks(ctx context.Context, public, tmp string) ([]video.Track, error) {
	a := l.Audio
	var tracks []video.Track
	if l.Series == "magic" && a.Music == "" {
		path := filepath.Join(tmp, "music.wav")
		if err := l.score(path); err != nil {
			return nil, err
		}
		tracks = append(tracks, video.Track{Path: path, Gain: a.MusicVolume})
	}
	if a.Music != "" {
		tracks = append(tracks, video.Track{Path: filepath.Join(public, a.Music), Gain: a.MusicVolume})
	}
	if a.Voiceover != "" {
		return append(tracks, video.Track{Path: filepath.Join(public, a.Voiceover), Gain: a.VoiceoverVolume}), nil
	}
	for i, c := range l.Captions {
		path := filepath.Join(tmp, fmt.Sprintf("%02d.aiff", i))
		if c.Voice == "" {
			c.Voice = "Tingting"
		}
		if c.Rate == 0 {
			c.Rate = 170
		}
		if out, err := exec.CommandContext(ctx, "say", "-v", c.Voice, "-r", strconv.Itoa(c.Rate), "-o", path, "--", c.Text).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("say: %w %s", err, out)
		}
		out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
		if err != nil {
			return nil, err
		}
		seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		if err != nil || seconds <= 0 || seconds*1000 > float64(c.EndMs-c.StartMs) {
			return nil, fmt.Errorf("caption %q does not fit (%gs)", c.Text, seconds)
		}
		tracks = append(tracks, video.Track{Path: path, Gain: a.VoiceoverVolume, Start: time.Duration(c.StartMs) * time.Millisecond})
	}
	return tracks, nil
}

func save(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
func render(ctx context.Context, path, dir string, check bool) error {
	var l lesson
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &l); err != nil {
		return err
	}
	if err = l.validate(); err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	prefix := filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), ".json"))
	m := video.Movie{Width: 1080, Height: 1920, FPS: 30, Frames: 1800}
	draw := l.draw
	samples := []int{30, 300, 720, 1160, 1500, -1}
	if l.Series == "magic" {
		draw = l.magic
		samples = []int{30, 470, 660, 990, 1410, 1650, -1}
	}
	if check {
		for _, i := range samples {
			name := fmt.Sprintf("-frame%d.png", i)
			if i < 0 {
				m.Height = 1440
				i = 30
				name = "-xhs-cover.png"
			}
			img, err := m.Still(ctx, draw, i)
			if err != nil {
				return err
			}
			if err = save(prefix+name, img); err != nil {
				return err
			}
		}
		return nil
	}
	tmp, err := os.MkdirTemp("", "keel-voice-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tracks, err := l.tracks(ctx, filepath.Join(filepath.Dir(path), "..", "public"), tmp)
	if err != nil {
		return err
	}
	return m.MP4WithAudio(ctx, prefix+".mp4", draw, tracks)
}
func main() {
	dir := flag.String("out", "work/story", "output directory")
	check := flag.Bool("check", false, "render stills and cover only")
	flag.Parse()
	if flag.NArg() == 0 {
		log.Fatal("provide episodes/*.json")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	for _, path := range flag.Args() {
		log.Print(filepath.Base(path))
		if err := render(ctx, path, *dir, *check); err != nil {
			log.Fatal(err)
		}
	}
}
