// SPDX-License-Identifier: Unlicense OR MIT

package app

import "testing"

func TestIOSKeyboardOverlap(t *testing.T) {
	tests := []struct {
		name                           string
		vx, vy, vw, vh, kx, ky, kw, kh float64
		want                           float64
	}{
		{
			name: "docked portrait iPad keyboard",
			vx:   0, vy: 0, vw: 834, vh: 1194,
			kx: 0, ky: 881, kw: 834, kh: 313,
			want: 313,
		},
		{
			name: "hiding keyboard off-screen below",
			vx:   0, vy: 0, vw: 834, vh: 1194,
			kx: 0, ky: 1194, kw: 834, kh: 313,
			want: 0,
		},
		{
			name: "Stage Manager window partially overlapped at bottom",
			vx:   0, vy: 0, vw: 700, vh: 800,
			kx: -50, ky: 620, kw: 1024, kh: 313,
			want: 180,
		},
		{
			name: "floating iPad keyboard above bottom edge",
			vx:   0, vy: 0, vw: 834, vh: 1194,
			kx: 260, ky: 600, kw: 320, kh: 254,
			want: 0,
		},
		{
			name: "hardware keyboard shortcut bar docked at bottom",
			vx:   0, vy: 0, vw: 834, vh: 1194,
			kx: 0, ky: 1139, kw: 834, kh: 55,
			want: 55,
		},
		{
			name: "keyboard taller than view clamps to view height",
			vx:   0, vy: 0, vw: 320, vh: 200,
			kx: 0, ky: -50, kw: 320, kh: 300,
			want: 200,
		},
		{
			name: "empty keyboard frame",
			vx:   0, vy: 0, vw: 834, vh: 1194,
			kx: 0, ky: 1194, kw: 0, kh: 0,
			want: 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := iosKeyboardOverlap(tc.vx, tc.vy, tc.vw, tc.vh, tc.kx, tc.ky, tc.kw, tc.kh)
			if got != tc.want {
				t.Fatalf("iosKeyboardOverlap() = %v, want %v", got, tc.want)
			}
		})
	}
}
