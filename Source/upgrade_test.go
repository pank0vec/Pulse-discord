package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func isolateUpgrade(t *testing.T) {
	old, oldPair := options, pairCode
	oldBrowser, oldSystem, oldPaused := browserOn, systemOn, paused
	oldInFlight, oldCache := inFlight, cache
	oldAsk, oldKey, oldPrevious := ask, askKey, previousKey
	oldDecisions := decisions
	oldPC, oldTabs := pc, tabs
	oldBackground := browserBackground
	oldHeld, oldRaw, oldID := held, rawDisplay, displayID
	oldSounds, oldSoundSeen := sounds, soundSeen
	options = prefs{Mode: "browser", ActiveOnly: true, Muted: map[string]bool{}}
	browserOn = true
	systemOn = true
	paused = false
	pc = Track{}
	tabs = map[string]Track{}
	browserBackground = map[string]time.Time{}
	forgetHeld()
	sounds = nil
	soundSeen = time.Time{}
	ask = question{}
	askKey = ""
	previousKey = ""
	decisions = map[string]choice{}
	inFlight = false
	cache = map[string]entry{}
	t.Cleanup(func() {
		options, pairCode = old, oldPair
		browserOn, systemOn, paused = oldBrowser, oldSystem, oldPaused
		pc, tabs = oldPC, oldTabs
		browserBackground = oldBackground
		held, rawDisplay, displayID = oldHeld, oldRaw, oldID
		sounds, soundSeen = oldSounds, oldSoundSeen
		ask, askKey, previousKey = oldAsk, oldKey, oldPrevious
		decisions = oldDecisions
		inFlight, cache = oldInFlight, oldCache
	})
}
func TestNoQuestionsPlaybackRegression(t *testing.T) {
	isolateUpgrade(t)
	song := Track{Title: "Luminous Forest", Artist: "Sample Artist", Source: "Браузер", Player: "www.youtube.com", Kind: "video", Tab: "23-0", Active: true, Playing: true, Duration: 193, Position: 84, seen: time.Now()}
	tabs[song.Tab] = song
	options.NoWarnings = true
	got := presence()
	if got.Title != song.Title || got.Artist != song.Artist || got.Duration != song.Duration || got.Idle || ask.ID != "" {
		t.Fatalf("no-questions hid or changed track: %#v", got)
	}
	if activity(got).(map[string]any)["timestamps"] == nil {
		t.Fatal("progress lost")
	}
	options.Catalog = true
	inFlight = true // Simulate an existing in-flight search; no network.
	if got := presence(); got.Title != song.Title {
		t.Fatal("pending recognition hid playing music")
	}
	options.Catalog = false
	options.NoWarnings = false
	if got := presence(); got.Title != "" || ask.ID == "" {
		t.Fatal("warning mode did not prompt")
	}
	options.NoWarnings = true
	if got := presence(); got.Title != song.Title || ask.ID != "" {
		t.Fatal("question was not removed")
	}
	options.ConfirmedOnly = true
	if got := presence(); got.Title != "" {
		t.Fatal("explicit strict filter did not suppress unverified content")
	}
	options.ConfirmedOnly = false
	for _, kind := range []string{"ad", "podcast", "window"} {
		v := song
		v.Kind = kind
		if got, _ := choose(v); got.Title != "" {
			t.Fatalf("unsafe auto publish %s", kind)
		}
	}
	options.Muted[identity(song)] = true
	if got, _ := choose(song); got.Title != "" {
		t.Fatal("muted source bypassed")
	}
}
func TestPairingAndPermissionsUpgrade(t *testing.T) {
	isolateUpgrade(t)
	pairCode = strings.Repeat("b", 32)
	req := func(o, key, body string) int {
		r := httptest.NewRequest("POST", "http://127.0.0.1:39764/pulse", strings.NewReader(body))
		r.Header.Set("Origin", o)
		r.Header.Set("X-Pulse", "1")
		r.Header.Set("X-Pulse-Key", key)
		w := httptest.NewRecorder()
		handle(w, r)
		return w.Code
	}
	if req(origin, "", `{"action":"ping"}`) != 403 || req("https://example.com", pairCode, `{"action":"ping"}`) != 403 {
		t.Fatal("unauthorized request accepted")
	}
	if req(origin, pairCode, `{"action":"ping"}`) != 200 {
		t.Fatal("valid paired request denied")
	}
	if req(origin, pairCode, `{"tab":"8-1","title":"frame"}`) != 403 {
		t.Fatal("frame allowed")
	}
	options.Mode = "windows"
	if req(origin, pairCode, `{"tab":"8-0","title":"forbidden"}`) != 403 {
		t.Fatal("browser mode bypass")
	}
	options.Mode = "browser"
	if req(origin, pairCode, `{"tab":"8-0","active":true,"playing":true,"title":"Track","artist":"Artist","kind":"audio","player":"open.spotify.com"}`) != 200 || current().Title != "Track" {
		t.Fatal("paired track lost")
	}
	if req(origin, pairCode, `{"tab":"8-0","ended":true}`) != 200 || presence().Title != "" {
		t.Fatal("ended track frozen")
	}
}
func TestRecognitionSequence(t *testing.T) {
	song := Track{Title: "Luminous Forest", Artist: "Sample Artist", Duration: 193}
	var order []string
	first := func(Track, bool) entry { order = append(order, "original"); return entry{} }
	y := func(*http.Client, Track) (result, error) { order = append(order, "youtube"); return result{}, nil }
	w := func(*http.Client, Track) (result, error) {
		order = append(order, "internet")
		r := result{Title: song.Title, Provider: "MusicBrainz"}
		r.Artist.Name = song.Artist
		return r, nil
	}
	if r := cascade(song, true, true, false, first, y, w); r.Song.Provider != "MusicBrainz" || strings.Join(order, ",") != "original,youtube,internet" {
		t.Fatal(order, r)
	}
	order = nil
	hit := func(*http.Client, Track) (result, error) {
		order = append(order, "youtube")
		return result{Title: song.Title, Provider: "YouTube"}, nil
	}
	if r := cascade(song, true, true, false, first, hit, w); r.Song.Provider != "YouTube" || strings.Join(order, ",") != "original,youtube" {
		t.Fatal(order, r)
	}
	order = nil
	if r := cascade(song, true, false, false, first, y, w); foundResult(r.Song) || strings.Join(order, ",") != "original" {
		t.Fatal("external consent ignored", order)
	}
}
func TestYouTubeMetadataMatching(t *testing.T) {
	song := Track{Title: "Luminous Forest", Artist: "Sample Artist", Duration: 193}
	body := []byte(`<script>var ytInitialData = {"contents":[{"videoRenderer":{"videoId":"abcdefghijk","title":{"runs":[{"text":"Sample Artist - Luminous Forest (Official Audio)"}]},"ownerText":{"simpleText":"Sample Artist"},"lengthText":{"simpleText":"3:13"}}}]};</script>`)
	hit, e := parseYouTube(body, song)
	if e != nil || hit.Provider != "YouTube" || hit.Title != "Luminous Forest" || hit.Artist.Name != "Sample Artist" {
		t.Fatalf("bad matching: %#v %v", hit, e)
	}
	song.Duration = 800
	if hit, _ := parseYouTube(body, song); foundResult(hit) {
		t.Fatal("wrong duration matched")
	}
}
func TestIdleCardsAndPermanentIgnore(t *testing.T) {
	isolateUpgrade(t)
	options.Cards = []IdleCard{{"1", "Example activity", "Second line", 0}}
	options.ActiveCard = "1"
	if got := presence(); !got.Card || got.Title != "Example activity" {
		t.Fatal("idle card missing")
	}
	song := Track{Title: "Track", Artist: "Artist", Source: "Браузер", Player: "open.spotify.com", Tab: "3-0", Active: true, Kind: "audio", seen: time.Now(), Duration: 180, Position: 45}
	tabs[song.Tab] = song
	if got := presence(); got.Card || got.Title != "Track" {
		t.Fatal("card blocked music")
	}
	delete(tabs, song.Tab)
	if got := presence(); !got.Idle || got.Title != "Track" {
		t.Fatal("pause replaced despite setting")
	}
	options.ReplacePaused = true
	if got := presence(); !got.Card {
		t.Fatal("pause replacement missing")
	}
	tabs[song.Tab] = song
	presence()
	if e := ignoreTrack(displayID, -1); e != "" || len(options.Skips) != 1 || options.Skips[0].Until != -1 {
		t.Fatal("permanent ignore", e)
	}
	if !ignoreMatch(song) {
		t.Fatal("permanent ignore not active")
	}
}
func TestUpdateManifestIntegrity(t *testing.T) {
	hashes := map[string]string{}
	for _, f := range runtimeFiles {
		hashes[f] = strings.Repeat("a", 64)
	}
	m := updateManifest{"5.15.2", hashes}
	if !validUpdate(m) || newer("5.3.0", releaseVersion) || newer("5.4", releaseVersion) {
		t.Fatal("version validation")
	}
	delete(hashes, "Pulse.exe")
	hashes["../../unsafe.exe"] = strings.Repeat("a", 64)
	if validUpdate(m) {
		t.Fatal("unapproved update path")
	}
}

func TestWindowsCardPriorityAndLocalPreview(t *testing.T) {
	isolateUpgrade(t)
	options.Mode = "windows"
	options.NoWarnings = false
	card := Track{Current: true, Title: "Current track", Artist: "Artist", Player: "BraveSoftware.Brave", Source: "Windows", Kind: "video", Position: 30, Duration: 190, MonitorOK: true, Sessions: []Session{
		{Current: true, Player: "BraveSoftware.Brave", State: "Playing", Title: "Current track", Artist: "Artist", Kind: "video", Position: 30, Duration: 190},
		{Player: "Other.exe", State: "Playing", Title: "Other track", Artist: "Other", Kind: "music"},
	}}
	ingestWindowsFrame(card)
	if len(candidates()) == 0 || candidates()[0].Title != "Current track" {
		t.Fatal("current Windows card not prioritized")
	}
	// The real current song remains visible locally even when it needs confirmation.
	snap := snapshot()
	if !snap["win"].(bool) || !snap["localOnly"].(bool) || snap["track"].(Track).Title != "Current track" {
		t.Fatal("local Windows card lost", snap["track"])
	}
	if got := presence(); got.Title == "Current track" {
		t.Fatal("confirmation bypass")
	}
	options.NoWarnings = true
	if got := presence(); got.Title != "Current track" || got.Position != 30 {
		t.Fatal("Windows mode did not show current track")
	}
	// Transient Unknown is accepted only with the current OS card and matching audio.
	card.Title = ""
	card.Sessions = card.Sessions[:1]
	card.Sessions[0].State = "Unknown"
	ingestWindowsFrame(card)
	sounds = []Session{{Player: "brave.exe", State: "Sound"}}
	soundSeen = time.Now()
	if got := presence(); got.Title != "Current track" || got.Idle {
		t.Fatal("current Brave card was lost")
	}
	card.Sessions[0].State = "Paused"
	ingestWindowsFrame(card)
	if got := presence(); got.Title != "Current track" || !got.Idle {
		t.Fatal("paused card was promoted to playing")
	}
	ingestWindowsFrame(Track{MonitorError: "GSMTC недоступен"})
	snap = snapshot()
	if snap["win"].(bool) || snap["winInfo"] != "GSMTC недоступен" {
		t.Fatal("monitor issue was hidden")
	}
}
