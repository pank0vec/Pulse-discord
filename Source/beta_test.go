package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBetaSwitchAndHold(t *testing.T) {
	old := options
	path := settingsFile
	defer func() {
		options = old
		settingsFile = path
		pc = Track{}
		tabs = map[string]Track{}
		sounds = nil
		forgetHeld()
		detected()
	}()
	settingsFile = filepath.Join(t.TempDir(), "p.json")
	options = prefs{Mode: "windows", Beta: true, Muted: map[string]bool{}}
	pc = Track{Source: "Windows", Player: "Brave", Title: "Один", Artist: "Example", Kind: "music", Position: 81, Duration: 156, seen: time.Now()}
	tabs = map[string]Track{"1": {Title: "Два", Artist: "Example", Kind: "audio", Source: "Браузер", Player: "open.spotify.com", Tab: "1", Active: true, seen: time.Now()}}
	if presence().Title != "Один" {
		t.Fatal("Brave unavailable")
	}
	save := pc
	pc = Track{seen: time.Now()}
	stop := presence()
	if stop.Title != "Один" || !stop.Idle {
		t.Fatal("pause")
	}
	a := activity(stop).(map[string]any)
	if a["timestamps"] != nil || !strings.Contains(a["state"].(string), "1:21 / 2:36") {
		t.Fatal(a)
	}
	paused = true
	if presence().Title != "" {
		t.Fatal("privacy")
	}
	paused = false
	save.Title = "Следующий"
	pc = save
	if presence().Idle || presence().Title != "Следующий" {
		t.Fatal("next")
	}
	if ignoreTrack(displayID, 30) != "" || presence().Title != "" {
		t.Fatal("ignore")
	}
	options.Skips = nil
	loadPrefs()
	if presence().Title != "" || len(options.Skips) != 1 {
		t.Fatal("persist")
	}
	options.Skips[0].Until = time.Now().Unix() - 1
	if presence().Title != "Следующий" {
		t.Fatal("expired")
	}
	pickSource("browser", "")
	if presence().Title != "Два" {
		t.Fatal("extension")
	}
	pickSource("app", "brave.exe")
	if presence().Title != "Следующий" {
		t.Fatal("target")
	}
	pickSource("app", "example.exe")
	if presence().Title != "" {
		t.Fatal("crossed source")
	}
	soundSeen = time.Now()
	sounds = []Session{{Player: "example.exe", State: "Sound"}}
	if presence().Title != "" || ask.ID == "" {
		t.Fatal("unknown")
	}
	if ignoreTrack("q"+ask.ID, 17) != "" || ask.ID != "" {
		t.Fatal("manual timer")
	}
	cancelSkip(options.Skips[0].ID)
	presence()
	if answer(ask.ID, true, "Свой трек", "Автор") != "" || presence().Title != "Свой трек" {
		t.Fatal("manual")
	}
	if ignoreTrack(displayID, 60) != "" || presence().Title != "" {
		t.Fatal("60")
	}
}
func TestSimilarNames(t *testing.T) {
	r := result{ID: 1, Title: "Северный ветер", Duration: 171}
	r.Artist.Name = "Группа"
	a := Track{Title: "Севрный ветер", Artist: "Группа", Duration: 172}
	if !similar(a, r) {
		t.Fatal("typo")
	}
	a.Artist = "Кто-то другой"
	if similar(a, r) {
		t.Fatal("wrong artist")
	}
	a.Artist = "Группа"
	a.Duration = 400
	if similar(a, r) {
		t.Fatal("wrong duration")
	}
}
