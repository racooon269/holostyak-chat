//go:build windows

package main

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestWindowsTray(t *testing.T) {
	if os.Getenv("HC_TRAY_TEST") != "yes" {
		t.Skip("native desktop test requires opt-in")
	}
	ctx, quit := context.WithTimeout(context.Background(), 7*time.Second)
	defer quit()
	h, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := u32.NewProc("LoadIconW").Call(h, 1)
	if icon == 0 {
		t.Fatal("missing embedded app icon")
	}
	result := make(chan uint32, 1)
	go func() {
		find := u32.NewProc("FindWindowW")
		proc := u32.NewProc("GetWindowThreadProcessId")
		name := wstr("HolostyakChatLocalTray1")
		for i := 0; i < 45; i++ {
			if !wait(ctx, 100*time.Millisecond) {
				return
			}
			hwnd, _, _ := find.Call(ptr(name), 0)
			runtime.KeepAlive(name)
			if hwnd != 0 {
				var pid uint32
				proc.Call(hwnd, ptr(&pid))
				if pid == uint32(os.Getpid()) {
					result <- pid
					quit()
					return
				}
			}
		}
		quit()
	}()
	runWindow(ctx, "", quit)
	select {
	case pid := <-result:
		t.Logf("tray callback window PID=%d, app icon present, clean exit", pid)
	default:
		t.Fatal("tray window missing")
	}
}
