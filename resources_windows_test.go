//go:build windows

package main

import (
	"fmt"
	"runtime"
	"unsafe"
)

type memoryCounters struct {
	Size, Faults                                                                          uint32
	PeakWS, WS, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, Private uintptr
}

func init() {
	self, _, _ := kernel.NewProc("GetCurrentProcess").Call()
	mem := kernel.NewProc("K32GetProcessMemoryInfo")
	times := kernel.NewProc("GetProcessTimes")
	handles := kernel.NewProc("GetProcessHandleCount")
	processSample = func() string {
		var m memoryCounters
		var start, end, sys, user uint64
		var count uint32
		m.Size = uint32(unsafe.Sizeof(m))
		ok, _, _ := mem.Call(self, ptr(&m), uintptr(m.Size))
		if ok == 0 {
			return ""
		}
		times.Call(self, ptr(&start), ptr(&end), ptr(&sys), ptr(&user))
		handles.Call(self, ptr(&count))
		return fmt.Sprintf("process CPU=%.5fs cores=%d working=%.2fMiB peakWS=%.2fMiB private=%.2fMiB handles=%d", float64(sys+user)/1e7, runtime.NumCPU(), float64(m.WS)/1048576, float64(m.PeakWS)/1048576, float64(m.Private)/1048576, count)
	}
}
