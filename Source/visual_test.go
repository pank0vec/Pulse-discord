package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestVisualIsolation(t *testing.T) {
	isolateUpgrade(t)
	options.Mode = "windows"
	held = Track{Title: "Test"}
	rawDisplay = Track{Player: "Brave", Source: "Windows"}
	visualLevel()
	visualSample("Brave", "Spotify.exe", .95)
	visualSample("Brave", "brave.exe", .63)
	visualSample("Brave", "brave.exe", .1)
	if visualLevel() != .63 || visualLevel() != 0 {
		t.Fatal("peak isolation")
	}
	visual.Lock()
	visual.until = time.Now().Add(-time.Second)
	visual.Unlock()
	if visualTarget() != "" {
		t.Fatal("stale visual subscription")
	}
	options.MotionOff = true
	visualLevel()
	if visualTarget() != "" {
		t.Fatal("motion disabled")
	}
}
func TestViewPrefs(t *testing.T) {
	isolateUpgrade(t)
	old := settingsFile
	defer func() { settingsFile = old }()
	settingsFile = filepath.Join(t.TempDir(), "prefs.json")
	options.NoWarnings = true
	tabs["1-0"] = Track{Title: "Test", Artist: "Artist", Player: "open.spotify.com", Tab: "1-0", Kind: "audio", Source: "Браузер", Active: true, seen: time.Now()}
	before := presence()
	id := displayID
	for _, k := range []string{"masterMode", "motionOff"} {
		if e := settings(k); e != "" {
			t.Fatal(e)
		}
	}
	loadPrefs()
	if !options.MasterMode || !options.MotionOff || !options.NoWarnings || presence().Title != before.Title || displayID != id || paused {
		t.Fatal("view changed playback")
	}
}

func TestWaveModes(t *testing.T) {
	isolateUpgrade(t)
	old := settingsFile
	defer func() { settingsFile = old }()
	settingsFile = filepath.Join(t.TempDir(), "prefs.json")
	options.MotionOff = true
	for _, name := range []string{"bars", "silk", "ribbon", "dots", "graph", "speaker"} {
		if setVisualStyle(name) != "" {
			t.Fatal(name)
		}
		loadPrefs()
		if options.VisualStyle != name || !options.MotionOff {
			t.Fatal("preferences", name)
		}
	}
	if setVisualStyle("bad") == "" || options.VisualStyle != "speaker" {
		t.Fatal("invalid option")
	}
}

func TestSystemSound(t *testing.T) {
	isolateUpgrade(t)
	defer func() {
		visual.Lock()
		visual.player = ""
		visual.peak = 0
		visual.until = time.Time{}
		visual.Unlock()
	}()
	sourceLevel(true)
	if visualTarget() != "@system" {
		t.Fatal("requires track")
	}
	visualSample("@system", "game.exe", .85)
	visualSample("@system", "browser.exe", .4)
	if sourceLevel(true) != .85 || sourceLevel(true) != 0 {
		t.Fatal("system meter")
	}
	visualSample("@system", "player.exe", .77)
	if sourceLevel(false) != 0 || visualTarget() != "" {
		t.Fatal("stale sound")
	}
	options.MotionOff = true
	sourceLevel(true)
	if visualTarget() != "" {
		t.Fatal("disabled")
	}
}
