//go:build windows

package c2

import "golang.zx2c4.com/wireguard/conn"

// Use the portable socket bind on all Windows targets: the WinRing bind's v4 receive
// routine stops for good on WSAECONNRESET (an ICMP port-unreachable caused by a peer
// endpoint that went away, e.g. the short-lived bootstrap tunnel socket), after which the
// listener silently ignores every new handshake. The standard Go net bind survives it.
func newWGUDPBind() conn.Bind {
	return conn.NewStdNetBind()
}
