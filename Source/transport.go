package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed transport.ps1
var transportScript string

type transportTarget struct {
	Player, Title, Artist, Action string
	Position, Duration            float64
}

var controlling bool
var controlNotice string
var noticeUntil time.Time

// Called with mu held. Use original media properties, even after recognition.
func targetFor(t Track, local bool) (transportTarget, string) {
	if t.Title == "" || t.Card || time.Since(pc.seen) >= 10*time.Second {
		return transportTarget{}, ""
	}
	raw := rawDisplay
	if local {
		raw = t
	}
	var match Session
	count := 0
	for _, s := range pc.Sessions {
		if s.Title != raw.Title || s.Artist != raw.Artist || s.Player == "" || s.State == "Stopped" || s.State == "Closed" {
			continue
		}
		switch raw.Source {
		case "Windows":
			if raw.Player != s.Player {
				continue
			}
		case "Браузер":
			if !browserApp.MatchString(s.Player) || !browserOn {
				continue
			}
		default:
			continue
		}
		count++
		match = s
	}
	if count != 1 {
		return transportTarget{}, ""
	}
	dest := transportTarget{Player: match.Player, Title: match.Title, Artist: match.Artist, Duration: t.Duration}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%q %q %q %q %q", match.Player, match.Title, match.Artist, raw.Tab, displayID))))
	return dest, id
}

func validCommand(action string, pos, duration float64) bool {
	switch action {
	case "previous", "next", "stop":
		return pos == 0
	case "seek":
		return duration > 0 && duration < 86400 && pos >= 0 && pos <= duration
	}
	return false
}

func sendTransport(id, action string, pos float64) string {
	mu.Lock()
	defer mu.Unlock()
	if controlling {
		return "Дождись ответа плеера"
	}
	track, local, _ := visibleTrack(detected())
	dest, key := targetFor(track, local)
	if key == "" || id != key {
		return "Трек изменился или плеер недоступен"
	}
	if !validCommand(action, pos, dest.Duration) {
		return "Команда недоступна"
	}
	dest.Action = action
	dest.Position = math.Round(pos*1000) / 1000
	controlling = true
	controlNotice = ""
	go runTransport(dest)
	return ""
}

func executeTransport(dest transportTarget) string {
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	prelude, _, _ := strings.Cut(script, "$coverKey=")
	cmd := exec.CommandContext(ctx, path, "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodedPowerShell(prelude+transportScript))
	data, _ := json.Marshal(dest)
	cmd.Stdin = bytes.NewReader(data)
	hide(cmd)
	out, err := cmd.CombinedOutput()
	result := strings.TrimSpace(string(out))
	notice := ""
	if err != nil || result != "ok" {
		notice = "Плеер не поддерживает команду или трек сменился"
		if result == "paused" {
			notice = "Плеер поддерживает только паузу без сброса позиции"
		}
		logEvent("WARN", "Управление", fmt.Sprintf("%s · %v · %.500s", dest.Action, err, result))
	} else {
		logEvent("INFO", "Управление", dest.Action+" · "+dest.Player)
	}
	return notice
}
func runTransport(dest transportTarget) {
	notice := executeTransport(dest)
	mu.Lock()
	controlling = false
	controlNotice = notice
	noticeUntil = time.Now().Add(5 * time.Second)
	mu.Unlock()
}
