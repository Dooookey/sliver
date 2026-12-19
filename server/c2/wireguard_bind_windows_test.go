//go:build windows

package c2

import (
	"testing"

	"golang.zx2c4.com/wireguard/conn"
)

func TestWindowsWGUDPBindUsesStandardSockets(t *testing.T) {
	if _, ok := newWGUDPBind().(*conn.StdNetBind); !ok {
		t.Fatal("Windows WireGuard bind did not use standard sockets")
	}
}
