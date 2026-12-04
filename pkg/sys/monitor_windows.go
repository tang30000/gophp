//go:build windows

package sys

import (
	"runtime"
	"syscall"
	"unsafe"
)

type windowsMonitor struct{}

func newPlatformMonitor() MemoryMonitor {
	return &windowsMonitor{}
}

// GetAvailableMemory returns total available physical memory on Windows.
func (w *windowsMonitor) GetAvailableMemory() uint64 {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	globalMemoryStatusEx := kernel32.NewProc("GlobalMemoryStatusEx")

	// MEMORYSTATUSEX struct
	var memInfo struct {
		Length               uint32
		MemoryLoad           uint32
		TotalPhys            uint64
		AvailPhys            uint64
		TotalPageFile        uint64
		AvailPageFile        uint64
		TotalVirtual         uint64
		AvailVirtual         uint64
		AvailExtendedVirtual uint64
	}
	memInfo.Length = uint32(unsafe.Sizeof(memInfo))

	ret, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&memInfo)))
	if ret == 0 {
		return 0
	}

	return memInfo.AvailPhys
}

// GetProcessRSS returns the Resident Set Size for the current process on Windows.
// Using runtime.MemStats.Sys as an approximation for memory allocated from OS.
func (w *windowsMonitor) GetProcessRSS() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Sys
}
