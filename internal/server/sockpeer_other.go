//go:build !linux && !darwin

package server

import "net"

func connPeerPID(*net.UnixConn) int { return 0 }

func parentPID(int) int { return 0 }

func (s *Server) resolveSocketPeerOS(int, map[string]string, map[string]bool) socketPeerOwner {
	return socketPeerOwner{}
}
