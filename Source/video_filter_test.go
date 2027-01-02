package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func videoFixture(title, artist, category string) Track {
	return Track{Source: "Браузер", Player: "www.youtube.com", Title: title, Artist: artist, Category: category, MediaID: "abcdefghijk", Kind: "video", Tab: "1-0", Active: true, Playing: true, Duration: 193, seen: time.Now()}
}
func TestVideoFilterClassificationBeta(t *testing.T) {
	cases := []struct {
		name  string
		track Track
		show  bool
	}{
		{"ordinary unknown video", videoFixture("Сегодня я попробовал новое приложение", "Creator", ""), false},
		{"gaming category", videoFixture("Band - North (Official Music Video)", "Channel", "video"), false},
		{"nonmusic category", videoFixture("Удивительная история", "Creator", "nonmusic"), false},
		{"short even with music name", videoFixture("Band - North (Official Audio)", "Channel", "shorts"), false},
		{"stale metadata after navigation", videoFixture("Band - North (Official Audio)", "Channel", "pending"), false},
		{"reaction overrides music category", videoFixture("Реакция на клип Band - North (Official Music Video)", "Creator", "music"), false},
		{"review with official audio", videoFixture("Official Audio Review - Band", "Creator", ""), false},
		{"trailer with official video label", videoFixture("Game Trailer (Official Video)", "Studio", ""), false},
		{"ambiguous artist dash", videoFixture("Channel - Новый выпуск", "Creator", ""), false},
		{"official music video", videoFixture("Band - North (Official Music Video)", "Channel", ""), true},
		{"category music no dash", videoFixture("North", "Band", "music"), true},
		{"music category legitimate song name", videoFixture("Chemical Reaction", "Band", "music"), true},
		{"topic", videoFixture("North", "Band - Topic", ""), true},
		{"vevo", videoFixture("Band - North", "BandVEVO", ""), true},
		{"YouTube Music", Track{Source: "Браузер", Player: "music.youtube.com", Kind: "video", Title: "North", Artist: "Band", Active: true}, true},
		{"podcast in YouTube Music", Track{Source: "Браузер", Player: "music.youtube.com", Kind: "audio", Title: "Подкаст выпуск 12", Artist: "Channel", Active: true}, false},
		{"generic video site", Track{Source: "Браузер", Player: "example.net", Kind: "video", Title: "Interesting", Artist: "Channel", Active: true}, false},
		{"native Windows music", Track{Source: "Windows", Player: "Spotify.exe", Kind: "music", Title: "North", Artist: "Band"}, true},
		{"native browser audio", Track{Source: "Браузер", Player: "open.spotify.com", Kind: "audio", Title: "North", Artist: "Band", Active: true}, true},
		{"Windows falsely labelled music", Track{Source: "Windows", Player: "Brave.exe", Kind: "music", Title: "Очень интересный выпуск", Artist: "Creator"}, false},
		{"Windows movie", Track{Source: "Windows", Player: "VideoPlayer.exe", Kind: "video", Title: "Film", Artist: "Studio"}, false},
		{"window video file", Track{Source: "Микшер", Player: "vlc", Kind: "window", Title: "movie.mp4"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			isolateUpgrade(t)
			options.VideoFilterBeta = true
			options.NoWarnings = true
			got, why := choose(c.track)
			if (got.Title != "") != c.show {
				t.Fatalf("show=%t want=%t reason=%s", got.Title != "", c.show, why)
			}
			if !c.show && (!videoFilterReason(why) || askKey != "") {
				t.Fatalf("video not filtered automatically: %s %s", why, askKey)
			}
			// Warning mode cannot make rejected content appear via confirmation prompt.
			if !c.show {
				options.NoWarnings = false
				got, why = choose(c.track)
				if got.Title != "" || askKey != "" {
					t.Fatal(got, why)
				}
			}
		})
	}
}
func TestVideoFilterNoLeakAfterSwitch(t *testing.T) {
	isolateUpgrade(t)
	options.VideoFilterBeta = true
	options.NoWarnings = true
	song := videoFixture("Band - North (Official Audio)", "Channel", "")
	tabs[song.Tab] = song
	if p := presence(); p.Title != "North" || activity(p) == nil {
		t.Fatal("song missing", p)
	}
	video := videoFixture("New video without descriptive words", "Creator", "")
	video.MediaID = "zyxwvutsrqp"
	tabs[video.Tab] = video
	decisions[playback(video)] = choice{Yes: true, Title: "Old manual approval", Artist: "Creator"}
	if p := presence(); p.Title != "" || activity(p) != nil || held.Title != "" || displayID != "" || ask.ID != "" {
		t.Fatalf("video/held leak: %+v held=%+v", p, held)
	}
	if tr, local, _ := visibleTrack(Track{}); tr.Title != "" || local {
		t.Fatal("local preview leaked", tr)
	}
	masked := maskVideoSession(Session{Title: video.Title, Artist: video.Artist, State: "Playing"}, video)
	if masked.Title != "" || masked.Artist != "" || masked.State != "FilteredVideo" {
		t.Fatal("raw source leaked")
	}
	delete(tabs, video.Tab)
	if p := presence(); p.Title != "" {
		t.Fatal("stale song resurrected", p)
	}
	tabs[song.Tab] = song
	if p := presence(); p.Title != "North" {
		t.Fatal("music did not resume", p)
	}
}
func TestVideoFilterCatalogProof(t *testing.T) {
	isolateUpgrade(t)
	options.VideoFilterBeta = true
	options.NoWarnings = true
	options.Catalog = true
	v := videoFixture("North", "Channel", "")
	r := result{ID: 1, Title: "North", Duration: v.Duration}
	r.Artist.Name = "Different artist"
	k := currentRecognitionKey(v)
	cache[k] = entry{Song: r, Until: time.Now().Add(time.Hour)}
	if got, _ := choose(v); got.Title != "" || !betaHidden(v) {
		t.Fatal("title-only catalogue result was trusted")
	}
	r.Artist.Name = "Channel"
	r.Duration = 400
	cache[k] = entry{Song: r, Until: time.Now().Add(time.Hour)}
	if got, _ := choose(v); got.Title != "" {
		t.Fatal("wrong duration trusted")
	}
	r.Duration = 192
	cache[k] = entry{Song: r, Until: time.Now().Add(time.Hour)}
	if got, _ := choose(v); got.Title != "North" || betaHidden(v) {
		t.Fatal("exact catalogue match rejected", got)
	}
	delete(cache, k)
	inFlight = true
	if got, why := choose(v); got.Title != "" || !strings.Contains(why, "Проверяю") || askKey != "" {
		t.Fatal(got, why)
	}
}
func TestVideoFilterConcurrentWindows(t *testing.T) {
	isolateUpgrade(t)
	options.VideoFilterBeta = true
	options.NoWarnings = true
	options.Mode = "windows"
	pc = Track{seen: time.Now(), Sessions: []Session{{Player: "Brave.exe", State: "Playing", Current: true, Title: "Unverified movie", Artist: "Creator", Kind: "video"}, {Player: "Spotify.exe", State: "Playing", Title: "North", Artist: "Band", Kind: "music"}}}
	if got := presence(); got.Title != "North" {
		t.Fatal("video displaced audio source", got)
	}
}
func TestVideoFilterPreferenceOptIn(t *testing.T) {
	isolateUpgrade(t)
	old := settingsFile
	t.Cleanup(func() { settingsFile = old })
	settingsFile = filepath.Join(t.TempDir(), "Preferences.json")
	if e := os.WriteFile(settingsFile, []byte(`{"Mode":"browser","NoWarnings":true,"BackgroundPrefsV1":true}`), 0600); e != nil {
		t.Fatal(e)
	}
	loadPrefs()
	if options.VideoFilterBeta {
		t.Fatal("beta must be opt-in")
	}
	v := videoFixture("Unknown title", "Creator", "")
	tabs[v.Tab] = v
	if p := presence(); p.Title != v.Title {
		t.Fatal("off changed legacy behavior")
	}
	if msg := settings("videoFilterBeta"); msg != "" {
		t.Fatal(msg)
	}
	if p := presence(); p.Title != "" {
		t.Fatal("toggle did not clear")
	}
	loadPrefs()
	if !options.VideoFilterBeta {
		t.Fatal("setting not saved")
	}
	if msg := settings("videoFilterBeta"); msg != "" {
		t.Fatal(msg)
	}
	if p := presence(); p.Title != v.Title {
		t.Fatal("disable did not restore legacy behavior")
	}
}
