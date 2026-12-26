package localsend

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/wlynxg/anet"
)

// Discovery handles UDP multicast announcements (protocol section 3.1).
type Discovery struct {
	Group           string // "224.0.0.167"
	Port            int    // 53317
	IncludeLoopback bool   // tests: also use 127.0.0.1
	Self            func() DeviceInfo
	// OnMessage is called for every message from another device.
	OnMessage func(ip string, msg DeviceInfo)

	conn   *net.UDPConn
	mu     sync.Mutex
	joined map[string]bool
}

// localIPv4 lists usable interface addresses for multicast. anet is the
// standard library elsewhere; on Android 11+ it avoids the netlink calls
// apps are no longer allowed to make (net.Interfaces fails there).
func localIPv4(includeLoopback bool) []net.IP {
	var out []net.IP
	ifs, err := anet.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifi := range ifs {
		if ifi.Flags&net.FlagUp == 0 {
			continue
		}
		loop := ifi.Flags&net.FlagLoopback != 0
		if loop && !includeLoopback {
			continue
		}
		if !loop && ifi.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, _ := anet.InterfaceAddrsByInterface(&ifi)
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.To4())
				break
			}
		}
	}
	return out
}

// Start binds the multicast port and listens until ctx ends.
func (d *Discovery) Start(ctx context.Context) error {
	lc := net.ListenConfig{Control: reuseControl}
	pc, err := lc.ListenPacket(ctx, "udp4", fmt.Sprintf("0.0.0.0:%d", d.Port))
	if err != nil {
		return err
	}
	d.conn = pc.(*net.UDPConn)
	d.joined = map[string]bool{}
	if err := d.joinAll(); err != nil {
		d.conn.Close()
		return err
	}
	go func() {
		<-ctx.Done()
		d.conn.Close()
	}()
	go d.readLoop()
	return nil
}

// joinAll joins the group on every interface not joined yet (interfaces come
// and go: Wi-Fi reconnects, cables).
func (d *Discovery) joinAll() error {
	group := net.ParseIP(d.Group)
	if group == nil || group.To4() == nil {
		return fmt.Errorf("grupo multicast inválido: %q", d.Group)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var lastErr error
	ok := len(d.joined) > 0
	for _, ip := range localIPv4(d.IncludeLoopback) {
		if d.joined[ip.String()] {
			continue
		}
		if err := joinGroup(d.conn, group, ip); err != nil {
			lastErr = err
			continue
		}
		d.joined[ip.String()] = true
		ok = true
	}
	if !ok && lastErr != nil {
		return lastErr
	}
	return nil
}

func (d *Discovery) readLoop() {
	buf := make([]byte, 65536)
	for {
		n, addr, err := d.conn.ReadFromUDP(buf)
		if err != nil {
			if strings.Contains(err.Error(), "use of closed") {
				return
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		var msg DeviceInfo
		if json.Unmarshal(buf[:n], &msg) != nil || msg.Alias == "" || msg.Fingerprint == "" {
			continue
		}
		if strings.EqualFold(msg.Fingerprint, d.Self().Fingerprint) {
			continue // our own announcement, looped back
		}
		ip := addr.IP.To4()
		if ip == nil {
			continue
		}
		if d.OnMessage != nil {
			go d.OnMessage(ip.String(), msg)
		}
	}
}

// Send multicasts our info. announce=true asks others to answer.
func (d *Discovery) Send(announce bool) error {
	_ = d.joinAll()
	msg := d.Self()
	msg.Version = ProtocolVersion
	a := announce
	msg.Announce = &a
	msg.Announcement = &a // protocol v1 name, for older apps
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	dst := &net.UDPAddr{IP: net.ParseIP(d.Group), Port: d.Port}
	var lastErr error
	sent := 0
	for _, ip := range localIPv4(d.IncludeLoopback) {
		lc := net.ListenConfig{Control: senderControl(ip)}
		pc, err := lc.ListenPacket(context.Background(), "udp4", "0.0.0.0:0")
		if err != nil {
			lastErr = err
			continue
		}
		if _, err := pc.WriteTo(payload, dst); err != nil {
			lastErr = err
		} else {
			sent++
		}
		pc.Close()
	}
	if sent == 0 && lastErr != nil {
		return lastErr
	}
	return nil
}

// Announce sends the start-up burst, like the official apps.
func (d *Discovery) Announce(ctx context.Context) {
	for _, delay := range []time.Duration{100 * time.Millisecond, 500 * time.Millisecond, 2 * time.Second} {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		_ = d.Send(true)
	}
}
