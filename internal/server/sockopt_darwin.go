//go:build darwin

package server

import (
	"net"
	"syscall"
)

const tcpNotSentLowat = 0x201 // TCP_NOTSENT_LOWAT on macOS

func setTCPNotSentLowat(c net.Conn, bytes int) {
	tc := unwrapTCPConn(c)
	if tc == nil || bytes <= 0 {
		return
	}
	raw, err := tc.SyscallConn()
	if err != nil {
		return
	}
	_ = raw.Control(func(fd uintptr) {
		_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpNotSentLowat, bytes)
	})
}
