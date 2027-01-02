package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func titleTestSong() Track {
	return Track{Title: "Luminous Forest", Artist: "Video uploader", Source: "Браузер", Player: "www.youtube.com", Tab: "42-0", MediaID: "aBcDeFgHiJk", Kind: "video", Active: true, Playing: true, Duration: 193, seen: time.Now()}
}
func titleTestHit(title, artist string, seconds float64) result {
	r := result{Title: title, Duration: seconds, Provider: "iTunes"}
	r.Artist.Name = artist
	return r
}
func isolateTitle(t *testing.T) {
	isolateUpgrade(t)
	oldCache, oldInFlight, oldTime := titleCache, titleInFlight, lastTitleSearch
	titleCache = map[string]entry{}
	titleInFlight = false
	lastTitleSearch = time.Time{}
	t.Cleanup(func() { titleCache, titleInFlight, lastTitleSearch = oldCache, oldInFlight, oldTime })
}
func TestTitleLookupStrictMatching(t *testing.T) {
	song := titleTestSong()
	hit := titleTestHit("Luminous Forest", "Real Artist", 194)
	for _, tc := range []struct {
		name  string
		track Track
		rows  []result
		want  bool
	}{
		{"uploader is not singer", song, []result{hit}, true},
		{"duration mismatch", song, []result{titleTestHit(song.Title, "Real Artist", 210)}, false},
		{"substring rejected", song, []result{titleTestHit(song.Title+" live", "Real Artist", 193)}, false},
		{"ambiguous artists", song, []result{hit, titleTestHit(song.Title, "Other Artist", 192)}, false},
		{"same artist duplicate", song, []result{hit, titleTestHit(song.Title, "Real Artist", 193)}, true},
		{"case normalized", song, []result{titleTestHit("LUMINOUS—FOREST", "Real Artist", 193)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := foundResult(selectTitleRecording(tc.track, tc.rows)); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	song.Artist = ""
	if !foundResult(selectTitleRecording(song, []result{hit})) {
		t.Fatal("missing artist should match")
	}
	song.Artist = hit.Artist.Name
	if got := selectTitleRecording(song, []result{hit, titleTestHit(song.Title, "Other Artist", 193)}); got.Artist.Name != song.Artist {
		t.Fatal("known artist should disambiguate")
	}
	song.Duration = 0
	if foundResult(selectTitleRecording(song, []result{hit})) {
		t.Fatal("unmeasured duration should require confirmation")
	}
}
func TestTitleCheckIndependent(t *testing.T) {
	isolateTitle(t)
	song := titleTestSong()
	tabs[song.Tab] = song
	options.NoWarnings = true
	options.TitleCheckBeta = true
	titleInFlight = true
	if got := presence(); got.Title != "" || !strings.HasPrefix(reason, titleFilterPrefix) || ask.ID != "" {
		t.Fatalf("pending title check leaked: %+v %s", got, reason)
	}
	titleInFlight = false
	r := titleTestHit(song.Title, "Real Artist", 193)
	titleCache[titleKey(song)] = entry{Song: r, Until: time.Now().Add(time.Hour)}
	if got := presence(); got.Title != song.Title || got.Artist != r.Artist.Name || betaHidden(song) {
		t.Fatalf("title check didn't allow: %+v", got)
	}
	video := song
	video.Category = "nonmusic"
	tabs[song.Tab] = video
	if got := presence(); got.Title != "" || !betaHidden(video) || ask.ID != "" {
		t.Fatalf("hard video bypassed: %+v", got)
	}
	options.TitleCheckBeta = false
	if got := presence(); got.Title == "" {
		t.Fatal("disabling independent title check did not restore old behavior")
	}
}
func TestSongQuestionAnswers(t *testing.T) {
	isolateTitle(t)
	song := titleTestSong()
	tabs[song.Tab] = song
	options.NoWarnings = true
	options.ConfirmedOnly = true
	options.Beta = true
	options.TitleCheckBeta = true
	options.SongQuestionBeta = true
	titleCache[titleKey(song)] = entry{Info: "Нет совпадения", Until: time.Now().Add(time.Hour)}
	oldApproved := len(approved)
	if got := presence(); got.Title != "" || ask.ID == "" || ask.Mode != "song" {
		t.Fatalf("no question: %+v %+v", got, ask)
	}
	id := ask.ID
	if msg := answer(id, true, song.Title, "Corrected Artist"); msg != "" {
		t.Fatal(msg)
	}
	got := presence()
	if got.Title != song.Title || got.Artist != "Corrected Artist" || betaHidden(song) || ask.ID != "" {
		t.Fatalf("yes did not pass through: %+v", got)
	}
	if len(approved) != oldApproved {
		t.Fatal("temporary approval was saved in fuzzy memory")
	}
	if activity(got) == nil {
		t.Fatal("no Discord activity")
	}
	// An approved song must not override later, authoritative nonmusic evidence.
	song.Category = "nonmusic"
	tabs[song.Tab] = song
	if got := presence(); got.Title != "" || !betaHidden(song) || ask.ID != "" {
		t.Fatal("explicit video passed or asked")
	}
	// A stopped record must require a new decision next time.
	delete(tabs, song.Tab)
	presence()
	song.Category = ""
	tabs[song.Tab] = song
	if got := presence(); got.Title != "" || ask.ID == "" || ask.ID == id {
		t.Fatal("confirmation persisted after playback ended")
	}
	id = ask.ID
	if msg := answer(id, false, "", ""); msg != "" {
		t.Fatal(msg)
	}
	if got := presence(); got.Title != "" || !betaHidden(song) || ask.ID != "" {
		t.Fatal("no did not hide")
	}
	// Confirm stale question IDs do not authorize a different track.
	delete(tabs, song.Tab)
	presence()
	song.Title = "Different Track"
	song.MediaID = "zBcDeFgHiJk"
	tabs[song.Tab] = song
	titleCache[titleKey(song)] = entry{Info: "Нет совпадения", Until: time.Now().Add(time.Hour)}
	presence()
	if msg := answer(id, true, "Different Track", ""); msg == "" {
		t.Fatal("stale answer accepted")
	}
}
func TestSongQuestionIndependent(t *testing.T) {
	isolateTitle(t)
	song := titleTestSong()
	tabs[song.Tab] = song
	options.NoWarnings = true
	options.SongQuestionBeta = true
	if got := presence(); got.Title != "" || ask.Mode != "song" {
		t.Fatal("song question requires old beta unnecessarily")
	}
	if msg := answer(ask.ID, true, song.Title, song.Artist); msg != "" {
		t.Fatal(msg)
	}
	if got := presence(); got.Title != song.Title {
		t.Fatal("approval failed")
	}
	song.Category = "shorts"
	tabs[song.Tab] = song
	if got := presence(); got.Title != "" || ask.ID != "" {
		t.Fatal("shorts bypassed")
	}
}

func TestTitleAndSongPreferences(t *testing.T) {
	isolateTitle(t)
	old := settingsFile
	t.Cleanup(func() { settingsFile = old })
	settingsFile = filepath.Join(t.TempDir(), "Preferences.json")
	if err := os.WriteFile(settingsFile, []byte(`{"Mode":"browser","NoWarnings":true,"BackgroundPrefsV1":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	loadPrefs()
	if options.TitleCheckBeta || options.SongQuestionBeta {
		t.Fatal("not opt-in")
	}
	if msg := settings("titleCheckBeta"); msg != "" {
		t.Fatal(msg)
	}
	loadPrefs()
	if !options.TitleCheckBeta || options.SongQuestionBeta || options.VideoFilterBeta {
		t.Fatal("title preference not independent")
	}
	if msg := settings("songQuestionBeta"); msg != "" {
		t.Fatal(msg)
	}
	loadPrefs()
	if !options.TitleCheckBeta || !options.SongQuestionBeta {
		t.Fatal("preferences not saved")
	}
	if msg := settings("titleCheckBeta"); msg != "" {
		t.Fatal(msg)
	}
	loadPrefs()
	if options.TitleCheckBeta || !options.SongQuestionBeta {
		t.Fatal("disabling title disabled question")
	}
}
