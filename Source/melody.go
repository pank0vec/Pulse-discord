package main

// Melody recognition state. All mutable state here is protected by mu.
// No PCM is persisted or placed in dashboard / Discord messages.
import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const melodyPrefix = "Распознавание по мелодии · БЕТА: "
const melodyMaxSongs = 64
const melodyMaxSegments = 3

type melodyRecord struct {
	Title, Artist string
	Segments      [][]uint64
}
type melodyFile struct {
	Version int
	Records []melodyRecord
}
type melodyTicket struct {
	Key        string
	Generation uint64
}
type melodyResult struct {
	Analysis acousticAnalysis
	Song     result
	At       time.Time
	SongAt   time.Time
}
type melodyRuntime struct {
	Started                     time.Time
	Ticket                      melodyTicket
	Result                      melodyResult
	Status                      string
	Busy, Attempted, OnlineBusy bool
	Cancel                      context.CancelFunc
}

var melody melodyRuntime
var melodyRecords []melodyRecord
var melodyFilePath string
var melodyToken string // session-only; never serialized or returned to the browser
var melodyOnlineLast time.Time
var melodyClock uint64
var melodyFaultUntil time.Time

// Category by itself can be inaccurate for a soundtrack uploaded under Gaming.
// Explicit blockers (speech/tutorial, podcasts, ads, Shorts, stale SPA metadata)
// remain hard blocks. Only a fingerprint or explicit user approval may pass
// category-only exclusions; a weak music-like signal is not enough.
func melodyCategoryOnly(t Track) bool {
	if !ytCategory(t) || (t.Category != "video" && t.Category != "nonmusic") {
		return false
	}
	if spokenVideo.MatchString(t.Title) || betaVideoWords.MatchString(t.Title) || videoFormat.MatchString(t.Title) {
		return false
	}
	return t.Kind != "ad" && t.Kind != "podcast" && t.Kind != "image"
}
func melodyEligibleClass(t Track) bool {
	class, _, _ := betaClassify(t)
	return class != filterVideo || melodyCategoryOnly(t)
}

// Require one fresh playing media candidate and one active mixer process.
// This is best-effort correlation, not an isolated per-tab WASAPI stream.
func melodyCandidateLocked() (Track, string) {
	if !options.MelodyBeta || paused {
		return Track{}, ""
	}
	if time.Now().Before(melodyFaultUntil) {
		return Track{}, "Звуковой анализ недоступен"
	}
	if time.Since(soundSeen) > 3*time.Second || len(sounds) != 1 {
		return Track{}, "Нужен один звучащий источник"
	}
	var list []Track
	for _, t := range candidates() {
		if t.Player == "" || time.Since(t.seen) > 10*time.Second || t.Ended {
			continue
		}
		if t.Source == "Браузер" && !t.Playing {
			continue
		}
		if t.Source == "Windows" && !t.Playing { // only a confirmed Playing OS card
			if t.Kind != "window" {
				continue
			}
		}
		list = append(list, t)
	}
	if len(list) != 1 {
		return Track{}, "Нужен один активный медиаплеер"
	}
	t := list[0]
	if t.Caption || t.Title == "" || options.Muted[identity(t)] || ignoreMatch(t) || t.Source == "Браузер" && options.ActiveOnly && !t.Active || !melodyEligibleClass(t) {
		return Track{}, "Запись исключена из анализа"
	}
	if c, ok := decisions[playback(t)]; ok && !c.Yes {
		return Track{}, "Запись скрыта по твоему выбору"
	}
	a := sounds[0].Player
	if t.Source == "Браузер" {
		if !browserApp.MatchString(a) {
			return Track{}, "Звук не совпадает с браузером"
		}
	} else if !sameApp(a, t.Player) && !matchesProcess(t.Player, a) {
		return Track{}, "Звук не совпадает с плеером"
	}
	return t, "Слушаю звук Windows (10 секунд)"
}
func melodyResetLocked(status string) {
	if melody.Cancel != nil {
		melody.Cancel()
	}
	melodyClock++
	melody = melodyRuntime{Ticket: melodyTicket{Generation: melodyClock}, Status: status}
}
func melodyCaptureTarget() melodyTicket {
	mu.Lock()
	defer mu.Unlock()
	t, why := melodyCandidateLocked()
	if t.Player == "" {
		if melody.Ticket.Key != "" {
			melodyResetLocked(why)
		} else {
			melody.Status = why
		}
		return melody.Ticket
	}
	key := playback(t)
	if melody.Ticket.Key != key {
		melodyResetLocked(why)
		melody.Ticket.Key = key
		melody.Started = time.Now()
	} else if (melody.Result.At.IsZero() && time.Since(melody.Started) > 18*time.Second) || (!melody.Result.At.IsZero() && time.Since(melody.Result.At) > 24*time.Second) {
		melody.Status = "Недостаточно звука из выбранного выхода"
	}
	return melody.Ticket
}
func melodyAudioUnavailable() {
	mu.Lock()
	defer mu.Unlock()
	if options.MelodyBeta {
		melodyFaultUntil = time.Now().Add(4 * time.Second)
		melodyResetLocked("Звуковой анализ недоступен")
	}
}
func melodyEvidence(t Track) (melodyResult, bool) {
	if !options.MelodyBeta || paused {
		return melodyResult{}, false
	}
	if melody.Ticket.Key != playback(t) || melody.Result.At.IsZero() || time.Since(melody.Result.At) > 24*time.Second {
		return melodyResult{}, false
	}
	candidate, _ := melodyCandidateLocked()
	if candidate.Player == "" || playback(candidate) != melody.Ticket.Key {
		return melodyResult{}, false
	}
	return melody.Result, true
}
func melodyWaiting(t Track) bool {
	if !options.MelodyBeta || paused {
		return false
	}
	candidate, _ := melodyCandidateLocked()
	if candidate.Player == "" || playback(candidate) != playback(t) {
		return false
	}
	if melody.Status == "Звуковой анализ недоступен" {
		return false
	}
	if melody.Ticket.Key != playback(t) {
		return true
	}
	if melody.OnlineBusy {
		return true
	}
	_, ok := melodyEvidence(t)
	return !ok && (melody.Started.IsZero() || time.Since(melody.Started) < 18*time.Second)
}

func loadMelodyFile(path string) {
	melodyFilePath = path
	melodyRecords = nil
	f, e := os.Open(path)
	if e != nil {
		return
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 12<<20))
	if e != nil {
		return
	}
	var d melodyFile
	if json.Unmarshal(data, &d) != nil || d.Version != 1 || len(d.Records) > melodyMaxSongs {
		return
	}
	for _, s := range d.Records {
		if clean(s.Title) != s.Title || s.Title == "" || clean(s.Artist) != s.Artist || len(s.Segments) > melodyMaxSegments {
			continue
		}
		var valid [][]uint64
		for _, p := range s.Segments {
			if len(p) < 100 || len(p) > melodyMaxHashes {
				continue
			}
			ok := true
			for _, h := range p {
				if h>>48 != 0 || timeOf(h) > melodyRate*melodySeconds/melodyHop {
					ok = false
					break
				}
			}
			if ok {
				valid = append(valid, p)
			}
		}
		if len(valid) > 0 {
			melodyRecords = append(melodyRecords, melodyRecord{s.Title, s.Artist, valid})
		}
	}
}
func saveMelodyFileLocked() {
	if melodyFilePath == "" {
		return
	}
	b, e := json.Marshal(melodyFile{1, melodyRecords})
	if e != nil {
		return
	}
	f, e := os.CreateTemp(filepath.Dir(melodyFilePath), "melody-*.tmp")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	closeErr := f.Close()
	if e != nil || closeErr != nil || os.Rename(f.Name(), melodyFilePath) != nil {
		logEvent("WARN", "Мелодия", "Не удалось сохранить локальную базу отпечатков")
	}
}
func clearMelodyLibrary() string {
	mu.Lock()
	defer mu.Unlock()
	if melodyFilePath != "" {
		if err := os.Remove(melodyFilePath); err != nil && !os.IsNotExist(err) {
			return "Не удалось удалить базу отпечатков"
		}
	}
	melodyRecords = nil
	melodyResetLocked("")
	forgetHeld()
	return "Локальные отпечатки удалены"
}

// Learn only explicitly confirmed music, authoritative music metadata, or
// actual online matches. Never teach the classifier from its own heuristic.
func rememberMelodyLocked(title, artist string, p acousticAnalysis) {
	title, artist = clean(title), clean(artist)
	if title == "" || p.Active < .65 || len(p.Hashes) < 100 {
		return
	}
	for i := range melodyRecords {
		r := &melodyRecords[i]
		if norm(title) != norm(r.Title) || norm(artist) != norm(r.Artist) {
			continue
		}
		if len(r.Segments) >= melodyMaxSegments {
			return
		}
		for _, segment := range r.Segments {
			if compareLandmarks(p.Hashes, segment).reliable() {
				return
			}
		}
		r.Segments = append(r.Segments, append([]uint64(nil), p.Hashes...))
		saveMelodyFileLocked()
		return
	}
	if len(melodyRecords) >= melodyMaxSongs {
		melodyRecords = melodyRecords[1:]
	}
	melodyRecords = append(melodyRecords, melodyRecord{title, artist, [][]uint64{append([]uint64(nil), p.Hashes...)}})
	saveMelodyFileLocked()
}
func matchMelody(p acousticAnalysis, records []melodyRecord) result {
	if p.Active < .55 {
		return result{}
	}
	var best, other float64
	var hit melodyRecord
	for _, r := range records {
		var score float64
		for _, s := range r.Segments {
			m := compareLandmarks(p.Hashes, s)
			if m.reliable() {
				score = math.Max(score, m.Score)
			}
		}
		if score > best {
			other = best
			best = score
			hit = r
		} else {
			other = math.Max(other, score)
		}
	}
	if best == 0 || other >= best*.75 {
		return result{}
	}
	r := result{Title: hit.Title, Provider: "Локальный отпечаток"}
	r.Artist.Name = hit.Artist
	return r
}
func melodyKnown(t Track) (Track, bool) {
	class, display, _ := betaClassify(t)
	if class == filterMusic && display.Artist != "" {
		return display, true
	}
	if class == filterNormal && t.Artist != "" && t.Title != "" && (t.Kind == "music" || platform(t).Domain != "") {
		return t, true
	}
	if e, ok := cachedTitle(t); options.TitleCheckBeta && ok && foundResult(e.Song) {
		return resolvedRecording(t, e.Song), true
	}
	if cachedVideoMusic(t) {
		e := cache[currentRecognitionKey(t)]
		return resolvedRecording(t, e.Song), true
	}
	return Track{}, false
}

// Called with a fresh PCM buffer owned only by this goroutine. Copy only the
// immutable reference slices; the database may be edited while FFT runs.
func processMelodyWindow(ticket melodyTicket, pcm []float32) {
	defer clear(pcm)
	mu.Lock()
	t, _ := melodyCandidateLocked()
	if ticket != melody.Ticket || t.Player == "" || playback(t) != ticket.Key || melody.Busy {
		mu.Unlock()
		return
	}
	melody.Busy = true
	records := make([]melodyRecord, len(melodyRecords))
	for i, r := range melodyRecords {
		records[i] = melodyRecord{r.Title, r.Artist, append([][]uint64(nil), r.Segments...)}
	}
	mu.Unlock()

	analysis := analyseAcoustic(pcm)
	hit := matchMelody(analysis, records)

	mu.Lock()
	t, _ = melodyCandidateLocked()
	if ticket != melody.Ticket || t.Player == "" || playback(t) != ticket.Key {
		if ticket == melody.Ticket {
			melody.Busy = false
		}
		mu.Unlock()
		return
	}
	melody.Busy = false
	// Never carry an old match indefinitely (one video can contain many songs).
	songAt := time.Time{}
	if foundResult(hit) {
		songAt = time.Now()
	} else if foundResult(melody.Result.Song) && analysis.Active >= .55 && time.Since(melody.Result.SongAt) < 40*time.Second {
		hit = melody.Result.Song
		songAt = melody.Result.SongAt
	}
	melody.Result = melodyResult{Analysis: analysis, Song: hit, At: time.Now(), SongAt: songAt}
	if foundResult(hit) {
		melody.Status = "Совпадение: " + hit.Title
	} else if analysis.LikelyMusic {
		melody.Status = "Звук похож на музыку"
	} else {
		melody.Status = "Мелодия не подтверждена"
	}
	if c, ok := decisions[ticket.Key]; ok && c.Yes {
		rememberMelodyLocked(c.Title, c.Artist, analysis)
	} else if known, ok := melodyKnown(t); ok {
		rememberMelodyLocked(known.Title, known.Artist, analysis)
	}
	// No network by default. Once per continuous playback, no faster than
	// once per 30 s; skip known songs, ambiguous mixed sources and hard blocks.
	_, known := melodyKnown(t)
	manual, decided := decisions[ticket.Key]
	onlineAllowed := !(decided && manual.Yes) && melodyToken != "" && !melody.Attempted && !melody.OnlineBusy && time.Since(melodyOnlineLast) >= 30*time.Second &&
		!known && !foundResult(hit) && analysis.Active >= .65 && t.Kind != "window" && len(pcm) == melodyRate*melodySeconds
	if !onlineAllowed {
		if melody.OnlineBusy {
			melody.Status = "Ищу песню онлайн…"
		}
		mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	melody.Cancel = cancel
	melody.Attempted = true
	melody.OnlineBusy = true
	melodyOnlineLast = time.Now()
	melody.Status = "Ищу песню онлайн…"
	token := melodyToken
	mu.Unlock()

	r, err := recognizeAudD(ctx, externalClient(), "https://api.audd.io/", token, pcm)
	cancel()
	mu.Lock()
	defer mu.Unlock()
	t, _ = melodyCandidateLocked()
	if ticket != melody.Ticket || t.Player == "" || playback(t) != ticket.Key || melodyToken != token {
		return
	}
	melody.OnlineBusy = false
	melody.Cancel = nil
	if err != nil {
		melody.Status = "Онлайн-проверка недоступна (ключ, лимит или сеть)"
		return
	}
	if foundResult(r) {
		melody.Result.Song = r
		melody.Result.At = time.Now()
		melody.Result.SongAt = time.Now()
		melody.Status = "Найдено онлайн: " + r.Title
		rememberMelodyLocked(r.Title, r.Artist.Name, analysis)
	} else {
		melody.Status = "В онлайн-базе совпадение не найдено"
	}
}
func setMelodyOnline(token string) string {
	mu.Lock()
	defer mu.Unlock()
	token = strings.TrimSpace(token)
	if token == "" {
		melodyToken = ""
		melodyResetLocked("")
		return "Онлайн-распознавание выключено"
	}
	if !options.MelodyBeta {
		return "Сначала включи распознавание по мелодии"
	}
	if len(token) > 256 || strings.ContainsAny(token, "\r\n\x00\t ") {
		return "Проверь API-ключ AudD"
	}
	melodyToken = token
	melodyResetLocked("")
	return "Онлайн включено до закрытия Pulse"
}

func melodySnapshotLocked() map[string]any {
	return map[string]any{"status": melody.Status, "online": melodyToken != "", "count": len(melodyRecords), "busy": melody.Busy || melody.OnlineBusy}
}

// WAV in memory only. 10 seconds max, mono, signed PCM. The endpoint and
// credential are not included in URLs/logs. Never accept redirects.
func encodeMelodyWAV(pcm []float32) []byte {
	n := min(len(pcm), melodyRate*melodySeconds)
	var b bytes.Buffer
	b.Grow(44 + n*2)
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	put(uint32(36 + n*2))
	b.WriteString("WAVEfmt ")
	put(uint32(16))
	put(uint16(1))
	put(uint16(1))
	put(uint32(melodyRate))
	put(uint32(melodyRate * 2))
	put(uint16(2))
	put(uint16(16))
	b.WriteString("data")
	put(uint32(n * 2))
	for _, x := range pcm[:n] {
		v := float64(x)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		put(int16(math.Round(math.Max(-1, math.Min(1, v)) * 32767)))
	}
	return b.Bytes()
}
func recognizeAudD(ctx context.Context, client *http.Client, endpoint, token string, pcm []float32) (result, error) {
	if token == "" || len(pcm) != melodyRate*melodySeconds {
		return result{}, errors.New("invalid request")
	}
	wav := encodeMelodyWAV(pcm)
	defer clear(wav)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("api_token", token); err != nil {
		return result{}, err
	}
	f, err := w.CreateFormFile("file", "sample.wav")
	if err != nil {
		return result{}, err
	}
	if _, err = f.Write(wav); err != nil {
		return result{}, err
	}
	if err = w.Close(); err != nil {
		return result{}, err
	}
	defer clear(body.Bytes())
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, &body)
	if err != nil {
		return result{}, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	r, err := client.Do(req)
	if err != nil {
		return result{}, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return result{}, errors.New("recognition request failed")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return result{}, err
	}
	var reply struct {
		Status string
		Result *struct{ Title, Artist string }
	}
	if json.Unmarshal(data, &reply) != nil || reply.Status != "success" {
		return result{}, errors.New("recognition rejected")
	}
	if reply.Result == nil {
		return result{}, nil
	}
	title, artist := clean(reply.Result.Title), clean(reply.Result.Artist)
	if title == "" || artist == "" {
		return result{}, nil
	}
	out := result{Title: title, Provider: "AudD"}
	out.Artist.Name = artist
	return out, nil
}
