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

const windowTitle = "Pulse 5.15.1 Mods Beta   •   Discord"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--apply-update" {
		applyUpdateHelper(os.Args[2:])
		return
	}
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
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		alert("Не найдена папка локального профиля Windows.")
		return
	}
	profile := filepath.Join(local, "Pulse", "Profile")
	if e := setupProfile(profile); e != nil {
		alert("Не удалось создать локальный профиль Pulse.")
		return
	}
	consent := filepath.Join(profile, "MediaConsent.txt")
	if b, e := os.ReadFile(consent); e != nil || strings.TrimSpace(string(b)) != "allowed-v1" {
		title := ptr("Pulse • Разрешение на обнаружение")
		msg := ptr("Разрешить Pulse читать медиасеансы Windows, заголовки звучащих окон и уровень сигнала? Pulse не записывает звук. При отказе программа завершится. Показ Discord и внешнее распознавание выключены при первом запуске.")
		answer, _, _ := user.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x00000124)
		if answer != 6 {
			return
		}
		if e := os.WriteFile(consent, []byte("allowed-v1"), 0600); e != nil {
			alert("Не удалось сохранить разрешение.")
			return
		}
	}
	paused = true
	logEvent("INFO", "Pulse", "Запущена версия 5.15.1 Mods Beta")
	if auto {
		logEvent("INFO", "Windows", "Запуск через автозагрузку")
	}
	if paused {
		logEvent("INFO", "Pulse", "Показ скрыт при запуске")
	}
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
	if !installWindowMinimum(h) {
		logEvent("WARN", "Windows", "Не удалось ограничить минимальный размер окна")
	}
	fitPulseWindow(h)
	hasTray := installTray(h)
	w.Bind("autoState", startupMode)
	w.Bind("readConsole", getLog)
	w.Bind("uiFailure", uiFailure)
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
	modsRoot := filepath.Join(local, "Pulse", "Mods")
	mods, modsErr := newModStore(modsRoot)
	if modsErr == nil {
		if e := mods.ensureOfficialScene(); e != nil {
			logEvent("WARN", "Модификации", "Не удалось подготовить официальную тему")
		}
		w.Bind("readMods", mods.status)
		w.Bind("activateOfficialScene", mods.activateOfficialScene)
		w.Bind("deactivateOfficialScene", mods.deactivateOfficialScene)
		w.Bind("changeSceneStyle", mods.changeSceneStyle)
		w.Bind("changeSceneCenter", mods.changeSceneCenter)
		w.Bind("changeSceneIcon", mods.changeSceneIcon)
		w.Bind("chooseMod", mods.choose)
		w.Bind("setMascotColor", mods.setMascotColor)
		w.Bind("importModZip", mods.importZip)
		w.Bind("importMascot", mods.importMascot)
		w.Bind("openModsFolder", func() bool { return exec.Command("explorer.exe", modsRoot).Start() == nil })
	} else {
		logEvent("WARN", "Модификации", "Недоступна папка Mods")
	}
	w.Bind("snapshot", snapshot)
	w.Bind("sendTransport", sendTransport)
	w.Bind("openPlayer", openPlayer)
	w.Bind("setVisualStyle", setVisualStyle)
	isIconic := user.NewProc("IsIconic")
	w.Bind("readPulseLevel", func(mode string) [4]float64 {
		if shown, _, _ := visible.Call(h); shown == 0 {
			return [4]float64{}
		}
		if minimized, _, _ := isIconic.Call(h); minimized != 0 {
			return [4]float64{}
		}
		return mixFrame(mode)
	})
	w.Bind("pickSource", pickSource)
	w.Bind("ignoreTrack", ignoreTrack)
	w.Bind("cancelSkip", cancelSkip)
	w.Bind("forgetTrack", func() bool { mu.Lock(); defer mu.Unlock(); forgetHeld(); return true })
	w.Bind("settings", settings)
	w.Bind("melodyOnline", setMelodyOnline)
	w.Bind("melodyPortal", func() bool {
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "https://dashboard.audd.io/").Start() == nil
	})
	w.Bind("clearMelody", clearMelodyLibrary)
	w.Bind("saveAppearance", changeTheme)
	w.Bind("customTheme", customTheme)
	w.Bind("answerTrack", answer)
	alertQuestion = func() { user.NewProc("PostMessageW").Call(h, trayMessage+1, 0, 0) }
	w.Bind("switchSource", switchSource)
	w.Bind("configure", configure)
	w.Bind("removeDiscord", removeDiscord)
	w.Bind("showPair", showPair)
	w.Bind("rotatePair", rotatePair)
	w.Bind("revokePair", revokePair)
	w.Bind("saveCard", saveCard)
	w.Bind("deleteCard", deleteCard)
	w.Bind("selectCard", selectCard)
	w.Bind("checkUpdates", manualUpdateCheck)
	w.Bind("updateStatus", updateSnapshot)
	w.Bind("armUpdate", armUpdate)
	initUpdater(dir, profile)
	go autoUpdateLoop()
	w.Bind("toggle", func() bool { mu.Lock(); defer mu.Unlock(); setPauseLocked(); return paused })
	w.Bind("portal", func() bool {
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "https://discord.com/developers/applications").Start() == nil
	})
	w.Bind("folder", func() bool { return exec.Command("explorer.exe", filepath.Join(dir, "Extension")).Start() == nil })
	http.HandleFunc("/pulse", handle)
	go (&http.Server{ReadTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second}).Serve(l)
	go meterLoop()
	go bassLoop()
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
	finishUpdate()
}
