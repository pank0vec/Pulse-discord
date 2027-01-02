package main

import (
	"fmt"
	"strings"
	"time"
)

type choice struct {
	Yes           bool
	Title, Artist string
	SongApproval  bool
}
type question struct{ ID, Title, Artist, Source, Reason, Mode string }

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
	if options.NoWarnings {
		if options.ConfirmedOnly {
			return Track{}, "Неподтверждённая запись скрыта"
		}
		if t.Title != "" && t.Kind != "window" && !t.Caption && !strings.HasPrefix(t.Source, "Заголовок") {
			return t, "Без подтверждения · " + info
		}
		return Track{}, "Нет медиаданных. Для ручного подтверждения выключи «Музыка без вопросов»"
	}
	queueQuestion(t, info, "")
	return Track{}, "Жду подтверждения"
}
func queueQuestion(t Track, info, mode string) {
	if !paused && askKey == "" {
		k := playback(t)
		askKey = k
		questionTrack = t
		if previousKey != k || ask.ID == "" || ask.Mode != mode {
			sequence++
			ask = question{ID: fmt.Sprint(sequence), Title: t.Title, Artist: t.Artist, Source: identity(t), Reason: info, Mode: mode}
			if previousKey != k {
				alertQuestion()
			}
		}
	}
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
	if ask.Mode != "song" && options.Beta && yes && questionTrack.Title != "" && questionTrack.Kind != "window" && title == questionTrack.Title && artist == questionTrack.Artist {
		v := questionTrack
		v.Sessions = nil
		v.LocalArt = ""
		approved = append(approved, v)
		if len(approved) > 128 {
			approved = approved[1:]
		}
	}
	decisions[askKey] = choice{Yes: yes, Title: title, Artist: artist, SongApproval: yes && ask.Mode == "song"}
	if yes && options.MelodyBeta {
		if e, ok := melodyEvidence(questionTrack); ok {
			rememberMelodyLocked(title, artist, e.Analysis)
		}
	}
	if ask.Mode == "song" && !yes {
		forgetHeld()
	}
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
	if options.Mode == "windows" && systemOn && time.Since(pc.seen) < 10*time.Second {
		if t := windowsCard(); t.Title != "" {
			live[playback(t)] = true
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
