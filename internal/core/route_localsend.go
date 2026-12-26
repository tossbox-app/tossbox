package core

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/tossbox-app/tossbox/internal/localsend"
)

// localRoute is the local network route: the LocalSend protocol v2.
type localRoute struct {
	c    *Core
	mu   sync.Mutex
	node *localsend.Node
}

// n returns the running node, or nil when the route is stopped.
func (r *localRoute) n() *localsend.Node {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.node
}

func (r *localRoute) Name() string { return "localsend" }

func (r *localRoute) Start() error {
	// Never two servers at once: close the old one before binding again.
	r.Stop()
	cfg := r.c.cfg.Get()
	node := &localsend.Node{
		Opts: localsend.Options{
			Port:            cfg.Network.Port,
			MulticastPort:   cfg.Network.MulticastPort,
			MulticastGroup:  cfg.Network.MulticastGroup,
			HTTPS:           cfg.Network.HTTPS,
			IncludeLoopback: r.c.opts.IncludeLoopback,
			ScanPort:        cfg.Network.MulticastPort,
			RetryDelay:      r.c.opts.RetryDelay,
			ResumeAttempts:  r.c.opts.ResumeAttempts,
		},
		ID:    r.c.id,
		Alias: func() string { return r.c.cfg.Get().Device.Name },
		Device: func() (string, string) {
			d := r.c.cfg.Get().Device
			return d.Type, d.Model
		},
		Settings: func() localsend.ServerSettings { return localsend.ServerSettings{PIN: r.c.cfg.Get().Receive.PIN} },
		Handler:  &lsHandler{c: r.c, route: r},
	}
	if err := node.Start(); err != nil {
		return err
	}
	r.mu.Lock()
	r.node = node
	r.mu.Unlock()
	go r.scanIfAlone()
	return nil
}

// scanIfAlone runs the HTTP subnet scan when multicast found nobody.
func (r *localRoute) scanIfAlone() {
	time.Sleep(4 * time.Second)
	n := r.n()
	if n == nil || r.c.countRoute(r.Name()) > 0 || r.c.opts.NoScan {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r.c.emit("scanning", true)
	n.Scan(ctx)
	r.c.emit("scanning", false)
}

func (r *localRoute) Stop() {
	r.mu.Lock()
	n := r.node
	r.node = nil
	r.mu.Unlock()
	if n != nil {
		n.Stop()
	}
}

func (r *localRoute) Refresh() {
	n := r.n()
	if n == nil {
		return
	}
	n.Refresh()
	go r.scanIfAlone()
}

func (r *localRoute) Port() int {
	n := r.n()
	if n == nil || n.Server == nil {
		return 0
	}
	return n.Server.Port()
}

// PreferredPort is the configured port when it was taken and the route
// fell back to another one (Port); 0 otherwise.
func (r *localRoute) PreferredPort() int {
	n := r.n()
	if n == nil || !n.PortFallback() {
		return 0
	}
	return n.Opts.Port
}

func (r *localRoute) Probe(ctx context.Context, addr string) (Device, error) {
	n := r.n()
	if n == nil {
		return Device{}, errors.New("rede local desligada")
	}
	host, portS, err := net.SplitHostPort(addr)
	port := r.c.cfg.Get().Network.MulticastPort
	if err != nil {
		host = addr
	} else if p, err := strconv.Atoi(portS); err == nil {
		port = p
	}
	p, err := n.Probe(ctx, host, port)
	if err != nil {
		return Device{}, err
	}
	return deviceFromPeer(p, r.Name()), nil
}

func (r *localRoute) Alive(ctx context.Context, d Device) bool {
	n := r.n()
	if n == nil {
		return false
	}
	p, err := n.Client.Register(ctx, d.Protocol, d.IP, d.Port, d.Fingerprint)
	if err != nil {
		return false
	}
	r.c.peerSeen(deviceFromPeer(p, r.Name()))
	return true
}

func peerOf(d Device) localsend.Peer {
	p := localsend.Peer{IP: d.IP, Port: d.Port, Protocol: d.Protocol, Fingerprint: d.Fingerprint}
	if len(d.Features) > 0 {
		p.Info.Tossbox = &localsend.TossboxInfo{Features: d.Features}
	}
	return p
}

func (r *localRoute) Send(ctx context.Context, d Device, items []SendItem, pin string, progress func(Progress)) error {
	n := r.n()
	if n == nil {
		return errors.New("rede local desligada")
	}
	var li []localsend.SendItem
	for _, it := range items {
		li = append(li, localsend.SendItem{Path: it.Path, Text: it.Text})
	}
	return n.Client.Send(ctx, peerOf(d), li, pin, func(p localsend.SendProgress) {
		progress(Progress{State: p.State, SessionID: p.SessionID, Bytes: p.Bytes, Total: p.Total,
			FileName: p.FileName, FilesDone: p.FilesDone, Files: p.Files, Delivered: p.Delivered})
	})
}

func (r *localRoute) CancelIncoming(id string) {
	n := r.n()
	if n == nil {
		return
	}
	p, ok := n.Server.CancelSession(id)
	if !ok || p.IP == "" {
		return
	}
	// Tell the sender, as the official apps do.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = n.Client.Cancel(ctx, p, id)
	}()
}

func deviceFromPeer(p localsend.Peer, route string) Device {
	return Device{
		Fingerprint: p.Fingerprint,
		Alias:       p.Info.Alias,
		DeviceModel: p.Info.DeviceModel,
		DeviceType:  localsend.NormalizedType(p.Info.DeviceType),
		IP:          p.IP,
		Port:        p.Port,
		Protocol:    p.Protocol,
		Verified:    p.Verified,
		Route:       route,
		Features:    p.Info.Features(),
		LastSeen:    time.Now(),
	}
}

func peerRef(p localsend.Peer) PeerRef {
	return PeerRef{Fingerprint: p.Fingerprint, Alias: p.Info.Alias, DeviceType: localsend.NormalizedType(p.Info.DeviceType),
		DeviceModel: p.Info.DeviceModel, IP: p.IP, Verified: p.Verified}
}

// lsHandler receives LocalSend server/discovery callbacks.
type lsHandler struct {
	c     *Core
	route *localRoute
}

func (h *lsHandler) PeerSeen(p localsend.Peer) {
	h.c.peerSeen(deviceFromPeer(p, h.route.Name()))
}

func (h *lsHandler) Incoming(ctx context.Context, s *localsend.IncomingSession) localsend.Decision {
	req := Request{ID: s.ID, Peer: peerRef(s.Peer), Total: s.Total, Created: time.Now()}
	for _, f := range s.Files {
		req.Files = append(req.Files, FileInfo{ID: f.ID, Name: f.FileName, Size: f.Size, Type: f.FileType})
	}
	// Senders that never announced themselves still appear in the list.
	if s.Peer.Fingerprint != "" {
		h.c.peerSeen(deviceFromPeer(s.Peer, h.route.Name()))
	}
	trusted := s.Peer.Verified || s.Peer.Protocol == "http"
	status, accept, folder := h.c.incoming(ctx, req, s.Message, trusted)
	return localsend.Decision{Status: status, Accept: accept, Folder: folder}
}

func (h *lsHandler) ReceiveEvent(ev localsend.ReceiveEvent) {
	h.c.receiveEvent(ev.SessionID, ev.Kind, ev.FileID, ev.FileName, ev.Path, ev.Bytes, ev.Total, ev.Err)
}

func (h *lsHandler) RemoteCancel(ip, sessionID string) {
	h.c.remoteCancel(ip, sessionID)
}
