package main

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowRect struct{ Left, Top, Right, Bottom int32 }
type windowPlacement struct {
	Length, Flags, Show    uint32
	MinX, MinY, MaxX, MaxY int32
	Normal                 windowRect
}
type savedWindow struct {
	Rect      windowRect
	Maximized bool
}
type monitorInfo struct {
	Size          uint32
	Monitor, Work windowRect
	Flags         uint32
}

var restoredWindow atomic.Bool

// Find only the main window owned by the current process. The tray window has
// a different title. Never modify a foreign window with the same title.
func ownWindow() uintptr {
	h, _, _ := user32.NewProc("FindWindowW").Call(0, uintptr(unsafe.Pointer(wide("Home Bills"))))
	if h == 0 {
		return 0
	}
	var pid uint32
	user32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid != windows.GetCurrentProcessId() {
		return 0
	}
	return h
}

// The saved normal rectangle is in WINDOWPLACEMENT workspace coordinates. If
// a monitor or DPI changed, prefer the application's default centred window
// rather than risking an unreachable title bar.
func usableWindow(r windowRect) bool {
	w, h := int64(r.Right)-int64(r.Left), int64(r.Bottom)-int64(r.Top)
	if w < 720 || h < 540 || w > 16384 || h > 16384 {
		return false
	}
	m, _, _ := user32.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&r)), 0)
	if m == 0 {
		return false
	}
	info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	ok, _, _ := user32.NewProc("GetMonitorInfoW").Call(m, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return false
	}
	// Allow the small invisible resize border, but not a window off screen.
	const edge = 16
	dx, dy := int64(info.Work.Left)-int64(info.Monitor.Left), int64(info.Work.Top)-int64(info.Monitor.Top)
	return int64(r.Left)+dx >= int64(info.Work.Left)-edge && int64(r.Top)+dy >= int64(info.Work.Top)-edge &&
		int64(r.Right)+dx <= int64(info.Work.Right)+edge && int64(r.Bottom)+dy <= int64(info.Work.Bottom)+edge
}

func (d *Desktop) restoreWindow(_ context.Context) {
	if restoredWindow.Load() {
		return
	}
	var h uintptr
	// Wails dispatches OnDomReady concurrently with its first ShowWindow.
	// Wait briefly for the native window to be visible before applying state.
	for i := 0; i < 20; i++ {
		h = ownWindow()
		if h != 0 {
			visible, _, _ := user32.NewProc("IsWindowVisible").Call(h)
			if visible != 0 {
				break
			}
		}
		h = 0
		time.Sleep(50 * time.Millisecond)
	}
	if h == 0 || restoredWindow.Swap(true) {
		return
	}
	k, e := registryConfig()
	if e != nil {
		return
	}
	defer k.Close()
	raw, _, e := k.GetStringValue("WindowPlacement0910")
	if e != nil || len(raw) > 512 {
		return
	}
	var saved savedWindow
	if json.Unmarshal([]byte(raw), &saved) != nil || !usableWindow(saved.Rect) {
		return
	}
	p := windowPlacement{Length: uint32(unsafe.Sizeof(windowPlacement{}))}
	ok, _, _ := user32.NewProc("GetWindowPlacement").Call(h, uintptr(unsafe.Pointer(&p)))
	if ok == 0 {
		return
	}
	p.Flags = 0
	p.Show = 1
	p.Normal = saved.Rect
	if saved.Maximized {
		p.Show = 3
	}
	user32.NewProc("SetWindowPlacement").Call(h, uintptr(unsafe.Pointer(&p)))
}
func (d *Desktop) saveWindow() {
	h := ownWindow()
	if h == 0 {
		return
	}
	visible, _, _ := user32.NewProc("IsWindowVisible").Call(h)
	if visible == 0 {
		return
	} // closing via tray should not overwrite last visible state
	p := windowPlacement{Length: uint32(unsafe.Sizeof(windowPlacement{}))}
	ok, _, _ := user32.NewProc("GetWindowPlacement").Call(h, uintptr(unsafe.Pointer(&p)))
	if ok == 0 || !usableWindow(p.Normal) {
		return
	}
	// WPF_RESTORETOMAXIMIZED also preserves a maximized window minimized to tray.
	raw, e := json.Marshal(savedWindow{Rect: p.Normal, Maximized: p.Show == 3 || p.Flags&2 != 0})
	if e != nil {
		return
	}
	k, e := registryConfig()
	if e != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("WindowPlacement0910", string(raw))
}
