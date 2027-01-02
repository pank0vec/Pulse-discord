package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Skip struct {
	ID, Label string
	Keys      []string
	Until     int64
}

var held, rawDisplay, questionTrack Track
var approved []Track
var displayID string
var generation uint64
var browserApp = regexp.MustCompile("(?i)chrome|msedge|firefox|brave|opera|browser|vivaldi")

func alias(t Track) string {
	title := norm(t.Title)
	a := norm(t.Artist)
	if title == "" {
		return "empty:" + playback(t)
	}
	if a != "" && !strings.HasPrefix(title, a+" ") {
		title = a + " " + title
	}
	return title
}
func ignoreMatch(t Track) bool {
	k := alias(t)
	for _, x := range options.Skips {
		if x.Until == -1 || time.Now().Unix() < x.Until {
			for _, v := range x.Keys {
				if k == v {
					return true
				}
			}
		}
	}
	return false
}
func prune() {
	now := time.Now().Unix()
	kept := options.Skips[:0]
	for _, s := range options.Skips {
		if s.Until == -1 || s.Until > now {
			kept = append(kept, s)
		}
	}
	if len(kept) != len(options.Skips) {
		options.Skips = kept
		savePrefs()
	}
}
func cancelSkip(id string) string {
	mu.Lock()
	defer mu.Unlock()
	for i, s := range options.Skips {
		if s.ID == id {
			options.Skips = append(options.Skips[:i], options.Skips[i+1:]...)
			return savePrefs()
		}
	}
	return ""
}
func ignoreTrack(id string, minutes int) string {
	mu.Lock()
	defer mu.Unlock()
	return ignoreLocked(id, minutes)
}
func ignoreLocked(id string, minutes int) string {
	if minutes != -1 && (minutes < 1 || minutes > 525600) {
		return "Укажи от 1 до 525600 минут"
	}
	detected()
	var t, raw Track
	if id != "" && id == displayID && held.Title != "" {
		t = held
		raw = rawDisplay
	} else if ask.ID != "" && id == "q"+ask.ID {
		t = questionTrack
		raw = t
	} else {
		return "Трек уже сменился. Проверь название."
	}
	label := strings.Trim(t.Artist+" — "+t.Title, " —")
	if label == "" {
		label = "Без названия · " + t.Player
	}
	until := int64(-1)
	if minutes != -1 {
		until = time.Now().Add(time.Duration(minutes) * time.Minute).Unix()
	}
	x := Skip{fmt.Sprint(time.Now().UnixNano()), label, []string{alias(raw), alias(t)}, until}
	options.Skips = append(options.Skips, x)
	if ignoreMatch(held) || ignoreMatch(rawDisplay) {
		forgetHeld()
	}
	delete(decisions, playback(raw))
	detected()
	if minutes == -1 {
		logEvent("INFO", "Фильтр", "Трек пропущен до отмены")
	} else {
		logEvent("INFO", "Фильтр", fmt.Sprintf("Трек пропущен на %d мин.", minutes))
	}
	return savePrefs()
}
func forgetHeld() { held = Track{}; rawDisplay = Track{}; displayID = "" }
func hold(t, raw Track) {
	if playback(rawDisplay) != playback(raw) || displayID == "" {
		generation++
		displayID = fmt.Sprintf("t%d", generation)
	}
	rawDisplay = raw
	held = t
	held.Sessions = nil
	held.Position = positionNow(t)
	held.seen = time.Time{}
}
func positionNow(t Track) float64 {
	p := t.Position
	if t.Duration > 0 && !t.seen.IsZero() {
		p += time.Since(t.seen).Seconds()
	}
	if t.Duration > 0 {
		p = math.Min(p, t.Duration)
	}
	return math.Max(p, 0)
}
func displayTrack(t Track) (Track, bool) {
	if t.Title != "" {
		return t, false
	}
	if held.Title != "" && !ignoreMatch(held) && !options.ReplacePaused && !hasLiveCandidate() {
		return held, true
	}
	if len(candidates()) == 0 {
		if card := idleCard(); card.Title != "" {
			return card, false
		}
	}
	return Track{}, false
}
func pickSource(mode, player string) string {
	mu.Lock()
	defer mu.Unlock()
	if mode != "windows" && mode != "browser" && mode != "app" || len(player) > 512 {
		return "Выбери источник"
	}
	if mode == "windows" {
		systemOn = true
		player = ""
	}
	if mode == "browser" {
		browserOn = true
		player = ""
	}
	if mode == "app" && player == "" {
		return "Сначала выбери приложение"
	}
	if mode != options.Mode || player != options.Target {
		forgetHeld()
		if mode != "browser" {
			tabs = map[string]Track{}
			browserBackground = map[string]time.Time{}
		}
		askKey = ""
		previousKey = ""
		ask = question{}
	}
	options.Mode = mode
	options.Target = player
	if mode == "app" {
		delete(options.Muted, "ПК · "+player)
	}
	logEvent("INFO", "Pulse", "Изменён способ отслеживания")
	return savePrefs()
}
func sameApp(a, b string) bool {
	a = strings.ToLower(a)
	b = strings.ToLower(b)
	if a == b {
		return true
	}
	a = strings.TrimSuffix(a, ".exe")
	b = strings.TrimSuffix(b, ".exe")
	if a == b {
		return true
	}
	for _, v := range []string{"brave", "firefox", "chrome", "spotify", "msedge", "opera", "vivaldi", "yandexmusic", "applemusic", "aimp", "foobar2000", "musicbee"} {
		if strings.Contains(a, v) && strings.Contains(b, v) {
			return true
		}
	}
	return false
}
func appSources() []string {
	m := map[string]bool{}
	if options.Target != "" {
		m[options.Target] = true
	}
	if time.Since(pc.seen) < 10*time.Second {
		if pc.Player != "" {
			m[pc.Player] = true
		}
		for _, s := range pc.Sessions {
			if s.Player != "" {
				m[s.Player] = true
			}
		}
	}
	if time.Since(soundSeen) < 4*time.Second {
		for _, s := range sounds {
			if s.Player != "Приложение" && s.Player != "" {
				m[s.Player] = true
			}
		}
	}
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func mixerTrack() Track {
	if options.Mode == "windows" && systemOn && time.Since(soundSeen) < 3*time.Second {
		if v := legacyCard(); v.Title != "" {
			return v
		}
	}
	if options.Mode == "windows" && systemOn && time.Since(soundSeen) < 4*time.Second && len(sounds) == 1 && len(pc.Sessions) == 0 && (held.Title == "" || rawDisplay.Source == "Микшер") {
		return Track{Source: "Микшер", Player: sounds[0].Player, Kind: "window", seen: soundSeen}
	}
	if options.Mode == "app" && time.Since(soundSeen) < 4*time.Second {
		for _, s := range sounds {
			if sameApp(s.Player, options.Target) {
				return Track{Player: s.Player, Source: "Микшер", Title: s.Title, Kind: "window", seen: soundSeen}
			}
		}
	}
	return Track{}
}
func candidates() []Track {
	var list []Track
	if browserOn && (options.Mode == "browser" || options.Mode == "") {
		for _, t := range tabs {
			list = append(list, t)
		}
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.Active != b.Active {
				return a.Active
			}
			if a.Tab == selected {
				return true
			}
			if b.Tab == selected {
				return false
			}
			return a.Tab < b.Tab
		})
	}
	if (systemOn && options.Mode != "browser" || options.Mode == "app") && time.Since(pc.seen) < 10*time.Second {
		if options.Mode == "windows" {
			if card := windowsCard(); card.Title != "" {
				cards := []Track{card}
				if videoGuardActive() {
					for _, s := range pc.Sessions {
						if s.State == "Playing" && s.Title != "" && (s.Player != card.Player || s.Title != card.Title || s.Artist != card.Artist) {
							cards = append(cards, Track{Source: "Windows", Player: s.Player, Title: s.Title, Artist: s.Artist, Kind: s.Kind, Position: s.Position, Duration: s.Duration, LocalArt: s.Thumbnail, Playing: true, seen: pc.seen})
						}
					}
				}
				return cards
			}
			return windowsFallback()
		}
		add := func(t Track) {
			if options.Mode == "app" && !sameApp(t.Player, options.Target) {
				return
			}
			if options.Mode == "" && browserApp.MatchString(t.Player) {
				return
			}
			list = append(list, t)
		}
		if pc.Title != "" {
			add(pc)
		}
		// If Brave/Chromium briefly returns Unknown, trust only the current OS card
		// backed by a matching process with real audio output. Never promote Paused/Stopped.
		if len(list) == 0 && time.Since(soundSeen) < 3*time.Second {
			for _, s := range pc.Sessions {
				if !s.Current || s.Title == "" || (s.State != "Unknown" && s.State != "Changing" && s.State != "Opened") {
					continue
				}
				for _, audio := range sounds {
					if sameApp(s.Player, audio.Player) {
						add(Track{Title: s.Title, Artist: s.Artist, Player: s.Player, Source: "Windows", Kind: s.Kind, Position: s.Position, Duration: s.Duration, seen: pc.seen, LocalArt: s.Thumbnail, Playing: true})
						break
					}
				}
				if len(list) > 0 {
					break
				}
			}
		}
		for _, s := range pc.Sessions {
			if s.State == "Playing" && (pc.Title == "" || s.Player != pc.Player || s.Title != pc.Title) {
				add(Track{Title: clean(s.Title), Artist: clean(s.Artist), Player: s.Player, Source: "Windows", Kind: s.Kind, Position: s.Position, Duration: s.Duration, seen: pc.seen, LocalArt: s.Thumbnail})
			}
		}
	}
	if len(list) == 0 {
		if t := mixerTrack(); t.Player != "" {
			list = append(list, t)
		}
	}
	return list
}

// Compare normalized names only with a supporting artist or duration.
func closeName(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	x, y := []rune(a), []rune(b)
	n := min(len(x), len(y))
	if n < 7 || len(x) > 180 || len(y) > 180 {
		return false
	}
	budget := min(3, n/7)
	if abs(len(x)-len(y)) > budget {
		return false
	}
	d := make([]int, len(y)+1)
	for j := range d {
		d[j] = j
	}
	for i, c := range x {
		prev := d[0]
		d[0] = i + 1
		for j, v := range y {
			q := d[j+1]
			cost := 1
			if v == c {
				cost = 0
			}
			d[j+1] = min(q+1, d[j]+1, prev+cost)
			prev = q
		}
	}
	return d[len(y)] <= budget
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func similar(t Track, r result) bool {
	if r.ID < 1 || r.Duration <= 0 || t.Duration <= 0 || math.Abs(r.Duration-t.Duration) > 6 {
		return false
	}
	a, b := norm(t.Artist), norm(r.Artist.Name)
	name, title := norm(t.Title), norm(r.Title)
	if b == "" || title == "" || name == "" {
		return false
	}
	if a == b && closeName(name, title) {
		return true
	}
	if strings.HasPrefix(name, b+" ") && closeName(strings.TrimPrefix(name, b+" "), title) {
		return true
	}
	return a == "" && name == title && len([]rune(name)) >= 10 && math.Abs(r.Duration-t.Duration) <= 2
}

func hasLiveCandidate() bool {
	for _, candidate := range candidates() {
		if candidate.Source == "Браузер" && options.ActiveOnly && !candidate.Active {
			continue
		}
		return true
	}
	return false
}
func presence() Track {
	if paused {
		return Track{}
	}
	t := detected()
	if t.Title != "" {
		return t
	}
	if held.Title == "" || ignoreMatch(held) || ignoreMatch(rawDisplay) || options.Muted[identity(rawDisplay)] {
		if len(candidates()) == 0 {
			return idleCard()
		}
		return Track{}
	}
	if rawDisplay.Source == "Браузер" && !browserOn || rawDisplay.Source != "Браузер" && !systemOn && options.Mode != "app" {
		return Track{}
	}
	if hasLiveCandidate() {
		// A live but unconfirmed/filtered record is not a pause. Never publish a stale held track.
		return Track{}
	}
	if options.ReplacePaused {
		if len(candidates()) == 0 {
			return idleCard()
		}
		return Track{}
	}
	t = held
	t.Idle = true
	return t
}
func timeLabel(n float64) string {
	seconds := int(math.Max(0, n))
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
