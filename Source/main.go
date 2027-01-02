package main

import (
	"bufio"

	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"unicode/utf16"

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
	Partial           bool    `json:"partial,omitempty"`
	Current           bool    `json:"current,omitempty"`
	Title             string  `json:"title"`
	Artist            string  `json:"artist"`
	Source            string  `json:"source"`
	Position          float64 `json:"position"`
	Duration          float64 `json:"duration"`
	Tab, Action       string
	Idle              bool   `json:"-"`
	LocalArt          string `json:"thumbnail,omitempty"`
	Playing           bool   `json:"playing"`
	BackgroundPlaying bool   `json:"backgroundPlaying,omitempty"`
	Ended             bool   `json:"ended"`
	MonitorOK         bool   `json:"monitorOK,omitempty"`
	MonitorError      string `json:"monitorError,omitempty"`
	Card              bool   `json:"card,omitempty"`
	CardType          int    `json:"-"`
	Provider          string `json:"-"`
	ExternalID        string `json:"-"`
	Minutes           int
	ThemeIndex        int
	ThemeColor        string
	DecisionID        string    `json:"decisionID"`
	Category          string    `json:"category,omitempty"`
	Kind              string    `json:"kind"`
	Active            bool      `json:"active"`
	Cover             string    `json:"-"`
	CatalogID         int64     `json:"-"`
	Art               string    `json:"art"`
	MediaID           string    `json:"mediaID"`
	Caption           bool      `json:"caption"`
	Player            string    `json:"player"`
	Sessions          []Session `json:"sessions,omitempty"`
	seen              time.Time
}

var mu sync.Mutex
var pc Track
var tabs = map[string]Track{}
var browserBackground = map[string]time.Time{}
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

// Only fresh, explicitly authorized browser-tab heartbeats can enable
// anonymous background visual feedback. Called with mu held.
func backgroundSound() bool {
	if !browserReceive() || !options.BackgroundReaction {
		return false
	}
	for k, seen := range browserBackground {
		if time.Since(seen) >= 10*time.Second {
			delete(browserBackground, k)
			continue
		}
		return true
	}
	return false
}
func detected() Track {
	for key, seen := range browserBackground {
		if time.Since(seen) >= 10*time.Second {
			delete(browserBackground, key)
		}
	}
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
	mu.Lock()
	defer mu.Unlock()
	if !validPair(r.Header.Get("X-Pulse-Key")) {
		diagnostic("ERROR", "Расширение", "Проверь код подключения расширения", "HTTP 403 · код не принят")
		http.Error(w, "Forbidden", 403)
		return
	}
	var t Track
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&t); err != nil {
		fault("Расширение", "Некорректный формат данных", err)
		http.Error(w, "Invalid", 400)
		return
	}
	browserSeen = time.Now()
	if t.Tab == "" {
		trace("Расширение", "Команда "+clean(t.Action))
	}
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
		if !tabPattern.MatchString(t.Tab) || !browserReceive() {
			http.Error(w, "Forbidden", 403)
			return
		}
		if options.BackgroundReaction && !t.Active && !t.Ended && (t.Playing || t.BackgroundPlaying) {
			browserBackground[t.Tab] = time.Now()
		} else {
			delete(browserBackground, t.Tab)
		}
		if options.ActiveOnly && !t.Active {
			if rawDisplay.Tab == t.Tab {
				forgetHeld()
			}
			t.Title = ""
			t.Playing = false
		}
		if t.Ended {
			if rawDisplay.Tab == t.Tab {
				forgetHeld()
			}
			t.Title = ""
			t.Playing = false
		}
		t.Card = false
		t.CardType = 0
		t.Provider = ""
		t.ExternalID = ""
		traceMedia("Расширение", t)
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
			if rawDisplay.Tab == t.Tab && t.Position >= 0 && held.Title != "" {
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
	} else if t.Action == "toggle" && !paused {
		setPauseLocked()
	}
	w.Header().Set("Content-Type", "application/json")
	data := map[string]any{"titles": false, "receive": browserReceive(), "activeOnly": options.ActiveOnly, "backgroundReaction": options.BackgroundReaction, "configured": valid.MatchString(appID)}
	if t.Tab == "" && t.Action != "ping" {
		tr, idle := displayTrack(detected())
		data["idle"] = idle
		data["displayID"] = displayID
		tr.Sessions = nil
		data["appearance"] = options.Appearance
		data["track"] = tr
		data["question"] = ask
		if message != "" {
			logEvent("ERROR", "Расширение", message)
		}
		data["error"] = message
		data["rich"] = preview(tr)
		data["reason"] = reason
		data["paused"] = paused
		data["status"] = status
	}
	json.NewEncoder(w).Encode(data)
}

var windowsMonitorStatus = "Подключение к системной карточке…"

func encodedPowerShell(source string) string {
	units := utf16.Encode([]rune(source))
	raw := make([]byte, len(units)*2)
	for i, c := range units {
		binary.LittleEndian.PutUint16(raw[i*2:], c)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// Accept only a successful OS media snapshot. Local art never leaves the PC.
func ingestWindowsFrame(t Track) {
	mu.Lock()
	defer mu.Unlock()
	if t.MonitorError != "" {
		if windowsMonitorStatus != t.MonitorError {
			logEvent("WARN", "Windows", t.MonitorError)
		}
		windowsMonitorStatus = t.MonitorError
		pc = Track{}
		return
	}
	t.Title = clean(t.Title)
	t.Artist = clean(t.Artist)
	t.Player = clean(t.Player)
	t.seen = time.Now()
	for i := range t.Sessions {
		t.Sessions[i].Title = clean(t.Sessions[i].Title)
		t.Sessions[i].Artist = clean(t.Sessions[i].Artist)
		t.Sessions[i].Player = clean(t.Sessions[i].Player)
	}
	if held.Title != "" && rawDisplay.Source == "Windows" {
		for _, session := range t.Sessions {
			if session.State == "Stopped" && session.Player == rawDisplay.Player {
				forgetHeld()
				break
			}
			if session.State == "Paused" && session.Player == rawDisplay.Player && session.Title == rawDisplay.Title && session.Duration > 0 && session.Position >= 0 {
				held.Position = math.Min(session.Position, session.Duration)
			}
		}
	}
	traceMedia("Windows", t)
	for _, ss := range t.Sessions {
		trace("GSMTC", fmt.Sprintf("%s · %s · текущий %t · %.1f / %.1f с", ss.Player, ss.State, ss.Current, ss.Position, ss.Duration))
	}
	pc = t
	windowsMonitorStatus = "Системная карточка на связи"
}
func monitorStatus(s string) {
	mu.Lock()
	if windowsMonitorStatus != s {
		logEvent("WARN", "Windows", s)
	}
	windowsMonitorStatus = s
	pc = Track{}
	mu.Unlock()
}
func monitor() {
	for {
		path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		encoded := encodedPowerShell(fmt.Sprintf("$ownerId=%d\n", os.Getpid()) + script)
		cmd := exec.Command(path, "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encoded)
		out, e := cmd.StdoutPipe()
		if e != nil {
			monitorStatus("Не удалось открыть канал медиасеансов")
			time.Sleep(3 * time.Second)
			continue
		}
		errOut, e := cmd.StderrPipe()
		if e != nil {
			out.Close()
			monitorStatus("Ошибка канала PowerShell")
			time.Sleep(3 * time.Second)
			continue
		}
		hide(cmd)
		if e = cmd.Start(); e != nil {
			out.Close()
			errOut.Close()
			fault("PowerShell", "Не удалось запустить монитор", e)
			monitorStatus("Не удалось запустить монитор PowerShell. Повтор через 3 с.")
			time.Sleep(3 * time.Second)
			continue
		}
		go monitorErrors(errOut)
		frames := make(chan Track, 1)
		done := make(chan struct{})
		stop := make(chan struct{})
		go func() {
			defer close(done)
			sc := bufio.NewScanner(out)
			sc.Buffer(make([]byte, 65536), 8<<20)
			for sc.Scan() {
				var t Track
				if err := json.Unmarshal(sc.Bytes(), &t); err != nil {
					fault("Windows", "Не удалось прочитать кадр медиасеанса", err)
					continue
				}
				if t.MonitorOK || t.MonitorError != "" {
					select {
					case frames <- t:
					case <-stop:
						return
					}
				}
			}
			fault("Windows", "Сбой канала медиасеансов", sc.Err())
		}()
		watchdog := time.NewTimer(20 * time.Second)
	readLoop:
		for {
			select {
			case t := <-frames:
				ingestWindowsFrame(t)
				if !watchdog.Stop() {
					select {
					case <-watchdog.C:
					default:
					}
				}
				watchdog.Reset(20 * time.Second)
			case <-done:
				break readLoop
			case <-watchdog.C:
				logEvent("ERROR", "Windows", "Монитор не ответил за 20 секунд. Перезапускаю.")
				_ = cmd.Process.Kill()
				break readLoop
			}
		}
		watchdog.Stop()
		close(stop)
		fault("PowerShell", "Монитор завершился с ошибкой", cmd.Wait())
		monitorStatus("Медиасеансы недоступны. Повтор подключения через 3 с.")
		time.Sleep(3 * time.Second)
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
	if t.Card {
		a := map[string]any{"type": t.CardType, "details": t.Title}
		if t.Artist != "" {
			a["state"] = t.Artist
		}
		return a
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
				select {
				case <-done:
					return
				default:
					fault("Discord", "Связь с Discord прервалась", e)
				}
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
				Data            struct {
					Message string
					Code    int
				}
			}
			if e := json.Unmarshal(p.body, &msg); e != nil {
				fault("Discord", "Ошибка ответа Discord", e)
				continue
			}
			trace("Discord", fmt.Sprintf("Входящий пакет · op=%d cmd=%s evt=%s · %d байт", p.op, msg.Cmd, msg.Evt, len(p.body)))
			if msg.Evt == "ERROR" {
				diagnostic("ERROR", "Discord", "Discord отклонил запрос", fmt.Sprintf("Код %d · %s · %s", msg.Data.Code, msg.Cmd, msg.Data.Message))
				report("Discord • запрос отклонён")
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
			if ready {
				send(f, 1, map[string]any{"cmd": "SET_ACTIVITY", "args": map[string]any{"pid": os.Getpid(), "activity": nil}, "nonce": "disconnect"})
			}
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
			if t.Idle == last.Idle && t.Card == last.Card && t.CardType == last.CardType && t.Provider == last.Provider && t.ExternalID == last.ExternalID && t.Title == last.Title && t.Artist == last.Artist && t.Source == last.Source && t.Player == last.Player && t.Cover == last.Cover && t.CatalogID == last.CatalogID && t.Art == last.Art && t.MediaID == last.MediaID && int64(t.Duration) == int64(last.Duration) {
				delta := t.seen.Unix() - int64(t.Position) - (last.seen.Unix() - int64(last.Position))
				if (t.Idle && int(t.Position) == int(last.Position)) || (!t.Idle && (t.Duration == 0 || delta < 3 && delta > -3)) {
					continue
				}
			}
			nonce = fmt.Sprint(time.Now().UnixNano())
			if err := send(f, 1, map[string]any{"cmd": "SET_ACTIVITY", "args": map[string]any{"pid": os.Getpid(), "activity": activity(t)}, "nonce": nonce}); err != nil {
				fault("Discord", "Не удалось отправить статус", err)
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
