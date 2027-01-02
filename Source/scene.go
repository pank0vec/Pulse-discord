package main

import (
	"embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// A scene remains declarative: the only data provided by a mod are local images.
type ModScene struct {
	OverviewLeft    string `json:"overviewLeft"`
	OverviewRight   string `json:"overviewRight"`
	ConsoleLeft     string `json:"consoleLeft"`
	ConsoleRight    string `json:"consoleRight"`
	Center          string `json:"center"`
	SourcesLeft     string `json:"sourcesLeft,omitempty"`
	SourcesRight    string `json:"sourcesRight,omitempty"`
	SettingsLeft    string `json:"settingsLeft,omitempty"`
	SettingsRight   string `json:"settingsRight,omitempty"`
	AppearanceLeft  string `json:"appearanceLeft,omitempty"`
	AppearanceRight string `json:"appearanceRight,omitempty"`
}

func (s *ModScene) requiredAssets() []*string {
	if s == nil {
		return nil
	}
	return []*string{&s.OverviewLeft, &s.OverviewRight, &s.ConsoleLeft, &s.ConsoleRight, &s.Center}
}
func (s *ModScene) extraAssets() []*string {
	if s == nil {
		return nil
	}
	return []*string{&s.SourcesLeft, &s.SourcesRight, &s.SettingsLeft, &s.SettingsRight, &s.AppearanceLeft, &s.AppearanceRight}
}
func (s *ModScene) assets() []*string {
	return append(s.requiredAssets(), s.extraAssets()...)
}

// Old official installations get missing built-in poses from this release,
// without modifying their local manifest, images, palette or preferences.
func fillOfficialExtraScene(s *ModScene) {
	if s == nil {
		return
	}
	names := []string{"sources-left.png", "sources-right.png", "settings-left.png", "settings-right.png", "appearance-left.png", "appearance-right.png"}
	for i, dest := range s.extraAssets() {
		if *dest != "" {
			continue
		}
		if b, e := officialSceneAssets.ReadFile("official_scene/" + names[i]); e == nil {
			if uri, e := imageURI(b); e == nil {
				*dest = uri
			}
		}
	}
}

type SceneStyle struct {
	Color string `json:"color,omitempty"`
	Size  int    `json:"size"`
	Glow  int    `json:"glow"`
}
type ScenePreferences struct {
	Styles     map[string]SceneStyle `json:"styles,omitempty"`
	CenterMode string                `json:"centerMode,omitempty"`
}

func sceneSlot(slot string) bool {
	switch slot {
	case "overviewLeft", "overviewRight", "consoleLeft", "consoleRight", "center", "sourcesLeft", "sourcesRight", "settingsLeft", "settingsRight", "appearanceLeft", "appearanceRight":
		return true
	}
	return false
}
func validSceneStyle(v SceneStyle) bool {
	return (v.Color == "" || colorPattern.MatchString(v.Color)) && v.Size >= 50 && v.Size <= 100 && v.Glow >= 0 && v.Glow <= 20
}
func cleanScenePrefs(p map[string]ScenePreferences) {
	for id, v := range p {
		if !validModID(id) {
			delete(p, id)
			continue
		}
		if v.CenterMode != "icon" && v.CenterMode != "visualizer" {
			v.CenterMode = ""
		}
		for slot, style := range v.Styles {
			if !sceneSlot(slot) || !validSceneStyle(style) {
				delete(v.Styles, slot)
			} else {
				style.Color = strings.ToUpper(style.Color)
				v.Styles[slot] = style
			}
		}
		p[id] = v
	}
}
func (s *ModStore) sceneExists(id string) string {
	m, _, err := loadMod(s.root, id, false)
	if err != nil {
		return err.Error()
	}
	if m.Mascot == nil || m.Mascot.Scene == nil {
		return "В пакете нет боковых персонажей"
	}
	return ""
}
func (s *ModStore) changeSceneStyle(id, slot, color string, size, glow int, reset bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if msg := s.sceneExists(id); msg != "" {
		return msg
	}
	style := SceneStyle{Color: strings.ToUpper(color), Size: size, Glow: glow}
	if !sceneSlot(slot) || (!reset && !validSceneStyle(style)) {
		return "Неверные параметры оформления"
	}
	sel := s.selected()
	if sel.ScenePrefs == nil {
		sel.ScenePrefs = map[string]ScenePreferences{}
	}
	if _, ok := sel.ScenePrefs[id]; !ok && len(sel.ScenePrefs) >= 32 {
		return "Слишком много сохранённых тем"
	}
	p := sel.ScenePrefs[id]
	if p.Styles == nil {
		p.Styles = map[string]SceneStyle{}
	}
	if reset {
		delete(p.Styles, slot)
	} else {
		p.Styles[slot] = style
	}
	sel.ScenePrefs[id] = p
	if err := s.save(sel); err != nil {
		return err.Error()
	}
	return ""
}
func (s *ModStore) changeSceneCenter(id, mode string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if msg := s.sceneExists(id); msg != "" {
		return msg
	}
	if mode != "icon" && mode != "visualizer" {
		return "Неверный вид центра"
	}
	sel := s.selected()
	if sel.ScenePrefs == nil {
		sel.ScenePrefs = map[string]ScenePreferences{}
	}
	if _, ok := sel.ScenePrefs[id]; !ok && len(sel.ScenePrefs) >= 32 {
		return "Слишком много сохранённых тем"
	}
	p := sel.ScenePrefs[id]
	p.CenterMode = mode
	sel.ScenePrefs[id] = p
	if err := s.save(sel); err != nil {
		return err.Error()
	}
	return ""
}
func sceneIconName(id string) string { return "scene-icon-" + id + ".png" }
func (s *ModStore) changeSceneIcon(id, encoded string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if msg := s.sceneExists(id); msg != "" {
		return msg
	}
	name := sceneIconName(id)
	if encoded == "" {
		if err := os.Remove(filepath.Join(s.root, name)); err != nil && !os.IsNotExist(err) {
			return err.Error()
		}
		return ""
	}
	b, err := decodeModInput(encoded, modFileLimit)
	if err != nil {
		return err.Error()
	}
	if _, err = imageURI(b); err != nil {
		return err.Error()
	}
	tmp, err := os.CreateTemp(s.root, ".scene-icon-")
	if err != nil {
		return err.Error()
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err != nil {
		tmp.Close()
		return err.Error()
	}
	if err = tmp.Close(); err != nil {
		return err.Error()
	}
	if err = os.Rename(tmp.Name(), filepath.Join(s.root, name)); err != nil {
		return err.Error()
	}
	return ""
}

const officialSceneID = "pulse-official-sides"

//go:embed official_scene/*
var officialSceneAssets embed.FS

func (s *ModStore) ensureOfficialScene() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, _, e := loadMod(s.root, officialSceneID, false); e == nil {
		return nil
	}
	if _, e := os.Lstat(filepath.Join(s.root, officialSceneID)); !os.IsNotExist(e) {
		if e != nil {
			return e
		}
		return errors.New("Повреждена папка официальной темы")
	}
	files := map[string][]byte{}
	entries, e := officialSceneAssets.ReadDir("official_scene")
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		b, e := officialSceneAssets.ReadFile("official_scene/" + entry.Name())
		if e != nil {
			return e
		}
		files[entry.Name()] = b
	}
	_, e = s.install(files)
	return e
}

// These bindings now control only the official side images, not the theme or player.
func (s *ModStore) activateOfficialScene() string {
	if e := s.ensureOfficialScene(); e != nil {
		return e.Error()
	}
	return s.choose("sides", officialSceneID)
}

func (s *ModStore) deactivateOfficialScene() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	sel := s.selected()
	if sel.SideMascot != officialSceneID {
		return ""
	}
	enabled := false
	sel.SidesEnabled = &enabled
	if e := s.save(sel); e != nil {
		return e.Error()
	}
	return ""
}

// Prevent preferences from growing beyond the bounded selection file.
func sceneSelectionFits(sel ModSelection) bool {
	b, e := json.MarshalIndent(sel, "", "  ")
	return e == nil && len(b) <= modManifestLimit
}
