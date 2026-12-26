//go:build linux

package localsend

import (
	"net"
	"syscall"
)

const soReusePort = 0xf // SO_REUSEPORT, missing from package syscall on linux

// reuseControl lets several programs (Tossbox, LocalSend) share the
// multicast port, as the official apps also set SO_REUSEADDR/SO_REUSEPORT.
func reuseControl(network, address string, c syscall.RawConn) error {
	var serr error
	err := c.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		if serr == nil {
			_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReusePort, 1)
		}
	})
	if err != nil {
		return err
	}
	return serr
}

func joinGroup(conn *net.UDPConn, group, ifaddr net.IP) error {
	rc, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	mreq := &syscall.IPMreq{}
	copy(mreq.Multiaddr[:], group.To4())
	copy(mreq.Interface[:], ifaddr.To4())
	var serr error
	err = rc.Control(func(fd uintptr) {
		serr = syscall.SetsockoptIPMreq(int(fd), syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP, mreq)
	})
	if err != nil {
		return err
	}
	if serr == syscall.EADDRINUSE {
		return nil // already joined on this interface
	}
	return serr
}

// senderControl returns a Control func that routes multicast through the
// interface with address ifaddr, with TTL 1 and loopback on (so other
// programs on this computer hear us too).
func senderControl(ifaddr net.IP) func(string, string, syscall.RawConn) error {
	return func(network, address string, c syscall.RawConn) error {
		var serr error
		err := c.Control(func(fd uintptr) {
			var a [4]byte
			copy(a[:], ifaddr.To4())
			if serr = syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, a); serr != nil {
				return
			}
			if serr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, 1); serr != nil {
				return
			}
			serr = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, 1)
		})
		if err != nil {
			return err
		}
		return serr
	}
}

// reuseAddrOnly sets only SO_REUSEADDR, as Dart (the official LocalSend
// app) does by default; used by tests.
func reuseAddrOnly(network, address string, c syscall.RawConn) error {
	var serr error
	err := c.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	})
	if err != nil {
		return err
	}
	return serr
}
