package procmon

import (
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// From XNU's osfmk/mach/host_info.h.
const (
	hostCPULoadInfo = 3
	hostVMInfo64    = 4
)

// vmStats64 is vm_statistics64 (osfmk/mach/vm_statistics.h), 152 bytes.
type vmStats64 struct {
	free, active, inactive, wire uint32
	_                            [9]uint64
	purgeable, _                 uint32
	_                            [4]uint64
	compressor, _                uint32
	external, internal           uint32
	_                            uint64
}

type hostAPI struct {
	self    uint32
	stats   func(uint32, int32, *[4]uint32, *uint32) int32
	stats64 func(uint32, int32, *vmStats64, *uint32) int32
}

var loadHost = sync.OnceValue(func() *hostAPI {
	var self func() uint32
	api := &hostAPI{}
	purego.RegisterLibFunc(&self, purego.RTLD_DEFAULT, "mach_host_self")
	purego.RegisterLibFunc(&api.stats, purego.RTLD_DEFAULT, "host_statistics")
	purego.RegisterLibFunc(&api.stats64, purego.RTLD_DEFAULT, "host_statistics64")
	api.self = self()
	return api
})

func readHost() (h hostCounters, ok bool) {
	api := loadHost()
	var cpu [4]uint32 // user, system, idle, nice
	n := uint32(len(cpu))
	if api.stats(api.self, hostCPULoadInfo, &cpu, &n) != 0 {
		return h, false
	}
	h.busy = uint64(cpu[0]) + uint64(cpu[1]) + uint64(cpu[3])
	h.all = h.busy + uint64(cpu[2])
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return h, false
	}
	var vm vmStats64
	n = 152 / 4
	if api.stats64(api.self, hostVMInfo64, &vm, &n) != 0 {
		return h, false
	}
	// Used as Activity Monitor has it: app memory (anonymous, not
	// purgeable), wired and compressed.
	h.memTotal = total
	h.memUsed = min(total, (uint64(vm.internal-min(vm.purgeable, vm.internal))+uint64(vm.wire)+uint64(vm.compressor))*uint64(unix.Getpagesize()))
	return h, true
}
