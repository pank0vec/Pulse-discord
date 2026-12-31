package main

import (
	"bufio"

	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"

	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"strings"
	"sync"
	"time"
	"unicode"
)

const origin = "chrome-extension://gkbaoabokfpfhjadelljagohjfbcjaao"

//go:embed media.ps1
var script string

type Track struct {
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Source      string  `json:"source"`
	Position    float64 `json:"position"`
	Duration    float64 `json:"duration"`
	Tab, Action string
	Idle        bool   `json:"-"`
	LocalArt    string `json:"thumbnail,omitempty"`
	Playing     bool   `json:"playing"`
	Minutes     int
	ThemeIndex  int
	ThemeColor  string
	DecisionID  string    `json:"decisionID"`
	Kind        string    `json:"kind"`
	Active      bool      `json:"active"`
	Cover       string    `json:"-"`
	CatalogID   int64     `json:"-"`
	Art         string    `json:"art"`
	MediaID     string    `json:"mediaID"`
	Caption     bool      `json:"caption"`
	Player      string    `json:"player"`
	Sessions    []Session `json:"sessions,omitempty"`
	seen        time.Time
}

var mu sync.Mutex
var pc Track
var tabs = map[string]Track{}
var selected string
var paused bool
var status = "Ожидание"

func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var b strings.Builder
	for _, c := range s {
		if !unicode.IsControl(c) {
			if b.Len()+len(string(c)) > 120 {
				break
			}
			b.WriteRune(c)
		}
	}
	return b.String()
}
func current() Track {
	if paused {
		return Track{}
	}
	return detected()
}
func detected() Track {
	for key, t := range tabs {
		if time.Since(t.seen) >= 10*time.Second {
			delete(tabs, key)
		}
	}
	return filtered()
}
func handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Host != "127.0.0.1:39764" || r.Header.Get("Origin") != origin || r.Header.Get("X-Pulse") != "1" {
		http.Error(w, "Forbidden", 403)
		return
	}
	var t Track
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&t) != nil {
		http.Error(w, "Invalid", 400)
		return
	}
	mu.Lock()
	defer mu.Unlock()
	browserSeen = time.Now()
	message := ""
	if t.Tab == "" && t.Action == "ignore" {
		message = ignoreLocked(t.DecisionID, t.Minutes)
	}
	if t.Tab == "" && t.Action == "theme" {
		message = themeLocked(t.ThemeIndex, t.ThemeColor)
	}
	if t.Tab == "" && (t.Action == "yes" || t.Action == "no") {
		message = answerLocked(t.DecisionID, t.Action == "yes", t.Title, t.Artist)
	}
	if t.Tab != "" {
		t.Player = clean(t.Player)
		t.Source = "Браузер"
		t.Sessions = nil
		t.LocalArt = ""
		if t.Caption {
			t.Title = ""
		}
		t.Title = clean(t.Title)
		t.Artist = clean(t.Artist)
		t.seen = time.Now()
		if t.Title == "" && !t.Playing {
			if rawDisplay.Tab == t.Tab && t.Position > 0 && held.Title != "" {
				held.Position = t.Position
			}
			delete(tabs, t.Tab)
		} else {
			old, ok := tabs[t.Tab]
			if !ok || old.Title != t.Title || old.Artist != t.Artist {
				selected = t.Tab
			}
			tabs[t.Tab] = t
		}
	} else if t.Action == "toggle" {
		setPauseLocked()
	}
	w.Header().Set("Content-Type", "application/json")
	data := map[string]any{"titles": false}
	if t.Tab == "" && t.Action != "ping" {
		tr, idle := displayTrack(detected())
		data["idle"] = idle
		data["displayID"] = displayID
		tr.Sessions = nil
		data["appearance"] = options.Appearance
		data["track"] = tr
		data["question"] = ask
		data["error"] = message
		data["rich"] = preview(tr)
		data["reason"] = reason
		data["paused"] = paused
		data["status"] = status
	}
	json.NewEncoder(w).Encode(data)
}
func monitor() {
	for {
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", fmt.Sprintf("$ownerId=%d\n", os.Getpid())+script)
		out, e := cmd.StdoutPipe()
		if e != nil {
			return
		}
		hide(cmd)
		if cmd.Start() != nil {
			logEvent("ERROR", "Windows", "Не удалось запустить монитор медиасеансов")
			return
		}
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 65536), 8<<20)
		for sc.Scan() {
			var t Track
			if json.Unmarshal(sc.Bytes(), &t) == nil {
				t.Title = clean(t.Title)
				t.Artist = clean(t.Artist)
				t.seen = time.Now()
				mu.Lock()
				if held.Title != "" && rawDisplay.Source == "Windows" {
					for _, session := range t.Sessions {
						if session.State == "Paused" && session.Player == rawDisplay.Player && session.Title == rawDisplay.Title && session.Duration > 0 && session.Position >= 0 {
							held.Position = math.Min(session.Position, session.Duration)
						}
					}
				}
				pc = t
				mu.Unlock()
			}
		}
		cmd.Wait()
		logEvent("WARN", "Windows", "Повтор подключения через 30 с")
		time.Sleep(30 * time.Second)
	}
}

type packet struct {
	op   uint32
	body []byte
}

func send(w io.Writer, op uint32, data any) error {
	raw, ok := data.([]byte)
	if !ok {
		raw, _ = json.Marshal(data)
	}
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, op)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(raw)))
	_, err := w.Write(append(b, raw...))
	return err
}
func read(r io.Reader) (packet, error) {
	var h [2]uint32
	if binary.Read(r, binary.LittleEndian, &h) != nil || h[1] > 1048576 {
		return packet{}, io.ErrUnexpectedEOF
	}
	p := packet{h[0], make([]byte, h[1])}
	_, err := io.ReadFull(r, p.body)
	return p, err
}
func activity(t Track) any {
	if t.Title == "" {
		return nil
	}
	a := map[string]any{"type": 2, "details": t.Title}
	enrich(a, t)
	if t.Artist != "" {
		a["state"] = t.Artist
	}
	if t.Idle {
		state := "Ⅱ Пауза"
		if t.Duration > 0 {
			state += " · " + timeLabel(t.Position) + " / " + timeLabel(t.Duration)
		}
		if t.Artist != "" {
			state += " · " + t.Artist
		}
		a["state"] = clean(state)
		return a
	}
	if t.Duration > 0 && t.Duration < 86400 && t.Position >= 0 && t.Position < t.Duration {
		start := t.seen.Unix() - int64(t.Position)
		a["timestamps"] = map[string]int64{"start": start, "end": start + int64(t.Duration)}
	}
	return a
}
func report(s string) {
	mu.Lock()
	defer mu.Unlock()
	if status != s {
		status = s
		level := "INFO"
		switch s {
		case "Discord принял трек", "Discord подключён", "Статус очищен":
			level = "OK"
		case "Введи Application ID", "Запусти Discord для Windows":
			level = "WARN"
		case "Жду ответа Discord":
		default:
			level = "ERROR"
		}
		if strings.HasPrefix(s, "Discord •") {
			s = "Клиент отклонил запрос. Проверь подключение."
		}
		logEvent(level, "Discord", s)
	}
}

var clearRequest = make(chan chan bool)
var dial func(string) (io.ReadWriteCloser, error)

func connect(id string) {
	defer func() { mu.Lock(); linked = false; accepted = Track{}; mu.Unlock() }()
	var f io.ReadWriteCloser
	for i := 0; i < 10; i++ {
		f, _ = dial(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i))
		if f != nil {
			break
		}
	}
	if f == nil {
		report("Запусти Discord для Windows")
		return
	}
	defer f.Close()
	if send(f, 0, map[string]any{"v": 1, "client_id": id}) != nil {
		return
	}
	ch := make(chan packet)
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(ch)
		for {
			p, e := read(f)
			if e != nil {
				return
			}
			select {
			case ch <- p:
			case <-done:
				return
			}
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	ready := false
	pending := time.Now()
	var last Track
	var nonce string
	for {
		select {
		case p, ok := <-ch:
			if !ok || p.op == 2 {
				report("Discord закрыл соединение. Проверь Application ID")
				return
			}
			if p.op == 3 {
				if send(f, 4, p.body) != nil {
					return
				}
				continue
			}
			var msg struct {
				Evt, Cmd, Nonce string
				Data            struct{ Message string }
			}
			json.Unmarshal(p.body, &msg)
			if msg.Evt == "ERROR" {
				report("Discord • " + clean(msg.Data.Message))
				return
			}
			if msg.Evt == "READY" {
				ready = true
				mu.Lock()
				linked = true
				mu.Unlock()
				pending = time.Time{}
				report("Discord подключён")
			}
			if msg.Cmd == "SET_ACTIVITY" && nonce != "" && msg.Nonce == nonce {
				mu.Lock()
				accepted = last
				mu.Unlock()
				nonce = ""
				pending = time.Time{}
				if last.Title == "" {
					report("Статус очищен")
				} else {
					report("Discord принял трек")
				}
			}
		case ack := <-clearRequest:
			if ready {
				send(f, 1, map[string]any{"cmd": "SET_ACTIVITY", "args": map[string]any{"pid": os.Getpid(), "activity": nil}, "nonce": "exit"})
			}
			close(ack)
			return
		case <-restart:
			return
		case <-tick.C:
			if !pending.IsZero() && time.Since(pending) > 12*time.Second {
				report("Discord не ответил")
				return
			}
			if !ready || !pending.IsZero() {
				continue
			}
			mu.Lock()
			t := presence()
			mu.Unlock()
			if t.Idle == last.Idle && t.Title == last.Title && t.Artist == last.Artist && t.Source == last.Source && t.Player == last.Player && t.Cover == last.Cover && t.CatalogID == last.CatalogID && t.Art == last.Art && t.MediaID == last.MediaID && int64(t.Duration) == int64(last.Duration) {
				delta := t.seen.Unix() - int64(t.Position) - (last.seen.Unix() - int64(last.Position))
				if (t.Idle && int(t.Position) == int(last.Position)) || (!t.Idle && (t.Duration == 0 || delta < 3 && delta > -3)) {
					continue
				}
			}
			nonce = fmt.Sprint(time.Now().UnixNano())
			if send(f, 1, map[string]any{"cmd": "SET_ACTIVITY", "args": map[string]any{"pid": os.Getpid(), "activity": activity(t)}, "nonce": nonce}) != nil {
				return
			}
			last = t
			report("Жду ответа Discord")
			pending = time.Now()
			if t.Title != "" {
				logEvent("INFO", "Discord", "Отправлены данные трека")
			}
		}
	}
}
