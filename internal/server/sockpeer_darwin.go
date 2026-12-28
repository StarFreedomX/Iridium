//go:build darwin

package server

import (
	"net"

	"golang.org/x/sys/unix"
)

func connPeerPID(uc *net.UnixConn) int {
	rc, err := uc.SyscallConn()
	if err != nil {
		return 0
	}
	var pid int
	_ = rc.Control(func(fd uintptr) {
		if p, err := unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID); err == nil && p > 0 {
			pid = p
		}
	})
	return pid
}

func parentPID(pid int) int {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || kp == nil {
		return 0
	}
	return int(kp.Eproc.Ppid)
}

func (s *Server) resolveSocketPeerOS(int, map[string]string, map[string]bool) socketPeerOwner {
	return socketPeerOwner{}
}
