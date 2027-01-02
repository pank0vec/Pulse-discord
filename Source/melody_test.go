package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Deterministic non-musical DSP test signals, not commercial tracks or samples.
func testAcousticProbe(seed int64, seconds int) []float32 {
	rng := rand.New(rand.NewSource(seed))
	pcm := make([]float32, melodyRate*seconds)
	segment := melodyRate / 2
	var freqs [5]float64
	for start := 0; start < len(pcm); start += segment {
		for i := range freqs {
			freqs[i] = 100 + float64(i*310) + rng.Float64()*225
		}
		for j := 0; j < segment && start+j < len(pcm); j++ {
			x := float64(j) / melodyRate
			env := .65 + .35*math.Cos(2*math.Pi*2*x)
			for k, f := range freqs {
				pcm[start+j] += float32((.15 - float64(k)*.012) * env * math.Sin(2*math.Pi*f*x))
			}
		}
	}
	return pcm
}
func isolateMelody(t *testing.T) {
	isolateTitle(t)
	old, oldRecords, oldPath, oldToken, oldLast, oldClock := melody, melodyRecords, melodyFilePath, melodyToken, melodyOnlineLast, melodyClock
	melody = melodyRuntime{}
	melodyRecords = nil
	melodyFilePath = ""
	melodyToken = ""
	melodyOnlineLast = time.Time{}
	melodyClock = 0
	t.Cleanup(func() {
		melody, melodyRecords, melodyFilePath, melodyToken, melodyOnlineLast, melodyClock = old, oldRecords, oldPath, oldToken, oldLast, oldClock
	})
}
func TestAcousticLandmarksDifferentOffsetVolumeNoise(t *testing.T) {
	ref := testAcousticProbe(123, 14)
	a := analyseAcoustic(ref[:melodyRate*10])
	q := append([]float32(nil), ref[melodyRate*3+145:melodyRate*13+145]...)
	rng := rand.New(rand.NewSource(22))
	for i := range q {
		q[i] = q[i]*.37 + float32((rng.Float64()-.5)*.003)
	}
	b := analyseAcoustic(q)
	match := compareLandmarks(b.Hashes, a.Hashes)
	t.Logf("poly=%+v match=%+v", a.LikelyMusic, match)
	if !match.reliable() {
		t.Fatalf("offset and volume match rejected: %+v", match)
	}
	other := analyseAcoustic(testAcousticProbe(44, 10))
	if m := compareLandmarks(other.Hashes, a.Hashes); m.reliable() {
		t.Fatalf("different signal accepted: %+v", m)
	}
	records := []melodyRecord{{"Known recording", "Sample artist", [][]uint64{a.Hashes}}}
	if hit := matchMelody(b, records); hit.Title != "Known recording" {
		t.Fatalf("no matching track: %+v", hit)
	}
	records = append(records, melodyRecord{"Other recording", "Another", [][]uint64{a.Hashes}})
	if foundResult(matchMelody(b, records)) {
		t.Fatal("ambiguous fingerprint accepted")
	}
}
func TestAcousticMusicLikeAndNoise(t *testing.T) {
	a := analyseAcoustic(testAcousticProbe(100, 10))
	t.Logf("test tone mix: active %.2f poly %.2f stable %.2f rhythm %.2f", a.Active, a.Polyphonic, a.Stable, a.Rhythm)
	if !a.LikelyMusic {
		t.Fatal("sustained polyphonic signal not classified")
	}
	silence := make([]float32, melodyRate*10)
	if analyseAcoustic(silence).LikelyMusic {
		t.Fatal("silence is music")
	}
	rng := rand.New(rand.NewSource(2))
	for i := range silence {
		silence[i] = float32(rng.Float64()*.4 - .2)
	}
	if a := analyseAcoustic(silence); a.LikelyMusic {
		t.Fatal("noise classified as music")
	}
	// Speech-like single varying harmonic source, with pauses (not a voice recording).
	var phase float64
	for i := range silence {
		t := float64(i) / melodyRate
		f := 115 + 35*math.Sin(2*math.Pi*.9*t) + 13*math.Sin(2*math.Pi*3*t)
		phase += 2 * math.Pi * f / melodyRate
		env := math.Max(0, math.Sin(2*math.Pi*2.7*t))
		silence[i] = float32(env * (.21*math.Sin(phase) + .1*math.Sin(2*phase) + .06*math.Sin(3*phase) + .04*math.Sin(4*phase)))
	}
	if a := analyseAcoustic(silence); a.LikelyMusic {
		t.Fatal("monophonic speech-like signal classified as music")
	}
}
func TestMelodySamplerAndWAV(t *testing.T) {
	var s melodySampler
	s.reset(48000, 2)
	packet := make([]float32, 480*2)
	for i := range packet {
		packet[i] = .25
	}
	for i := 0; i < 1000; i++ {
		s.feed(packet, 480, false)
	}
	if len(s.samples) != melodyRate*10 || math.Abs(float64(s.samples[20])-.25) > .001 {
		t.Fatal("sample rate/length wrong")
	}
	b := encodeMelodyWAV(s.samples)
	if string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || binary.LittleEndian.Uint32(b[24:28]) != melodyRate || len(b) != 44+melodyRate*20 {
		t.Fatal("invalid 10 s WAV")
	}
}
func TestAudDRequestMock(t *testing.T) {
	pcm := testAcousticProbe(10, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RawQuery != "" {
			t.Error("wrong request")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			http.Error(w, "bad", 400)
			return
		}
		if r.FormValue("api_token") != "test-key" {
			t.Error("missing key")
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		if len(b) != 44+melodyRate*20 || !bytes.Equal(b[:4], []byte("RIFF")) {
			t.Error("wrong audio window")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"success","result":{"title":"Detected song","artist":"Detected artist"}}`)
	}))
	defer srv.Close()
	r, err := recognizeAudD(context.Background(), srv.Client(), srv.URL, "test-key", pcm)
	if err != nil || r.Title != "Detected song" || r.Artist.Name != "Detected artist" || r.Provider != "AudD" {
		t.Fatalf("reply %+v %v", r, err)
	}
}
func melodyTestTarget() Track {
	s := titleTestSong()
	s.Category = ""
	s.Duration = 195
	return s
}
func TestMelodyGuardAndIsolation(t *testing.T) {
	isolateMelody(t)
	options.MelodyBeta = true
	options.NoWarnings = true
	options.SongQuestionBeta = true
	s := melodyTestTarget()
	tabs[s.Tab] = s
	sounds = []Session{{Player: "brave.exe"}}
	soundSeen = time.Now()
	ticket := melodyCaptureTarget()
	if ticket.Key != playback(s) {
		t.Fatal("no eligible target")
	}
	if got := presence(); got.Title != "" || ask.ID != "" || !strings.HasPrefix(reason, melodyPrefix) {
		t.Fatalf("pending leaked %+v %s", got, reason)
	}
	melody.Result = melodyResult{Analysis: acousticAnalysis{Active: 1, LikelyMusic: true}, At: time.Now()}
	if p := presence(); p.Title != s.Title || betaHidden(s) {
		t.Fatalf("music-like signal failed: %+v", p)
	}
	// It is not safe to publish a heuristic match when another process plays.
	sounds = append(sounds, Session{Player: "chat.exe"})
	if p := presence(); p.Title != "" || !betaHidden(s) {
		t.Fatal("mixed source published")
	}
	sounds = sounds[:1]
	soundSeen = time.Now()
	melodyCaptureTarget()
	s.Category = "video"
	tabs[s.Tab] = s
	if p := presence(); p.Title != "" {
		t.Fatal("category-only video bypassed by heuristic")
	}
	r := result{Title: "Recognized by audio", Provider: "AudD"}
	r.Artist.Name = "Artist"
	melody.Result = melodyResult{Song: r, At: time.Now()}
	if p := presence(); p.Title != r.Title || p.Artist != r.Artist.Name {
		t.Fatalf("fingerprint didn't override category-only hint: %+v", p)
	}
	s.Category = "shorts"
	tabs[s.Tab] = s
	if p := presence(); p.Title != "" || ask.ID != "" {
		t.Fatal("Shorts bypassed")
	}
	s.Category = "video"
	s.Title = "Reaction to song"
	tabs[s.Tab] = s
	if p := presence(); p.Title != "" || ask.ID != "" {
		t.Fatal("explicit reaction bypassed")
	}
	s.Title = "New recording"
	s.Category = ""
	s.MediaID = "zYXwvUTsrQp"
	tabs[s.Tab] = s
	if p := presence(); p.Title != "" {
		t.Fatal("stale audio result applied to new video")
	}
}
func TestMelodyPreferenceAndLearning(t *testing.T) {
	isolateMelody(t)
	old := settingsFile
	t.Cleanup(func() { settingsFile = old })
	settingsFile = filepath.Join(t.TempDir(), "Preferences.json")
	os.WriteFile(settingsFile, []byte(`{"Mode":"browser","BackgroundPrefsV1":true}`), 0600)
	loadPrefs()
	if options.MelodyBeta || melodyToken != "" {
		t.Fatal("not opt-in")
	}
	if msg := settings("melodyBeta"); msg != "" {
		t.Fatal(msg)
	}
	loadPrefs()
	if !options.MelodyBeta || options.TitleCheckBeta || options.VideoFilterBeta || options.SongQuestionBeta {
		t.Fatal("not independent")
	}
	if msg := setMelodyOnline("test-only-key"); !strings.Contains(msg, "включено") {
		t.Fatal(msg)
	}
	data, _ := json.Marshal(options)
	if bytes.Contains(data, []byte("test-only-key")) {
		t.Fatal("key persisted")
	}
	melodyFilePath = filepath.Join(t.TempDir(), "MelodyFingerprints.json")
	a := analyseAcoustic(testAcousticProbe(500, 10))
	rememberMelodyLocked("Local recording", "Artist", a)
	if len(melodyRecords) != 1 {
		t.Fatal("no learning")
	}
	b, _ := os.ReadFile(melodyFilePath)
	if bytes.Contains(b, []byte("test-only-key")) || bytes.Contains(b, []byte("PCM")) {
		t.Fatal("sensitive/raw data stored")
	}
	loadMelodyFile(melodyFilePath)
	if got := matchMelody(a, melodyRecords); got.Title != "Local recording" {
		t.Fatal("saved fingerprints don't match")
	}
	if msg := clearMelodyLibrary(); !strings.Contains(msg, "удалены") {
		t.Fatal(msg)
	}
	if _, e := os.Stat(melodyFilePath); !os.IsNotExist(e) || len(melodyRecords) != 0 {
		t.Fatal("clear failed")
	}
	if msg := settings("melodyBeta"); msg != "" {
		t.Fatal(msg)
	}
	if options.MelodyBeta || melodyToken != "" {
		t.Fatal("disable didn't clear token")
	}
}

func TestMelodyControllerLearnsAndRecognizesRenamedRecording(t *testing.T) {
	isolateMelody(t)
	options.MelodyBeta = true
	options.NoWarnings = true
	s := melodyTestTarget()
	s.Category = "music"
	s.Artist = "Known artist"
	s.Title = "Known recording"
	tabs[s.Tab] = s
	sounds = []Session{{Player: "brave.exe"}}
	soundSeen = time.Now()
	ticket := melodyCaptureTarget()
	processMelodyWindow(ticket, testAcousticProbe(922, 10))
	if len(melodyRecords) != 1 {
		t.Fatal("verified music did not teach the local fingerprint database")
	}
	s.Category = "video"
	s.Artist = "Uploader"
	s.Title = "Different uploaded title"
	s.MediaID = "zYXwvUTsrQp"
	tabs[s.Tab] = s
	s.seen = time.Now()
	soundSeen = time.Now()
	newTicket := melodyCaptureTarget()
	if ticket == newTicket {
		t.Fatal("source generation not invalidated")
	}
	processMelodyWindow(ticket, testAcousticProbe(922, 10))
	if p := presence(); p.Title != "" {
		t.Fatal("stale capture accepted")
	}
	processMelodyWindow(newTicket, testAcousticProbe(922, 10))
	if p := presence(); p.Title != "Known recording" || p.Artist != "Known artist" || activity(p) == nil {
		t.Fatalf("renamed music not recognized: %+v", p)
	}
}
func TestMelodyTimeoutAndWindowPrivacy(t *testing.T) {
	isolateMelody(t)
	options.MelodyBeta = true
	options.SongQuestionBeta = true
	s := melodyTestTarget()
	tabs[s.Tab] = s
	sounds = []Session{{Player: "brave.exe"}}
	soundSeen = time.Now()
	melodyCaptureTarget()
	melody.Started = time.Now().Add(-20 * time.Second)
	if p := presence(); p.Title != "" || ask.ID == "" {
		t.Fatal("unavailable capture never offered manual confirmation")
	}
	options.Mode = "app"
	options.Target = "vlc.exe"
	tabs = map[string]Track{}
	sounds = []Session{{Player: "vlc.exe", Title: "Private window title"}}
	soundSeen = time.Now()
	win := mixerTrack()
	ticket := melodyCaptureTarget()
	if ticket.Key != playback(win) {
		t.Fatal("window fixture not eligible")
	}
	melody.Result = melodyResult{Analysis: acousticAnalysis{Active: 1, LikelyMusic: true}, At: time.Now()}
	if p := presence(); p.Title != "" {
		t.Fatal("private window caption auto-published on weak audio evidence")
	}
}
