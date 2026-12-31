package main

import (
	_ "embed"
	"github.com/Microsoft/go-winio"
	wv "github.com/jchv/go-webview2"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed dashboard.html
var page string

func alert(msg string) {
	title, _ := syscall.UTF16PtrFromString("Pulse")
	body, _ := syscall.UTF16PtrFromString(msg)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 16)
}

const windowTitle = "Pulse 5.1.1 Beta   •   Discord"

func main() {
	runtime.LockOSThread()
	wait := len(os.Args) > 1 && os.Args[1] == "--wait-discord"
	auto := wait || len(os.Args) > 1 && os.Args[1] == "--startup"
	if wait && !waitDiscord() {
		return
	}
	dial = func(path string) (io.ReadWriteCloser, error) {
		timeout := 300 * time.Millisecond
		return winio.DialPipe(path, &timeout)
	}
	hide = func(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
	l, err := net.Listen("tcp", "127.0.0.1:39764")
	if err != nil {
		if auto {
			return
		}
		if existing, _, _ := user.NewProc("FindWindowW").Call(0, uintptr(unsafe.Pointer(ptr(windowTitle)))); existing != 0 {
			showPulse(existing)
			return
		}
		alert("Порт 39764 занят. Закрой предыдущую копию Pulse.")
		return
	}
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	settingsFile = filepath.Join(dir, "Preferences.json")
	loadPrefs()
	paused = options.StartPaused
	logEvent("INFO", "Pulse", "Запущена версия 5.1.1 Beta")
	if auto {
		logEvent("INFO", "Windows", "Запуск через автозагрузку")
	}
	if paused {
		logEvent("INFO", "Pulse", "Показ скрыт при запуске")
	}
	idPath = filepath.Join(dir, "ApplicationID.txt")
	b, _ := os.ReadFile(idPath)
	if id := strings.TrimSpace(string(b)); valid.MatchString(id) {
		appID = id
	}
	w := wv.NewWithOptions(wv.WebViewOptions{DataPath: filepath.Join(os.Getenv("LOCALAPPDATA"), "Pulse", "WebView"), AutoFocus: true, WindowOptions: wv.WindowOptions{Title: windowTitle, Width: 1070, Height: 810, Center: true}})
	if w == nil {
		alert("Установи Microsoft Edge WebView2 Runtime.")
		return
	}
	defer w.Destroy()
	h := uintptr(w.Window())
	hasTray := installTray(h)
	w.Bind("autoState", startupMode)
	w.Bind("readConsole", getLog)
	w.Bind("clearConsole", clearLog)
	w.Bind("exportConsole", exportLog)
	if !hasTray {
		logEvent("WARN", "Windows", "Недоступен системный трей")
	}
	w.Bind("autoSet", setAuto)
	w.Bind("minimizePulse", func() bool {
		if !trayOK {
			return false
		}
		user.NewProc("ShowWindow").Call(h, 0)
		return true
	})
	w.Bind("listen", func() bool {
		mu.Lock()
		t, _ := displayTrack(detected())
		_, link := destination(t)
		mu.Unlock()
		if link == "" {
			return false
		}
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link).Start() == nil
	})
	if auto && !options.ShowOnLogin && hasTray && appID != "" {
		user.NewProc("ShowWindow").Call(h, 0)
	}
	w.Bind("snapshot", snapshot)
	w.Bind("pickSource", pickSource)
	w.Bind("ignoreTrack", ignoreTrack)
	w.Bind("cancelSkip", cancelSkip)
	w.Bind("forgetTrack", func() bool { mu.Lock(); defer mu.Unlock(); forgetHeld(); return true })
	w.Bind("settings", settings)
	w.Bind("saveAppearance", changeTheme)
	w.Bind("answerTrack", answer)
	alertQuestion = func() { user.NewProc("PostMessageW").Call(h, trayMessage+1, 0, 0) }
	w.Bind("switchSource", switchSource)
	w.Bind("configure", configure)
	w.Bind("toggle", func() bool { mu.Lock(); defer mu.Unlock(); setPauseLocked(); return paused })
	w.Bind("portal", func() bool {
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "https://discord.com/developers/applications").Start() == nil
	})
	w.Bind("folder", func() bool { return exec.Command("explorer.exe", filepath.Join(dir, "Extension")).Start() == nil })
	http.HandleFunc("/pulse", handle)
	go (&http.Server{ReadTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second}).Serve(l)
	go meterLoop()
	go monitor()
	go discord()
	w.SetHtml(page)
	w.Run()
	ack := make(chan bool)
	select {
	case clearRequest <- ack:
		select {
		case <-ack:
		case <-time.After(300 * time.Millisecond):
		}
	case <-time.After(100 * time.Millisecond):
	}
}
