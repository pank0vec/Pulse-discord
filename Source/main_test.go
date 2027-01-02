package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPulse(t *testing.T) {
	oldOpts, oldPair := options, pairCode
	oldBrowser, oldSystem := browserOn, systemOn
	defer func() {
		options, pairCode = oldOpts, oldPair
		browserOn, systemOn = oldBrowser, oldSystem
		tabs = map[string]Track{}
		pc = Track{}
		forgetHeld()
		paused = false
	}()
	options.Mode = "browser"
	browserOn = true
	pairCode = strings.Repeat("a", 32)

	pc = Track{Title: "PC", Source: "Windows", Kind: "music", Artist: "Artist", seen: time.Now()}
	request := func(o, s string) int {
		r := httptest.NewRequest("POST", "http://127.0.0.1:39764/pulse", strings.NewReader(s))
		r.Header.Set("Origin", o)
		r.Header.Set("X-Pulse", "1")
		r.Header.Set("X-Pulse-Key", pairCode)
		w := httptest.NewRecorder()
		handle(w, r)
		return w.Code
	}
	if request("https://example.com", "{}") != 403 {
		t.Fatal()
	}
	request(origin, `{"active":true,"kind":"audio","player":"open.spotify.com","tab":"1-0","title":"  Трек ","artist":"Группа","duration":120,"position":20}`)
	if current().Title != "Трек" {
		t.Fatal()
	}
	var buf bytes.Buffer
	send(&buf, 1, activity(current()))
	p, e := read(&buf)
	if e != nil || p.op != 1 || !strings.Contains(string(p.body), `"type":2`) || !strings.Contains(string(p.body), "timestamps") {
		t.Fatal()
	}
	request(origin, `{"action":"toggle"}`)
	if activity(current()) != nil {
		t.Fatal()
	}
	request(origin, `{"action":"toggle"}`)
	if !paused {
		t.Fatal("extension re-enabled publication")
	}
	setPauseLocked()
	request(origin, `{"active":true,"kind":"audio","player":"open.spotify.com","tab":"2-0","title":"Другой","artist":"Group"}`)
	request(origin, `{"active":true,"kind":"audio","player":"open.spotify.com","tab":"1-0","title":"Трек","artist":"Группа"}`)
	if current().Title != "Другой" {
		t.Fatal("unstable tab")
	}
	request(origin, `{"active":true,"kind":"audio","player":"open.spotify.com","tab":"2-0","title":""}`)
	if current().Title != "Трек" {
		t.Fatal("fallback")
	}
	old := tabs["1-0"]
	old.seen = time.Now().Add(-12 * time.Second)
	tabs["1-0"] = old
	if current().Title != "" {
		t.Fatal("stale tab")
	}
	options.Mode = "windows"
	systemOn = true
	if current().Title != "PC" {
		t.Fatal()
	}
}
func TestDiagnostics(t *testing.T) {

	tabs = map[string]Track{}
	pc = Track{}
	paused = false
	sounds = []Session{{Player: "Player", Title: "Test window", State: "Sound"}}
	soundSeen = time.Now()
	if current().Title != "" {
		t.Fatal("leaked title")
	}
	tabs["x"] = Track{Title: "Tab", Caption: true, seen: time.Now()}
	if current().Title != "" {
		t.Fatal("caption leaked")
	}
	pc = Track{Title: "Song", Artist: "Artist", Kind: "music", Source: "Windows", seen: time.Now()}
	paused = true
	if current().Title != "" || snapshot()["track"].(Track).Title != "Song" {
		t.Fatal("pause")
	}
	paused = false
	sounds = nil
	tabs = map[string]Track{}
	pc = Track{}
}
func TestLocalDiscord(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(10 * time.Second))
	dial = func(string) (io.ReadWriteCloser, error) { return a, nil }
	pc = Track{Title: "Track", Artist: "Artist", Kind: "music", Source: "Windows", seen: time.Now()}
	ended := make(chan bool)
	go func() { connect("123456789012345678"); close(ended) }()
	if p, e := read(b); e != nil || p.op != 0 {
		t.Fatal("handshake")
	}
	send(b, 1, map[string]string{"evt": "READY"})
	p, e := read(b)
	if e != nil || !bytes.Contains(p.body, []byte("Track")) {
		t.Fatal("track")
	}
	var msg struct{ Nonce string }
	json.Unmarshal(p.body, &msg)
	send(b, 1, map[string]string{"cmd": "SET_ACTIVITY", "nonce": msg.Nonce})
	send(b, 3, []byte("ping"))
	read(b)
	if snapshot()["accepted"] != "Track" {
		t.Fatal("ack")
	}
	mu.Lock()
	saved := pc
	pc = Track{seen: time.Now()}
	mu.Unlock()
	p, e = read(b)
	if e != nil || !bytes.Contains(p.body, []byte("Пауза")) || bytes.Contains(p.body, []byte("timestamps")) {
		t.Fatal("paused presence", e, string(p.body))
	}
	json.Unmarshal(p.body, &msg)
	send(b, 1, map[string]string{"cmd": "SET_ACTIVITY", "nonce": msg.Nonce})
	mu.Lock()
	saved.Title = "New track"
	saved.seen = time.Now()
	pc = saved
	mu.Unlock()
	p, e = read(b)
	if e != nil || !bytes.Contains(p.body, []byte("New track")) || bytes.Contains(p.body, []byte("Пауза")) {
		t.Fatal("track change", e, string(p.body))
	}
	json.Unmarshal(p.body, &msg)
	send(b, 1, map[string]string{"cmd": "SET_ACTIVITY", "nonce": msg.Nonce})
	mu.Lock()
	paused = true
	mu.Unlock()
	p, e = read(b)
	if e != nil || !bytes.Contains(p.body, []byte(`"activity":null`)) {
		t.Fatal("clear")
	}
	b.Close()
	<-ended
	paused = false
	pc = Track{}
}
