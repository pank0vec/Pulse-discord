package main

// Update is opt-in. The original publisher's HTTPS manifest and SHA-256 protect
// integrity, not against compromise of the publisher; installation is explicit.
import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const releaseVersion = "5.15.1"
const updateBase = "https://raw.githubusercontent.com/pank0vec/Pulse-discord/main/"

var runtimeFiles = []string{
	"Pulse.exe", "Extension/icon128.png", "Extension/icon16.png", "Extension/icon24.png",
	"Extension/icon32.png", "Extension/icon48.png", "Extension/icon64.png", "Extension/manifest.json",
	"Extension/panel.html", "Extension/panel.js", "Extension/player.js", "Extension/relay.js",
	"Extension/theme.css", "Extension/theme.js", "Extension/worker.js",
}

type updateManifest struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}

var updateState struct {
	sync.Mutex
	install, profile, stage, message, version string
	running, armed                            bool
}

func initUpdater(dir, profile string) {
	updateState.Lock()
	defer updateState.Unlock()
	updateState.install = dir
	updateState.profile = profile
	updateState.message = "Проверка обновлений выключена"
}
func versionParts(v string) ([3]int, bool) {
	var r [3]int
	p := strings.Split(v, ".")
	if len(p) != 3 {
		return r, false
	}
	for i, s := range p {
		if len(s) < 1 || len(s) > 5 {
			return r, false
		}
		for _, c := range s {
			if c < '0' || c > '9' {
				return r, false
			}
		}
		n, e := strconv.Atoi(s)
		if e != nil {
			return r, false
		}
		r[i] = n
	}
	return r, true
}
func newer(a, b string) bool {
	x, ok := versionParts(a)
	y, ok2 := versionParts(b)
	if !ok || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

var shaPattern = regexp.MustCompile("^[0-9a-fA-F]{64}$")

func validUpdate(m updateManifest) bool {
	if !newer(m.Version, releaseVersion) || len(m.Files) != len(runtimeFiles) {
		return false
	}
	for _, f := range runtimeFiles {
		if !shaPattern.MatchString(m.Files[f]) {
			return false
		}
	}
	return true
}
func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func updateSnapshot() map[string]any {
	updateState.Lock()
	defer updateState.Unlock()
	return map[string]any{"message": updateState.message, "version": updateState.version, "ready": updateState.stage != "", "running": updateState.running, "armed": updateState.armed}
}
func updateError(s string) {
	if s == "Новой версии нет" {
		logEvent("INFO", "Обновления", s)
	} else {
		logEvent("ERROR", "Обновления", s)
	}
	updateState.Lock()
	updateState.running = false
	updateState.message = s
	updateState.Unlock()
}
func manualUpdateCheck() string {
	updateState.Lock()
	if updateState.running {
		updateState.Unlock()
		return "Проверка уже идёт"
	}
	if updateState.stage != "" {
		updateState.Unlock()
		return "Обновление уже готово"
	}
	if updateState.profile == "" {
		updateState.Unlock()
		return "Обновления недоступны"
	}
	updateState.running = true
	updateState.message = "Проверка версии…"
	profile := updateState.profile
	updateState.Unlock()
	go downloadUpdate(profile)
	return ""
}
func downloadUpdate(profile string) {
	client := externalClient()
	b, e := metadataGet(client, updateBase+"pulse-update.json", 128*1024)
	if e != nil {
		updateError("Сервер обновлений недоступен")
		return
	}
	var m updateManifest
	if json.Unmarshal(b, &m) != nil {
		updateError("Недействительный список обновления")
		return
	}
	if !newer(m.Version, releaseVersion) {
		updateError("Новой версии нет")
		return
	}
	if !validUpdate(m) {
		updateError("Несовместимый или неполный список обновления")
		return
	}
	stage, e := os.MkdirTemp(profile, "update-")
	if e != nil {
		updateError("Не удалось создать папку обновления")
		return
	}
	done := false
	defer func() {
		if !done {
			os.RemoveAll(stage)
		}
	}()
	for _, f := range runtimeFiles {
		payload, e := metadataGet(client, updateBase+f, 32<<20)
		if e != nil || !strings.EqualFold(digest(payload), m.Files[f]) {
			updateError("Ошибка SHA-256 или загрузки: " + f)
			return
		}
		target := filepath.Join(stage, filepath.FromSlash(f))
		if os.MkdirAll(filepath.Dir(target), 0700) != nil || os.WriteFile(target, payload, 0600) != nil {
			updateError("Не удалось сохранить обновление")
			return
		}
	}
	if e = os.WriteFile(filepath.Join(stage, "pulse-update.json"), b, 0600); e != nil {
		updateError("Не удалось сохранить список обновления")
		return
	}
	updateState.Lock()
	updateState.stage = stage
	updateState.version = m.Version
	updateState.running = false
	updateState.message = "Обновление готово. Подтверди установку при выходе."
	updateState.Unlock()
	done = true
}
func autoUpdateLoop() {
	for {
		mu.Lock()
		enabled := options.AutoUpdates
		mu.Unlock()
		if enabled {
			manualUpdateCheck()
		}
		time.Sleep(6 * time.Hour)
	}
}
func armUpdate() string {
	updateState.Lock()
	defer updateState.Unlock()
	if updateState.stage == "" {
		return "Нет готового обновления"
	}
	updateState.armed = true
	updateState.message = "Установка после выхода из Pulse через трей."
	return ""
}

// The helper is a copy of the running, trusted Pulse binary, not a downloaded
// executable. It waits for the old process and verifies each staged file again.
func finishUpdate() {
	updateState.Lock()
	stage, install, armed := updateState.stage, updateState.install, updateState.armed
	updateState.Unlock()
	if !armed || stage == "" || install == "" {
		return
	}
	exe, e := os.Executable()
	if e != nil || !strings.EqualFold(filepath.Base(exe), "Pulse.exe") {
		return
	}
	data, e := os.ReadFile(exe)
	if e != nil {
		return
	}
	helper := filepath.Join(stage, "Pulse-update-helper.exe")
	if os.WriteFile(helper, data, 0700) != nil {
		return
	}
	cmd := exec.Command(helper, "--apply-update", fmt.Sprint(os.Getpid()), stage, install)
	hide(cmd)
	if e = cmd.Start(); e == nil {
		cmd.Process.Release()
	}
}
