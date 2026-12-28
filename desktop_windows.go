//go:build windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	u32      = syscall.NewLazyDLL("user32.dll")
	kernel   = syscall.NewLazyDLL("kernel32.dll")
	shell    = syscall.NewLazyDLL("shell32.dll")
	defproc  = u32.NewProc("DefWindowProcW")
	post     = u32.NewProc("PostMessageW")
	iconProc = shell.NewProc("Shell_NotifyIconW")
	destroy  = u32.NewProc("DestroyWindow")
)

func wstr(s string) *uint16   { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }
func showError(s string) {
	u32.NewProc("MessageBoxW").Call(0, ptr(wstr(s)), ptr(wstr("Холостяк. Чат")), 0x30)
}
func openWindow(site string) {
	// Open a separate compact window in the installed browser, without changing
	// the default browser, account preferences or any OBS scene.
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
	} {
		if !filepath.IsAbs(p) {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		cmd := exec.Command(p, "--app="+site, "--window-size=1100,780", "--no-first-run", "--no-default-browser-check")
		if cmd.Start() == nil {
			_ = cmd.Process.Release()
			return
		}
	}
	r, _, _ := shell.NewProc("ShellExecuteW").Call(0, ptr(wstr("open")), ptr(wstr(site)), 0, 0, 1)
	if r <= 32 {
		showError("Откройте в браузере " + site)
	}
}

// Native taskbar notification icon for the portable Windows build.
type winClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	SmallIcon                          uintptr
}
type xy struct{ X, Y int32 }
type winMsg struct {
	Window  uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      xy
	Private uint32
}
type trayIcon struct {
	Size               uint32
	Window             uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, StateMask   uint32
	Info               [256]uint16
	Version            uint32
	Title              [64]uint16
	InfoFlags          uint32
	Guid               [16]byte
	BalloonIcon        uintptr
}

func runWindow(ctx context.Context, site string, quit context.CancelFunc) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mod, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := u32.NewProc("LoadIconW").Call(mod, 1)
	if icon == 0 {
		icon, _, _ = u32.NewProc("LoadIconW").Call(0, 32512)
	}
	cls := wstr("HolostyakChatLocalTray1")
	notify := trayIcon{ID: 1, Flags: 7, Message: 0x8001, Icon: icon}
	notify.Size = uint32(unsafe.Sizeof(notify))
	tip, _ := syscall.UTF16FromString("Холостяк. Чат 1.0  •  Открыть ленту")
	copy(notify.Tip[:], tip)
	taskbar, _, _ := u32.NewProc("RegisterWindowMessageW").Call(ptr(wstr("TaskbarCreated")))
	askExit := func(hwnd uintptr) {
		if ctx.Err() != nil {
			return
		}
		// Yes/No, warning icon, default No. Opening or dismissing the menu
		// must never stop the collector during a stream.
		action, _, _ := u32.NewProc("MessageBoxW").Call(hwnd, ptr(wstr("Завершить работу чата? Все три подключения остановятся, а сообщения исчезнут из OBS.")), ptr(wstr("Холостяк. Чат")), 0x134)
		if action == 6 {
			quit()
		}
	}
	menu := func(hwnd uintptr) {
		var pt xy
		u32.NewProc("GetCursorPos").Call(ptr(&pt))
		popup, _, _ := u32.NewProc("CreatePopupMenu").Call()
		defer u32.NewProc("DestroyMenu").Call(popup)
		item := u32.NewProc("AppendMenuW")
		item.Call(popup, 0, 1, ptr(wstr("Открыть Холостяк. Чат")))
		item.Call(popup, 0, 2, ptr(wstr("Оверлей OBS · только Twitch")))
		item.Call(popup, 0, 4, ptr(wstr("Оверлей OBS · все площадки")))
		item.Call(popup, 0x800, 0, 0)
		item.Call(popup, 0, 3, ptr(wstr("Завершить работу…")))
		u32.NewProc("SetForegroundWindow").Call(hwnd)
		id, _, _ := u32.NewProc("TrackPopupMenu").Call(popup, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
		post.Call(hwnd, 0, 0, 0)
		switch id {
		case 1:
			go openWindow(site)
		case 2:
			go openWindow(site + "obs?only=twitch")
		case 4:
			go openWindow(site + "obs?only=all")
		case 3:
			askExit(hwnd)
		}
	}
	callback := syscall.NewCallback(func(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
		if msg == notify.Message {
			switch l & 0xffff {
			case 0x0202:
				go openWindow(site)
			case 0x0205, 0x007b:
				menu(hwnd)
			}
			return 0
		}
		if taskbar != 0 && uintptr(msg) == taskbar {
			iconProc.Call(0, ptr(&notify))
			return 0
		}
		switch msg {
		case 0x0010:
			if ctx.Err() == nil {
				askExit(hwnd)
			} else {
				destroy.Call(hwnd)
			}
			return 0
		case 0x0002:
			iconProc.Call(2, ptr(&notify))
			u32.NewProc("PostQuitMessage").Call(0)
			return 0
		case 0x0016:
			if w != 0 {
				quit()
			}
			return 0
		}
		r, _, _ := defproc.Call(hwnd, uintptr(msg), w, l)
		return r
	})
	wc := winClass{Proc: callback, Instance: mod, Icon: icon, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	u32.NewProc("RegisterClassExW").Call(ptr(&wc))
	hwnd, _, _ := u32.NewProc("CreateWindowExW").Call(0, ptr(cls), ptr(wstr("Холостяк. Чат")), 0, 0, 0, 0, 0, 0, 0, mod, 0)
	if hwnd == 0 {
		showError("Не удалось открыть значок в области уведомлений.")
		quit()
		return
	}
	notify.Window = hwnd
	iconProc.Call(0, ptr(&notify))
	go func() { <-ctx.Done(); post.Call(hwnd, 0x0010, 0, 0) }()
	if site != "" {
		go openWindow(site)
	}
	var m winMsg
	get := u32.NewProc("GetMessageW")
	dispatch := u32.NewProc("DispatchMessageW")
	translate := u32.NewProc("TranslateMessage")
	for {
		r, _, _ := get.Call(ptr(&m), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translate.Call(ptr(&m))
		dispatch.Call(ptr(&m))
	}
	runtime.KeepAlive(&notify)
}
