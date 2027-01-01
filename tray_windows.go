package main

import (
	"golang.org/x/sys/windows"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	user32     = windows.NewLazySystemDLL("user32.dll")
	shell32    = windows.NewLazySystemDLL("shell32.dll")
	kernel32   = windows.NewLazySystemDLL("kernel32.dll")
	notifyIcon = shell32.NewProc("Shell_NotifyIconW")
	trayWindow atomic.Uintptr
	trayReady  atomic.Bool
	trayStop   atomic.Bool
)

const trayMessage = 0x8001

type winPoint struct{ X, Y int32 }
type winMessage struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             winPoint
	Private        uint32
}
type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
	SmallIcon                          uintptr
}
type notificationIcon struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                windows.GUID
	BalloonIcon         uintptr
}

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func addTray(hwnd uintptr) bool {
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := user32.NewProc("LoadIconW").Call(instance, 1)
	if icon == 0 {
		icon, _, _ = user32.NewProc("LoadIconW").Call(0, 32512)
	}
	n := notificationIcon{Window: hwnd, ID: 1, Flags: 1 | 2 | 4, Callback: trayMessage, Icon: icon}
	n.Size = uint32(unsafe.Sizeof(n))
	copy(n.Tip[:], windows.StringToUTF16("Home Bills"))
	r, _, _ := notifyIcon.Call(0, uintptr(unsafe.Pointer(&n)))
	return r != 0
}
func trayBalloon() bool {
	hwnd := trayWindow.Load()
	if !trayReady.Load() || hwnd == 0 {
		return false
	}
	n := notificationIcon{Window: hwnd, ID: 1, Flags: 16, InfoFlags: 1, Version: 10000}
	n.Size = uint32(unsafe.Sizeof(n))
	copy(n.Title[:], windows.StringToUTF16("Home Bills"))
	copy(n.Info[:], windows.StringToUTF16("Есть новые уведомления. Откройте Home Bills."))
	r, _, _ := notifyIcon.Call(1, uintptr(unsafe.Pointer(&n)))
	return r != 0
}
func stopTray() {
	trayStop.Store(true)
	if h := trayWindow.Load(); h != 0 {
		user32.NewProc("PostMessageW").Call(h, 0x10, 0, 0)
	}
}
func runTray(show, quit func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	name := wide("HomeBills.LocalTray.08")
	taskbar, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	proc := syscall.NewCallback(func(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
		if uintptr(msg) == taskbar {
			trayReady.Store(addTray(hwnd))
			if !trayReady.Load() {
				go show()
			}
			return 0
		}
		switch msg {
		case trayMessage:
			switch uint32(l) {
			case 0x203, 0x202:
				go show()
			case 0x205:
				menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
				if menu != 0 {
					user32.NewProc("AppendMenuW").Call(menu, 0, 1, uintptr(unsafe.Pointer(wide("Открыть Home Bills"))))
					user32.NewProc("AppendMenuW").Call(menu, 0, 2, uintptr(unsafe.Pointer(wide("Выход"))))
					var p winPoint
					user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
					user32.NewProc("SetForegroundWindow").Call(hwnd)
					cmd, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x100|2, uintptr(p.X), uintptr(p.Y), 0, hwnd, 0)
					user32.NewProc("DestroyMenu").Call(menu)
					user32.NewProc("PostMessageW").Call(hwnd, 0, 0, 0)
					if cmd == 1 {
						go show()
					}
					if cmd == 2 {
						go quit()
					}
				}
			}
			return 0
		case 0x10: // WM_CLOSE
			n := notificationIcon{Window: hwnd, ID: 1}
			n.Size = uint32(unsafe.Sizeof(n))
			notifyIcon.Call(2, uintptr(unsafe.Pointer(&n)))
			trayReady.Store(false)
			user32.NewProc("DestroyWindow").Call(hwnd)
			return 0
		case 2:
			user32.NewProc("PostQuitMessage").Call(0)
			return 0
		}
		r, _, _ := user32.NewProc("DefWindowProcW").Call(hwnd, uintptr(msg), w, l)
		return r
	})
	c := wndClass{Proc: proc, Instance: instance, Class: name}
	c.Size = uint32(unsafe.Sizeof(c))
	a, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c)))
	if a == 0 {
		return
	}
	hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	trayWindow.Store(hwnd)
	trayReady.Store(addTray(hwnd))
	if trayStop.Load() {
		stopTray()
	}
	defer func() { trayWindow.Store(0); trayReady.Store(false) }()
	var m winMessage
	for {
		r, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
}
