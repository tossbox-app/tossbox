package core

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
	"rsc.io/qr"

	"github.com/tossbox-app/tossbox/internal/localsend"
	"github.com/tossbox-app/tossbox/internal/remote"
	"github.com/tossbox-app/tossbox/internal/rtc"
	"github.com/tossbox-app/tossbox/internal/signal"
)

// PairedPeer is a device paired through the Tossbox server. Its public
// key is pinned here at pairing time: later connections must be signed by
// it, whatever the server says.
type PairedPeer struct {
	ID     string    `json:"id"`
	Pub    string    `json:"pub"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind,omitempty"`
	LanFP  string    `json:"lan_fp,omitempty"`
	Server string    `json:"server"`
	Paired time.Time `json:"paired"`
	Online bool      `json:"online"`
}

// fingerprint is how the core lists the device: its LocalSend fingerprint
// when it has one (so it is the same device on both routes), otherwise an
// id from its key (web app, phones without LocalSend).
func (p PairedPeer) fingerprint() string {
	if p.LanFP != "" {
		return strings.ToUpper(p.LanFP)
	}
	return "SRV:" + p.ID
}

// ServerStatus is shown in Settings.
type ServerStatus struct {
	Enabled bool         `json:"enabled"`
	Address string       `json:"address"`
	State   string       `json:"state"` // off | connecting | connected | disconnected: ...
	Member  bool         `json:"member"`
	ID      string       `json:"id"`
	Paired  []PairedPeer `json:"paired"`
	Error   string       `json:"error,omitempty"`
}

// PairCode is shown while pairing.
type PairCode struct {
	Code    string   `json:"code"`
	Expires int64    `json:"expires"`
	Link    string   `json:"link"`
	QR      []string `json:"qr"` // rows of '1' (dark) and '0'
}

type answerWait struct {
	peer string
	ch   chan signal.RTC
}

type acceptedSession struct {
	transfer string
	accept   []string
	folder   string
	expires  time.Time
}

type serverRoute struct {
	c   *Core
	key ed25519.PrivateKey

	mu       sync.Mutex
	client   *remote.Client
	cancel   context.CancelFunc
	address  string
	invite   string
	state    string
	lastErr  string
	paired   map[string]PairedPeer // by server id
	online   map[string]bool
	answers  map[string]answerWait // by WebRTC session
	sessions map[string]*acceptedSession
	incoming map[string]context.CancelFunc // core transfer id -> cancel
}

func newServerRoute(c *Core, key ed25519.PrivateKey) *serverRoute {
	r := &serverRoute{c: c, key: key, state: "off", paired: map[string]PairedPeer{}, online: map[string]bool{},
		answers: map[string]answerWait{}, sessions: map[string]*acceptedSession{}, incoming: map[string]context.CancelFunc{}}
	c.loadJSON(filepath.Join(c.opts.ConfigDir, "paired.json"), &r.paired)
	return r
}

func (r *serverRoute) Name() string { return "server" }

func (r *serverRoute) myID() string { return signal.DeviceID(r.key.Public().(ed25519.PublicKey)) }

// Start connects to the configured server.
func (r *serverRoute) Start() error {
	cfg := r.c.cfg.Get()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		return nil
	}
	if !cfg.Server.Enabled || cfg.Server.Address == "" {
		r.state = "off"
		return nil
	}
	if _, err := remote.WSURL(cfg.Server.Address); err != nil {
		r.state, r.lastErr = "off", err.Error()
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.address = strings.TrimRight(cfg.Server.Address, "/")
	r.state = "connecting"
	cl := &remote.Client{URL: r.address, Key: r.key, Hello: r.hello}
	// Events from a client that was replaced or stopped are ignored (its
	// last "disconnected" would overwrite the new state).
	cl.Events = func(m signal.Msg) {
		r.mu.Lock()
		current := r.client == cl
		r.mu.Unlock()
		if current {
			r.event(m)
		}
	}
	r.client = cl
	go cl.Run(ctx)
	return nil
}

func (r *serverRoute) hello() remote.Hello {
	cfg := r.c.cfg.Get()
	r.mu.Lock()
	inv := r.invite
	r.mu.Unlock()
	// The certificate fingerprint ties this device to the one seen on the
	// local network, so it is listed once whatever the route.
	return remote.Hello{Name: cfg.Device.Name, Kind: cfg.Device.Type, LanFP: r.c.id.Fingerprint, Invite: inv}
}

func (r *serverRoute) Stop() {
	r.mu.Lock()
	cancel := r.cancel
	r.cancel, r.client = nil, nil
	r.state = "off"
	r.online = map[string]bool{}
	for _, c := range r.incoming {
		c()
	}
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	r.c.remoteChanged()
}

func (r *serverRoute) Refresh() {}

func (r *serverRoute) Probe(ctx context.Context, addr string) (Device, error) {
	return Device{}, errors.New("use o pareamento para aparelhos pelo servidor")
}

func (r *serverRoute) Alive(ctx context.Context, d Device) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, p := range r.paired {
		if p.fingerprint() == d.Fingerprint {
			return r.online[id]
		}
	}
	return false
}

func (r *serverRoute) savePaired() {
	r.mu.Lock()
	cp := map[string]PairedPeer{}
	for k, v := range r.paired {
		v.Online = false
		cp[k] = v
	}
	r.mu.Unlock()
	_ = writeJSONFile(filepath.Join(r.c.opts.ConfigDir, "paired.json"), cp)
}

// event handles messages from the server.
func (r *serverRoute) event(m signal.Msg) {
	switch m.Type {
	case "state":
		r.mu.Lock()
		r.state = m.Message
		if m.Message != "connected" {
			r.online = map[string]bool{}
		}
		r.mu.Unlock()
		r.c.remoteChanged()
	case signal.TWelcome:
		r.mu.Lock()
		r.online = map[string]bool{}
		if m.Member {
			r.invite = ""
			r.lastErr = ""
		}
		for _, p := range m.Peers {
			if old, ok := r.paired[p.ID]; ok && old.Pub == p.Pub {
				old.Name, old.Kind, old.LanFP = p.Name, p.Kind, p.LanFP
				r.paired[p.ID] = old
				r.online[p.ID] = p.Online
			}
		}
		r.mu.Unlock()
		r.savePaired()
		r.c.remoteChanged()
	case signal.TPresence:
		if m.Peer == nil {
			return
		}
		r.mu.Lock()
		if old, ok := r.paired[m.Peer.ID]; ok && old.Pub == m.Peer.Pub {
			old.Name, old.Kind, old.LanFP = m.Peer.Name, m.Peer.Kind, m.Peer.LanFP
			r.paired[m.Peer.ID] = old
			r.online[m.Peer.ID] = m.Online != nil && *m.Online
		}
		r.mu.Unlock()
		r.c.remoteChanged()
	case signal.TPaired:
		if m.Peer != nil {
			r.addPaired(*m.Peer)
		}
	case signal.TUnpaired:
		if m.Peer != nil {
			r.mu.Lock()
			delete(r.paired, m.Peer.ID)
			delete(r.online, m.Peer.ID)
			r.mu.Unlock()
			r.savePaired()
			r.c.remoteChanged()
		}
	case signal.TError:
		r.mu.Lock()
		r.lastErr = m.Message
		if r.lastErr == "" {
			r.lastErr = m.Error
		}
		r.mu.Unlock()
		r.c.emit("server", r.Status())
	case signal.TSignal:
		var x signal.RTC
		if json.Unmarshal(m.Data, &x) != nil {
			return
		}
		switch x.Kind {
		case "offer":
			go r.answer(m.From, x)
		case "answer", "bye":
			r.mu.Lock()
			w, ok := r.answers[x.Session]
			r.mu.Unlock()
			if ok && w.peer == m.From {
				select {
				case w.ch <- x:
				default:
				}
			}
		}
	}
}

func (r *serverRoute) addPaired(p signal.PeerInfo) {
	if _, err := signal.DecodeKey(p.Pub); err != nil || signal.DeviceID(mustKey(p.Pub)) != p.ID {
		return
	}
	r.mu.Lock()
	r.paired[p.ID] = PairedPeer{ID: p.ID, Pub: p.Pub, Name: p.Name, Kind: p.Kind, LanFP: p.LanFP, Server: r.address, Paired: time.Now()}
	r.online[p.ID] = p.Online
	r.invite, r.lastErr = "", ""
	r.mu.Unlock()
	r.savePaired()
	r.c.remoteChanged()
	r.c.emit("paired", PairedPeer{ID: p.ID, Name: p.Name, Kind: p.Kind})
}

func mustKey(s string) ed25519.PublicKey {
	k, _ := signal.DecodeKey(s)
	return k
}

// Status for the interface.
func (r *serverRoute) Status() ServerStatus {
	cfg := r.c.cfg.Get()
	r.mu.Lock()
	defer r.mu.Unlock()
	s := ServerStatus{Enabled: cfg.Server.Enabled, Address: cfg.Server.Address, State: r.state, ID: r.myID(), Error: r.lastErr, Paired: []PairedPeer{}}
	if r.client != nil {
		_, s.Member = r.client.State()
	}
	for id, p := range r.paired {
		p.Online = r.online[id]
		s.Paired = append(s.Paired, p)
	}
	sort.Slice(s.Paired, func(i, j int) bool { return s.Paired[i].Name < s.Paired[j].Name })
	return s
}

// devices lists paired devices reachable through the server now.
func (r *serverRoute) devices() []Device {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Device
	for id, p := range r.paired {
		if !r.online[id] {
			continue
		}
		out = append(out, Device{Fingerprint: p.fingerprint(), Alias: p.Name, DeviceType: localsend.NormalizedType(p.Kind),
			DeviceModel: "", Verified: true, Route: "server", Paired: true, Remote: true, LastSeen: time.Now()})
	}
	return out
}

// pairedByFP finds a paired peer from the fingerprint the core uses.
func (r *serverRoute) pairedByFP(fp string) (PairedPeer, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.paired {
		if p.fingerprint() == fp {
			p.Online = r.online[p.ID]
			return p, true
		}
	}
	return PairedPeer{}, false
}

func (r *serverRoute) conn() (*remote.Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.client == nil {
		return nil, errors.New("servidor desligado nos ajustes")
	}
	if r.state != "connected" {
		return nil, errors.New("sem conexão com o servidor")
	}
	return r.client, nil
}

// ---- pairing ----

func (r *serverRoute) PairCreate(ctx context.Context) (PairCode, error) {
	cl, err := r.conn()
	if err != nil {
		return PairCode{}, err
	}
	m, err := cl.Request(ctx, signal.Msg{Type: signal.TPairCreate})
	if err != nil {
		return PairCode{}, err
	}
	r.mu.Lock()
	addr := r.address
	r.mu.Unlock()
	lan := r.c.id.Fingerprint
	pc := PairCode{Code: m.Code, Expires: m.Expires,
		Link: signal.PairLink(addr, m.Code, signal.EncodeKey(r.key.Public().(ed25519.PublicKey)), lan)}
	if code, err := qr.Encode(pc.Link, qr.M); err == nil {
		for y := 0; y < code.Size; y++ {
			var b strings.Builder
			for x := 0; x < code.Size; x++ {
				if code.Black(x, y) {
					b.WriteByte('1')
				} else {
					b.WriteByte('0')
				}
			}
			pc.QR = append(pc.QR, b.String())
		}
	}
	return pc, nil
}

func (r *serverRoute) PairClaim(ctx context.Context, code string) (PairedPeer, error) {
	cl, err := r.conn()
	if err != nil {
		return PairedPeer{}, err
	}
	m, err := cl.Request(ctx, signal.Msg{Type: signal.TPairClaim, Code: code})
	if err != nil {
		return PairedPeer{}, err
	}
	if m.Peer == nil {
		return PairedPeer{}, errors.New("resposta sem aparelho")
	}
	r.addPaired(*m.Peer)
	p, _ := r.pairedByID(m.Peer.ID)
	return p, nil
}

func (r *serverRoute) pairedByID(id string) (PairedPeer, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.paired[id]
	p.Online = r.online[id]
	return p, ok
}

func (r *serverRoute) Unpair(ctx context.Context, id string) error {
	r.mu.Lock()
	_, ok := r.paired[id]
	delete(r.paired, id)
	delete(r.online, id)
	r.mu.Unlock()
	if !ok {
		return errors.New("aparelho não pareado")
	}
	r.savePaired()
	r.c.remoteChanged()
	if cl, err := r.conn(); err == nil {
		_ = cl.Send(signal.Msg{Type: signal.TUnpair, ID: id})
	}
	return nil
}

func (r *serverRoute) setInvite(code string) {
	r.mu.Lock()
	r.invite = strings.TrimSpace(code)
	r.mu.Unlock()
}

// ---- WebRTC ----

func (r *serverRoute) iceServers(ctx context.Context) ([]webrtc.ICEServer, error) {
	cl, err := r.conn()
	if err != nil {
		return nil, err
	}
	m, err := cl.Request(ctx, signal.Msg{Type: signal.TTURNRequest})
	if err != nil {
		return nil, err
	}
	if m.TURN == nil || len(m.TURN.URLs) == 0 {
		return nil, nil
	}
	var stun, turn []string
	for _, u := range m.TURN.URLs {
		if strings.HasPrefix(u, "stun:") {
			stun = append(stun, u)
		} else {
			turn = append(turn, u)
		}
	}
	var out []webrtc.ICEServer
	if len(stun) > 0 {
		out = append(out, webrtc.ICEServer{URLs: stun})
	}
	if len(turn) > 0 && m.TURN.Username != "" {
		out = append(out, webrtc.ICEServer{URLs: turn, Username: m.TURN.Username, Credential: m.TURN.Credential})
	}
	return out, nil
}

func (r *serverRoute) relayOnly() bool {
	return r.c.opts.ForceRelay || os.Getenv("TOSSBOX_FORCE_RELAY") == "1"
}

func randomID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *serverRoute) signal(peer string, x signal.RTC) error {
	cl, err := r.conn()
	if err != nil {
		return err
	}
	b, _ := json.Marshal(x)
	return cl.Send(signal.Msg{Type: signal.TSignal, To: peer, Data: b})
}

// dial opens a verified WebRTC connection to a paired device.
func (r *serverRoute) dial(ctx context.Context, p PairedPeer) (*rtc.Conn, error) {
	pub, err := signal.DecodeKey(p.Pub)
	if err != nil {
		return nil, err
	}
	ice, err := r.iceServers(ctx)
	if err != nil {
		return nil, err
	}
	gctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, sdp, err := rtc.Offer(gctx, rtc.Options{ICE: ice, RelayOnly: r.relayOnly()})
	if err != nil {
		return nil, err
	}
	x := signal.RTC{Kind: "offer", Session: randomID(), SDP: sdp}
	me := r.myID()
	if err := signal.SignRTC(r.key, &x, me, p.ID); err != nil {
		conn.Close()
		return nil, err
	}
	w := answerWait{peer: p.ID, ch: make(chan signal.RTC, 1)}
	r.mu.Lock()
	r.answers[x.Session] = w
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.answers, x.Session)
		r.mu.Unlock()
	}()
	if err := r.signal(p.ID, x); err != nil {
		conn.Close()
		return nil, err
	}
	var ans signal.RTC
	select {
	case ans = <-w.ch:
	case <-time.After(30 * time.Second):
		conn.Close()
		return nil, errors.New("o outro aparelho não respondeu pelo servidor")
	case <-ctx.Done():
		conn.Close()
		return nil, ctx.Err()
	}
	if ans.Kind == "bye" {
		conn.Close()
		return nil, fmt.Errorf("o outro aparelho recusou a ligação: %s", ans.Reason)
	}
	if !signal.VerifyRTC(pub, ans, p.ID, me) {
		conn.Close()
		return nil, errors.New("a resposta não foi assinada pelo aparelho pareado")
	}
	if err := conn.SetAnswer(ans.SDP); err != nil {
		conn.Close()
		return nil, err
	}
	octx, ocancel := context.WithTimeout(ctx, 30*time.Second)
	defer ocancel()
	if err := conn.WaitOpen(octx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("não foi possível ligar os dois aparelhos: %w", err)
	}
	return conn, nil
}

// answer accepts a verified offer from a paired device and receives.
func (r *serverRoute) answer(from string, x signal.RTC) {
	p, ok := r.pairedByID(from)
	bye := func(reason string) {
		_ = r.signal(from, signal.RTC{Kind: "bye", Session: x.Session, Reason: reason})
	}
	if !ok {
		bye("not paired")
		return
	}
	pub, err := signal.DecodeKey(p.Pub)
	if err != nil || !signal.VerifyRTC(pub, x, from, r.myID()) {
		bye("bad signature")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ice, err := r.iceServers(ctx)
	if err != nil {
		bye("ice")
		return
	}
	gctx, gcancel := context.WithTimeout(ctx, 20*time.Second)
	conn, sdp, err := rtc.Answer(gctx, rtc.Options{ICE: ice, RelayOnly: r.relayOnly()}, x.SDP)
	gcancel()
	if err != nil {
		bye("webrtc")
		return
	}
	defer conn.Close()
	a := signal.RTC{Kind: "answer", Session: x.Session, SDP: sdp}
	if err := signal.SignRTC(r.key, &a, r.myID(), from); err != nil {
		return
	}
	if err := r.signal(from, a); err != nil {
		return
	}
	octx, ocancel := context.WithTimeout(ctx, 40*time.Second)
	err = conn.WaitOpen(octx)
	ocancel()
	if err != nil {
		return
	}
	rc := &rtcReceiver{r: r, peer: p, conn: conn, ctx: ctx, cancel: cancel}
	_ = rtc.Receive(ctx, conn, p.fingerprint(), rc)
	rc.finish()
}

// rtcReceiver connects one incoming WebRTC transfer to the core.
type rtcReceiver struct {
	r      *serverRoute
	peer   PairedPeer
	conn   *rtc.Conn
	ctx    context.Context
	cancel context.CancelFunc
	id     string
	ended  bool
}

func (rc *rtcReceiver) peerRef() PeerRef {
	return PeerRef{Fingerprint: rc.peer.fingerprint(), Alias: rc.peer.Name, DeviceType: localsend.NormalizedType(rc.peer.Kind), Verified: true}
}

func (rc *rtcReceiver) Decide(ctx context.Context, o rtc.Proposal) rtc.Decision {
	r := rc.r
	// A transfer that was already accepted and lost its connection
	// continues without asking again.
	key := rc.peer.ID + "/" + o.Session
	r.mu.Lock()
	for k, s := range r.sessions {
		if time.Now().After(s.expires) {
			delete(r.sessions, k)
		}
	}
	prev := r.sessions[key]
	r.mu.Unlock()
	if prev != nil && o.Message == nil {
		rc.id = prev.transfer
		rc.register()
		r.c.updateTransfer(rc.id, func(t *Transfer) { t.State = StateRunning; t.Error = ""; t.Path = rc.conn.Path() })
		return rtc.Decision{Accept: prev.accept, Folder: prev.folder}
	}
	rc.id = newID()
	req := Request{ID: rc.id, Peer: rc.peerRef(), Total: o.Total, Created: time.Now()}
	for _, f := range o.Files {
		req.Files = append(req.Files, FileInfo{ID: f.ID, Name: f.FileName, Size: f.Size, Type: f.FileType})
	}
	rc.register()
	status, accept, folder := r.c.incoming(ctx, req, o.Message, true)
	if o.Message != nil && status == 0 {
		return rtc.Decision{Status: 204}
	}
	if status != 0 {
		return rtc.Decision{Status: status}
	}
	r.c.updateTransfer(rc.id, func(t *Transfer) { t.Path = rc.conn.Path() })
	r.mu.Lock()
	r.sessions[key] = &acceptedSession{transfer: rc.id, accept: accept, folder: folder, expires: time.Now().Add(30 * time.Minute)}
	r.mu.Unlock()
	return rtc.Decision{Accept: accept, Folder: folder}
}

func (rc *rtcReceiver) register() {
	rc.r.mu.Lock()
	rc.r.incoming[rc.id] = rc.cancel
	rc.r.mu.Unlock()
}

func (rc *rtcReceiver) Event(kind, fileID, fileName, path string, bytes, total int64, errS string) {
	if rc.id == "" {
		return
	}
	if kind == "finished" || kind == "canceled" {
		rc.ended = true
		rc.r.mu.Lock()
		for k, s := range rc.r.sessions {
			if s.transfer == rc.id && (kind == "finished" || rc.ctx.Err() != nil) {
				delete(rc.r.sessions, k)
			}
		}
		rc.r.mu.Unlock()
		if kind == "canceled" && rc.ctx.Err() == nil {
			// The connection dropped: the sender will come back for
			// the rest; show it as waiting rather than finished.
			rc.r.c.updateTransfer(rc.id, func(t *Transfer) { t.State = StateWaiting; t.Error = errS })
			go rc.r.expireWaiting(rc.id)
			return
		}
	}
	rc.r.c.receiveEvent(rc.id, kind, fileID, fileName, path, bytes, total, errS)
}

func (rc *rtcReceiver) finish() {
	rc.r.mu.Lock()
	delete(rc.r.incoming, rc.id)
	rc.r.mu.Unlock()
}

// expireWaiting gives up on an interrupted incoming transfer whose sender
// did not come back.
func (r *serverRoute) expireWaiting(id string) {
	time.Sleep(2 * time.Minute)
	r.c.mu.Lock()
	t, ok := r.c.transfers[id]
	waiting := ok && t.State == StateWaiting
	r.c.mu.Unlock()
	if waiting {
		r.c.receiveEvent(id, "canceled", "", "", "", t.Bytes, t.Total, "a ligação caiu")
	}
}

func (r *serverRoute) CancelIncoming(id string) {
	r.mu.Lock()
	c := r.incoming[id]
	for k, s := range r.sessions {
		if s.transfer == id {
			delete(r.sessions, k)
		}
	}
	r.mu.Unlock()
	if c != nil {
		c()
	}
}

// Send transfers to a paired device through the server, reconnecting (and
// resuming) if the connection drops.
func (r *serverRoute) Send(ctx context.Context, d Device, items []SendItem, pin string, progress func(Progress)) error {
	p, ok := r.pairedByFP(d.Fingerprint)
	if !ok {
		return errors.New("aparelho não pareado")
	}
	var li []localsend.SendItem
	for _, it := range items {
		li = append(li, localsend.SendItem{Path: it.Path, Text: it.Text})
	}
	files, err := localsend.PrepareFiles(li)
	if err != nil {
		return err
	}
	session := randomID()
	alias := r.c.cfg.Get().Device.Name
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		conn, err := r.dial(ctx, p)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		path := conn.Path()
		err = rtc.Send(ctx, conn, session, alias, files, func(sp localsend.SendProgress) {
			progress(Progress{State: sp.State, SessionID: sp.SessionID, Bytes: sp.Bytes, Total: sp.Total,
				FileName: sp.FileName, FilesDone: sp.FilesDone, Files: sp.Files, Delivered: sp.Delivered, Path: path})
		})
		conn.Close()
		if err == nil || ctx.Err() != nil {
			return err
		}
		if errors.Is(err, localsend.ErrDeclined) || errors.Is(err, localsend.ErrBusy) || errors.Is(err, rtc.ErrCanceledByPeer) {
			if errors.Is(err, rtc.ErrCanceledByPeer) {
				return errCanceledByReceiver
			}
			return err
		}
		lastErr = err
	}
	return lastErr
}

var errCanceledByReceiver = errors.New("canceled_by_receiver")

func signalRename(name string) signal.Msg { return signal.Msg{Type: signal.TRename, Name: name} }
