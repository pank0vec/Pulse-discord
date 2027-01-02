package main

import (
	"fmt"
	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
	"golang.org/x/sys/windows"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var user = windows.NewLazySystemDLL("user32.dll")
var top = user.NewProc("GetTopWindow")
var nextWindow = user.NewProc("GetWindow")
var visible = user.NewProc("IsWindowVisible")
var caption = user.NewProc("GetWindowTextW")
var imageName = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")

func windowInfo(pid uint32) Session {
	s := Session{State: "Sound", Player: "Приложение"}
	h, e := windows.OpenProcess(0x1000, false, pid)
	if e == nil {
		defer windows.CloseHandle(h)
		buf := make([]uint16, 1024)
		n := uint32(len(buf))
		ok, _, _ := imageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
		if ok != 0 {
			s.Player = filepath.Base(windows.UTF16ToString(buf))
		}
	}
	hwnd, _, _ := top.Call(0)
	for i := 0; i < 2048 && hwnd != 0; i++ {
		var owner uint32
		windows.GetWindowThreadProcessId(windows.HWND(hwnd), &owner)
		if owner == pid {
			if v, _, _ := visible.Call(hwnd); v != 0 {
				buf := make([]uint16, 512)
				caption.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
				if t := clean(windows.UTF16ToString(buf)); t != "" {
					s.Title = t
					break
				}
			}
		}
		hwnd, _, _ = nextWindow.Call(hwnd, 2)
	}
	return s
}

type tap struct {
	pid   uint32
	meter *wca.IAudioMeterInformation
}

func peak(c *wca.IAudioSessionControl, taps *[]tap) uint32 {
	defer c.Release()
	var meter *wca.IAudioMeterInformation
	if c.PutQueryInterface(wca.IID_IAudioMeterInformation, &meter) != nil || meter == nil {
		return 0
	}
	retain := false
	defer func() {
		if !retain {
			meter.Release()
		}
	}()
	var level float32
	if meter.GetPeakValue(&level) != nil || (taps == nil && level < 0.0001) {
		return 0
	}
	var ctrl *wca.IAudioSessionControl2
	if c.PutQueryInterface(wca.IID_IAudioSessionControl2, &ctrl) != nil || ctrl == nil {
		return 0
	}
	defer ctrl.Release()
	var id uint32
	ctrl.GetProcessId(&id)
	if taps != nil && id != 0 {
		retain = true
		*taps = append(*taps, tap{id, meter})
	}
	if level < 0.0001 {
		return 0
	}
	return id
}
func device(d *wca.IMMDevice, ids map[uint32]bool, taps *[]tap) bool {
	defer d.Release()
	var m *wca.IAudioSessionManager2
	hr, _, _ := syscall.SyscallN(d.VTable().Activate, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(wca.IID_IAudioSessionManager2)), 23, 0, uintptr(unsafe.Pointer(&m)))
	if hr != 0 || m == nil {
		return false
	}
	defer m.Release()
	var list *wca.IAudioSessionEnumerator
	if m.GetSessionEnumerator(&list) != nil || list == nil {
		return false
	}
	defer list.Release()
	var n int
	if list.GetCount(&n) != nil {
		return false
	}
	for j := 0; j < n; j++ {
		var c *wca.IAudioSessionControl
		if list.GetSession(j, &c) == nil && c != nil {
			if id := peak(c, taps); id != 0 {
				ids[id] = true
			}
		}
	}
	return true
}
func scanAudio(en *wca.IMMDeviceEnumerator, taps *[]tap, names map[uint32]string) ([]Session, bool) {
	var devices *wca.IMMDeviceCollection
	if en.EnumAudioEndpoints(0, 1, &devices) != nil || devices == nil {
		return nil, false
	}
	defer devices.Release()
	ids := map[uint32]bool{}
	var count uint32
	devices.GetCount(&count)
	ok := false
	for i := uint32(0); i < count; i++ {
		var d *wca.IMMDevice
		if devices.Item(i, &d) == nil && d != nil {
			if device(d, ids, taps) {
				ok = true
			}
		}
	}
	var list []Session
	for id := range ids {
		session := windowInfo(id)
		names[id] = session.Player
		list = append(list, session)
	}
	return list, ok
}
func meterLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, 0); err != nil {
		fault("Микшер", "Не удалось инициализировать COM", err)
		return
	}
	defer ole.CoUninitialize()
	var en *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, 23, wca.IID_IMMDeviceEnumerator, &en); err != nil || en == nil {
		fault("Микшер", "Не удалось открыть список аудиоустройств", err)
		return
	}
	defer en.Release()
	for {
		var taps []tap
		var collect *[]tap
		if visualTarget() != "" {
			collect = &taps
		}
		names := map[uint32]string{}
		list, ok := scanAudio(en, collect, names)
		mu.Lock()
		if ok {
			meterSeen = time.Now()
			sounds = list
			soundSeen = time.Now()
		}
		mu.Unlock()
		if !ok {
			logEvent("ERROR", "Микшер", "Не удалось получить аудиосеансы Windows")
		}
		var maxLevel float32
		deadline := time.Now().Add(time.Second)
		for len(taps) > 0 && time.Now().Before(deadline) {
			target := visualTarget()
			if target == "" {
				break
			}
			for _, v := range taps {
				var level float32
				if v.meter.GetPeakValue(&level) != nil || level < 0.0001 {
					continue
				}
				if _, ok := names[v.pid]; !ok {
					names[v.pid] = windowInfo(v.pid).Player
				}
				if level > maxLevel {
					maxLevel = level
				}
				visualSample(target, names[v.pid], level)
			}
			time.Sleep(25 * time.Millisecond)
		}
		for _, v := range taps {
			v.meter.Release()
		}
		trace("Микшер", fmt.Sprintf("Активных процессов %d · измерителей %d · общий пик %.1f%%", len(list), len(taps), maxLevel*100))
		time.Sleep(time.Until(deadline))
	}
}
