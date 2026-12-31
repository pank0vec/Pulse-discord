package main

import (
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
	ID       int64
	Title    string
	Duration float64
	Artist   struct{ Name string }
	Album    struct {
		Cover string `json:"cover_medium"`
	}
}
type entry struct {
	Song  result
	Info  string
	Until time.Time
}
type prefs struct {
	Mode, Target                         string
	Beta                                 bool
	Skips                                []Skip
	LogTitles, StartPaused, ShowOnLogin  bool
	Appearance                           Appearance
	Catalog, ActiveOnly, NoBrowser, NoPC bool
	Muted                                map[string]bool
}

var options = prefs{ActiveOnly: true, Muted: map[string]bool{}}
var settingsFile string
var cache = map[string]entry{}
var lastSearch time.Time
var inFlight bool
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
func lookup(t Track) entry { return lookupMode(t, false) }
func lookupMode(t Track, beta bool) entry {
	fail := entry{Info: "Каталог недоступен", Until: time.Now().Add(2 * time.Minute)}
	client := http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Get("https://api.deezer.com/search/track?limit=15&q=" + url.QueryEscape(query(t)))
	if e != nil {
		return fail
	}
	defer res.Body.Close()
	var data struct{ Data []result }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1024*1024)).Decode(&data) != nil || data.Data == nil {
		return fail
	}
	for _, song := range data.Data {
		if match(t, song) {
			return entry{song, "Подтверждено в Deezer", time.Now().Add(6 * time.Hour)}
		}
	}
	if beta {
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
	return fmt.Sprintf("%s\n%s\n%d", norm(t.Title), norm(t.Artist), int(t.Duration))
}
func search(t Track) entry {
	beta := options.Beta
	k := key(t)
	if beta {
		k = "beta/" + k
	}
	if v, ok := cache[k]; ok && time.Now().Before(v.Until) {
		return v
	}
	if !paused && !inFlight && time.Since(lastSearch) >= 3*time.Second && query(t) != "" {
		lastSearch = time.Now()
		inFlight = true
		go func() {
			v := lookupMode(t, beta)
			level := "OK"
			if v.Song.ID == 0 {
				level = "WARN"
			}
			logEvent(level, "Deezer", v.Info)
			mu.Lock()
			defer mu.Unlock()
			inFlight = false
			if options.Catalog {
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
		return Track{}, "Пропущено"
	}
	if c, ok := decisions[playback(t)]; ok {
		return manually(t, c)
	}
	if t.Kind == "window" || t.Title == "" {
		return uncertain(t, "Плеер не передал данные трека. Укажи название вручную")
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
	if !options.Catalog {
		if known {
			return t, "Данные музыкального плеера"
		}
		return uncertain(t, "Проверка по каталогу выключена")
	}
	if known && artwork(t) != "" {
		return t, "Данные музыкального плеера"
	}
	e := search(t)
	if e.Song.ID > 0 {
		t.Title = clean(e.Song.Title)
		t.Artist = clean(e.Song.Artist.Name)
		t.CatalogID = e.Song.ID
		if coverFormat.MatchString(e.Song.Album.Cover) {
			t.Cover = e.Song.Album.Cover
		}
		return t, e.Info
	}
	if known {
		return t, "Музыка · " + e.Info
	}
	if e.Info == "Проверка по каталогу…" {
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
	for _, c := range list {
		t, why := choose(c)
		if reason == "" {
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
	options.Mode = "windows"
	options.Beta = true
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
		options.Beta = !options.Beta
	case "catalog":
		options.Catalog = !options.Catalog
		if !options.Catalog {
			cache = map[string]entry{}
		}
	case "focus":
		options.ActiveOnly = !options.ActiveOnly
	default:
		if len(k) > 512 {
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
