package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testModImage(t *testing.T) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	im.Set(2, 2, color.RGBA{150, 90, 250, 255})
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func testModZIP(t *testing.T, files map[string][]byte) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}
func TestModsInstallSelectPersist(t *testing.T) {
	root := t.TempDir()
	s, e := newModStore(root)
	if e != nil {
		t.Fatal(e)
	}
	im := testModImage(t)
	if msg := s.importMascot("Мой персонаж", base64.StdEncoding.EncodeToString(im)); msg != "" {
		t.Fatal(msg)
	}
	state := s.status()
	if len(state.Packs) != 1 || state.Mascot == nil || !strings.HasPrefix(state.Mascot.Idle, "data:image/png;base64,") {
		t.Fatalf("mascot import: %+v", state)
	}
	mascotID := state.Selected.Mascot
	manifest := ModManifest{API: 1, ID: "purple", Name: "Purple", Version: "1.0", Theme: &ModPalette{BG: "#17111F", Panel: "#281C35", Text: "#FFFFFF", Accent: "#AD75FF", Radius: 12}}
	m, _ := json.Marshal(manifest)
	encoded := testModZIP(t, map[string][]byte{"purple/mod.json": m})
	if msg := s.importZip(encoded); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.choose("theme", "purple"); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.importZip(encoded); msg == "" {
		t.Fatal("duplicate accepted")
	}
	second, _ := newModStore(root)
	state = second.status()
	if state.Selected.Mascot != mascotID || state.Selected.Theme != "purple" || state.Theme == nil {
		t.Fatal("selection lost")
	}
	if msg := s.choose("mascot", "purple"); msg == "" {
		t.Fatal("invalid capability accepted")
	}
	if msg := s.choose("all", ""); msg != "" {
		t.Fatal(msg)
	}
	state = s.status()
	if state.Mascot != nil || state.Theme != nil || len(state.Packs) != 2 {
		t.Fatal("disable should keep installed packs")
	}
}
func TestModsRejectUnsafePackages(t *testing.T) {
	s, _ := newModStore(t.TempDir())
	im := testModImage(t)
	m := []byte(`{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png"}}`)
	for name := range map[string]bool{"../bad.png": true, "C:/bad.png": true, "nested/bad.png": true, "payload.js": true, "CON.png": true, "payload.exe": true, "cat.png.": true} {
		b := testModZIP(t, map[string][]byte{"mod.json": m, "cat.png": im, name: im})
		if msg := s.importZip(b); msg == "" {
			t.Fatalf("accepted unsafe file %s", name)
		}
	}
	for _, bad := range []string{`{"api":2,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png"}}`, `{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"../cat.png"}}`, `{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"https://site.test/a.png"}}`, `{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png"},"script":"alert(1)"}`} {
		if msg := s.importZip(testModZIP(t, map[string][]byte{"mod.json": []byte(bad), "cat.png": im})); msg == "" {
			t.Fatalf("accepted %s", bad)
		}
	}
	if msg := s.importZip(testModZIP(t, map[string][]byte{"mod.json": m, "cat.png": []byte(`<svg onload="alert(1)"/>`)})); msg == "" {
		t.Fatal("accepted SVG")
	}
	if len(s.status().Packs) != 0 {
		t.Fatal("invalid pack installed")
	}
}
func TestModsManualFolderAndRecovery(t *testing.T) {
	root := t.TempDir()
	s, _ := newModStore(root)
	dir := filepath.Join(root, "cat")
	os.Mkdir(dir, 0700)
	os.WriteFile(filepath.Join(dir, "mod.json"), []byte(`{"api":1,"id":"cat","name":"Cat","version":"1","mascot":{"idle":"cat.png","playing":"cat.png","beat":"cat.png","reaction":"pulse"}}`), 0600)
	os.WriteFile(filepath.Join(dir, "cat.png"), testModImage(t), 0600)
	if msg := s.choose("mascot", "cat"); msg != "" {
		t.Fatal(msg)
	}
	if st := s.status(); st.Mascot == nil || st.Mascot.Playing == "" || st.Mascot.Reaction != "pulse" {
		t.Fatal("missing state")
	}
	os.Remove(filepath.Join(dir, "cat.png"))
	if st := s.status(); st.Mascot != nil || len(st.Warnings) == 0 {
		t.Fatal("damaged pack should fall back")
	}
}

func TestModsMascotColorsIndependentAndPersistent(t *testing.T) {
	root := t.TempDir()
	s, err := newModStore(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"official", "second"} {
		m := ModManifest{API: 1, ID: id, Name: id, Version: "1.0", Mascot: &ModCharacter{Idle: "idle.png"}, Theme: &ModPalette{BG: "#101010", Panel: "#202020", Text: "#FFFFFF", Accent: "#A177FF", Radius: 12}}
		b, _ := json.Marshal(m)
		if msg := s.importZip(testModZIP(t, map[string][]byte{"mod.json": b, "idle.png": testModImage(t)})); msg != "" {
			t.Fatal(msg)
		}
	}
	if msg := s.setMascotColor("official", "#00ccaa"); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.setMascotColor("second", "#FF4477"); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.setMascotColor("official", "url(bad)"); msg == "" {
		t.Fatal("unsafe tint accepted")
	}
	if msg := s.setMascotColor("../outside", "#FFFFFF"); msg == "" {
		t.Fatal("unsafe ID accepted")
	}
	if msg := s.choose("mascot", "official"); msg != "" {
		t.Fatal(msg)
	}
	if msg := s.choose("theme", "second"); msg != "" {
		t.Fatal(msg)
	}
	st := s.status()
	if st.Mascot == nil || st.Mascot.Tint != "#00CCAA" || st.Theme == nil || st.Theme.Accent != "#A177FF" {
		t.Fatal("tint changed unrelated theme")
	}
	if msg := s.choose("mascot", "second"); msg != "" {
		t.Fatal(msg)
	}
	if st := s.status(); st.Mascot == nil || st.Mascot.Tint != "#FF4477" {
		t.Fatal("second tint not selected")
	}
	if msg := s.choose("all", ""); msg != "" {
		t.Fatal(msg)
	}
	again, _ := newModStore(root)
	if st := again.status(); st.Mascot != nil || st.Theme != nil || len(st.Selected.MascotColors) != 2 {
		t.Fatal("disable deleted stored colors")
	}
	if msg := again.setMascotColor("official", ""); msg != "" {
		t.Fatal(msg)
	}
	if msg := again.choose("mascot", "official"); msg != "" {
		t.Fatal(msg)
	}
	if st := again.status(); st.Mascot == nil || st.Mascot.Tint != "" || st.Selected.MascotColors["second"] != "#FF4477" {
		t.Fatal("reset changed other mascot")
	}
	if msg := again.choose("mascot", "second"); msg != "" {
		t.Fatal(msg)
	}
	if st := again.status(); st.Mascot.Tint != "#FF4477" || !strings.HasPrefix(st.Mascot.Idle, "data:image/png;base64,") {
		t.Fatal("asset or color lost")
	}
}
