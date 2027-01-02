package main

import (
	"sync"
	"time"
)

// The WebView receives only a peak value. No media samples or window names.
var visual struct {
	sync.Mutex
	player string
	until  time.Time
	peak   float32
}

func visualTarget() string {
	visual.Lock()
	defer visual.Unlock()
	if time.Now().After(visual.until) {
		return ""
	}
	return visual.player
}
func visualLevel() float32 { return sourceLevel(false) }
func sourceLevel(system bool) float32 {
	mu.Lock()
	player := rawDisplay.Player
	if rawDisplay.Source == "Браузер" {
		player = "@browser"
	}
	if system {
		player = "@system"
	}
	if !system && options.Mode == "browser" {
		player = ""
		if browserOn {
			if backgroundSound() {
				player = "@browser"
			}
			for _, t := range tabs {
				if time.Since(t.seen) < 10*time.Second && t.Title != "" && (t.Active || options.BackgroundReaction && !options.ActiveOnly) && !options.Muted[identity(t)] && !ignoreMatch(t) {
					player = "@browser"
					break
				}
			}
			// A foreground selection may use the OS mixer without a new frame yet.
			if rawDisplay.Source == "Браузер" && rawDisplay.Active && held.Title != "" {
				player = "@browser"
			}
		}
	}
	if options.MotionOff || (!system && options.Mode != "browser" && held.Title == "") {
		player = ""
	}
	mu.Unlock()
	visual.Lock()
	defer visual.Unlock()
	if visual.player != player || time.Now().After(visual.until) {
		visual.peak = 0
	}
	visual.player = player
	visual.until = time.Now().Add(400 * time.Millisecond)
	p := visual.peak
	visual.peak = 0
	return p
}
func visualSample(target, app string, p float32) {
	if target == "" || app == "" || !(p > 0 && p <= 1) {
		return
	}
	if target == "@browser" {
		if !browserApp.MatchString(app) {
			return
		}
	} else if target != "@system" && !sameApp(target, app) {
		return
	}
	visual.Lock()
	defer visual.Unlock()
	if visual.player == target && p > visual.peak {
		visual.peak = p
	}
}

func setVisualStyle(style string) string {
	switch style {
	case "bars", "silk", "ribbon", "dots", "graph", "speaker":
	default:
		return "Неизвестный вид визуализации"
	}
	mu.Lock()
	defer mu.Unlock()
	options.VisualStyle = style
	return savePrefs()
}
