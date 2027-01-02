package main

import (
	"math"
	"strings"
	"time"
)

// Optional strict classifier. It never uses the presence of a video element,
// a hyphen or a duration by itself as proof that content is a song.
const videoFilterPrefix = "Фильтр видео · БЕТА: "
const (
	filterNormal  = iota // ordinary audio / native music: retain legacy behavior
	filterMusic          // positive local evidence that a video is musical
	filterVideo          // explicit non-music evidence: never publish or ask
	filterUnknown        // video-capable source with insufficient music evidence
)

var betaVideoWords = words(`реакция на|разбор (песни|клипа|трека|альбома)|обзор (игры|фильма|сериала|техники|клипа|альбома)|как (сделать|настроить|играть|установить|пройти|решить|исправить)|полный фильм|полная серия|серия [0-9]+|сезон [0-9]+|урок [0-9]+|выпуск [0-9]+|прямой эфир новостей|новости сегодня|распаковка|матч (дня|финал)|игровой стрим|reaction to|reacts? to|full (movie|episode)|season [0-9]+|episode [0-9]+|news today|breaking news|movie review|music video review|music video reaction|official audio review|lyrics explained|reacting to|review of|how to|tutorial|gameplay walkthrough|let['’]?s play|documentary|behind the scenes|video essay|podcast episode|unboxing|highlights`)
var betaMusicWords = words(`official (music video|audio|lyric video|visualizer)|music video|lyric video|официальный (клип|трек)|официальное аудио|музыкальный клип|премьера (клипа|трека|песни)|текст песни|visualizer`)
var videoFile = words(`mp4|mkv|avi|mov|webm|m4v|wmv`)

func videoFilterReason(s string) bool {
	return strings.HasPrefix(s, videoFilterPrefix) || strings.HasPrefix(s, titleFilterPrefix) || strings.HasPrefix(s, songQuestionPrefix) || strings.HasPrefix(s, melodyPrefix)
}
func ytCategory(t Track) bool {
	return t.Source == "Браузер" && platform(t).Domain == "youtube.com" && videoID.MatchString(t.MediaID)
}
func videoRisk(t Track) bool {
	domain := platform(t).Domain
	if t.Kind == "video" || t.Kind == "image" || t.Kind == "window" || (domain == "youtube.com" || domain == "music.youtube.com") {
		return true
	}
	// Windows media sessions from general-purpose browsers may misleadingly say
	// "music"; require other evidence rather than treating that label as proof.
	if t.Source == "Windows" && browserApp.MatchString(t.Player) && domain == "" {
		return true
	}
	if t.Source == "Браузер" {
		return t.Kind != "music" && t.Kind != "audio" && domain == ""
	}
	if t.Source == "Windows" {
		return t.Kind != "music" && t.Kind != "audio" && domain == ""
	}
	return false
}

func betaClassify(t Track) (int, Track, string) {
	if t.Kind == "ad" || t.Kind == "podcast" || t.Kind == "image" {
		return filterVideo, Track{}, "Реклама, подкаст или неподходящий тип"
	}
	if !videoRisk(t) {
		return filterNormal, t, ""
	}
	title := strings.Join(strings.Fields(t.Title), " ")
	domain := platform(t).Domain
	// Category/route must belong to the current YouTube ID, not a prior SPA page.
	if ytCategory(t) {
		switch t.Category {
		case "pending":
			return filterVideo, Track{}, "Ожидаю актуальные данные нового видео"
		case "shorts":
			return filterVideo, Track{}, "Shorts скрыт"
		case "video", "nonmusic":
			return filterVideo, Track{}, "Немузыкальная категория YouTube"
		}
	}
	if spokenVideo.MatchString(title) || betaVideoWords.MatchString(title) {
		return filterVideo, Track{}, "Распознан разговорный или видеоформат"
	}
	if t.Kind == "window" && strings.Contains(title, ".") && videoFile.MatchString(title) {
		return filterVideo, Track{}, "Видеофайл"
	}
	// A music category from the current ID is stronger than a single ambiguous
	// word in a title (e.g. a song named 'Chemical Reaction').
	musicCategory := ytCategory(t) && t.Category == "music"
	if !musicCategory && videoReason(t) != "" && !betaMusicWords.MatchString(title) {
		return filterVideo, Track{}, "Распознан немузыкальный формат"
	}
	if t.Title == "" {
		return filterUnknown, Track{}, "Не удалось подтвердить, что это музыка"
	}
	if domain == "music.youtube.com" || musicCategory || topicChannel.MatchString(t.Artist) && (domain == "youtube.com" || t.Source == "Windows" && browserApp.MatchString(t.Player)) || vevoChannel.MatchString(t.Artist) && (domain == "youtube.com" || t.Source == "Windows" && browserApp.MatchString(t.Player)) {
		display := t
		parts := t
		parts.Kind = "video"
		if normalized, why := musicVideo(parts); why != "" {
			display.Title, display.Artist = normalized.Title, normalized.Artist
		}
		return filterMusic, display, "Музыкальная категория или плеер"
	}
	// Clear music-video labels also require real title/artist metadata. For
	// ordinary Windows browser cards preserve the original source/kind.
	if betaMusicWords.MatchString(title) {
		parts := t
		parts.Kind = "video"
		n, a := trackParts(parts)
		if norm(n) != "" && norm(a) != "" {
			display := t
			display.Title, display.Artist = n, a
			return filterMusic, display, "Музыкальный клип или аудио"
		}
	}
	if domain != "" && domain != "youtube.com" && domain != "music.youtube.com" && t.Kind != "video" && t.Kind != "window" {
		return filterMusic, t, "Музыкальный плеер"
	}
	return filterUnknown, Track{}, "Запись не подтверждена как музыка"
}

// Reject catalogue title-only and fuzzy hits for uncertain videos. Require
// matching artist/title and comparable duration; no extra network access is
// requested unless the existing catalogue settings already explicitly allow it.
func betaVerified(t Track, r result) bool {
	if !foundResult(r) || t.Duration <= 0 || r.Duration <= 0 || math.Abs(t.Duration-r.Duration) > math.Min(10, math.Max(3, r.Duration*.04)) {
		return false
	}
	if r.ID > 0 && match(t, r) {
		return true
	}
	p := t
	p.Kind = "video"
	return exactExternal(p, r.Title, r.Artist.Name, r.Duration)
}
func currentRecognitionKey(t Track) string {
	k := key(t)
	if options.ExtendedRecognition {
		k = "extended/" + boolString(options.Catalog) + "/" + k
	}
	if options.Beta {
		k = "beta/" + k
	}
	return k
}
func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
func cachedVideoMusic(t Track) bool {
	if t.Kind == "window" || (!options.Catalog && !options.ExtendedRecognition) {
		return false
	}
	e, ok := cache[currentRecognitionKey(t)]
	return ok && time.Now().Before(e.Until) && betaVerified(t, e.Song)
}
func videoGuardActive() bool {
	return options.VideoFilterBeta || options.TitleCheckBeta || options.SongQuestionBeta || options.MelodyBeta
}

func guardClassify(t Track) (int, Track, string) {
	class, display, why := betaClassify(t)
	if options.MelodyBeta && class == filterVideo && melodyCategoryOnly(t) {
		return filterUnknown, Track{}, "Категория YouTube не подтверждает музыку"
	}
	if class == filterNormal && (options.TitleCheckBeta || options.SongQuestionBeta || options.MelodyBeta) && t.Artist == "" && t.Title != "" && platform(t).Domain == "" {
		return filterUnknown, Track{}, "Исполнитель неизвестен"
	}
	return class, display, why
}

func betaHidden(t Track) bool {
	if !videoGuardActive() {
		return false
	}
	class, _, _ := guardClassify(t)
	if class == filterVideo {
		return true
	}
	if c, ok := decisions[playback(t)]; ok && !c.Yes {
		return true
	}
	if class != filterUnknown {
		return false
	}
	if options.SongQuestionBeta && decisions[playback(t)].SongApproval {
		return false
	}
	if options.MelodyBeta {
		if e, ok := melodyEvidence(t); ok && (foundResult(e.Song) || e.Analysis.LikelyMusic && t.Kind != "window" && !melodyCategoryOnly(t) && !melodyWaiting(t)) {
			return false
		}
	}
	if options.TitleCheckBeta {
		if e, ok := cachedTitle(t); ok && foundResult(e.Song) {
			return false
		}
	}
	return !cachedVideoMusic(t)
}

func chooseBetaVideo(t Track) (Track, string, bool) {
	if !videoGuardActive() {
		return Track{}, "", false
	}
	class, display, why := guardClassify(t)
	switch class {
	case filterNormal:
		return Track{}, "", false
	case filterVideo:
		return Track{}, videoFilterPrefix + why, true
	case filterMusic:
		return display, "Музыка · " + why, true
	case filterUnknown:
		if c := decisions[playback(t)]; options.SongQuestionBeta && c.Yes && c.SongApproval {
			display, reason := manually(t, c)
			return display, reason, true
		}
		pending := false
		melodyPending, melodyInfo := false, ""
		if options.MelodyBeta {
			if e, ok := melodyEvidence(t); ok {
				if foundResult(e.Song) {
					display := resolvedRecording(t, e.Song)
					return display, "Музыка · совпал акустический отпечаток", true
				}
				if e.Analysis.LikelyMusic && t.Kind != "window" && !melodyCategoryOnly(t) && !melodyWaiting(t) && t.Title != "" {
					// Music-like evidence confirms content type only, not title/artist.
					return t, "Музыка · по звуковым признакам (БЕТА)", true
				}
				melodyInfo = "Звук не подтвердил песню"
				if e.Analysis.LikelyMusic {
					melodyInfo = "Звук похож на музыку, но тип видео неоднозначен"
				}
			}
			melodyPending = melodyWaiting(t)
		}
		titleInfo := ""
		if options.TitleCheckBeta {
			e := searchTitle(t)
			if foundResult(e.Song) {
				return resolvedRecording(t, e.Song), "Музыка · совпали название и длительность", true
			}
			pending = e.Info == lookupPending
			titleInfo = e.Info
		}
		if t.Kind != "window" && t.Title != "" && (options.Catalog || options.ExtendedRecognition) {
			e := search(t)
			if betaVerified(t, e.Song) {
				return resolvedRecording(t, e.Song), "Музыка · подтверждено каталогом", true
			}
			pending = pending || e.Info == lookupPending
		}
		if melodyPending {
			return Track{}, melodyPrefix + "Анализирую звук, запись пока скрыта", true
		}
		if pending {
			prefix := videoFilterPrefix
			if options.TitleCheckBeta {
				prefix = titleFilterPrefix
			}
			return Track{}, prefix + "Проверяю запись, пока скрыта", true
		}
		if titleInfo != "" {
			why = titleInfo
		}
		if melodyInfo != "" {
			why = melodyInfo
		}
		if options.MelodyBeta && melodyInfo == "" {
			why = "Нет надёжного результата анализа звука"
		}
		if options.SongQuestionBeta {
			queueQuestion(t, why, "song")
			return Track{}, songQuestionPrefix + "Жду ответа «Это песня?»", true
		}
		if options.MelodyBeta {
			return Track{}, melodyPrefix + why, true
		}
		if options.TitleCheckBeta {
			return Track{}, titleFilterPrefix + why, true
		}
		return Track{}, videoFilterPrefix + why, true
	}
	return Track{}, videoFilterPrefix + "Не удалось подтвердить музыку", true
}

func resolvedRecording(t Track, r result) Track {
	t.Provider = r.Provider
	t.ExternalID = r.ExternalID
	t.Title = clean(r.Title)
	t.Artist = clean(r.Artist.Name)
	t.CatalogID = r.ID
	if coverFormat.MatchString(r.Album.Cover) {
		t.Cover = r.Album.Cover
	}
	return t
}
