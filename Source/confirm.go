package main

import (
	"fmt"
	"strings"
	"time"
)

type choice struct {
	Yes           bool
	Title, Artist string
}
type question struct{ ID, Title, Artist, Source, Reason string }

var decisions = map[string]choice{}
var ask question
var alertQuestion = func() {}
var sequence uint64
var previousKey string
var askKey string

func playback(t Track) string {
	return t.Source + "\n" + t.Player + "\n" + t.Tab + "\n" + t.MediaID + "\n" + t.Title + "\n" + t.Artist
}
func manually(t Track, c choice) (Track, string) {
	if !c.Yes {
		return Track{}, "Пропущено по твоему выбору"
	}
	t.Title = c.Title
	t.Artist = c.Artist
	return t, "Подтверждено вручную"
}
func uncertain(t Track, info string) (Track, string) {
	if !paused && askKey == "" {
		k := playback(t)
		askKey = k
		questionTrack = t
		if previousKey != k || ask.ID == "" {
			sequence++
			ask = question{fmt.Sprint(sequence), t.Title, t.Artist, identity(t), info}
			if previousKey != k {
				alertQuestion()
			}
		}
	}
	return Track{}, "Жду подтверждения"
}
func answer(id string, yes bool, title, artist string) string {
	mu.Lock()
	defer mu.Unlock()
	return answerLocked(id, yes, title, artist)
}
func answerLocked(id string, yes bool, title, artist string) string {
	detected()
	if askKey == "" || ask.ID != id {
		return "Источник изменился. Проверь текущий трек."
	}
	title = clean(title)
	artist = clean(artist)
	if yes && strings.TrimSpace(title) == "" {
		return "Введи название трека"
	}
	if options.Beta && yes && questionTrack.Title != "" && questionTrack.Kind != "window" && title == questionTrack.Title && artist == questionTrack.Artist {
		v := questionTrack
		v.Sessions = nil
		v.LocalArt = ""
		approved = append(approved, v)
		if len(approved) > 128 {
			approved = approved[1:]
		}
	}
	decisions[askKey] = choice{yes, title, artist}
	ask = question{}
	askKey = ""
	previousKey = ""
	return ""
}
func expireChoices() {
	live := map[string]bool{}
	for _, t := range tabs {
		live[playback(t)] = true
	}
	if time.Since(pc.seen) < 10*time.Second {
		live[playback(pc)] = true
		for _, s := range pc.Sessions {
			if s.State == "Playing" {
				live[playback(Track{Source: "Windows", Title: clean(s.Title), Artist: clean(s.Artist), Player: s.Player})] = true
			}
		}
	}
	if t := mixerTrack(); t.Player != "" {
		live[playback(t)] = true
	}
	for k := range decisions {
		if !live[k] {
			delete(decisions, k)
		}
	}
}
