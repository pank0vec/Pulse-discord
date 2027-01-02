package main

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Session struct {
	Current                            bool
	Thumbnail                          string
	Player, State, Title, Artist, Kind string
	Position, Duration                 float64
}

var appID, idPath string
var accepted Track
var linked bool
var meterSeen, soundSeen time.Time
var sounds []Session

var systemOn = true
var browserOn = true

func switchSource(key string) bool {
	mu.Lock()
	defer mu.Unlock()
	defer savePrefs()
	switch key {
	case "system":
		systemOn = !systemOn
		return systemOn
	case "browser":
		browserOn = !browserOn
		if !browserOn {
			tabs = map[string]Track{}
			browserBackground = map[string]time.Time{}
			if rawDisplay.Source == "Браузер" {
				forgetHeld()
			}
		}
		return browserOn

	}
	return false
}

var browserSeen time.Time
var restart = make(chan struct{}, 1)
var valid = regexp.MustCompile("^[0-9]{17,20}$")
var hide = func(*exec.Cmd) {}

func snapshot() map[string]any {
	mu.Lock()
	defer mu.Unlock()
	track := detected()
	win := time.Since(pc.seen) < 10*time.Second
	observeLocked(track, win)
	var sources []Session
	if win {
		for _, session := range pc.Sessions {
			sources = append(sources, maskVideoSession(session, Track{Source: "Windows", Player: session.Player, Title: session.Title, Artist: session.Artist, Kind: session.Kind, Duration: session.Duration}))
		}
	}
	for _, t := range tabs {
		sources = append(sources, maskVideoSession(Session{Player: "Вкладка · " + t.Player, State: map[bool]string{true: "Playing", false: "Background"}[t.Active], Title: t.Title, Artist: t.Artist, Kind: t.Kind, Position: t.Position, Duration: t.Duration}, t))
	}
	if time.Since(soundSeen) < 4*time.Second {
		for _, audio := range sounds {
			if videoGuardActive() {
				if browserApp.MatchString(audio.Player) && (track.Title == "" || rawDisplay.Source == "Браузер" || !sameApp(rawDisplay.Player, audio.Player)) {
					audio.Title = ""
					audio.Artist = ""
				}
				for _, ss := range pc.Sessions {
					if sameApp(ss.Player, audio.Player) && betaHidden(Track{Source: "Windows", Player: ss.Player, Title: ss.Title, Artist: ss.Artist, Kind: ss.Kind, Duration: ss.Duration}) {
						audio.Title = ""
						audio.Artist = ""
						break
					}
				}
			}
			sources = append(sources, audio)
		}
	}

	track, localOnly, idle := visibleTrack(track)
	raw := rawDisplay
	if localOnly {
		raw = track
	}
	background := raw.Source == "Браузер" && !raw.Active
	_, target := targetFor(track, localOnly)
	if time.Now().After(noticeUntil) {
		controlNotice = ""
	}
	track.Sessions = nil
	opts := options
	opts.Skips = append([]Skip{}, options.Skips...)
	opts.Cards = append([]IdleCard{}, options.Cards...)
	opts.Muted = map[string]bool{}
	for k, v := range options.Muted {
		opts.Muted[k] = v
	}
	acceptedTitle := accepted.Title
	if videoGuardActive() && (track.Title == "" || acceptedTitle != track.Title) {
		acceptedTitle = ""
	}
	return map[string]any{"melody": melodySnapshotLocked(), "browserBackground": background, "backgroundSound": backgroundSound(), "transport": target, "controlling": controlling, "controlNotice": controlNotice, "appsList": appSources(), "winInfo": windowsMonitorStatus, "localOnly": localOnly, "idle": idle, "displayID": displayID, "question": ask, "options": opts, "reason": reason, "rich": preview(track), "systemOn": systemOn, "browserOn": browserOn, "meter": time.Since(meterSeen) < 6*time.Second, "track": track, "win": win, "browser": time.Since(browserSeen) < 80*time.Second, "tabs": len(tabs), "linked": linked, "accepted": acceptedTitle, "status": status, "paused": paused, "id": appID, "sources": sources}
}
func configure(id string) string {
	id = strings.TrimSpace(id)
	if !valid.MatchString(id) {
		return "Нужны 17–20 цифр Application ID"
	}
	if os.WriteFile(idPath, []byte(id), 0600) != nil {
		return "Нет доступа к папке. Перенеси Pulse в Документы."
	}
	mu.Lock()
	appID = id
	linked = false
	accepted = Track{}
	status = "Подключение…"
	logEvent("INFO", "Discord", "Настройки подключения обновлены")
	mu.Unlock()
	select {
	case restart <- struct{}{}:
	default:
	}
	return ""
}
func removeDiscord() string {
	mu.Lock()
	defer mu.Unlock()
	if e := os.Remove(idPath); e != nil && !os.IsNotExist(e) {
		return "Не удалось удалить ID"
	}
	appID = ""
	paused = true
	linked = false
	accepted = Track{}
	select {
	case restart <- struct{}{}:
	default:
	}
	return ""
}
func discord() {
	for {
		mu.Lock()
		id := appID
		mu.Unlock()
		if valid.MatchString(id) {
			connect(id)
		} else {
			report("Введи Application ID")
		}
		select {
		case <-restart:
		case <-time.After(4 * time.Second):
		}
	}
}

func visibleTrack(track Track) (Track, bool, bool) {
	track, idle := displayTrack(track)
	localOnly := false
	// Local view can always show the real OS card while publication awaits approval.
	if track.Title == "" && (options.Mode == "windows" && systemOn || options.Mode == "browser" && browserOn) {
		for _, candidate := range candidates() {
			if betaHidden(candidate) {
				continue
			}
			browserVideo := candidate.Source == "Браузер" && (!options.ActiveOnly || candidate.Active)
			if _, decided := decisions[playback(candidate)]; browserVideo && decided {
				continue
			}
			if candidate.Kind == "window" {
				if _, exists := decisions[playback(candidate)]; exists {
					continue
				}
			}
			if (candidate.Source == "Windows" || candidate.Kind == "window" || browserVideo) && candidate.Title != "" && !candidate.Caption && !options.Muted[identity(candidate)] && !ignoreMatch(candidate) && candidate.Kind != "ad" && candidate.Kind != "podcast" {
				track = candidate
				localOnly = true
				break
			}
		}
	}
	return track, localOnly, idle
}

// Leave source controls visible but never print the filtered/rejected video title.
func maskVideoSession(s Session, t Track) Session {
	if betaHidden(t) {
		s.Title = ""
		s.Artist = ""
		s.Thumbnail = ""
		s.Duration = 0
		s.Position = 0
		s.State = "FilteredVideo"
	}
	return s
}
