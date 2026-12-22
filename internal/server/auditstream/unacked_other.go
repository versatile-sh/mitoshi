//go:build !linux

package auditstream

import "net"

func unacked(net.Conn) (int, bool) { return 0, false }
