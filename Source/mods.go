package main

// Pulse Mods API v1: local, declarative packs. No executable files, URLs,
// arbitrary CSS or scripts are loaded. The dashboard receives only typed data.
import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const modFileLimit = 5 * 1024 * 1024
const modPackLimit = 20 * 1024 * 1024
const modManifestLimit = 32 * 1024

var modIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
var modAssetPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$`)

// Reject Windows device aliases and names that Windows normalizes implicitly.
func ordinaryModName(s string) bool {
	if strings.Contains(s, "..") || strings.HasSuffix(s, ".") {
		return false
	}
	stem := strings.ToUpper(strings.SplitN(s, ".", 2)[0])
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CLOCK$":
		return false
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9' {
		return false
	}
	return true
}
func validModID(s string) bool    { return modIDPattern.MatchString(s) && ordinaryModName(s) }
func validModAsset(s string) bool { return modAssetPattern.MatchString(s) && ordinaryModName(s) }

type ModPalette struct {
	BG     string `json:"bg"`
	Panel  string `json:"panel"`
	Text   string `json:"text"`
	Accent string `json:"accent"`
	Radius int    `json:"radius"`
}
type ModCharacter struct {
	Idle     string    `json:"idle"`
	Playing  string    `json:"playing,omitempty"`
	Paused   string    `json:"paused,omitempty"`
	Beat     string    `json:"beat,omitempty"`
	Reaction string    `json:"reaction,omitempty"`
	Size     int       `json:"size,omitempty"`
	Scene    *ModScene `json:"scene,omitempty"`
}
type ModManifest struct {
	API         int           `json:"api"`
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Author      string        `json:"author,omitempty"`
	Description string        `json:"description,omitempty"`
	Mascot      *ModCharacter `json:"mascot,omitempty"`
	Theme       *ModPalette   `json:"theme,omitempty"`
}
type ModSelection struct {
	Mascot       string                      `json:"mascot"`
	Theme        string                      `json:"theme"`
	SideMascot   string                      `json:"sideMascot,omitempty"`
	SidesEnabled *bool                       `json:"sidesEnabled,omitempty"`
	MascotColors map[string]string           `json:"mascotColors,omitempty"`
	ScenePrefs   map[string]ScenePreferences `json:"scenePrefs,omitempty"`
}
type ActiveMascot struct {
	Name          string            `json:"name"`
	Tint          string            `json:"tint,omitempty"`
	SceneSettings *ScenePreferences `json:"sceneSettings,omitempty"`
	ModCharacter
}
type ModsStatus struct {
	Packs    []ModManifest `json:"packs"`
	Selected ModSelection  `json:"selected"`
	Mascot   *ActiveMascot `json:"mascot,omitempty"`
	Sides    *ActiveMascot `json:"sides,omitempty"`
	Theme    *ModPalette   `json:"theme,omitempty"`
	Warnings []string      `json:"warnings"`
}
type ModStore struct {
	root string
	mu   sync.Mutex
}

func newModStore(root string) (*ModStore, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	return &ModStore{root: root}, nil
}
func boundedFile(dir, name string, limit int) ([]byte, error) {
	// Only single-component, regular files. Do not follow links or read arbitrary paths.
	if !validModAsset(name) {
		return nil, errors.New("недопустимое имя файла")
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, errors.New("файл слишком большой или не является обычным файлом")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errors.New("файл слишком большой")
	}
	return b, nil
}
func imageURI(b []byte) (string, error) {
	if len(b) == 0 || len(b) > modFileLimit {
		return "", errors.New("изображение пустое или больше 5 МБ")
	}
	typ := http.DetectContentType(b)
	switch typ {
	case "image/png", "image/jpeg", "image/gif":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 {
			return "", errors.New("повреждённое изображение или размер больше 4096×4096")
		}
	case "image/webp":
		// WebP is decoded by WebView2; its RIFF header gives the canvas size.
		if len(b) < 30 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
			return "", errors.New("повреждённый WebP")
		}
		w, h := 0, 0
		switch string(b[12:16]) {
		case "VP8X":
			w = 1 + int(b[24]) + int(b[25])<<8 + int(b[26])<<16
			h = 1 + int(b[27]) + int(b[28])<<8 + int(b[29])<<16
		case "VP8L":
			if b[20] != 0x2f {
				return "", errors.New("повреждённый WebP")
			}
			w = 1 + int(b[21]) + int(b[22]&0x3f)<<8
			h = 1 + int(b[22]>>6) + int(b[23])<<2 + int(b[24]&0x0f)<<10
		case "VP8 ":
			if b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
				return "", errors.New("повреждённый WebP")
			}
			w = int(b[26]) + int(b[27]&0x3f)<<8
			h = int(b[28]) + int(b[29]&0x3f)<<8
		}
		if w < 1 || h < 1 || w > 4096 || h > 4096 {
			return "", errors.New("недопустимый размер WebP")
		}
	default:
		return "", errors.New("поддерживаются PNG, JPEG, GIF и WebP")
	}
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}
func validLabel(s string, n int) bool {
	return strings.TrimSpace(s) != "" && len([]rune(s)) <= n && !strings.ContainsAny(s, "\r\n\x00")
}
func modParse(b []byte) (ModManifest, error) {
	var m ModManifest
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, fmt.Errorf("mod.json: %w", err)
	}
	if d.Decode(new(any)) != io.EOF {
		return m, errors.New("лишние данные в mod.json")
	}
	if m.API != 1 || !validModID(m.ID) || !validLabel(m.Name, 80) || !validLabel(m.Version, 24) || len([]rune(m.Author)) > 80 || len([]rune(m.Description)) > 400 || m.Mascot == nil && m.Theme == nil {
		return m, errors.New("проверь api=1, id, name, version и наличие mascot или theme")
	}
	if p := m.Theme; p != nil {
		if !colorPattern.MatchString(p.BG) || !colorPattern.MatchString(p.Panel) || !colorPattern.MatchString(p.Text) || !colorPattern.MatchString(p.Accent) || p.Radius < 0 || p.Radius > 32 {
			return m, errors.New("цвета должны быть #RRGGBB, скругление 0–32")
		}
	}
	if c := m.Mascot; c != nil {
		if c.Idle == "" {
			return m, errors.New("готовность: mascot.idle обязателен")
		}
		if c.Size == 0 {
			c.Size = 140
		}
		if c.Size < 64 || c.Size > 220 {
			return m, errors.New("размер персонажа 64–220")
		}
		if c.Reaction == "" {
			c.Reaction = "bounce"
		}
		switch c.Reaction {
		case "bounce", "pulse", "none":
		default:
			return m, errors.New("reaction: bounce, pulse или none")
		}
		for _, asset := range c.Scene.requiredAssets() {
			if !validModAsset(*asset) {
				return m, errors.New("scene: нужны пять локальных изображений")
			}
		}
		for _, asset := range c.Scene.extraAssets() {
			if *asset != "" && !validModAsset(*asset) {
				return m, errors.New("scene: допустимы только локальные изображения")
			}
		}
		for _, s := range []string{c.Idle, c.Playing, c.Paused, c.Beat} {
			if s != "" && !validModAsset(s) {
				return m, errors.New("путь изображения должен быть простым именем файла")
			}
		}
	}
	return m, nil
}
func loadMod(root, id string, withAssets bool) (ModManifest, *ActiveMascot, error) {
	var m ModManifest
	if !validModID(id) {
		return m, nil, errors.New("неверный ID")
	}
	dir := filepath.Join(root, id)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return m, nil, errors.New("папка мода отсутствует или является ссылкой")
	}
	b, err := boundedFile(dir, "mod.json", modManifestLimit)
	if err != nil {
		return m, nil, err
	}
	m, err = modParse(b)
	if err != nil {
		return m, nil, err
	}
	if m.ID != id {
		return m, nil, errors.New("ID должен совпадать с именем папки")
	}
	if m.Mascot == nil {
		return m, nil, nil
	}
	a := &ActiveMascot{Name: m.Name, ModCharacter: *m.Mascot}
	if m.Mascot.Scene != nil {
		copyScene := *m.Mascot.Scene
		a.Scene = &copyScene
	}
	// Validate each asset even for a non-active pack. Deduplicate identical files.
	assets := map[string]string{}
	totalAssetBytes := 0
	for _, s := range append([]*string{&a.Idle, &a.Playing, &a.Paused, &a.Beat}, a.Scene.assets()...) {
		if *s == "" {
			continue
		}
		key := *s
		if data, ok := assets[key]; ok {
			*s = data
			continue
		}
		b, err := boundedFile(dir, key, modFileLimit)
		if err != nil {
			return m, nil, fmt.Errorf("%s: %w", key, err)
		}
		totalAssetBytes += len(b)
		if totalAssetBytes > modPackLimit {
			return m, nil, errors.New("суммарный размер изображений больше 20 МБ")
		}
		data, err := imageURI(b)
		if err != nil {
			return m, nil, fmt.Errorf("%s: %w", key, err)
		}
		assets[key] = data
		*s = data
	}
	if !withAssets {
		return m, nil, nil
	}
	if id == officialSceneID {
		fillOfficialExtraScene(a.Scene)
	}
	return m, a, nil
}
func (s *ModStore) selected() ModSelection {
	var sel ModSelection
	if b, e := boundedFile(s.root, "selection.json", modManifestLimit); e == nil {
		_ = json.Unmarshal(b, &sel)
	}
	if !validModID(sel.Mascot) {
		sel.Mascot = ""
	}
	if !validModID(sel.Theme) {
		sel.Theme = ""
	}
	// Migrate the old combined scene only when the independent setting is absent.
	// Afterwards changing a palette or center mascot can never toggle the sides.
	if sel.SidesEnabled == nil {
		enabled := false
		if sel.Mascot != "" {
			if m, _, err := loadMod(s.root, sel.Mascot, false); err == nil && m.Mascot != nil && m.Mascot.Scene != nil {
				sel.SideMascot, enabled = sel.Mascot, true
			}
		}
		sel.SidesEnabled = &enabled
	}
	if !validModID(sel.SideMascot) {
		sel.SideMascot = ""
		enabled := false
		sel.SidesEnabled = &enabled
	}
	// Local, independent per-character styling; old selection files have no map.
	if len(sel.MascotColors) > 128 {
		sel.MascotColors = nil
	}
	for id, color := range sel.MascotColors {
		if !validModID(id) || !colorPattern.MatchString(color) {
			delete(sel.MascotColors, id)
		} else {
			sel.MascotColors[id] = strings.ToUpper(color)
		}
	}
	if len(sel.ScenePrefs) > 32 {
		sel.ScenePrefs = nil
	}
	cleanScenePrefs(sel.ScenePrefs)
	return sel
}
func (s *ModStore) save(sel ModSelection) error {
	if !sceneSelectionFits(sel) {
		return errors.New("Слишком много сохранённых настроек")
	}
	b, _ := json.MarshalIndent(sel, "", "  ")
	f, e := os.CreateTemp(s.root, ".selection-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), filepath.Join(s.root, "selection.json"))
}
func (s *ModStore) status() ModsStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := ModsStatus{Packs: []ModManifest{}, Warnings: []string{}, Selected: s.selected()}
	entries, e := os.ReadDir(s.root)
	if e != nil {
		out.Warnings = append(out.Warnings, e.Error())
		return out
	}
	sideID := ""
	if out.Selected.SidesEnabled != nil && *out.Selected.SidesEnabled {
		sideID = out.Selected.SideMascot
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validModID(entry.Name()) {
			continue
		}
		id := entry.Name()
		m, a, e := loadMod(s.root, id, id == out.Selected.Mascot || id == sideID)
		if e != nil {
			out.Warnings = append(out.Warnings, id+": "+e.Error())
			continue
		}
		out.Packs = append(out.Packs, m)
		if id == out.Selected.Mascot || id == sideID {
			if a != nil {
				a.Tint = out.Selected.MascotColors[id]
				if a.Scene != nil {
					p := out.Selected.ScenePrefs[id]
					a.SceneSettings = &p
					if b, e := boundedFile(s.root, sceneIconName(id), modFileLimit); e == nil {
						if uri, e := imageURI(b); e == nil {
							a.Scene.Center = uri
						}
					}
				}
			}
			if id == out.Selected.Mascot {
				out.Mascot = a
			}
			if id == sideID && a != nil && a.Scene != nil {
				out.Sides = a
			}
		}
		if id == out.Selected.Theme {
			out.Theme = m.Theme
		}
	}
	if out.Selected.Mascot != "" && out.Mascot == nil {
		out.Warnings = append(out.Warnings, "Выбранный персонаж недоступен")
		out.Selected.Mascot = ""
	}
	if sideID != "" && out.Sides == nil {
		out.Warnings = append(out.Warnings, "Боковые персонажи недоступны")
		enabled := false
		out.Selected.SidesEnabled = &enabled
	}
	if out.Selected.Theme != "" && out.Theme == nil {
		out.Warnings = append(out.Warnings, "Выбранная тема недоступна")
		out.Selected.Theme = ""
	}
	return out
}
func (s *ModStore) choose(kind, id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	sel := s.selected()
	if kind == "all" && id == "" {
		sel.Mascot, sel.Theme = "", ""
		enabled := false
		sel.SidesEnabled = &enabled
	} else {
		if kind != "mascot" && kind != "theme" && kind != "sides" {
			return "Неизвестный тип мода"
		}
		if id != "" {
			m, _, err := loadMod(s.root, id, false)
			if err != nil {
				return err.Error()
			}
			if kind == "mascot" && m.Mascot == nil || kind == "theme" && m.Theme == nil || kind == "sides" && (m.Mascot == nil || m.Mascot.Scene == nil) {
				return "Пакет не содержит этот тип мода"
			}
		}
		switch kind {
		case "mascot":
			sel.Mascot = id
		case "theme":
			sel.Theme = id
		case "sides":
			enabled := id != ""
			sel.SidesEnabled = &enabled
			if enabled {
				sel.SideMascot = id
			}
		}
	}
	if err := s.save(sel); err != nil {
		return "Не удалось сохранить выбор: " + err.Error()
	}
	return ""
}

// Save tint independently of both the selected mascot and theme. Empty
// restores the original image; no PNG/GIF/WebP assets are rewritten.
func (s *ModStore) setMascotColor(id, color string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if color != "" && !colorPattern.MatchString(color) {
		return "Нужен цвет в формате #RRGGBB"
	}
	m, _, err := loadMod(s.root, id, false)
	if err != nil {
		return err.Error()
	}
	if m.Mascot == nil {
		return "Пакет не содержит персонажа"
	}
	sel := s.selected()
	if sel.MascotColors == nil {
		sel.MascotColors = map[string]string{}
	}
	if color == "" {
		delete(sel.MascotColors, id)
	} else {
		if _, ok := sel.MascotColors[id]; !ok && len(sel.MascotColors) >= 128 {
			return "Слишком много сохранённых цветов"
		}
		sel.MascotColors[id] = strings.ToUpper(color)
	}
	if err := s.save(sel); err != nil {
		return "Не удалось сохранить цвет: " + err.Error()
	}
	return ""
}
func decodeModInput(encoded string, max int) ([]byte, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(max) {
		return nil, errors.New("файл слишком большой")
	}
	b, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil || len(b) > max {
		return nil, errors.New("ошибка чтения файла или превышен лимит")
	}
	return b, nil
}
func (s *ModStore) install(files map[string][]byte) (string, error) {
	m, e := modParse(files["mod.json"])
	if e != nil {
		return "", e
	}
	target := filepath.Join(s.root, m.ID)
	if _, e = os.Lstat(target); !os.IsNotExist(e) {
		return "", errors.New("Мод с таким ID уже существует. Удали или переименуй его папку вручную.")
	}
	tmp, e := os.MkdirTemp(s.root, ".import-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(tmp)
	dir := filepath.Join(tmp, m.ID)
	if e = os.Mkdir(dir, 0700); e != nil {
		return "", e
	}
	for name, data := range files {
		if e = os.WriteFile(filepath.Join(dir, name), data, 0600); e != nil {
			return "", e
		}
	}
	if _, _, e = loadMod(tmp, m.ID, false); e != nil {
		return "", e
	}
	if e = os.Rename(dir, target); e != nil {
		return "", e
	}
	return m.ID, nil
}
func extractModZip(b []byte) (map[string][]byte, error) {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return nil, errors.New("некорректный ZIP")
	}
	if len(z.File) > 32 {
		return nil, errors.New("в ZIP не более 32 файлов")
	}
	files := map[string][]byte{}
	seen := map[string]bool{}
	total := 0
	prefix := ""
	found := false
	for _, f := range z.File {
		if f.Name == "mod.json" || strings.HasSuffix(f.Name, "/mod.json") && strings.Count(f.Name, "/") == 1 {
			if found {
				return nil, errors.New("в ZIP должен быть ровно один mod.json")
			}
			prefix = strings.TrimSuffix(f.Name, "mod.json")
			found = true
		}
	}
	if !found {
		return nil, errors.New("в ZIP отсутствует mod.json")
	}
	if prefix != "" && !validModAsset(strings.TrimSuffix(prefix, "/")) {
		return nil, errors.New("недопустимая папка ZIP")
	}
	for _, f := range z.File {
		if f.FileInfo().IsDir() && f.Name == prefix {
			continue
		}
		if !strings.HasPrefix(f.Name, prefix) || !f.Mode().IsRegular() {
			return nil, errors.New("в ZIP разрешены только обычные файлы в папке мода")
		}
		name := strings.TrimPrefix(f.Name, prefix)
		if !validModAsset(name) {
			return nil, errors.New("недопустимый путь ZIP")
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".txt", ".md":
		case ".json":
			if name != "mod.json" {
				return nil, errors.New("разрешён только mod.json")
			}
		default:
			return nil, errors.New("недопустимый тип файла: " + name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, errors.New("дублирование файлов ZIP")
		}
		seen[key] = true
		limit := modFileLimit
		if name == "mod.json" {
			limit = modManifestLimit
		}
		if f.UncompressedSize64 > uint64(limit) {
			return nil, errors.New("файл в ZIP слишком большой")
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		data, e := io.ReadAll(io.LimitReader(r, int64(limit)+1))
		r.Close()
		if e != nil || len(data) > limit {
			return nil, errors.New("ошибка распаковки")
		}
		total += len(data)
		if total > modPackLimit {
			return nil, errors.New("пакет больше 20 МБ после распаковки")
		}
		files[name] = data
	}
	return files, nil
}
func (s *ModStore) importZip(encoded string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, e := decodeModInput(encoded, modPackLimit)
	if e != nil {
		return e.Error()
	}
	files, e := extractModZip(b)
	if e != nil {
		return e.Error()
	}
	_, e = s.install(files)
	if e != nil {
		return e.Error()
	}
	return ""
}
func (s *ModStore) importMascot(name, encoded string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if !validLabel(name, 80) {
		return "Введи имя персонажа (до 80 символов)"
	}
	b, e := decodeModInput(encoded, modFileLimit)
	if e != nil {
		return e.Error()
	}
	if _, e = imageURI(b); e != nil {
		return e.Error()
	}
	ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp", "image/gif": "gif"}[http.DetectContentType(b)]
	var nonce [8]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return e.Error()
	}
	id := "mascot-" + hex.EncodeToString(nonce[:])
	asset := "character." + ext
	m := ModManifest{API: 1, ID: id, Name: name, Version: "1.0", Mascot: &ModCharacter{Idle: asset, Reaction: "bounce", Size: 140}}
	manifest, _ := json.MarshalIndent(m, "", "  ")
	if _, e = s.install(map[string][]byte{"mod.json": manifest, asset: b}); e != nil {
		return e.Error()
	}
	sel := s.selected()
	sel.Mascot = id
	if e = s.save(sel); e != nil {
		return "Персонаж установлен, но не выбран: " + e.Error()
	}
	return ""
}
