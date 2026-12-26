package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tossbox-app/tossbox/internal/config"
	"github.com/tossbox-app/tossbox/internal/identity"
	"github.com/tossbox-app/tossbox/internal/localsend"
)

// Options for a Core.
type Options struct {
	ConfigDir string
	DataDir   string
	// IncludeLoopback and NoScan are for tests.
	IncludeLoopback bool
	NoScan          bool
	// RequestTimeout declines a request nobody answered (default 5 min).
	RequestTimeout time.Duration
	// RetryDelay and ResumeAttempts tune retries of dropped uploads (tests).
	RetryDelay     time.Duration
	ResumeAttempts int
	// ForceRelay makes server-route connections use only the TURN relay.
	ForceRelay bool
}

// DefaultDataDir is $XDG_DATA_HOME/tossbox (or ~/.local/share/tossbox).
func DefaultDataDir() string {
	if d := os.Getenv("TOSSBOX_DATA_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "tossbox")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "tossbox")
}

type pending struct {
	req    Request
	answer chan answer
}

type answer struct {
	accept bool
	files  []string
	always bool
}

type outgoing struct {
	cancel     context.CancelFunc
	sessionID  string
	ip         string
	canceledBy string
}

// Core is the Tossbox engine.
type Core struct {
	opts Options
	cfg  *config.Store
	id   *identity.Identity

	mu        sync.Mutex
	devices   map[string]*Device
	prefs     map[string]DevicePrefs
	transfers map[string]*Transfer
	order     []string
	requests  map[string]*pending
	outgoing  map[string]*outgoing
	pinRetry  map[string]pinRetry
	history   []HistoryEntry
	subs      map[chan Event]struct{}
	routes    []Route
	local     *localRoute
	server    *serverRoute
	routeErr  string
	stop      chan struct{}
}

// New opens the configuration and identity. Call Start to go online.
func New(opts Options) (*Core, error) {
	if opts.ConfigDir == "" {
		opts.ConfigDir = config.DefaultDir()
	}
	if opts.DataDir == "" {
		opts.DataDir = DefaultDataDir()
	}
	if opts.RequestTimeout == 0 {
		opts.RequestTimeout = 5 * time.Minute
	}
	store, err := config.Open(opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	id, err := identity.LoadOrCreate(filepath.Join(opts.ConfigDir, "identity"))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(opts.DataDir, 0o700); err != nil {
		return nil, err
	}
	c := &Core{
		opts: opts, cfg: store, id: id,
		devices:   map[string]*Device{},
		prefs:     map[string]DevicePrefs{},
		transfers: map[string]*Transfer{},
		requests:  map[string]*pending{},
		outgoing:  map[string]*outgoing{},
		pinRetry:  map[string]pinRetry{},
		subs:      map[chan Event]struct{}{},
		stop:      make(chan struct{}),
	}
	c.loadJSON(filepath.Join(opts.ConfigDir, "devices.json"), &c.prefs)
	c.loadJSON(filepath.Join(opts.DataDir, "history.json"), &c.history)
	c.local = &localRoute{c: c}
	key, err := identity.LoadOrCreateKey(filepath.Join(opts.ConfigDir, "identity"))
	if err != nil {
		return nil, err
	}
	c.server = newServerRoute(c, key)
	return c, nil
}

func (c *Core) loadJSON(path string, v any) {
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func writeJSONFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Start brings the routes online.
func (c *Core) Start() error {
	err := c.startRoutes()
	go c.housekeeping()
	return err
}

func (c *Core) startRoutes() error {
	cfg := c.cfg.Get()
	c.mu.Lock()
	c.routes = nil
	c.routeErr = ""
	c.mu.Unlock()
	_ = c.server.Start()
	if !cfg.Network.LocalSend {
		return nil
	}
	if err := c.local.Start(); err != nil {
		c.mu.Lock()
		c.routeErr = err.Error()
		c.mu.Unlock()
		c.emit("status", c.Status())
		return fmt.Errorf("rede local: %w", err)
	}
	c.mu.Lock()
	c.routes = append(c.routes, c.local)
	c.mu.Unlock()
	return nil
}

func (c *Core) stopRoutes() {
	c.mu.Lock()
	routes := c.routes
	c.routes = nil
	c.devices = map[string]*Device{}
	c.mu.Unlock()
	for _, r := range routes {
		r.Stop()
	}
	c.emitDevices()
}

// remoteChanged: devices or state of the server route changed.
func (c *Core) remoteChanged() {
	c.emitDevices()
	c.emit("server", c.server.Status())
}

// ServerStatus describes the server connection and paired devices.
func (c *Core) ServerStatus() ServerStatus { return c.server.Status() }

// JoinServer turns the server route on with an address and, the first
// time, an invite code from the server's owner.
func (c *Core) JoinServer(address, invite string) error {
	n := c.cfg.Get()
	n.Server.Enabled = true
	n.Server.Address = strings.TrimRight(strings.TrimSpace(address), "/")
	c.server.setInvite(invite)
	c.server.Stop()
	if err := c.UpdateConfig(n); err != nil {
		return err
	}
	// Same address as before: UpdateConfig saw no change and did not
	// start it again.
	return c.server.Start()
}

// PairCreate asks the server for a pairing code to show.
func (c *Core) PairCreate(ctx context.Context) (PairCode, error) { return c.server.PairCreate(ctx) }

// PairClaim pairs with the device showing code.
func (c *Core) PairClaim(ctx context.Context, code string) (PairedPeer, error) {
	return c.server.PairClaim(ctx, code)
}

// Unpair forgets a paired device.
func (c *Core) Unpair(ctx context.Context, id string) error { return c.server.Unpair(ctx, id) }

func (c *Core) isPaired(fp string) bool {
	_, ok := c.server.pairedByFP(fp)
	return ok
}

// Close stops everything.
func (c *Core) Close() {
	select {
	case <-c.stop:
	default:
		close(c.stop)
	}
	c.mu.Lock()
	for _, o := range c.outgoing {
		o.cancel()
	}
	c.mu.Unlock()
	c.stopRoutes()
	c.server.Stop()
}

// Identity returns the device fingerprint.
func (c *Core) Fingerprint() string { return c.id.Fingerprint }

// Config returns the current settings.
func (c *Core) Config() config.Config { return c.cfg.Get() }

// ConfigPath is the settings file.
func (c *Core) ConfigPath() string { return c.cfg.Path() }

// UpdateConfig saves new settings and applies them.
func (c *Core) UpdateConfig(n config.Config) error {
	old := c.cfg.Get()
	if err := c.cfg.Update(n); err != nil {
		return err
	}
	n = c.cfg.Get()
	restart := old.Network != n.Network
	if old.Server != n.Server || (restart && old.Network.LocalSend != n.Network.LocalSend) {
		c.server.Stop()
		_ = c.server.Start()
	} else if old.Device != n.Device {
		if cl, err := c.server.conn(); err == nil {
			_ = cl.Send(signalRename(n.Device.Name))
		}
	}
	if restart {
		c.stopRoutes()
		if err := c.startRoutes(); err != nil {
			c.emit("config", n)
			return err
		}
	} else if old.Device != n.Device {
		c.Refresh() // announce the new name
	}
	c.emit("config", n)
	c.emit("status", c.Status())
	return nil
}

// SetReceiving turns receiving off (who_can_send = "nobody") or back on,
// restoring the choice in use before it was turned off. The core keeps
// running, so this device can still send.
func (c *Core) SetReceiving(on bool) error {
	n := c.cfg.Get()
	mark := filepath.Join(c.opts.ConfigDir, "receive-before-off")
	if !on {
		if n.Receive.WhoCanSend == config.WhoNobody {
			return nil
		}
		_ = os.WriteFile(mark, []byte(n.Receive.WhoCanSend), 0o600)
		n.Receive.WhoCanSend = config.WhoNobody
		return c.UpdateConfig(n)
	}
	if n.Receive.WhoCanSend != config.WhoNobody {
		return nil
	}
	n.Receive.WhoCanSend = config.WhoEveryone
	if b, err := os.ReadFile(mark); err == nil {
		if w := strings.TrimSpace(string(b)); w == config.WhoPaired || w == config.WhoEveryone {
			n.Receive.WhoCanSend = w
		}
	}
	_ = os.Remove(mark)
	return c.UpdateConfig(n)
}

// Status is shown by the interface.
type Status struct {
	Version     string `json:"version"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	Port        int    `json:"port"`
	// PreferredPort is set when the configured port was taken by another
	// program and Port is the free one found right after it.
	PreferredPort int      `json:"preferred_port,omitempty"`
	Addresses     []string `json:"addresses"`
	LocalSend     bool     `json:"localsend"`
	Multicast     bool     `json:"multicast"`
	Error         string   `json:"error,omitempty"`
	ConfigPath    string   `json:"config_path"`
	// Receiving is false when who_can_send is "nobody".
	Receiving bool `json:"receiving"`
}

func (c *Core) Status() Status {
	cfg := c.cfg.Get()
	c.mu.Lock()
	running := len(c.routes) > 0
	errS := c.routeErr
	c.mu.Unlock()
	s := Status{Version: Version, Name: cfg.Device.Name, Fingerprint: c.id.Fingerprint, LocalSend: running, Error: errS, ConfigPath: c.cfg.Path(),
		Receiving: cfg.Receive.WhoCanSend != config.WhoNobody}
	if running {
		s.Port = c.local.Port()
		s.PreferredPort = c.local.PreferredPort()
		if n := c.local.n(); n != nil {
			s.Multicast = n.MulticastOK()
		}
	}
	s.Addresses = localsend.LocalAddresses()
	return s
}

// ---- devices ----

func (c *Core) peerSeen(d Device) {
	if d.Fingerprint == "" || d.Fingerprint == c.id.Fingerprint {
		return
	}
	c.mu.Lock()
	old, ok := c.devices[d.Fingerprint]
	if ok && old.Verified && !d.Verified && old.IP == d.IP {
		// keep the verified data; just refresh
		old.LastSeen = d.LastSeen
		c.mu.Unlock()
		return
	}
	p := c.prefs[d.Fingerprint]
	d.Favorite, d.AutoAccept = p.Favorite, p.AutoAccept
	changed := !ok || old.Alias != d.Alias || old.IP != d.IP || old.Port != d.Port || old.DeviceType != d.DeviceType || old.Verified != d.Verified
	c.devices[d.Fingerprint] = &d
	if p.Favorite && (p.Alias != d.Alias || p.DeviceType != d.DeviceType) {
		p.Alias, p.DeviceType = d.Alias, d.DeviceType
		c.prefs[d.Fingerprint] = p
		go c.savePrefs()
	}
	c.mu.Unlock()
	if changed {
		c.emitDevices()
	}
}

func (c *Core) countRoute(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, d := range c.devices {
		if d.Route == name {
			n++
		}
	}
	return n
}

// Devices lists online devices, favorites first, then by name.
func (c *Core) Devices() []Device {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Device, 0, len(c.devices))
	seen := map[string]int{}
	for _, d := range c.devices {
		seen[d.Fingerprint] = len(out)
		out = append(out, *d)
	}
	c.mu.Unlock()
	remote := c.server.devices()
	c.mu.Lock()
	for _, d := range remote {
		if i, ok := seen[d.Fingerprint]; ok {
			out[i].Paired, out[i].Remote = true, true
			continue
		}
		p := c.prefs[d.Fingerprint]
		d.Favorite, d.AutoAccept = p.Favorite, p.AutoAccept
		out = append(out, d)
	}
	for i := range out {
		if !out[i].Paired && out[i].Route == "localsend" {
			if _, ok := c.server.pairedByFP(out[i].Fingerprint); ok {
				out[i].Paired = true
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Favorite != out[j].Favorite {
			return out[i].Favorite
		}
		if out[i].Alias != out[j].Alias {
			return out[i].Alias < out[j].Alias
		}
		return out[i].Fingerprint < out[j].Fingerprint
	})
	return out
}

// Favorites lists remembered favorite devices (online or not).
func (c *Core) Favorites() map[string]DevicePrefs {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]DevicePrefs{}
	for fp, p := range c.prefs {
		if p.Favorite || p.AutoAccept {
			out[fp] = p
		}
	}
	return out
}

func (c *Core) emitDevices() { c.emit("devices", c.Devices()) }

// SetFavorite marks a device as favorite and/or auto-accepted.
// Devices reached only through the server (paired, not on the local
// network) are not in c.devices: they are known from the pairing.
func (c *Core) SetFavorite(fp string, favorite, autoAccept bool) error {
	paired, isPaired := c.server.pairedByFP(fp)
	c.mu.Lock()
	p, known := c.prefs[fp]
	d := c.devices[fp]
	if d == nil && !known && !isPaired {
		c.mu.Unlock()
		return errors.New("aparelho desconhecido")
	}
	if d != nil {
		p.Alias, p.DeviceType = d.Alias, d.DeviceType
		d.Favorite, d.AutoAccept = favorite, autoAccept
	} else if isPaired {
		p.Alias, p.DeviceType = paired.Name, localsend.NormalizedType(paired.Kind)
	}
	p.Favorite, p.AutoAccept = favorite, autoAccept
	if !favorite && !autoAccept {
		delete(c.prefs, fp)
	} else {
		c.prefs[fp] = p
	}
	c.mu.Unlock()
	c.savePrefs()
	c.emitDevices()
	c.emit("favorites", c.Favorites())
	return nil
}

func (c *Core) savePrefs() {
	c.mu.Lock()
	cp := map[string]DevicePrefs{}
	for k, v := range c.prefs {
		cp[k] = v
	}
	c.mu.Unlock()
	_ = writeJSONFile(filepath.Join(c.opts.ConfigDir, "devices.json"), cp)
}

// Refresh looks for devices again.
func (c *Core) Refresh() {
	c.mu.Lock()
	routes := append([]Route(nil), c.routes...)
	c.mu.Unlock()
	for _, r := range routes {
		r.Refresh()
	}
}

// Probe adds a device by address.
func (c *Core) Probe(ctx context.Context, addr string) (Device, error) {
	c.mu.Lock()
	routes := append([]Route(nil), c.routes...)
	c.mu.Unlock()
	var lastErr error = errors.New("nenhuma rota ligada")
	for _, r := range routes {
		d, err := r.Probe(ctx, addr)
		if err == nil {
			return d, nil
		}
		lastErr = err
	}
	return Device{}, lastErr
}

func (c *Core) routeByName(name string) Route {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.routes {
		if r.Name() == name {
			return r
		}
	}
	return nil
}

// housekeeping drops devices that stopped answering and old transfers.
func (c *Core) housekeeping() {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-t.C:
		}
		c.mu.Lock()
		var stale []Device
		for _, d := range c.devices {
			if time.Since(d.LastSeen) > 45*time.Second {
				stale = append(stale, *d)
			}
		}
		// Forget finished transfers after a while.
		for id, tr := range c.transfers {
			if tr.Finished() && time.Since(tr.Updated) > 10*time.Minute {
				delete(c.transfers, id)
			}
		}
		c.mu.Unlock()
		for _, d := range stale {
			go func(d Device) {
				r := c.routeByName(d.Route)
				ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
				defer cancel()
				if r != nil && r.Alive(ctx, d) {
					return
				}
				c.mu.Lock()
				cur, ok := c.devices[d.Fingerprint]
				gone := ok && time.Since(cur.LastSeen) > 45*time.Second
				if gone {
					delete(c.devices, d.Fingerprint)
				}
				c.mu.Unlock()
				if gone {
					c.emitDevices()
				}
			}(d)
		}
	}
}

// ---- events ----

// Subscribe returns a channel of events; call the function to stop.
func (c *Core) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 256)
	c.mu.Lock()
	c.subs[ch] = struct{}{}
	c.mu.Unlock()
	return ch, func() {
		c.mu.Lock()
		if _, ok := c.subs[ch]; ok {
			delete(c.subs, ch)
			close(ch)
		}
		c.mu.Unlock()
	}
}

// Subscribers counts connected interfaces.
func (c *Core) Subscribers() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.subs)
}

func (c *Core) emit(typ string, data any) {
	ev := Event{Type: typ, Data: data}
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.subs {
		select {
		case ch <- ev:
		default: // slow subscriber: drop rather than block the core
		}
	}
}

// ---- transfers ----

// Transfers lists current transfers, newest first.
func (c *Core) Transfers() []Transfer {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Transfer
	for _, t := range c.transfers {
		cp := *t
		cp.Received = append([]FileInfo(nil), t.Received...)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	return out
}

// Requests lists incoming requests waiting for an answer.
func (c *Core) Requests() []Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Request
	for _, p := range c.requests {
		out = append(out, p.req)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out
}

func (c *Core) updateTransfer(id string, fn func(t *Transfer)) {
	c.mu.Lock()
	t, ok := c.transfers[id]
	if !ok {
		c.mu.Unlock()
		return
	}
	fn(t)
	t.Updated = time.Now()
	cp := *t
	cp.Received = append([]FileInfo(nil), t.Received...)
	c.mu.Unlock()
	c.emit("transfer", cp)
}

func (c *Core) addTransfer(t *Transfer) {
	t.Started = time.Now()
	t.Updated = t.Started
	c.mu.Lock()
	c.transfers[t.ID] = t
	cp := *t
	c.mu.Unlock()
	c.emit("transfer", cp)
}

// incoming decides on an incoming request: policy first, then the user.
func (c *Core) incoming(ctx context.Context, req Request, message *string, trusted bool) (status int, accept []string, folder string) {
	cfg := c.cfg.Get()
	c.mu.Lock()
	p := c.prefs[req.Peer.Fingerprint]
	c.mu.Unlock()
	// Devices paired through the server count as favorites.
	if trusted && c.isPaired(req.Peer.Fingerprint) {
		p.Favorite = true
	}
	known := trusted && (p.Favorite || p.AutoAccept)
	switch cfg.Receive.WhoCanSend {
	case config.WhoNobody:
		return 403, nil, ""
	case config.WhoPaired:
		if !known {
			return 403, nil, ""
		}
	}
	if message != nil {
		c.addHistory(HistoryEntry{ID: req.ID, Time: time.Now(), Direction: "in", Peer: req.Peer, Text: *message, State: StateDone})
		c.emit("message", map[string]any{"id": req.ID, "peer": req.Peer, "text": *message})
		return 0, nil, ""
	}
	folder = cfg.ReceiveFolder()
	all := make([]string, 0, len(req.Files))
	for _, f := range req.Files {
		all = append(all, f.ID)
	}
	tr := &Transfer{ID: req.ID, Direction: "in", Peer: req.Peer, State: StateAsking, Total: req.Total, Files: len(req.Files)}
	auto := trusted && (p.AutoAccept || (cfg.Receive.AutoAccept && p.Favorite))
	if auto {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return 500, nil, ""
		}
		tr.State = StateRunning
		c.addTransfer(tr)
		return 0, all, folder
	}
	pd := &pending{req: req, answer: make(chan answer, 1)}
	c.mu.Lock()
	c.requests[req.ID] = pd
	c.mu.Unlock()
	c.addTransfer(tr)
	c.emit("request", req)
	defer func() {
		c.mu.Lock()
		delete(c.requests, req.ID)
		c.mu.Unlock()
	}()
	timer := time.NewTimer(c.opts.RequestTimeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		c.updateTransfer(req.ID, func(t *Transfer) { t.State = StateCanceled; t.Error = "canceled_by_sender" })
		c.emit("request_closed", map[string]string{"id": req.ID, "reason": "canceled_by_sender"})
		return 403, nil, ""
	case <-timer.C:
		c.updateTransfer(req.ID, func(t *Transfer) { t.State = StateDeclined; t.Error = "timeout" })
		c.emit("request_closed", map[string]string{"id": req.ID, "reason": "timeout"})
		return 403, nil, ""
	case a := <-pd.answer:
		c.emit("request_closed", map[string]string{"id": req.ID, "reason": "answered"})
		if !a.accept {
			c.updateTransfer(req.ID, func(t *Transfer) { t.State = StateDeclined })
			return 403, nil, ""
		}
		if a.always && req.Peer.Fingerprint != "" {
			if err := c.SetFavorite(req.Peer.Fingerprint, true, true); err != nil {
				log.Printf("sempre aceitar %s: %v", req.Peer.Fingerprint, err)
			}
		}
		ids := all
		if len(a.files) > 0 {
			ids = a.files
		}
		var total int64
		sel := map[string]bool{}
		for _, id := range ids {
			sel[id] = true
		}
		for _, f := range req.Files {
			if sel[f.ID] {
				total += f.Size
			}
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			c.updateTransfer(req.ID, func(t *Transfer) { t.State = StateFailed; t.Error = err.Error() })
			return 500, nil, ""
		}
		c.updateTransfer(req.ID, func(t *Transfer) { t.State = StateRunning; t.Total = total; t.Files = len(ids) })
		return 0, ids, folder
	}
}

// Decide answers an incoming request.
func (c *Core) Decide(id string, accept bool, files []string, always bool) error {
	c.mu.Lock()
	p, ok := c.requests[id]
	c.mu.Unlock()
	if !ok {
		return errors.New("pedido não encontrado (já respondido ou cancelado)")
	}
	select {
	case p.answer <- answer{accept: accept, files: files, always: always}:
	default:
	}
	return nil
}

func (c *Core) receiveEvent(id, kind, fileID, fileName, path string, bytes, total int64, errS string) {
	var hist *HistoryEntry
	c.updateTransfer(id, func(t *Transfer) {
		t.Bytes, t.Total = bytes, total
		switch kind {
		case "progress":
			t.Current = fileName
		case "file_done":
			t.FilesDone++
			t.Received = append(t.Received, FileInfo{ID: fileID, Name: filepath.Base(path), Path: path})
			t.Current = fileName
		case "file_failed":
			t.Error = errS
		case "finished":
			t.State = StateDone
			t.Current = ""
		case "canceled":
			t.State = StateCanceled
			if errS != "" {
				t.Error = errS
			}
		}
		if kind == "finished" || kind == "canceled" {
			h := HistoryEntry{ID: t.ID, Time: time.Now(), Direction: "in", Peer: t.Peer, Files: t.Received, State: t.State}
			for i := range h.Files {
				if fi, err := os.Stat(h.Files[i].Path); err == nil {
					h.Files[i].Size = fi.Size()
				}
			}
			hist = &h
		}
	})
	if hist != nil {
		c.addHistory(*hist)
	}
}

// Send starts an outgoing transfer and returns its id.
func (c *Core) Send(fp string, paths []string, text *string, pin string) (string, error) {
	// The local network first; a paired device that is not here goes
	// through the server.
	c.mu.Lock()
	d, onLAN := c.devices[fp]
	var dev Device
	if onLAN {
		dev = *d
	}
	c.mu.Unlock()
	var r Route
	if onLAN {
		r = c.routeByName(dev.Route)
	}
	var remoteDev *Device
	for _, rd := range c.server.devices() {
		if rd.Fingerprint == fp {
			rd := rd
			remoteDev = &rd
		}
	}
	if r == nil {
		if remoteDev == nil {
			return "", errors.New("aparelho não está por perto")
		}
		dev, r = *remoteDev, c.server
	}
	var items []SendItem
	var files []FileInfo
	for _, p := range paths {
		fi, err := localsend.StatFile(p)
		if err != nil {
			return "", fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		items = append(items, SendItem{Path: p})
		files = append(files, FileInfo{Name: filepath.Base(p), Size: fi.Size(), Path: p})
	}
	if text != nil {
		items = append(items, SendItem{Text: text})
	}
	if len(items) == 0 {
		return "", errors.New("nada para enviar")
	}
	id := newID()
	ctx, cancel := context.WithCancel(context.Background())
	og := &outgoing{cancel: cancel, ip: dev.IP}
	c.mu.Lock()
	c.outgoing[id] = og
	c.mu.Unlock()
	peer := PeerRef{Fingerprint: dev.Fingerprint, Alias: dev.Alias, DeviceType: dev.DeviceType, DeviceModel: dev.DeviceModel, IP: dev.IP, Verified: dev.Verified}
	c.addTransfer(&Transfer{ID: id, Direction: "out", Peer: peer, State: StateWaiting, Files: len(items), Text: text != nil && len(paths) == 0})
	path := "lan"
	if r == Route(c.server) {
		path = ""
	}
	c.updateTransfer(id, func(t *Transfer) { t.Path = path })
	go func() {
		defer cancel()
		report := func(p Progress) {
			c.mu.Lock()
			if p.SessionID != "" {
				og.sessionID = p.SessionID
			}
			c.mu.Unlock()
			c.updateTransfer(id, func(t *Transfer) {
				switch p.State {
				case "sending":
					t.State = StateRunning
				case "done":
					t.State = StateDone
				}
				t.Bytes, t.Total, t.Current = p.Bytes, p.Total, p.FileName
				t.FilesDone, t.Files = p.FilesDone, p.Files
				if p.Path != "" {
					t.Path = p.Path
				}
			})
		}
		err := r.Send(ctx, dev, items, pin, report)
		// The device was on the local network but did not answer there:
		// try the server before giving up.
		if err != nil && r != Route(c.server) && remoteDev != nil && fallbackToServer(err) && ctx.Err() == nil {
			c.updateTransfer(id, func(t *Transfer) { t.Path = ""; t.Bytes = 0 })
			err = c.server.Send(ctx, *remoteDev, items, pin, report)
		}
		c.mu.Lock()
		delete(c.outgoing, id)
		by := og.canceledBy
		c.mu.Unlock()
		state, errS := StateDone, ""
		switch {
		case err == nil:
		case errors.Is(err, localsend.ErrPINRequired):
			state, errS = StatePINRequired, "pin_required"
		case errors.Is(err, localsend.ErrPINInvalid):
			state, errS = StatePINRequired, "pin_invalid"
		case errors.Is(err, localsend.ErrDeclined):
			state = StateDeclined
		case errors.Is(err, localsend.ErrBusy):
			state = StateBusy
		case errors.Is(err, localsend.ErrTooMany):
			state, errS = StateFailed, "too_many_attempts"
		case errors.Is(err, context.Canceled):
			state, errS = StateCanceled, by
		case errors.Is(err, errCanceledByReceiver):
			state, errS = StateCanceled, "canceled_by_receiver"
		default:
			state, errS = StateFailed, err.Error()
		}
		if state == StatePINRequired {
			c.mu.Lock()
			c.pinRetry[id] = pinRetry{fp: fp, paths: paths, text: text, until: time.Now().Add(15 * time.Minute)}
			c.mu.Unlock()
		}
		c.updateTransfer(id, func(t *Transfer) {
			t.State = state
			if errS != "" {
				t.Error = errS
			}
		})
		if state == StateDone || state == StateCanceled || state == StateFailed {
			h := HistoryEntry{ID: id, Time: time.Now(), Direction: "out", Peer: peer, Files: files, State: state}
			if text != nil {
				h.Text = *text
			}
			c.addHistory(h)
		}
	}()
	return id, nil
}

type pinRetry struct {
	fp    string
	paths []string
	text  *string
	until time.Time
}

// RetryWithPIN sends again what a transfer that stopped at "pin_required"
// was sending, now with the PIN. Any client can do it, not only the one
// that started the transfer. Returns the new transfer id.
func (c *Core) RetryWithPIN(id, pin string) (string, error) {
	c.mu.Lock()
	now := time.Now()
	for k, r := range c.pinRetry {
		if now.After(r.until) {
			delete(c.pinRetry, k)
		}
	}
	r, ok := c.pinRetry[id]
	delete(c.pinRetry, id)
	c.mu.Unlock()
	if !ok {
		return "", errors.New("esse envio não está esperando um PIN")
	}
	return c.Send(r.fp, r.paths, r.text, pin)
}

// fallbackToServer: errors that mean "could not reach it here", not a
// decision of the receiver.
func fallbackToServer(err error) bool {
	var se *localsend.StatusError
	switch {
	case errors.Is(err, localsend.ErrDeclined), errors.Is(err, localsend.ErrBusy), errors.Is(err, localsend.ErrPINRequired),
		errors.Is(err, localsend.ErrPINInvalid), errors.Is(err, localsend.ErrTooMany), errors.As(err, &se):
		return false
	}
	return true
}

// Cancel stops a transfer (either direction) or declines a request.
func (c *Core) Cancel(id string) error {
	c.mu.Lock()
	og, isOut := c.outgoing[id]
	_, isReq := c.requests[id]
	t, isT := c.transfers[id]
	c.mu.Unlock()
	switch {
	case isOut:
		og.cancel()
	case isReq:
		return c.Decide(id, false, nil, false)
	case isT && t.Direction == "in" && !t.Finished():
		c.mu.Lock()
		routes := append([]Route(nil), c.routes...)
		c.mu.Unlock()
		for _, r := range routes {
			r.CancelIncoming(id)
		}
		c.server.CancelIncoming(id)
	default:
		return errors.New("transferência não encontrada")
	}
	return nil
}

func (c *Core) remoteCancel(ip, sessionID string) {
	c.mu.Lock()
	var target *outgoing
	for _, o := range c.outgoing {
		if o.sessionID == sessionID && o.ip == ip {
			target = o
			o.canceledBy = "canceled_by_receiver"
		}
	}
	c.mu.Unlock()
	if target != nil {
		target.cancel()
	}
}

// ---- history ----

const maxHistory = 300

func (c *Core) addHistory(h HistoryEntry) {
	c.mu.Lock()
	c.history = append(c.history, h)
	if len(c.history) > maxHistory {
		c.history = c.history[len(c.history)-maxHistory:]
	}
	cp := append([]HistoryEntry(nil), c.history...)
	c.mu.Unlock()
	_ = writeJSONFile(filepath.Join(c.opts.DataDir, "history.json"), cp)
	c.emit("history", h)
}

// History returns entries, newest first.
func (c *Core) History() []HistoryEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]HistoryEntry, len(c.history))
	for i, h := range c.history {
		out[len(c.history)-1-i] = h
	}
	return out
}

// ClearHistory forgets the history (files are kept).
func (c *Core) ClearHistory() {
	c.mu.Lock()
	c.history = nil
	c.mu.Unlock()
	_ = writeJSONFile(filepath.Join(c.opts.DataDir, "history.json"), []HistoryEntry{})
	c.emit("history_cleared", nil)
}

func newID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%x", b[:])
}
