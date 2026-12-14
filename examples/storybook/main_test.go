package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestLesson(t *testing.T) {
	l := lesson{Number: 1, Art: "snow", DurationSeconds: 60, TitleLines: []string{"小兔", "下雪了"}, Hook: "雪在哪里？", Panels: []string{"一", "二", "三"}, Prompts: []string{"找", "想", "说"}, Captions: []caption{{Text: "你好", EndMs: 500}, {Text: "小兔", StartMs: 500, EndMs: 1500}}}
	if err := l.validate(); err != nil {
		t.Fatal(err)
	}
	l.Captions[1].StartMs = 499
	if l.validate() == nil {
		t.Fatal("overlap")
	}
	l.Captions[1].StartMs = 500
	l.TitleLines[0] = "一二三四五六七八九十一二三四五"
	if l.validate() == nil {
		t.Fatal("long title")
	}
}

func TestMagicGuides(t *testing.T) {
	for _, s := range []float64{.66, 1} {
		for _, sea := range []bool{false, true} {
			x, y := pointOnPath(sea, 0, s)
			midX, midY := pointOnPath(sea, .5, s)
			endX, endY := pointOnPath(sea, 1, s)
			if sea {
				if x >= 0 || endX <= 0 || midY >= y || math.Abs(midX) > .001 || math.Abs(y-endY) > .001 {
					t.Fatal("arc must rise and return to baseline")
				}
			} else if math.Hypot(endX-x, endY-y) > .001 || midY <= y {
				t.Fatal("circle must close at the top")
			}
		}
	}
}

func TestMagicEpisodes(t *testing.T) {
	for _, art := range []string{"flower", "rainbow"} {
		data, err := os.ReadFile(art + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var l lesson
		if err = json.Unmarshal(data, &l); err != nil {
			t.Fatal(err)
		}
		if err = l.validate(); err != nil {
			t.Fatal(err)
		}
		for _, c := range l.Captions {
			if c.EndMs > 45600 && c.StartMs < 53000 {
				t.Errorf("speech during independent turn: %s", c.Text)
			}
		}
		path := filepath.Join(t.TempDir(), "music.wav")
		if err = l.score(path); err != nil {
			t.Fatal(err)
		}
		wav, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(wav) != 44+60*24000*2 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
			t.Fatal("invalid music length or header")
		}
	}
}
