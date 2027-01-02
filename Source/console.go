package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Event struct{ At, Level, Source, Text, Detail string }

var journal struct {
	sync.Mutex
	Lines    []Event
	Revision uint64
}

func logEvent(level, source, text string) {
	diagnostic(level, source, text, "")
}
func getLog(revision int) map[string]any {
	journal.Lock()
	defer journal.Unlock()
	if revision >= 0 && uint64(revision) == journal.Revision {
		return nil
	}
	delta := int(journal.Revision) - revision
	partial := revision >= 0 && delta > 0 && delta <= len(journal.Lines)
	start := 0
	if partial {
		start = len(journal.Lines) - delta
	}
	lines := append([]Event{}, journal.Lines[start:]...)
	return map[string]any{"revision": journal.Revision, "lines": lines, "partial": partial, "limit": historyLimit}
}
func clearLog() bool {
	journal.Lock()
	defer journal.Unlock()
	journal.Lines = nil
	journal.Revision++
	return true
}
func exportLog() string {
	journal.Lock()
	lines := append([]Event{}, journal.Lines...)
	journal.Unlock()
	if len(lines) == 0 {
		return "В журнале нет записей"
	}
	var s strings.Builder
	s.WriteString("\ufeffPulse 5.15.1 Beta • " + time.Now().Format("02.01.2006") + "\r\n")
	for _, l := range lines {
		fmt.Fprintf(&s, "%s  [%s]  %s  %s\r\n", l.At, l.Level, l.Source, strings.TrimSpace(l.Text+" "+l.Detail))
	}
	file, e := os.CreateTemp(filepath.Dir(settingsFile), "Pulse-"+time.Now().Format("2006-01-02-150405")+"-*.txt")
	if e != nil {
		return "Не удалось создать файл в папке профиля"
	}
	_, e = file.WriteString(s.String())
	closed := file.Close()
	if e != nil || closed != nil {
		os.Remove(file.Name())
		return "Ошибка записи журнала"
	}
	return "Сохранено в " + file.Name()
}
func setPauseLocked() {
	paused = !paused
	if paused {
		cancelRecognitionLocked()
		cancelTitleLookupLocked()
		melodyResetLocked("")
		logEvent("INFO", "Pulse", "Показ в Discord приостановлен")
	} else {
		logEvent("INFO", "Pulse", "Показ в Discord возобновлён")
	}
}

var lastState = map[string]bool{}
var lastTrack, lastReason string

func observeLocked(t Track, win bool) {
	for _, item := range []struct {
		name string
		ok   bool
	}{{"Windows", win}, {"Браузер", time.Since(browserSeen) < 80*time.Second}, {"Микшер", time.Since(meterSeen) < 6*time.Second}} {
		old, seen := lastState[item.name]
		if item.ok != old || !seen {
			lastState[item.name] = item.ok
			if item.ok {
				logEvent("OK", item.name, "Подключено")
			} else if seen {
				logEvent("WARN", item.name, "Связь потеряна")
			} else {
				logEvent("INFO", item.name, "Ожидание данных")
			}
		}
	}
	now := playback(t)
	if now != lastTrack {
		if t.Title != "" {
			logEvent("INFO", t.Source, "Выбран трек"+trackNote(t))
		} else if lastTrack != "" {
			logEvent("INFO", "Pulse", "Нет выбранного трека")
		}
		lastTrack = now
	}
	if reason != lastReason && reason != "" {
		level := "INFO"
		if reason == "Жду подтверждения" {
			level = "WARN"
		}
		logEvent(level, "Фильтр", reason)
	}
	lastReason = reason
}
func trackNote(t Track) string {
	if !options.LogTitles {
		return ""
	}
	return " · " + strings.Trim(strings.Join([]string{t.Artist, t.Title}, " — "), " —")
}
func startupCommand(exe, mode string) string {
	if mode == "windows" {
		return `"` + exe + `" --startup`
	}
	if mode == "discord" {
		return `"` + exe + `" --wait-discord`
	}
	return ""
}
