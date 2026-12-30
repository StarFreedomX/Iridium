//go:build !linux && !darwin

package server

import "net"

func setTCPNotSentLowat(net.Conn, int) {}
