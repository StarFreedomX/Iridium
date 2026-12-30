//go:build windows

package cuhost

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	processPowerThrottlingInfo         = 4
	processPowerThrottlingStateVersion = 1
	processPowerThrottlingExecSpeed    = 1
)

type processPowerThrottlingState struct {
	Version     uint32
	ControlMask uint32
	StateMask   uint32
}

var (
	kernel32DLL               = windows.NewLazySystemDLL("kernel32.dll")
	procSetProcessInformation = kernel32DLL.NewProc("SetProcessInformation")
)

func setPlatformHighFPSPower(on bool) {
	if procSetProcessInformation.Find() != nil {
		return
	}
	state := processPowerThrottlingState{
		Version: processPowerThrottlingStateVersion,
	}
	if on {
		state.ControlMask = processPowerThrottlingExecSpeed
		state.StateMask = 0
	}
	_, _, _ = procSetProcessInformation.Call(
		uintptr(windows.CurrentProcess()),
		processPowerThrottlingInfo,
		uintptr(unsafe.Pointer(&state)),
		unsafe.Sizeof(state),
	)
}
