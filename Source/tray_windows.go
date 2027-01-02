package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runName = "PulseMusicPresence"
const trayMessage = 0x8000 + 81

func ptr(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func startupMode() string {
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if e != nil {
		return "off"
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(runName)
	exe, _ := os.Executable()
	for _, mode := range []string{"windows", "discord"} {
		if v == startupCommand(exe, mode) {
			return mode
		}
	}
	if v != "" {
		return "old"
	}
	return "off"
}
func setAuto(mode string) string {
	if mode != "off" && mode != "windows" && mode != "discord" {
		return "Неизвестный режим"
	}
	k, _, e := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if e == nil {
		defer k.Close()
		if mode == "off" {
			e = k.DeleteValue(runName)
			if e == registry.ErrNotExist {
				e = nil
			}
		} else {
			exe, _ := os.Executable()
			e = k.SetStringValue(runName, startupCommand(exe, mode))
		}
	}
	if e != nil || startupMode() != mode {
		logEvent("ERROR", "Windows", "Не удалось изменить автозагрузку")
		return "Не удалось изменить автозагрузку Windows"
	}
	logEvent("OK", "Windows", "Автозагрузка · "+map[string]string{"windows": "при входе", "discord": "после запуска Discord", "off": "выключена"}[mode])
	return ""
}
func waitDiscord() bool {
	check := windows.NewLazySystemDLL("kernel32.dll").NewProc("WaitNamedPipeW")
	for startupMode() == "discord" {
		for i := 0; i < 10; i++ {
			p := ptr(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i))
			if ok, _, _ := check.Call(uintptr(unsafe.Pointer(p)), 1); ok != 0 {
				return true
			}
		}
		time.Sleep(4 * time.Second)
	}
	return false
}

type notifyData struct {
	Size               uint32
	Window             uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, Mask        uint32
	Info               [256]uint16
	Version            uint32
	Title              [64]uint16
	InfoFlags          uint32
	GUID               [16]byte
	Balloon            uintptr
}

var shellNotify = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
var common = windows.NewLazySystemDLL("comctl32.dll")
var defSubclass = common.NewProc("DefSubclassProc")
var tray notifyData
var taskbarMsg uintptr
var trayOK bool
var callback = syscall.NewCallback(trayProc)

func showPulse(h uintptr) {
	user.NewProc("ShowWindow").Call(h, 9)
	fitPulseWindow(h)
	user.NewProc("SetForegroundWindow").Call(h)
}
func installTray(h uintptr) bool {
	taskbarMsg, _, _ = user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(ptr("TaskbarCreated"))))
	if ok, _, _ := common.NewProc("SetWindowSubclass").Call(h, callback, 1, 0); ok == 0 {
		return false
	}
	exe, _ := os.Executable()
	path := filepath.Join(filepath.Dir(exe), "Pulse.ico")
	loadIcon := func(metric uintptr) uintptr {
		size, _, _ := user.NewProc("GetSystemMetrics").Call(metric)
		load := user.NewProc("LoadImageW")
		icon, _, _ := load.Call(0, uintptr(unsafe.Pointer(ptr(path))), 1, size, size, 0x10)
		if icon == 0 {
			module, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
			icon, _, _ = load.Call(module, 1, 1, size, size, 0)
		}
		if icon == 0 {
			icon, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
		}
		return icon
	}
	icon := loadIcon(49) // SM_CXSMICON
	user.NewProc("SendMessageW").Call(h, 0x80, 0, icon)
	user.NewProc("SendMessageW").Call(h, 0x80, 1, loadIcon(11)) // SM_CXICON
	tray = notifyData{Size: uint32(unsafe.Sizeof(tray)), Window: h, ID: 1, Flags: 7, Message: trayMessage, Icon: icon}
	tip, _ := syscall.UTF16FromString("Pulse • Музыка в Discord")
	copy(tray.Tip[:], tip)
	ok, _, _ := shellNotify.Call(0, uintptr(unsafe.Pointer(&tray)))
	trayOK = ok != 0
	return trayOK
}

var quitting bool

func trayProc(h, msg, wp, lp, sub, ref uintptr) uintptr {
	if msg == 0x10 && trayOK && !quitting {
		user.NewProc("ShowWindow").Call(h, 0)
		return 0
	}
	if msg == taskbarMsg && msg != 0 {
		ok, _, _ := shellNotify.Call(0, uintptr(unsafe.Pointer(&tray)))
		trayOK = ok != 0
		if !trayOK {
			showPulse(h)
		}
		return 0
	}
	if msg == trayMessage+1 && trayOK {
		if shown, _, _ := visible.Call(h); shown == 0 {
			n := tray
			n.Flags = 16
			n.InfoFlags = 1
			title, _ := syscall.UTF16FromString("Pulse • Это музыка?")
			info, _ := syscall.UTF16FromString("Открой Pulse, чтобы подтвердить трек. Пока он скрыт.")
			copy(n.Title[:], title)
			copy(n.Info[:], info)
			shellNotify.Call(1, uintptr(unsafe.Pointer(&n)))
		}
		return 0
	}
	if msg == trayMessage {
		switch lp {
		case 0x202, 0x203, 0x405:
			showPulse(h)
		case 0x205:
			menu, _, _ := user.NewProc("CreatePopupMenu").Call()
			if menu == 0 {
				return 0
			}
			defer user.NewProc("DestroyMenu").Call(menu)
			mu.Lock()
			off := paused
			mu.Unlock()
			action := "Скрыть в Discord"
			if off {
				action = "Возобновить показ"
			}
			for i, name := range []string{"Открыть Pulse", action, "Выйти из Pulse"} {
				user.NewProc("AppendMenuW").Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(ptr(name))))
			}
			var point [2]int32
			user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&point[0])))
			user.NewProc("SetForegroundWindow").Call(h)
			cmd, _, _ := user.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(point[0]), uintptr(point[1]), 0, h, 0)
			switch cmd {
			case 1:
				showPulse(h)
			case 2:
				mu.Lock()
				setPauseLocked()
				mu.Unlock()
			case 3:
				quitting = true
				user.NewProc("PostMessageW").Call(h, 0x10, 0, 0)
			}
		}
		return 0
	}
	if msg == 2 {
		shellNotify.Call(2, uintptr(unsafe.Pointer(&tray)))
	}
	r, _, _ := defSubclass.Call(h, msg, wp, lp)
	return r
}
