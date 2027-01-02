package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestCatalogAndQuestion(t *testing.T) {
	oldFocus := options.ActiveOnly
	options.ActiveOnly = true // Exercise the optional foreground-only filter.
	defer func() { options.ActiveOnly = oldFocus }()
	defer func() {
		tabs = map[string]Track{}
		pc = Track{}
		options.Catalog = false
		cache = map[string]entry{}
		detected()
	}()
	pc = Track{}
	v := Track{Title: "Группа — Север (Official Video)", Source: "Браузер", Player: "www.youtube.com", Kind: "video", Active: true, Tab: "3", MediaID: "abcdefghijk", Duration: 191, Position: 60, seen: time.Now()}
	tabs = map[string]Track{"3": v}
	if current().Title != "" || ask.ID == "" {
		t.Fatal("video published or no prompt")
	}
	id := ask.ID
	current()
	if id != ask.ID {
		t.Fatal("repeated question")
	}
	if answer(id, false, "", "") != "" || current().Title != "" || ask.ID != "" {
		t.Fatal("skip")
	}
	delete(tabs, "3")
	current()
	tabs["3"] = v
	current()
	if id == ask.ID || answer(id, true, "stale", "") == "" {
		t.Fatal("stale")
	}
	if answer(ask.ID, true, "Север", "Группа") != "" || current().Title != "Север" {
		t.Fatal("confirm")
	}
	v.Active = false
	tabs["3"] = v
	if current().Title != "" {
		t.Fatal("background")
	}
	v.Active = true
	v.MediaID = "zbcdefghijk"
	tabs["3"] = v
	options.Catalog = true
	song := result{ID: 76, Duration: 192, Title: "Север"}
	song.Artist.Name = "Группа"
	song.Album.Cover = "https://cdn-images.dzcdn.net/images/cover/12345678901234567890123456789012/250x250.jpg"
	if !match(v, song) {
		t.Fatal("matching")
	}
	cache[key(v)] = entry{song, "ok", time.Now().Add(time.Hour)}
	got := current()
	if artwork(got) != song.Album.Cover || ask.ID != "" {
		t.Fatal("cover")
	}
	if _, url := destination(got); !strings.HasSuffix(url, "zbcdefghijk") {
		t.Fatal("link")
	}
	body := activity(got).(map[string]any)
	if body["buttons"] == nil || body["assets"] == nil || body["timestamps"] == nil {
		t.Fatal("rich presence")
	}
	v.Duration = 800
	if match(v, song) {
		t.Fatal("duration")
	}
	v.Title = "Разбор клипа Группа — Север"
	v.Duration = 191
	if match(v, song) {
		t.Fatal("false match")
	}
	cache[key(v)] = entry{Info: "Нет совпадения", Until: time.Now().Add(time.Hour)}
	tabs["3"] = v
	if current().Title != "" || ask.ID == "" {
		t.Fatal("miss did not prompt")
	}
	options.Muted[identity(v)] = true
	if current().Title != "" || ask.ID != "" {
		t.Fatal("mute")
	}
	delete(options.Muted, identity(v))
}
func TestLiveMetadata(t *testing.T) {
	if os.Getenv("PULSE_TEST_CATALOG") == "" {
		t.Skip()
	}
	v := lookup(Track{Title: "Für Elise", Artist: "Ludwig van Beethoven", Duration: 173})
	t.Log(v.Info, v.Song.Title, v.Song.Album.Cover)
	if v.Song.ID == 0 || !coverFormat.MatchString(v.Song.Album.Cover) {
		t.Fail()
	}
}
