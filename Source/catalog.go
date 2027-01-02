package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"

	"strings"
	"time"
	"unicode"
)

type result struct {
	ID                   int64
	Provider, ExternalID string
	Title                string
	Duration             float64
	Artist               struct{ Name string }
	Album                struct {
		Cover string `json:"cover_medium"`
	}
}
type entry struct {
	Song  result
	Info  string
	Until time.Time
}
type prefs struct {
	VisualStyle                                                                string
	AdvancedLog, MasterMode, MotionOff                                         bool
	Mode, Target                                                               string
	Beta, VideoFilterBeta, TitleCheckBeta, SongQuestionBeta, MelodyBeta        bool
	Skips                                                                      []Skip
	LogTitles, StartPaused, ShowOnLogin                                        bool
	Appearance                                                                 Appearance
	Catalog, ActiveOnly, NoBrowser, NoPC                                       bool
	BackgroundReaction, BackgroundPrefsV1                                      bool
	Muted                                                                      map[string]bool
	NoWarnings, ConfirmedOnly, ExtendedRecognition, ReplacePaused, AutoUpdates bool
	Cards                                                                      []IdleCard
	ActiveCard                                                                 string
}

var options = prefs{BackgroundReaction: true, BackgroundPrefsV1: true, Muted: map[string]bool{}}
var settingsFile string
var cache = map[string]entry{}
var lastSearch time.Time
var inFlight bool
var recognitionCancel context.CancelFunc

func cancelRecognitionLocked() {
	if recognitionCancel != nil {
		recognitionCancel()
		recognitionCancel = nil
	}
}

var reason string

var captions = regexp.MustCompile(`(?i)\s*[\[(]?(official music video|official video|official audio|lyric video|lyrics|music video|video clip|официальный клип|официальное видео|клип|текст песни|премьера клипа|премьера трека|hd|4k)[\])]?$|(?i)\s+-\s+(topic|youtube)$`)
var coverFormat = regexp.MustCompile(`^https://(cdn-images|e-cdns-images)\.dzcdn\.net/images/cover/[a-fA-F0-9]{32}/[a-zA-Z0-9.-]+\.jpg$`)

func strip(s string) string {
	for i := 0; i < 4; i++ {
		s = captions.ReplaceAllString(strings.TrimSpace(s), "")
	}
	return strings.TrimSpace(s)
}
func norm(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(strip(s)), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) }), " ")
}
func query(t Track) string {
	title := strip(t.Title)
	if titleSearch(t) {
		return title
	}
	a := strip(t.Artist)
	if strings.Contains(norm(title), norm(a)) || strings.Contains(title, " - ") || strings.Contains(title, " — ") {
		return title
	}
	return strings.TrimSpace(a + " " + title)
}
func match(t Track, r result) bool {
	if r.ID <= 0 || r.Duration < 1 {
		return false
	}
	a, n := norm(r.Artist.Name), norm(r.Title)
	if a == "" || n == "" {
		return false
	}
	title, artist := norm(t.Title), norm(t.Artist)
	if !((title == n && artist == a) || title == a+" "+n || title == n+" "+a) {
		return false
	}
	return t.Duration <= 0 || math.Abs(t.Duration-r.Duration) <= math.Min(45, math.Max(12, r.Duration*0.14))
}
func lookup(t Track) entry                { return lookupMode(t, false) }
func lookupMode(t Track, beta bool) entry { return lookupModeContext(context.Background(), t, beta) }
func lookupModeContext(ctx context.Context, t Track, beta bool) entry {
	fail := entry{Info: "Каталог недоступен", Until: time.Now().Add(2 * time.Minute)}
	client := http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.deezer.com/search/track?limit=15&q="+url.QueryEscape(query(t)), nil)
	if e != nil {
		return fail
	}
	res, e := client.Do(req)
	if e != nil {
		fault("Deezer", "Не удалось проверить трек", e)
		return fail
	}
	defer res.Body.Close()
	var data struct{ Data []result }
	trace("Deezer", res.Status)
	if res.StatusCode != 200 {
		diagnostic("ERROR", "Deezer", "Каталог недоступен", res.Status)
		return fail
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1024*1024)).Decode(&data); err != nil {
		fault("Deezer", "Не удалось прочитать ответ", err)
		return fail
	}
	if data.Data == nil {
		diagnostic("ERROR", "Deezer", "Каталог не вернул данные", "Отсутствует поле data")
		return fail
	}
	if song := selectRecording(t, data.Data); foundResult(song) {
		return entry{song, "Подтверждено в Deezer", time.Now().Add(6 * time.Hour)}
	}
	if beta && !titleSearch(t) {
		var hit result
		for _, song := range data.Data {
			if similar(t, song) {
				if hit.ID != 0 && norm(hit.Artist.Name) != norm(song.Artist.Name) {
					hit = result{}
					break
				}
				if hit.ID == 0 {
					hit = song
				}
			}
		}
		if hit.ID != 0 {
			return entry{hit, "Похожее название · бета", time.Now().Add(2 * time.Hour)}
		}
	}
	return entry{Info: "Совпадение не найдено", Until: time.Now().Add(20 * time.Minute)}
}
func key(t Track) string {
	return fmt.Sprintf("%s\n%s\n%g\n%t", norm(t.Title), norm(t.Artist), t.Duration, titleSearch(t))
}
func search(t Track) entry {
	beta := options.Beta
	deezer, extended := options.Catalog, options.ExtendedRecognition
	k := currentRecognitionKey(t)
	if v, ok := cache[k]; ok && time.Now().Before(v.Until) {
		return v
	}
	if !paused && !inFlight && time.Since(lastSearch) >= 3*time.Second && query(t) != "" {
		lastSearch = time.Now()
		inFlight = true
		ctx, cancel := context.WithCancel(context.Background())
		recognitionCancel = cancel
		go func() {
			defer cancel()
			v := cascade(t, deezer, extended, beta,
				func(t Track, b bool) entry { return lookupModeContext(ctx, t, b) },
				func(c *http.Client, t Track) (result, error) { return youtubeLookupContext(ctx, c, t) },
				func(c *http.Client, t Track) (result, error) { return internetLookupContext(ctx, c, t) })
			if ctx.Err() != nil {
				mu.Lock()
				inFlight = false
				recognitionCancel = nil
				mu.Unlock()
				return
			}
			level := "OK"
			if !foundResult(v.Song) {
				level = "WARN"
			}
			logEvent(level, "Распознавание", v.Info)
			mu.Lock()
			defer mu.Unlock()
			inFlight = false
			recognitionCancel = nil
			if ctx.Err() == nil && options.Catalog == deezer && options.ExtendedRecognition == extended && (deezer || extended) {
				if len(cache) > 256 {
					cache = map[string]entry{}
				}
				cache[k] = v
			}
		}()
	}
	return entry{Info: "Проверка по каталогу…"}
}
func identity(t Track) string {
	if t.Source == "Windows" || t.Source == "Микшер" {
		return "ПК · " + t.Player
	}
	return "Вкладка · " + t.Player
}
func choose(t Track) (Track, string) {
	if t.Caption || strings.HasPrefix(t.Source, "Заголовок") {
		return Track{}, "Нет названия трека"
	}
	if options.Muted[identity(t)] {
		return Track{}, "Источник выключен"
	}
	if t.Source == "Браузер" && options.ActiveOnly && !t.Active {
		return Track{}, "Фоновая вкладка"
	}
	if ignoreMatch(t) {
		return Track{}, "Трек временно исключён"
	}
	if t.Kind == "podcast" || t.Kind == "ad" {
		if videoGuardActive() {
			return Track{}, videoFilterPrefix + "Реклама или подкаст скрыты"
		}
		return Track{}, "Пропущено"
	}
	if c, ok := decisions[playback(t)]; ok && !c.Yes {
		if videoGuardActive() {
			return Track{}, songQuestionPrefix + "Скрыто по твоему выбору"
		}
		return manually(t, c)
	}
	if tr, why, handled := chooseBetaVideo(t); handled {
		if tr.Title != "" {
			if c, ok := decisions[playback(t)]; ok {
				return manually(t, c)
			}
		}
		return tr, why
	}
	if c, ok := decisions[playback(t)]; ok {
		return manually(t, c)
	}
	if t.Kind == "window" || t.Title == "" {
		return uncertain(t, "Проверь название из окна плеера или укажи его вручную")
	}
	if why := videoReason(t); why != "" {
		if options.NoWarnings {
			return Track{}, why
		}
		return uncertain(t, why)
	}
	if options.Beta {
		for _, old := range approved {
			if old.Player == t.Player && norm(old.Artist) == norm(t.Artist) && (norm(t.Title) == norm(old.Title) || (t.Artist != "" && closeName(norm(t.Title), norm(old.Title)) && t.Duration > 0 && old.Duration > 0 && math.Abs(t.Duration-old.Duration) <= 5)) {
				return t, "Уже подтверждено · бета"
			}
		}
	}
	service := platform(t).Domain
	known := t.Artist != "" && t.Kind != "video" && (t.Kind == "music" || service != "" && service != "youtube.com")
	if t.Source == "Браузер" && t.Kind != "audio" && service != "music.youtube.com" {
		known = false
	}
	if t.Kind == "video" || service == "youtube.com" || (t.Source == "Windows" && t.Kind != "music" && service == "") {
		known = false
	}
	display, why := musicVideo(t)
	if why != "" {
		known = true
	} else {
		why = "Данные музыкального плеера"
	}
	if !options.Catalog && !options.ExtendedRecognition {
		if known {
			return display, why
		}
		return uncertain(t, "Проверка по каталогу выключена")
	}
	verifyVideo := t.Kind == "video" || service == "youtube.com"
	if known && !verifyVideo && artwork(t) != "" {
		return display, why
	}
	e := search(t)
	if foundResult(e.Song) {
		return resolvedRecording(t, e.Song), e.Info
	}
	if known && !verifyVideo {
		return display, why + " · " + e.Info
	}
	if e.Info == lookupPending {
		if options.NoWarnings && !options.ConfirmedOnly {
			return uncertain(t, e.Info)
		}
		return Track{}, e.Info
	}
	return uncertain(t, e.Info)
}
func filtered() Track {
	expireChoices()
	askKey = ""
	defer func() {
		previousKey = askKey
		if askKey == "" {
			ask = question{}
		}
	}()

	prune()
	list := candidates()
	reason = ""
	filteredVideo := false
	for _, c := range list {
		t, why := choose(c)
		if videoFilterReason(why) {
			filteredVideo = true
		}
		if reason == "" || videoFilterReason(why) && !videoFilterReason(reason) {
			reason = why
		}
		if t.Title != "" {
			if ignoreMatch(t) {
				reason = "Трек временно исключён"
				continue
			}
			hold(t, c)
			reason = why
			return t
		}
	}
	if filteredVideo {
		forgetHeld()
	} // an excluded video must never resurrect the previous presence
	return Track{}
}
func savePrefs() string {
	options.NoBrowser = !browserOn
	options.NoPC = !systemOn
	b, _ := json.Marshal(options)
	if settingsFile != "" && os.WriteFile(settingsFile, b, 0600) != nil {
		logEvent("ERROR", "Pulse", "Не удалось сохранить Preferences.json")
		return "Настройки не сохранены"
	}
	return ""
}
func loadPrefs() {
	b, e := os.ReadFile(settingsFile)
	options = prefs{Mode: "windows", Beta: true, BackgroundReaction: true, StartPaused: true, Muted: map[string]bool{}}
	if e == nil {
		json.Unmarshal(b, &options)
	}
	if options.Mode == "windows" && options.NoPC && !options.NoBrowser {
		options.Mode = "browser"
	}
	if options.Muted == nil {
		options.Muted = map[string]bool{}
	}
	systemOn = !options.NoPC
	browserOn = !options.NoBrowser
	if !options.BackgroundPrefsV1 {
		options.ActiveOnly = false
		options.BackgroundReaction = true
		options.BackgroundPrefsV1 = true
		if e == nil {
			savePrefs()
		}
	}
}
func settings(k string) string {
	mu.Lock()
	defer mu.Unlock()
	switch k {
	case "logTitles":
		options.LogTitles = !options.LogTitles
		if !options.LogTitles {
			clearLog()
		}
	case "startPaused":
		options.StartPaused = !options.StartPaused
	case "showOnLogin":
		options.ShowOnLogin = !options.ShowOnLogin
	case "beta":
		cancelRecognitionLocked()
		options.Beta = !options.Beta
	case "videoFilterBeta", "titleCheckBeta", "songQuestionBeta", "melodyBeta":
		switch k {
		case "videoFilterBeta":
			options.VideoFilterBeta = !options.VideoFilterBeta
		case "melodyBeta":
			options.MelodyBeta = !options.MelodyBeta
			if !options.MelodyBeta {
				melodyToken = ""
			}
			melodyResetLocked("")
		case "titleCheckBeta":
			options.TitleCheckBeta = !options.TitleCheckBeta
			if !options.TitleCheckBeta {
				cancelTitleLookupLocked()
				titleCache = map[string]entry{}
			}
		case "songQuestionBeta":
			options.SongQuestionBeta = !options.SongQuestionBeta
			if !options.SongQuestionBeta {
				for key, c := range decisions {
					if c.SongApproval {
						delete(decisions, key)
					}
				}
			}
		}
		ask = question{}
		askKey = ""
		previousKey = ""
		forgetHeld() // never keep the old permissive status through a mode change
	case "advancedLog":
		options.AdvancedLog = !options.AdvancedLog
	case "masterMode":
		options.MasterMode = !options.MasterMode
	case "motionOff":
		options.MotionOff = !options.MotionOff
	case "warnings":
		options.NoWarnings = !options.NoWarnings
		ask = question{}
		askKey = ""
		previousKey = ""
	case "confirmedOnly":
		options.ConfirmedOnly = !options.ConfirmedOnly
	case "extended":
		cancelRecognitionLocked()
		options.ExtendedRecognition = !options.ExtendedRecognition
		cache = map[string]entry{}
	case "replacePaused":
		options.ReplacePaused = !options.ReplacePaused
	case "autoUpdates":
		options.AutoUpdates = !options.AutoUpdates
		if options.AutoUpdates {
			go manualUpdateCheck()
		}
	case "catalog":
		cancelRecognitionLocked()
		options.Catalog = !options.Catalog
		if !options.Catalog {
			cache = map[string]entry{}
		}
	case "focus":
		options.ActiveOnly = !options.ActiveOnly
		if options.ActiveOnly {
			for k, t := range tabs {
				if !t.Active {
					delete(tabs, k)
				}
			}
			if rawDisplay.Source == "Браузер" && !rawDisplay.Active {
				forgetHeld()
			}
		}
	case "backgroundReaction":
		options.BackgroundReaction = !options.BackgroundReaction
		if !options.BackgroundReaction {
			browserBackground = map[string]time.Time{}
		}
	default:
		if len(k) > 512 || (!strings.HasPrefix(k, "ПК · ") && !strings.HasPrefix(k, "Вкладка · ")) {
			return "Слишком длинное имя"
		}
		if options.Muted[k] {
			delete(options.Muted, k)
		} else {
			options.Muted[k] = true
		}
	}
	if e := savePrefs(); e != "" {
		return e
	}
	logEvent("INFO", "Pulse", "Настройки сохранены")
	return ""
}
