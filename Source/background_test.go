package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackgroundPreferencesMigration(t *testing.T) {
	isolateUpgrade(t)
	old := settingsFile
	t.Cleanup(func() { settingsFile = old })
	settingsFile = filepath.Join(t.TempDir(), "Preferences.json")
	if e := os.WriteFile(settingsFile, []byte(`{"Mode":"browser","ActiveOnly":true,"MasterMode":true}`), 0600); e != nil {
		t.Fatal(e)
	}
	loadPrefs()
	if options.ActiveOnly || !options.BackgroundReaction || !options.MasterMode || !options.BackgroundPrefsV1 {
		t.Fatal("old focus default not migrated", options)
	}
	if settings("focus") != "" || settings("backgroundReaction") != "" {
		t.Fatal("switch save")
	}
	loadPrefs()
	if !options.ActiveOnly || options.BackgroundReaction {
		t.Fatal("settings lost or migration repeated")
	}
}

func TestBackgroundPlaybackAndReaction(t *testing.T) {
	isolateUpgrade(t)
	old := settingsFile
	settingsFile = filepath.Join(t.TempDir(), "Preferences.json")
	t.Cleanup(func() { settingsFile = old })
	options.ActiveOnly = false
	options.BackgroundReaction = true
	options.BackgroundPrefsV1 = true
	options.NoWarnings = true
	pairCode = strings.Repeat("d", 32)
	post := func(v string) map[string]any {
		r := httptest.NewRequest("POST", "http://127.0.0.1:39764/pulse", strings.NewReader(v))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Pulse", "1")
		r.Header.Set("X-Pulse-Key", pairCode)
		w := httptest.NewRecorder()
		handle(w, r)
		if w.Code != 200 {
			t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
		}
		var data map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &data); e != nil {
			t.Fatal(e)
		}
		return data
	}
	playing := `{"tab":"42-0","active":false,"playing":true,"title":"Sample Song","artist":"Sample Artist","player":"music.youtube.com","kind":"audio","duration":180,"position":45}`
	post(strings.Replace(playing, `"active":false`, `"active":true`, 1))
	if presence().Title != "Sample Song" {
		t.Fatal("initial foreground")
	}
	id := displayID
	post(playing)
	t1 := presence()
	if displayID != id {
		t.Fatal("switching tab restarted the track")
	}
	if t1.Title != "Sample Song" || t1.Idle || !t1.Playing {
		t.Fatal("background not playing", t1)
	}
	snap := snapshot()
	if snap["idle"] != false || snap["browserBackground"] != true || snap["backgroundSound"] != true {
		t.Fatal("wrong background state", snap)
	}
	if snap["rich"].(map[string]any)["position"].(float64) < 45 {
		t.Fatal("position reset")
	}
	visualLevel()
	if visualTarget() != "@browser" {
		t.Fatal("no background meter")
	}
	visualSample("@browser", "brave.exe", .7)
	if visualLevel() != .7 {
		t.Fatal("no background reaction")
	}
	// Track remains in Discord when visual feedback is disabled.
	if settings("backgroundReaction") != "" {
		t.Fatal("setting")
	}
	post(playing)
	if presence().Title != "Sample Song" || snapshot()["backgroundSound"] != false {
		t.Fatal("visual toggle affected track")
	}
	visualLevel()
	if visualTarget() != "" {
		t.Fatal("reaction still running")
	}
	// Disable metadata tracking, but leave anonymous audio reaction available.
	if settings("focus") != "" || settings("backgroundReaction") != "" {
		t.Fatal("settings")
	}
	resp := post(`{"tab":"42-0","active":false,"playing":false,"backgroundPlaying":true}`)
	if resp["backgroundReaction"] != true || resp["activeOnly"] != true {
		t.Fatal("extension policy", resp)
	}
	if presence().Title != "" || snapshot()["track"].(Track).Title != "" || len(tabs) != 0 {
		t.Fatal("metadata leaked")
	}
	visualLevel()
	if visualTarget() != "@browser" || !backgroundSound() {
		t.Fatal("anonymous reaction lost")
	}
	// Real pause/end must remove the signal, not keep a false now-playing state.
	post(`{"tab":"42-0","active":false,"playing":false,"ended":true}`)
	visualLevel()
	if backgroundSound() || visualTarget() != "" {
		t.Fatal("stale after end")
	}
	post(`{"tab":"42-0","active":false,"playing":false,"backgroundPlaying":true}`)
	browserBackground["42-0"] = time.Now().Add(-11 * time.Second)
	if backgroundSound() {
		t.Fatal("stale heartbeat")
	}
	// Foreground playback continues, even if both background switches are off.
	settings("backgroundReaction")
	post(strings.Replace(playing, `"active":false`, `"active":true`, 1))
	if presence().Title != "Sample Song" {
		t.Fatal("foreground broken")
	}
	visualLevel()
	if visualTarget() != "@browser" {
		t.Fatal("foreground reaction broken")
	}
}
