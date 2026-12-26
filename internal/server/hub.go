package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/tossbox-app/tossbox/internal/signal"
)

const (
	pairCodeTTL    = 10 * time.Minute
	maxClaimFails  = 8
	claimWindow    = 10 * time.Minute
	helloTimeout   = 15 * time.Second
	pingEvery      = 25 * time.Second // below common proxy read timeouts (60 s)
	writeTimeout   = 10 * time.Second
	maxMessage     = 64 << 10
	maxConnections = 2000
)

type pairCode struct {
	owner   string
	expires time.Time
}

type claimFails struct {
	n     int
	since time.Time
}

// hub tracks connected devices and routes messages between them.
type hub struct {
	cfg   *Config
	store *store
	logf  func(string, ...any)

	mu    sync.Mutex
	conns map[string]*conn
	codes map[string]pairCode
	fails map[string]claimFails
}

func newHub(cfg *Config, st *store, logf func(string, ...any)) *hub {
	if logf == nil {
		logf = log.Printf
	}
	return &hub{cfg: cfg, store: st, logf: logf, conns: map[string]*conn{}, codes: map[string]pairCode{}, fails: map[string]claimFails{}}
}

type conn struct {
	h    *hub
	ws   *websocket.Conn
	ip   string
	send chan signal.Msg
	done chan struct{}

	dev Device // set after hello
}

func (h *hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

func (h *hub) online(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.conns[id]
	return ok
}

func (h *hub) sendTo(id string, m signal.Msg) bool {
	h.mu.Lock()
	c := h.conns[id]
	h.mu.Unlock()
	if c == nil {
		return false
	}
	c.push(m)
	return true
}

// push queues a message; a client too slow to read is dropped.
func (c *conn) push(m signal.Msg) {
	select {
	case c.send <- m:
	case <-c.done:
	default:
		c.ws.Close(websocket.StatusPolicyViolation, "too slow")
	}
}

func randomNonce() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (h *hub) peerInfo(d Device) signal.PeerInfo {
	return signal.PeerInfo{ID: d.ID, Pub: d.Pub, Name: d.Name, Kind: d.Kind, LanFP: d.LanFP, Online: h.online(d.ID)}
}

// serve runs one WebSocket connection until it closes.
func (h *hub) serve(ctx context.Context, ws *websocket.Conn, ip string) {
	ws.SetReadLimit(maxMessage)
	if h.count() >= maxConnections {
		ws.Close(websocket.StatusTryAgainLater, "server full")
		return
	}
	c := &conn{h: h, ws: ws, ip: ip, send: make(chan signal.Msg, 64), done: make(chan struct{})}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer close(c.done)
	go c.writer(ctx)

	nonce := randomNonce()
	c.push(signal.Msg{Type: signal.TChallenge, Nonce: nonce})
	hctx, hcancel := context.WithTimeout(ctx, helloTimeout)
	var hello signal.Msg
	err := readJSON(hctx, ws, &hello)
	hcancel()
	if err != nil || hello.Type != signal.THello {
		ws.Close(websocket.StatusPolicyViolation, "hello expected")
		return
	}
	pub, err := signal.DecodeKey(hello.Pub)
	if err != nil || !signal.Verify(pub, signal.HelloPayload(nonce), hello.Sig) {
		c.writeNow(ctx, signal.Msg{Type: signal.TError, Error: signal.ErrBadHello, Message: "assinatura inválida"})
		ws.Close(websocket.StatusPolicyViolation, "bad hello")
		return
	}
	id := signal.DeviceID(pub)
	member := h.cfg.OpenRegistration
	if old, ok := h.store.get(id); ok && old.Member {
		member = true
	}
	inviteErr := false
	if !member && hello.Invite != "" {
		if h.store.redeemInvite(hello.Invite) {
			member = true
			h.logf("aparelho %s entrou com convite", short(id))
		} else {
			inviteErr = true
		}
	}
	c.dev = h.store.upsert(Device{ID: id, Pub: hello.Pub, Name: clean(hello.Name, 64), Kind: clean(hello.Kind, 16), LanFP: clean(hello.LanFP, 80), Member: member})
	c.dev.Member = member

	h.mu.Lock()
	if old := h.conns[id]; old != nil {
		old.ws.Close(websocket.StatusNormalClosure, "replaced by a new connection")
	}
	h.conns[id] = c
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		last := h.conns[id] == c
		if last {
			delete(h.conns, id)
		}
		h.mu.Unlock()
		if last {
			h.announce(c.dev, false)
		}
	}()

	c.push(h.welcome(c))
	if inviteErr {
		c.push(signal.Msg{Type: signal.TError, Error: signal.ErrBadCode, Message: "convite desconhecido, usado ou vencido"})
	}
	h.announce(c.dev, true)

	for {
		var m signal.Msg
		if err := readJSON(ctx, ws, &m); err != nil {
			return
		}
		h.handle(c, m)
	}
}

func (h *hub) welcome(c *conn) signal.Msg {
	w := signal.Msg{Type: signal.TWelcome, ID: c.dev.ID, Member: c.dev.Member, PublicURL: h.cfg.PublicURL, Peers: []signal.PeerInfo{}}
	for _, d := range h.store.peersOf(c.dev.ID) {
		w.Peers = append(w.Peers, h.peerInfo(d))
	}
	return w
}

// announce tells paired devices that d came online or went away.
func (h *hub) announce(d Device, online bool) {
	info := h.peerInfo(d)
	info.Online = online
	for _, p := range h.store.peersOf(d.ID) {
		on := online
		h.sendTo(p.ID, signal.Msg{Type: signal.TPresence, Peer: &info, Online: &on})
	}
}

func (h *hub) handle(c *conn, m signal.Msg) {
	errMsg := func(code, text string) {
		c.push(signal.Msg{Type: signal.TError, Ref: m.Ref, Error: code, Message: text})
	}
	member := c.dev.Member
	switch m.Type {
	case signal.TPing:
		c.push(signal.Msg{Type: signal.TPong, Ref: m.Ref})

	case signal.TSignal:
		if !member {
			errMsg(signal.ErrNotMember, "")
			return
		}
		if m.To == "" || len(m.Data) == 0 || !h.store.paired(c.dev.ID, m.To) {
			errMsg(signal.ErrNotPaired, "")
			return
		}
		if !h.sendTo(m.To, signal.Msg{Type: signal.TSignal, From: c.dev.ID, Data: m.Data, Ref: m.Ref}) {
			errMsg(signal.ErrOffline, "")
		}

	case signal.TTURNRequest:
		if !member {
			errMsg(signal.ErrNotMember, "")
			return
		}
		c.push(signal.Msg{Type: signal.TTURN, Ref: m.Ref, TURN: h.iceServers(c.dev.ID)})

	case signal.TPairCreate:
		if !member {
			errMsg(signal.ErrNotMember, "")
			return
		}
		code, exp := h.newPairCode(c.dev.ID)
		c.push(signal.Msg{Type: signal.TPairCode, Ref: m.Ref, Code: code, Expires: exp.Unix()})

	case signal.TPairClaim:
		h.claim(c, m)

	case signal.TUnpair:
		if h.store.unpair(c.dev.ID, m.ID) {
			c.push(signal.Msg{Type: signal.TUnpaired, Ref: m.Ref, Peer: &signal.PeerInfo{ID: m.ID}})
			h.sendTo(m.ID, signal.Msg{Type: signal.TUnpaired, Peer: &signal.PeerInfo{ID: c.dev.ID}})
		}

	case signal.TRename:
		name := clean(m.Name, 64)
		if name == "" {
			return
		}
		c.dev.Name = name
		h.store.rename(c.dev.ID, name)
		h.announce(c.dev, true)

	default:
		errMsg(signal.ErrBadMessage, "tipo desconhecido")
	}
}

func (h *hub) iceServers(id string) *signal.TURN {
	if h.cfg.TURNSecret == "" {
		var stun []string
		for _, u := range h.cfg.TURNURLs {
			if strings.HasPrefix(u, "stun:") {
				stun = append(stun, u)
			}
		}
		return &signal.TURN{URLs: stun}
	}
	return turnCredentials(h.cfg.TURNSecret, h.cfg.TURNURLs, h.cfg.TURNTTL, id, time.Now())
}

func (h *hub) newPairCode(owner string) (string, time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for k, v := range h.codes {
		if v.owner == owner || now.After(v.expires) {
			delete(h.codes, k)
		}
	}
	for {
		var b [4]byte
		_, _ = rand.Read(b[:])
		code := fmt.Sprintf("%06d", binary.BigEndian.Uint32(b[:])%1000000)
		if _, used := h.codes[code]; !used {
			exp := now.Add(pairCodeTTL)
			h.codes[code] = pairCode{owner: owner, expires: exp}
			return code, exp
		}
	}
}

func (h *hub) claim(c *conn, m signal.Msg) {
	code := strings.ReplaceAll(strings.TrimSpace(m.Code), " ", "")
	now := time.Now()
	h.mu.Lock()
	f := h.fails[c.ip]
	if now.Sub(f.since) > claimWindow {
		f = claimFails{since: now}
	}
	if f.n >= maxClaimFails {
		h.mu.Unlock()
		c.push(signal.Msg{Type: signal.TError, Ref: m.Ref, Error: signal.ErrTooMany, Message: "tentativas demais; espere alguns minutos"})
		return
	}
	pc, ok := h.codes[code]
	if !ok || now.After(pc.expires) || pc.owner == c.dev.ID {
		f.n++
		h.fails[c.ip] = f
		h.mu.Unlock()
		c.push(signal.Msg{Type: signal.TError, Ref: m.Ref, Error: signal.ErrBadCode, Message: "código desconhecido ou vencido"})
		return
	}
	delete(h.codes, code)
	h.mu.Unlock()

	owner, ok := h.store.get(pc.owner)
	if !ok {
		c.push(signal.Msg{Type: signal.TError, Ref: m.Ref, Error: signal.ErrBadCode})
		return
	}
	h.store.pair(owner, c.dev)
	c.dev.Member = true
	h.logf("aparelhos %s e %s pareados", short(owner.ID), short(c.dev.ID))
	oi, ci := h.peerInfo(owner), h.peerInfo(c.dev)
	c.push(signal.Msg{Type: signal.TPaired, Ref: m.Ref, Peer: &oi, Member: true})
	h.sendTo(owner.ID, signal.Msg{Type: signal.TPaired, Peer: &ci, Member: true})
}

func (c *conn) writer(ctx context.Context) {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-c.send:
			if err := c.writeNow(ctx, m); err != nil {
				c.ws.Close(websocket.StatusGoingAway, "write failed")
				return
			}
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.ws.Ping(pctx)
			cancel()
			if err != nil {
				c.ws.Close(websocket.StatusGoingAway, "ping failed")
				return
			}
		}
	}
}

func (c *conn) writeNow(ctx context.Context, m signal.Msg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return c.ws.Write(wctx, websocket.MessageText, b)
}

func readJSON(ctx context.Context, ws *websocket.Conn, v any) error {
	typ, b, err := ws.Read(ctx)
	if err != nil {
		return err
	}
	if typ != websocket.MessageText {
		return fmt.Errorf("binary message")
	}
	return json.Unmarshal(b, v)
}

func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
