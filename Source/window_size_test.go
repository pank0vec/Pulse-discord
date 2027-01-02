package main

import "testing"

func TestFitWindowRect(t *testing.T) {
	cases := []struct {
		name  string
		input [8]int
		want  [4]int
	}{
		{"already visible", [8]int{100, 120, 1070, 810, 0, 0, 1920, 1040}, [4]int{100, 120, 1070, 810}},
		{"left clipped", [8]int{-175, 0, 1900, 1010, 0, 0, 1742, 1032}, [4]int{0, 0, 1742, 1010}},
		{"right and bottom clipped", [8]int{1500, 900, 1000, 700, 0, 0, 1920, 1040}, [4]int{920, 340, 1000, 700}},
		{"negative monitor", [8]int{-2100, -80, 1200, 800, -1920, 0, 0, 1040}, [4]int{-1920, 0, 1200, 800}},
		{"taskbar top and left", [8]int{0, 0, 1000, 720, 48, 40, 1920, 1080}, [4]int{48, 40, 1000, 720}},
		{"oversize", [8]int{300, 100, 1600, 1100, 0, 0, 1280, 680}, [4]int{0, 0, 1280, 680}},
		{"invalid monitor", [8]int{100, 100, 900, 620, 0, 0, 0, 0}, [4]int{100, 100, 900, 620}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := tc.input
			x, y, w, h := fitWindowRect(a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7])
			if got := [4]int{x, y, w, h}; got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
