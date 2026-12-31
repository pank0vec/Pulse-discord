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
	for i := 0; i < 320; i++ {
		logEvent("INFO", "Pulse", "Событие")
	}
	data := getLog(-1)
	if len(data["lines"].([]Event)) != 300 || getLog(int(data["revision"].(uint64))) != nil {
		t.Fatal("buffer")
	}
	file := strings.TrimPrefix(exportLog(), "Сохранено в ")
	b, e := os.ReadFile(file)
	if e != nil || strings.Count(string(b), "Событие") != 300 {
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
