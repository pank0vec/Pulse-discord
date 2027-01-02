package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJournal(t *testing.T) {
	old := settingsFile
	defer func() { settingsFile = old; clearLog() }()
	settingsFile = filepath.Join(t.TempDir(), "prefs.json")
	clearLog()
	for i := 0; i < historyLimit+20; i++ {
		logEvent("INFO", "Pulse", "Событие")
	}
	data := getLog(-1)
	if len(data["lines"].([]Event)) != historyLimit || getLog(int(data["revision"].(uint64))) != nil {
		t.Fatal("buffer")
	}
	file := strings.TrimPrefix(exportLog(), "Сохранено в ")
	b, e := os.ReadFile(file)
	if e != nil || strings.Count(string(b), "Событие") != historyLimit {
		t.Fatal(e)
	}
	clearLog()
	if len(getLog(-1)["lines"].([]Event)) != 0 {
		t.Fatal("not cleared")
	}
	if trackNote(Track{Title: "secret"}) != "" {
		t.Fatal("privacy")
	}
}
func TestBoot(t *testing.T) {
	exe := `C:\Users\A B\Pulse.exe`
	if startupCommand(exe, "windows") != `"C:\Users\A B\Pulse.exe" --startup` || startupCommand(exe, "discord") != `"C:\Users\A B\Pulse.exe" --wait-discord` || startupCommand(exe, "off") != "" {
		t.Fatal("startup command")
	}
}
func TestDiagnosticsPrivacyAndDelta(t *testing.T) {
	clearLog()
	defer clearLog()
	logEvent("INFO", "Pulse", "Старт")
	rev := getLog(-1)["revision"].(uint64)
	monitorErrors(strings.NewReader("GetCurrentSession | HRESULT -1 | test https://example.com/private?q=abcdef\n"))
	diagnostic("ERROR", "Discord", "Ошибка", "Код 4000 X-Pulse-Key: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	data := getLog(int(rev))
	lines := data["lines"].([]Event)
	if !data["partial"].(bool) || len(lines) != 2 || !strings.Contains(lines[0].Detail, "HRESULT") || strings.Contains(lines[0].Detail, "private") || strings.Contains(lines[1].Detail, "aaaa") {
		t.Fatal(lines)
	}
	clearLog()
	logEvent("WARN", "Pulse", "test")
	if getLog(int(rev + 2))["partial"].(bool) {
		t.Fatal("clear failed")
	}
}
