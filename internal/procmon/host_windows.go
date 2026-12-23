package procmon

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	getSystemTimes = kernel32.NewProc("GetSystemTimes")
	getMemStatus   = kernel32.NewProc("GlobalMemoryStatusEx")
)

// memoryStatus is MEMORYSTATUSEX.
type memoryStatus struct {
	size, load       uint32
	total, available uint64
	_                [5]uint64
}

func readHost() (h hostCounters, ok bool) {
	var idle, kernel, user windows.Filetime
	if r, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return h, false
	}
	h.all = ticks(kernel) + ticks(user) // kernel time includes idle
	h.busy = h.all - ticks(idle)
	var m memoryStatus
	m.size = uint32(unsafe.Sizeof(m))
	if r, _, _ := getMemStatus.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return h, false
	}
	h.memTotal, h.memUsed = m.total, m.total-m.available
	return h, true
}
