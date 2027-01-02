package main

import (
	"math"
	"testing"
	"time"
)

func TestTransportTarget(t *testing.T) {
	isolateUpgrade(t)
	rawDisplay = Track{Source: "Браузер", Player: "music.youtube.com", Title: "Original", Artist: "Artist", Tab: "4-0"}
	s := Session{Title: "Original", Artist: "Artist", Player: "brave.exe", State: "Playing"}
	pc = Track{seen: time.Now(), Sessions: []Session{s}}
	shown := Track{Title: "Recognized", Duration: 180}
	dest, id := targetFor(shown, false)
	if id == "" || dest.Title != "Original" || dest.Player != "brave.exe" {
		t.Fatal(dest)
	}
	pc.Sessions = append(pc.Sessions, s)
	if _, key := targetFor(shown, false); key != "" {
		t.Fatal("ambiguous")
	}
	pc.Sessions = pc.Sessions[:1]
	rawDisplay = Track{}
	win := Track{Source: "Windows", Title: s.Title, Artist: s.Artist, Player: s.Player}
	if _, key := targetFor(win, true); key == "" || key == id {
		t.Fatal("local Windows target")
	}
	pc.seen = time.Time{}
	if _, key := targetFor(win, true); key != "" {
		t.Fatal("stale")
	}
}
func TestTransportValidation(t *testing.T) {
	for _, op := range []string{"previous", "next", "stop"} {
		if !validCommand(op, 0, 0) {
			t.Fatal(op)
		}
	}
	for _, v := range []float64{-1, 121, math.NaN(), math.Inf(1)} {
		if validCommand("seek", v, 120) {
			t.Fatal(v)
		}
	}
	if !validCommand("seek", 60.5, 120) || validCommand("seek", 0, 0) || validCommand("other", 0, 120) {
		t.Fatal("validation")
	}
}

func TestBassSeparation(t *testing.T) {
	measure := func(hz float64) float64 {
		var f bassFilter
		var level float64
		for j := 0; j < 20; j++ {
			var data [480]float32
			for i := range data {
				data[i] = float32(.2 * math.Sin(2*math.Pi*hz*float64(i+j*480)/48000))
			}
			_, level = f.analyse(data[:], 1, 48000)
		}
		return level
	}
	if measure(65) < .6 || measure(2000) > .05 || measure(0) != 0 {
		t.Fatal("bass separation")
	}
}
