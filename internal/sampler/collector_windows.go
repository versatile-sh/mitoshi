//go:build windows

package sampler

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemTimes   = kernel32.NewProc("GetSystemTimes")
	procGlobalMemory     = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetDiskFreeSpace = kernel32.NewProc("GetDiskFreeSpaceExW")
)

type memoryStatusEx struct {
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

type windowsCollector struct {
	workspace string
	prevIdle  uint64
	prevTotal uint64
	have      bool
	first     bool
}

func newCollector(workspace string) Collector {
	return &windowsCollector{workspace: workspace, first: true}
}

func (c *windowsCollector) Close() error { return nil }

func filetime(f syscall.Filetime) uint64 {
	return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime)
}

func systemTimes() (idle, total uint64, ok bool) {
	var i, k, u syscall.Filetime
	r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	if r == 0 {
		return 0, 0, false
	}
	return filetime(i), filetime(k) + filetime(u), true
}

func diskFree(path string) uint64 {
	if path == "" {
		path = "."
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0
	}
	var avail, total, free uint64
	r, _, _ := procGetDiskFreeSpace.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return 0
	}
	return avail
}

func (c *windowsCollector) Collect(now time.Time) model.Sample {
	s := unavailable()
	s.T = now
	s.Cores = runtime.NumCPU()
	if idle, total, ok := systemTimes(); ok {
		if c.have && total > c.prevTotal && idle >= c.prevIdle {
			dt := float64(total - c.prevTotal)
			s.CPUPct = pct(dt-float64(idle-c.prevIdle), dt)
		}
		c.prevIdle, c.prevTotal = idle, total
	}
	m := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, _ := procGlobalMemory.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		s.MemTotal = m.TotalPhys
		s.MemAvailable = m.AvailPhys
		s.MemUsed = m.TotalPhys - m.AvailPhys
	}
	s.DiskFree = diskFree(c.workspace)
	c.have = true
	return s
}
