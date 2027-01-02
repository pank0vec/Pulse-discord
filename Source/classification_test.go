package main

import (
	"strings"
	"testing"
	"time"
)

func TestMediaClassification(t *testing.T) {
	for _, c := range []struct{ name, player, title, artist, category, want string }{
		{"audio", "www.youtube.com", "Группа — Север (Official Audio)", "Канал", "", "Север"},
		{"topic", "www.youtube.com", "Ночной город", "Группа - Topic", "", "Ночной город"},
		{"music", "music.youtube.com", "Город - Remix", "Группа", "", "Город - Remix"},
		{"category", "www.youtube.com", "Группа — Лето", "Label", "music", "Лето"},
		{"vevo", "www.youtube.com", "Band - North", "BandVEVO", "", "North"},
		{"windows", "Brave", "Группа — Север (Премьера клипа)", "Канал", "", "Север"},
		{"reaction", "www.youtube.com", "Реакция на Группа — Север (Official Music Video)", "Канал", "music", ""},
		{"spoken", "Brave", "Как установить плеер", "Автор", "", ""},
		{"podcast", "music.youtube.com", "Подкаст выпуск 12", "Канал", "", ""},
		{"review", "www.youtube.com", "Разбор клипа Группа — Север", "Канал", "music", ""},
		{"sports", "www.youtube.com", "Матч — Финал", "Канал", "video", ""},
		{"ambiguous", "www.youtube.com", "Группа — Север", "Канал", "", "?"},
		{"untrusted", "example.org", "Группа — Север", "Канал", "music", "?"},
		{"single", "www.youtube.com", "Video Games", "Канал", "", "?"},
		{"shortword", "www.youtube.com", "Новостино", "Канал", "", "?"},
	} {
		t.Run(c.name, func(t *testing.T) {
			isolateUpgrade(t)
			options.NoWarnings = true
			v := Track{Active: true, Playing: true, Kind: "video", Source: "Браузер", Player: c.player, Title: c.title, Artist: c.artist, Duration: 193, Category: c.category, MediaID: "abcdefghijk"}
			if c.player == "Brave" {
				v.Source = "Windows"
			}
			got, why := choose(v)
			if c.want == "?" {
				if got.Title != c.title {
					t.Fatal(why)
				}
				options.ConfirmedOnly = true
				if g, _ := choose(v); g.Title != "" {
					t.Fatal(g)
				}
			} else if got.Title != c.want || (c.want != "" && strings.Contains(got.Artist, "Topic")) {
				t.Fatal(got, why)
			}
			if askKey != "" {
				t.Fatal("unexpected question")
			}
		})
	}
}
func TestVideoAfterSong(t *testing.T) {
	isolateUpgrade(t)
	options.NoWarnings = true
	v := Track{Active: true, Playing: true, Kind: "video", Source: "Браузер", Player: "www.youtube.com", Title: "Band - North (Official Audio)", Artist: "Channel", Tab: "1-0", Duration: 180, seen: time.Now()}
	tabs[v.Tab] = v
	if presence().Title != "North" {
		t.Fatal("song not published")
	}
	v.Title = "Band - North (Official Audio) Reaction to music video"
	tabs[v.Tab] = v
	options.Catalog = true
	cache[key(v)] = entry{Song: result{ID: 123, Title: "North"}, Until: time.Now().Add(time.Hour)}
	if presence().Title != "" || inFlight {
		t.Fatal("stale or cached result")
	}
	if tr, local, _ := visibleTrack(Track{}); !local || tr.Title != v.Title {
		t.Fatal("local preview missing")
	}
	options.NoWarnings = false
	if presence().Title != "" || ask.ID == "" {
		t.Fatal("missing manual choice")
	}
	decisions[playback(v)] = choice{Yes: true, Title: "Custom", Artist: "Artist"}
	if presence().Title != "Custom" {
		t.Fatal("manual decision lost")
	}
	options.Muted[identity(v)] = true
	if presence().Title != "" {
		t.Fatal("mute ignored")
	}
}
func TestTitleSearch(t *testing.T) {
	v := Track{Title: "Летний вечер (Official Audio)", Artist: "Чужой канал", Player: "www.youtube.com", Kind: "video", Duration: 180}
	if query(v) != "Летний вечер" {
		t.Fatal(query(v))
	}
	first := result{ID: 1, Title: "Летний вечер", Duration: 183}
	first.Artist.Name = "Группа"
	other := first
	other.Artist.Name = "Вторая группа"
	if selectRecording(v, []result{first}).ID != 1 {
		t.Fatal("missing title match")
	}
	if foundResult(selectRecording(v, []result{first, other})) {
		t.Fatal("ambiguous artist")
	}
	v.Artist = other.Artist.Name
	if selectRecording(v, []result{first, other}).Artist.Name != v.Artist {
		t.Fatal("exact artist not preferred")
	}
	v.Artist = ""
	for _, d := range []float64{0, 179, 900} {
		v.Duration = d
		if foundResult(selectRecording(v, []result{first})) {
			t.Fatal(d)
		}
	}
	v.Duration = 180
	v.Title = "Летний вечер Remix"
	if foundResult(selectRecording(v, []result{first})) {
		t.Fatal("version mismatch")
	}
}
func TestVerifyClipEvenWithCover(t *testing.T) {
	isolateUpgrade(t)
	options.ConfirmedOnly = true
	options.NoWarnings = true
	options.ExtendedRecognition = true
	inFlight = true
	v := Track{Source: "Браузер", Player: "www.youtube.com", Title: "Band - North (Official Audio)", Active: true, Kind: "video", Art: "https://i.ytimg.com/vi/abcdefghijk/hqdefault.jpg", Duration: 191}
	if got, _ := choose(v); got.Title != "" {
		t.Fatal("art is not confirmation")
	}
	cache["extended/false/"+key(v)] = entry{Song: result{Title: "North", Provider: "MusicBrainz"}, Until: time.Now().Add(time.Hour)}
	if got, _ := choose(v); got.Title != "North" || got.Duration != v.Duration {
		t.Fatal(got)
	}
}
