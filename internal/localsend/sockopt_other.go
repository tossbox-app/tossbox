//go:build !linux

package localsend

import (
	"errors"
	"net"
	"syscall"
)

// Other systems arrive in the beta; until then multicast is Linux only and
// the HTTP subnet scan is the fallback.

func reuseControl(network, address string, c syscall.RawConn) error { return nil }

func joinGroup(conn *net.UDPConn, group, ifaddr net.IP) error {
	return errors.New("multicast ainda não suportado neste sistema")
}

func senderControl(ifaddr net.IP) func(string, string, syscall.RawConn) error {
	return func(string, string, syscall.RawConn) error { return nil }
}

func reuseAddrOnly(network, address string, c syscall.RawConn) error { return nil }
