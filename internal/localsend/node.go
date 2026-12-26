package localsend

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/tossbox-app/tossbox/internal/identity"
)

// Options configure a Node.
type Options struct {
	Port            int
	MulticastPort   int
	MulticastGroup  string
	HTTPS           bool
	IncludeLoopback bool
	// ScanPort is the port probed by the HTTP subnet scan (53317).
	ScanPort int
	// RetryDelay and ResumeAttempts tune retries of dropped uploads
	// (see Client); zero means the defaults.
	RetryDelay     time.Duration
	ResumeAttempts int
}

// Node is one LocalSend participant: server, client and discovery.
type Node struct {
	Opts  Options
	ID    *identity.Identity
	Alias func() string
	// Device returns deviceType and deviceModel (optional).
	Device   func() (string, string)
	Settings func() ServerSettings
	Handler  Handler

	Server    *Server
	Client    *Client
	Discovery *Discovery

	cancel   context.CancelFunc
	scanMu   sync.Mutex
	scanning bool
}

// Self is our device info as announced.
func (n *Node) Self() DeviceInfo {
	proto := "https"
	if !n.Opts.HTTPS {
		proto = "http"
	}
	port := n.Opts.Port
	if n.Server != nil && n.Server.ln != nil {
		port = n.Server.Port()
	}
	typ, model := "desktop", "Linux"
	if n.Device != nil {
		typ, model = n.Device()
	}
	return DeviceInfo{
		Alias:       n.Alias(),
		Version:     ProtocolVersion,
		DeviceModel: model,
		DeviceType:  typ,
		Fingerprint: n.ID.Fingerprint,
		Port:        port,
		Protocol:    proto,
		Download:    false,
		Tossbox:     SelfTossbox(),
	}
}

// TossboxVersion is announced in the "tossbox" field.
var TossboxVersion = "0.2"

// SelfTossbox describes our Tossbox extensions.
func SelfTossbox() *TossboxInfo {
	return &TossboxInfo{Version: TossboxVersion, Features: []string{FeatureResume}}
}

// Start opens the server and multicast discovery and announces us.
func (n *Node) Start() error {
	if n.cancel != nil {
		return errors.New("rede local já ligada")
	}
	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	n.Client = &Client{ID: n.ID, Self: n.Self, RetryDelay: n.Opts.RetryDelay, ResumeAttempts: n.Opts.ResumeAttempts}
	n.Server = &Server{Self: n.Self, Settings: n.Settings, Handler: n.Handler, ID: n.ID, HTTPS: n.Opts.HTTPS}
	if err := n.Server.Listen(n.Opts.Port); err != nil {
		cancel()
		n.cancel = nil
		return err
	}
	go n.Server.Serve()
	n.Discovery = &Discovery{
		Group:           n.Opts.MulticastGroup,
		Port:            n.Opts.MulticastPort,
		IncludeLoopback: n.Opts.IncludeLoopback,
		Self:            n.Self,
		OnMessage:       n.onMulticast,
	}
	if err := n.Discovery.Start(ctx); err != nil {
		// Not fatal: the HTTP scan still finds devices.
		n.Discovery = nil
	}
	go n.loop(ctx)
	return nil
}

// Stop closes everything.
func (n *Node) Stop() {
	if n.cancel != nil {
		n.cancel()
	}
	if n.Server != nil {
		n.Server.Close()
	}
}

// PortFallback reports whether the configured port was taken and the
// server listens on another one (Server.Port).
func (n *Node) PortFallback() bool {
	return n.Server != nil && n.Server.ln != nil && n.Opts.Port != 0 && n.Server.Port() != n.Opts.Port
}

// MulticastOK reports whether multicast discovery is running.
func (n *Node) MulticastOK() bool { return n.Discovery != nil }

func (n *Node) loop(ctx context.Context) {
	if n.Discovery != nil {
		n.Discovery.Announce(ctx)
	}
	// Re-announce regularly: every device answers with a register, which
	// keeps the list fresh and drops devices that went away.
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n.Discovery != nil {
				_ = n.Discovery.Send(true)
			}
		}
	}
}

// Refresh announces again (the user pressed "refresh").
func (n *Node) Refresh() {
	if n.Discovery != nil {
		go n.Discovery.Announce(context.Background())
	}
}

func (n *Node) onMulticast(ip string, msg DeviceInfo) {
	p := Peer{Info: msg, IP: ip, Port: msg.Port, Protocol: msg.Protocol, Fingerprint: msg.Fingerprint}
	if p.Port == 0 {
		p.Port = 53317
	}
	if p.Protocol != "http" {
		p.Protocol = "https"
	}
	p.Info.DeviceType = NormalizedType(msg.DeviceType)
	n.Handler.PeerSeen(p)
	if !msg.IsAnnouncement() {
		return
	}
	// Answer over HTTP (register); fall back to a multicast answer.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	peer, err := n.Client.Register(ctx, p.Protocol, ip, p.Port, p.Fingerprint)
	if err != nil {
		if n.Discovery != nil {
			_ = n.Discovery.Send(false)
		}
		return
	}
	n.Handler.PeerSeen(peer)
}

// Probe registers with one address (manual "add by address", tests).
func (n *Node) Probe(ctx context.Context, ip string, port int) (Peer, error) {
	proto := "https"
	if !n.Opts.HTTPS {
		proto = "http"
	}
	p, err := n.Client.Register(ctx, proto, ip, port, "")
	if err != nil && isTLSMismatch(err) {
		p, err = n.Client.Register(ctx, "http", ip, port, "")
	}
	if err != nil {
		return p, err
	}
	if p.Fingerprint == n.ID.Fingerprint {
		return p, errors.New("é este próprio aparelho")
	}
	n.Handler.PeerSeen(p)
	return p, nil
}

// ScanTargets lists the /24 neighbours of our private IPv4 addresses.
func ScanTargets(includeLoopback bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, ip := range localIPv4(includeLoopback) {
		if !ip.IsPrivate() {
			continue
		}
		base := ip.Mask(net.CIDRMask(24, 32)).To4()
		for h := 1; h < 255; h++ {
			c := net.IPv4(base[0], base[1], base[2], byte(h)).String()
			if c == ip.String() || seen[c] {
				continue
			}
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// Scan probes every /24 neighbour (protocol section 3.2), used when
// multicast finds nothing. It returns how many devices answered.
func (n *Node) Scan(ctx context.Context) int {
	n.scanMu.Lock()
	if n.scanning {
		n.scanMu.Unlock()
		return 0
	}
	n.scanning = true
	n.scanMu.Unlock()
	defer func() {
		n.scanMu.Lock()
		n.scanning = false
		n.scanMu.Unlock()
	}()
	port := n.Opts.ScanPort
	if port == 0 {
		port = 53317
	}
	targets := ScanTargets(false)
	sem := make(chan struct{}, 48)
	var wg sync.WaitGroup
	var mu sync.Mutex
	found := 0
	for _, ip := range targets {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			pctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			defer cancel()
			if _, err := n.Probe(pctx, ip, port); err == nil {
				mu.Lock()
				found++
				mu.Unlock()
			}
		}(ip)
	}
	wg.Wait()
	return found
}

// LocalAddresses lists this computer's IPv4 addresses on the networks.
func LocalAddresses() []string {
	var out []string
	for _, ip := range localIPv4(false) {
		out = append(out, ip.String())
	}
	return out
}
