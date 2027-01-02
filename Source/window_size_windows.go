package main

import (
	"syscall"
	"unsafe"
)

type windowRect struct{ Left, Top, Right, Bottom int32 }
type windowPoint struct{ X, Y int32 }
type minMaxInfo struct{ Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize windowPoint }
type pulseMonitorInfo struct {
	Size          uint32
	Monitor, Work windowRect
	Flags         uint32
}

var sizeCallback = syscall.NewCallback(sizeProc)

func installWindowMinimum(hwnd uintptr) bool {
	ok, _, _ := common.NewProc("SetWindowSubclass").Call(hwnd, sizeCallback, 2, 0)
	return ok != 0
}

func sizeProc(hwnd, msg, wparam, lparam, id, ref uintptr) uintptr {
	r, _, _ := defSubclass.Call(hwnd, msg, wparam, lparam)
	if msg == 0x0232 || msg == 0x007E || msg == 0x02E0 { // WM_EXITSIZEMOVE, WM_DISPLAYCHANGE, WM_DPICHANGED
		fitPulseWindow(hwnd)
	}
	if msg != 0x24 || lparam == 0 {
		return r
	} // WM_GETMINMAXINFO
	info := (*minMaxInfo)(unsafe.Pointer(lparam))
	dpi := uintptr(96)
	if proc := user.NewProc("GetDpiForWindow"); proc.Find() == nil {
		if d, _, _ := proc.Call(hwnd); d > 0 {
			dpi = d
		}
	}
	style, _, _ := user.NewProc("GetWindowLongW").Call(hwnd, ^uintptr(15)) // GWL_STYLE=-16
	ex, _, _ := user.NewProc("GetWindowLongW").Call(hwnd, ^uintptr(19))    // GWL_EXSTYLE=-20
	var rect windowRect
	if proc := user.NewProc("AdjustWindowRectExForDpi"); proc.Find() == nil {
		proc.Call(uintptr(unsafe.Pointer(&rect)), style, 0, ex, dpi)
	} else {
		user.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&rect)), style, 0, ex)
	}
	var monitor pulseMonitorInfo
	monitor.Size = uint32(unsafe.Sizeof(monitor))
	mon, _, _ := user.NewProc("MonitorFromWindow").Call(hwnd, 2)
	var ww, wh int
	if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&monitor))); ok != 0 {
		ww = int(monitor.Work.Right - monitor.Work.Left)
		wh = int(monitor.Work.Bottom - monitor.Work.Top)
	}
	w, h := minimumTrack(int(dpi), int(rect.Right-rect.Left), int(rect.Bottom-rect.Top), ww, wh)
	if int(info.MinTrackSize.X) < w {
		info.MinTrackSize.X = int32(w)
	}
	if int(info.MinTrackSize.Y) < h {
		info.MinTrackSize.Y = int32(h)
	}
	return r
}

// Only normal windows are repositioned; Windows owns maximized and minimized states.
func fitPulseWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if minimized, _, _ := user.NewProc("IsIconic").Call(hwnd); minimized != 0 {
		return
	}
	if maximized, _, _ := user.NewProc("IsZoomed").Call(hwnd); maximized != 0 {
		return
	}
	var rect windowRect
	if ok, _, _ := user.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return
	}
	var monitor pulseMonitorInfo
	monitor.Size = uint32(unsafe.Sizeof(monitor))
	mon, _, _ := user.NewProc("MonitorFromWindow").Call(hwnd, 2) // nearest monitor
	if mon == 0 {
		return
	}
	if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&monitor))); ok == 0 {
		return
	}
	x, y, w, h := int(rect.Left), int(rect.Top), int(rect.Right-rect.Left), int(rect.Bottom-rect.Top)
	nx, ny, nw, nh := fitWindowRect(x, y, w, h, int(monitor.Work.Left), int(monitor.Work.Top), int(monitor.Work.Right), int(monitor.Work.Bottom))
	if nx == x && ny == y && nw == w && nh == h {
		return
	}
	user.NewProc("SetWindowPos").Call(hwnd, 0, uintptr(nx), uintptr(ny), uintptr(nw), uintptr(nh), 0x0014) // no z-order change or activation
}
