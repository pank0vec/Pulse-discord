package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var pairCode, pairPath string
var pairPattern = regexp.MustCompile("^[0-9a-f]{32}$")
var tabPattern = regexp.MustCompile("^[0-9]+-0$")

func setupProfile(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	settingsFile = filepath.Join(dir, "Preferences.json")
	idPath = filepath.Join(dir, "ApplicationID.txt")
	pairPath = filepath.Join(dir, "Pairing.txt")
	loadPrefs()
	loadMelodyFile(filepath.Join(dir, "MelodyFingerprints.json"))
	if b, e := os.ReadFile(pairPath); e == nil {
		if v := strings.TrimSpace(string(b)); pairPattern.MatchString(v) {
			pairCode = v
		}
	}
	return nil
}
func validPair(key string) bool {
	return pairPattern.MatchString(pairCode) && pairPattern.MatchString(key) && subtle.ConstantTimeCompare([]byte(key), []byte(pairCode)) == 1
}
func browserReceive() bool { return browserOn && options.Mode == "browser" }
func rotatePair() map[string]string {
	mu.Lock()
	defer mu.Unlock()
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return map[string]string{"error": "Не удалось создать код"}
	}
	code := hex.EncodeToString(b[:])
	if e := os.WriteFile(pairPath, []byte(code), 0600); e != nil {
		return map[string]string{"error": "Не удалось сохранить код"}
	}
	pairCode = code
	tabs = map[string]Track{}
	browserBackground = map[string]time.Time{}
	browserSeen = time.Time{}
	if rawDisplay.Source == "Браузер" {
		forgetHeld()
	}
	return map[string]string{"code": code}
}
func showPair() map[string]string {
	mu.Lock()
	defer mu.Unlock()
	return map[string]string{"code": pairCode}
}
func revokePair() string {
	mu.Lock()
	defer mu.Unlock()
	if e := os.Remove(pairPath); e != nil && !os.IsNotExist(e) {
		return "Не удалось удалить код"
	}
	pairCode = ""
	tabs = map[string]Track{}
	browserBackground = map[string]time.Time{}
	browserSeen = time.Time{}
	if rawDisplay.Source == "Браузер" {
		forgetHeld()
	}
	return ""
}
