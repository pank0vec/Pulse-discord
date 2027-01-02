package main

import (
	"math"
	"regexp"
	"strings"
)

// Match whole words including Cyrillic. A dash, length or VIDEO element alone
// cannot establish whether a recording is a song.
func words(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(^|[^\pL\pN])(?:` + pattern + `)([^\pL\pN]|$)`)
}

var spokenVideo = words(`разбор (клипа|песни|трека|альбома)|реакция на|обзор (игры|фильма|клипа|альбома)|как (сделать|настроить|играть|установить)|прохождение игры|летсплей|видеоурок|интервью с|выпуск новостей|официальный трейлер|reaction to|reacts? to|music video reaction|lyrics explained|lyrics breakdown|song analysis|реакция на клип|album review|official trailer|gameplay walkthrough|let['’]?s play|how to (install|make|play|fix)|interview with|behind the scenes`)
var videoFormat = words(`подкаст|интервью|трейлер|влог|прохождение|обзор|туториал|подкасты|новости|podcast|interview|trailer|tutorial|vlog|gameplay|walkthrough|reaction|review|unboxing|shorts`)
var songFormat = words(`official (music video|audio|lyric video|visualizer)|music video|lyrics?|lyric video|официальный (клип|трек)|официальное аудио|премьера (клипа|трека|песни)|текст песни`)
var topicChannel = regexp.MustCompile(`(?i)\s+-\s+topic$`)
var vevoChannel = regexp.MustCompile(`(?i)[\pL\pN]vevo$`)

func videoReason(t Track) string {
	domain := platform(t).Domain
	if t.Kind != "video" && domain != "youtube.com" && domain != "music.youtube.com" && !(t.Source == "Windows" && domain == "" && t.Kind != "music") {
		return ""
	}
	title := strings.Join(strings.Fields(t.Title), " ")
	if spokenVideo.MatchString(title) {
		return "Видео · разговорный или обучающий формат"
	}
	if domain == "youtube.com" && t.Source == "Браузер" && videoID.MatchString(t.MediaID) && t.Category == "video" && !songFormat.MatchString(title) && !topicChannel.MatchString(t.Artist) {
		return "Видео · категория YouTube"
	}
	if videoFormat.MatchString(title) && !topicChannel.MatchString(t.Artist) && !songFormat.MatchString(title) && len(strings.Fields(title)) > 1 {
		return "Видео · формат в названии"
	}
	return ""
}

// Always keep the original metadata for decision keys, transport and lookup.
func musicVideo(t Track) (Track, string) {
	domain := platform(t).Domain
	yt := domain == "youtube.com" || domain == "music.youtube.com"
	if !yt && (t.Source != "Windows" || t.Kind == "music") {
		return t, ""
	}
	if t.Duration > 0 && (t.Duration < 25 || t.Duration > 1200) {
		return t, ""
	}
	parts := t
	if domain == "music.youtube.com" || topicChannel.MatchString(t.Artist) {
		parts.Kind = "audio"
	}
	title, artist := trackParts(parts)
	if norm(title) == "" || norm(artist) == "" {
		return t, ""
	}
	split := title != strip(t.Title)
	why := ""
	switch {
	case topicChannel.MatchString(t.Artist):
		why = "Канал исполнителя"
	case domain == "music.youtube.com" && t.Artist != "":
		why = "YouTube Music"
	case songFormat.MatchString(t.Title) && (split || t.Artist != ""):
		why = "Музыкальный клип или аудио"
	case split && vevoChannel.MatchString(t.Artist):
		why = "Клип VEVO"
	case split && t.Source == "Браузер" && domain == "youtube.com" && t.Category == "music" && videoID.MatchString(t.MediaID) && t.Artist != "":
		why = "Категория YouTube и исполнитель"
	default:
		return t, ""
	}
	t.Title, t.Artist = title, artist
	return t, why
}

// On ordinary YouTube pages Artist may be an uploader. Search for the
// title alone, but still prefer an exact artist match in the response.
func titleSearch(t Track) bool {
	title, artist := trackParts(t)
	if artist == "" {
		return true
	}
	return title == strip(t.Title) && t.Kind == "video" && !topicChannel.MatchString(t.Artist) && !vevoChannel.MatchString(t.Artist) && (platform(t).Domain == "youtube.com" || t.Source == "Windows" && platform(t).Domain == "")
}

func selectRecording(t Track, rows []result) result {
	var best result
	ambiguous := false
	for _, r := range rows {
		if !foundResult(r) || norm(r.Artist.Name) == "" {
			continue
		}
		if r.ID > 0 && match(t, r) || r.Provider != "" && exactExternal(t, r.Title, r.Artist.Name, r.Duration) {
			return r
		}
		if !titleSearch(t) || norm(t.Title) != norm(r.Title) || len([]rune(norm(t.Title))) < 4 || t.Duration < 25 || t.Duration > 1200 || r.Duration <= 0 || math.Abs(t.Duration-r.Duration) > 3 {
			continue
		}
		if foundResult(best) && norm(best.Artist.Name) != norm(r.Artist.Name) {
			ambiguous = true
		}
		if !foundResult(best) || math.Abs(t.Duration-r.Duration) < math.Abs(t.Duration-best.Duration) {
			best = r
		}
	}
	if ambiguous {
		return result{}
	}
	return best
}
