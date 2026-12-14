package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
)

// score builds a mono PCM soundtrack. Reuse the visual cue times so a
// change to the length of a gesture also moves its musical resolution.
func (l lesson) score(path string) error {
	const hz = 24000
	samples := make([]float64, hz*l.DurationSeconds)
	root := 261.626
	if l.Art == "rainbow" {
		root = 293.665
	}
	note := func(at float64, semitones int, amp float64) {
		omega := 2 * math.Pi * root * math.Exp2(float64(semitones)/12)
		start := int(at * hz)
		for i := 0; i < hz*2 && start+i < len(samples); i++ {
			t := float64(i) / hz
			envelope := (1 - math.Exp(-t*165)) * math.Exp(-t*4)
			samples[start+i] += amp * envelope * (math.Sin(omega*t) + .24*math.Sin(2.01*omega*t) + .09*math.Sin(3*omega*t))
		}
	}
	for i := 0; i < 80; i++ {
		step := [8]int{0, 7, 12, 16, 9, 4, 7, 2}[i%8]
		note(.75*float64(i), step-12, .027)
		if i%4 == 0 {
			note(.75*float64(i), step-24, .023)
		}
	}
	for index, r := range rounds {
		for i, step := range []int{0, 2, 4, 7, 12, 9, 7, 4} {
			if index == 2 {
				continue
			}
			note(r.start+float64(i)*(r.finish-r.start)/8, step+index*5, .081)
		}
		for i, step := range []int{0, 4, 7, 12, 16} {
			note(r.finish+float64(i)*.135, step, .098)
		}
	}
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	put := func(v uint32) { buf.Write(binary.LittleEndian.AppendUint32(nil, v)) }
	n := uint32(len(samples) * 2)
	put(n + 36)
	buf.WriteString("WAVEfmt ")
	put(16)
	put(1<<16 | 1) // mono, PCM
	put(hz)
	put(hz * 2)
	put(16<<16 | 2)
	buf.WriteString("data")
	put(n)
	for i, x := range samples {
		fade := min(1., float64(len(samples)-i)/hz)
		buf.Write(binary.LittleEndian.AppendUint16(nil, uint16(int16(x*fade*32767))))
	}
	return os.WriteFile(path, buf.Bytes(), 0600)
}
