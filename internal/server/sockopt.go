package server

import (
	"context"
	"net"
)

const cuStreamTCPNotSentLowat = 32 * 1024

type tcpConnKey struct{}

// withTCPConn stores the accepted TCP connection in request context so live
// preview stream handlers can cap the kernel unsent queue without shrinking SO_SNDBUF.
func withTCPConn(ctx context.Context, c net.Conn) context.Context {
	return context.WithValue(ctx, tcpConnKey{}, c)
}

func connFromContext(ctx context.Context) net.Conn {
	c, _ := ctx.Value(tcpConnKey{}).(net.Conn)
	return c
}

func unwrapTCPConn(c net.Conn) *net.TCPConn {
	for c != nil {
		if tc, ok := c.(*net.TCPConn); ok {
			return tc
		}
		if u, ok := c.(interface{ NetConn() net.Conn }); ok {
			next := u.NetConn()
			if next == c {
				break
			}
			c = next
			continue
		}
		break
	}
	return nil
}
