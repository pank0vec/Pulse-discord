package main

import (
	"math"
	"testing"
)

func TestRhythm(t *testing.T) {
	for _, rate := range []int{44100, 48000} {
		for _, mode := range []string{"silent", "sustain", "kick", "snare"} {
			var f bassFilter
			strikes := 0
			for i := 0; i < 200; i++ {
				data := make([]float32, rate/100)
				for j := range data {
					sec := float64(i*len(data)+j) / float64(rate)
					hz, amp := 65., .19
					if mode == "silent" {
						amp = 0
					}
					if mode == "snare" {
						hz = 3100
					}
					if mode == "kick" || mode == "snare" {
						amp *= math.Exp(-math.Mod(sec, .5) * 30)
					}
					data[j] = float32(amp * math.Sin(2*math.Pi*hz*sec))
				}
				f.analyse(data, 1, rate)
				if f.strike > 0 {
					strikes++
					if i%50 > 2 {
						t.Fatalf("late onset %s %d", mode, i)
					}
				}
			}
			if strikes != map[string]int{"silent": 0, "sustain": 1, "kick": 4, "snare": 4}[mode] {
				t.Fatalf("%s %d", mode, strikes)
			}
		}
	}
}
