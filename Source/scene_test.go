package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfficialSceneInstallAndStyle(t *testing.T) {
	root := t.TempDir()
	s, e := newModStore(root)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ensureOfficialScene(); e != nil {
		t.Fatal(e)
	}
	if e = s.ensureOfficialScene(); e != nil {
		t.Fatal(e)
	}
	if st := s.status(); len(st.Packs) != 1 || st.Mascot != nil {
		t.Fatalf("must be installed but opt-in: %+v", st.Selected)
	}
	if msg := s.activateOfficialScene(); msg != "" {
		t.Fatal(msg)
	}
	st := s.status()
	if st.Sides == nil || st.Sides.Scene == nil || st.Mascot != nil || st.Theme != nil {
		t.Fatal("side activation must not activate a theme or center mascot")
	}
	if msg := s.choose("mascot", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.choose("theme", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	sc := st.Sides.Scene
	images := map[string]bool{}
	for _, p := range sc.assets() {
		if !strings.HasPrefix(*p, "data:image/png;base64,") {
			t.Fatal("invalid image")
		}
		images[*p] = true
	}
	if len(images) != 11 {
		t.Fatal("eleven distinct assets expected")
	}
	if msg := s.changeSceneStyle(officialSceneID, "overviewLeft", "#66CCEE", 70, 15, false); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.changeSceneStyle(officialSceneID, "consoleRight", "#FF4499", 90, 2, false); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.changeSceneCenter(officialSceneID, "visualizer"); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.changeSceneStyle(officialSceneID, "overviewLeft", "bad", 70, 5, false); msg == "" {
		t.Fatal("invalid color")
	}
	if msg := s.changeSceneStyle(officialSceneID, "../bad", "#FFFFFF", 70, 5, false); msg == "" {
		t.Fatal("invalid slot")
	}
	if msg := s.changeSceneStyle(officialSceneID, "center", "#FFFFFF", 175, 5, false); msg == "" {
		t.Fatal("invalid size")
	}
	if msg := s.changeSceneStyle(officialSceneID, "center", "#FFFFFF", 75, 30, false); msg == "" {
		t.Fatal("invalid glow")
	}
	icon := base64.StdEncoding.EncodeToString(testModImage(t))
	if msg := s.changeSceneIcon(officialSceneID, icon); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.changeSceneIcon(officialSceneID, base64.StdEncoding.EncodeToString([]byte("<svg/>"))); msg == "" {
		t.Fatal("raw SVG accepted")
	}
	s2, _ := newModStore(root)
	st = s2.status()
	if st.Mascot.Scene.Center != "data:image/png;base64,"+icon {
		t.Fatal("custom icon not saved")
	}
	if st.Mascot.SceneSettings.CenterMode != "visualizer" || st.Mascot.SceneSettings.Styles["overviewLeft"].Color != "#66CCEE" || st.Mascot.SceneSettings.Styles["consoleRight"].Color != "#FF4499" {
		t.Fatal("preferences not persisted")
	}
	if msg := s2.choose("all", ""); msg != "" {
		t.Fatal(msg)
	}
	if msg := s2.activateOfficialScene(); msg != "" {
		t.Fatal(msg)
	}
	if msg := s2.choose("mascot", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	if msg := s2.changeSceneStyle(officialSceneID, "overviewLeft", "", 100, 4, true); msg != "" {
		t.Fatal(msg)
	}
	if msg := s2.changeSceneIcon(officialSceneID, ""); msg != "" {
		t.Fatal(msg)
	}
	st = s2.status()
	if _, ok := st.Mascot.SceneSettings.Styles["overviewLeft"]; ok {
		t.Fatal("left reset failed")
	}
	if st.Mascot.SceneSettings.Styles["consoleRight"].Color != "#FF4499" || st.Mascot.Scene.Center == ("data:image/png;base64,"+icon) {
		t.Fatal("other settings affected or icon not reset")
	}
	if _, e := os.Stat(filepath.Join(root, sceneIconName(officialSceneID))); !os.IsNotExist(e) {
		t.Fatal("icon file remains")
	}
}
func TestSceneRejectMissingAndUnsafeAssets(t *testing.T) {
	b := []byte(`{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png","scene":{"overviewLeft":"cat.png","overviewRight":"cat.png","consoleLeft":"cat.png","consoleRight":"cat.png","center":"../cat.png"}}}`)
	if _, e := modParse(b); e == nil {
		t.Fatal("unsafe scene asset")
	}
	b = []byte(`{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png","scene":{"overviewLeft":"cat.png"}}}`)
	if _, e := modParse(b); e == nil {
		t.Fatal("missing scene assets")
	}
}
func TestMinimumWindowTrack(t *testing.T) {
	w, h := minimumTrack(96, 16, 39, 1920, 1080)
	if w != 916 || h != 659 {
		t.Fatalf("%d %d", w, h)
	}
	w, h = minimumTrack(144, 24, 59, 1920, 1080)
	if w != 1374 || h != 989 {
		t.Fatalf("%d %d", w, h)
	}
	w, h = minimumTrack(192, 32, 78, 1366, 768)
	if w != 1366 || h != 768 {
		t.Fatalf("%d %d", w, h)
	}
}

func TestIndependentSidesSelectionAndMigration(t *testing.T) {
	root := t.TempDir()
	s, _ := newModStore(root)
	if err := s.ensureOfficialScene(); err != nil {
		t.Fatal(err)
	}
	if msg := s.importMascot("Ordinary mascot", base64.StdEncoding.EncodeToString(testModImage(t))); msg != "" {
		t.Fatal(msg)
	}
	centerID := s.selected().Mascot
	if msg := s.choose("theme", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	if st := s.status(); st.Sides != nil || st.Mascot == nil || st.Theme == nil {
		t.Fatal("theme or ordinary mascot triggered sides")
	}
	if msg := s.choose("sides", centerID); msg == "" {
		t.Fatal("non-scene mascot accepted as sides")
	}
	if msg := s.choose("sides", "../outside"); msg == "" {
		t.Fatal("unsafe side ID accepted")
	}
	if msg := s.choose("sides", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	if st := s.status(); st.Sides == nil || st.Mascot == nil || st.Selected.Mascot != centerID || st.Selected.Theme != officialSceneID {
		t.Fatal("side enable changed other selections")
	}
	if msg := s.changeSceneStyle(officialSceneID, "overviewRight", "#AA33CC", 85, 9, false); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.choose("theme", ""); msg != "" {
		t.Fatal(msg)
	}
	if st := s.status(); st.Sides == nil || st.Theme != nil {
		t.Fatal("palette change disabled sides")
	}
	if msg := s.choose("mascot", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.changeSceneCenter(officialSceneID, "icon"); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.choose("sides", ""); msg != "" {
		t.Fatal(msg)
	}
	s2, _ := newModStore(root)
	if st := s2.status(); st.Sides != nil || st.Mascot == nil || st.Mascot.Scene == nil || st.Selected.SideMascot != officialSceneID || *st.Selected.SidesEnabled {
		t.Fatal("side disable did not preserve independent center and remembered selection")
	}
	if msg := s2.choose("sides", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	if st := s2.status(); st.Sides == nil || st.Sides.SceneSettings.Styles["overviewRight"].Color != "#AA33CC" {
		t.Fatal("side preferences lost")
	}
	if msg := s2.choose("all", ""); msg != "" {
		t.Fatal(msg)
	}
	if st := s2.status(); st.Sides != nil || st.Mascot != nil || st.Theme != nil {
		t.Fatal("disable all failed")
	}
	// A file written before the new feature keeps its existing sides, center and palette.
	if err := os.WriteFile(filepath.Join(root, "selection.json"), []byte(`{"mascot":"pulse-official-sides","theme":"pulse-official-sides"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if st := s2.status(); st.Sides == nil || st.Mascot == nil || st.Theme == nil {
		t.Fatal("legacy scene not migrated")
	}
	if msg := s2.choose("sides", ""); msg != "" {
		t.Fatal(msg)
	}
	if st := s2.status(); st.Sides != nil || st.Mascot == nil || st.Theme == nil {
		t.Fatal("legacy explicit disable failed")
	}
	if msg := s2.choose("theme", ""); msg != "" {
		t.Fatal(msg)
	}
	if st := s2.status(); st.Sides != nil || st.Mascot == nil {
		t.Fatal("disabled legacy sides reactivated")
	}
}

func TestExtraPagesLegacyOfficialPack(t *testing.T) {
	root := t.TempDir()
	s, _ := newModStore(root)
	if err := s.ensureOfficialScene(); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, officialSceneID, "mod.json")
	original, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var m ModManifest
	if err = json.Unmarshal(original, &m); err != nil {
		t.Fatal(err)
	}
	m.Version = "2.0"
	for _, asset := range m.Mascot.Scene.extraAssets() {
		if err = os.Remove(filepath.Join(root, officialSceneID, *asset)); err != nil {
			t.Fatal(err)
		}
		*asset = ""
	}
	m.Theme.BG = "#123456"
	legacy, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(manifestPath, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.ensureOfficialScene(); err != nil {
		t.Fatal(err)
	}
	if msg := s.activateOfficialScene(); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.choose("theme", officialSceneID); msg != "" {
		t.Fatal(msg)
	}
	st := s.status()
	if st.Sides == nil || st.Theme == nil || st.Theme.BG != "#123456" || st.Mascot != nil {
		t.Fatal("selection or custom palette lost")
	}
	for _, asset := range st.Sides.Scene.extraAssets() {
		if !strings.HasPrefix(*asset, "data:image/png;base64,") {
			t.Fatal("missing fallback pose")
		}
	}
	for _, slot := range []string{"sourcesLeft", "sourcesRight", "settingsLeft", "settingsRight", "appearanceLeft", "appearanceRight"} {
		if msg := s.changeSceneStyle(officialSceneID, slot, "#33AAEE", 65, 8, false); msg != "" {
			t.Fatal(msg)
		}
	}
	s2, _ := newModStore(root)
	st = s2.status()
	for _, slot := range []string{"sourcesLeft", "sourcesRight", "settingsLeft", "settingsRight", "appearanceLeft", "appearanceRight"} {
		if got := st.Sides.SceneSettings.Styles[slot]; got.Color != "#33AAEE" || got.Size != 65 || got.Glow != 8 {
			t.Fatalf("style lost: %s", slot)
		}
	}
	after, err := os.ReadFile(manifestPath)
	if err != nil || string(after) != string(legacy) {
		t.Fatal("legacy manifest was modified")
	}
}
func TestOptionalSceneAssetsValidation(t *testing.T) {
	b := []byte(`{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png","scene":{"overviewLeft":"cat.png","overviewRight":"cat.png","consoleLeft":"cat.png","consoleRight":"cat.png","center":"cat.png","sourcesLeft":"../bad.png"}}}`)
	if _, err := modParse(b); err == nil {
		t.Fatal("unsafe optional path")
	}
	b = []byte(`{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png","scene":{"overviewLeft":"cat.png","overviewRight":"cat.png","consoleLeft":"cat.png","consoleRight":"cat.png","center":"cat.png"}}}`)
	if _, err := modParse(b); err != nil {
		t.Fatal("backward-compatible scene rejected", err)
	}
}
