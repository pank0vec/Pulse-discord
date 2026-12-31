package main

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Session struct {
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
		sources = append(sources, pc.Sessions...)
	}
	for _, t := range tabs {
		sources = append(sources, Session{"", "Вкладка · " + t.Player, map[bool]string{true: "Playing", false: "Background"}[t.Active], t.Title, t.Artist, t.Kind, t.Position, t.Duration})
	}
	if time.Since(soundSeen) < 4*time.Second {
		sources = append(sources, sounds...)
	}
	track, idle := displayTrack(track)
	track.Sessions = nil
	opts := options
	opts.Skips = append([]Skip{}, options.Skips...)
	opts.Muted = map[string]bool{}
	for k, v := range options.Muted {
		opts.Muted[k] = v
	}
	return map[string]any{"appsList": appSources(), "idle": idle, "displayID": displayID, "question": ask, "options": opts, "reason": reason, "rich": preview(track), "systemOn": systemOn, "browserOn": browserOn, "meter": time.Since(meterSeen) < 6*time.Second, "track": track, "win": win, "browser": time.Since(browserSeen) < 80*time.Second, "tabs": len(tabs), "linked": linked, "accepted": accepted.Title, "status": status, "paused": paused, "id": appID, "sources": sources}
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
