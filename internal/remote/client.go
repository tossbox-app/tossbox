// Package remote is the device side of the Tossbox server connection:
// it keeps a WebSocket to the server, proves the device key, and exposes
// requests (TURN credentials, pairing) and incoming events.
package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/tossbox-app/tossbox/internal/signal"
)

// Hello is what the device tells the server about itself.
type Hello struct {
	Name, Kind, LanFP string
	Invite            string // used until the server says we are a member
}

// Client is a connection to a Tossbox server that reconnects by itself.
type Client struct {
	URL   string // https://share.example.com
	Key   ed25519.PrivateKey
	Hello func() Hello
	// Events gets every unsolicited message from the server (welcome,
	// presence, signal, paired, unpaired, error) and state changes as
	// Msg{Type: "state", Message: "connected" | "connecting" | "disconnected: ..."}.
	Events func(signal.Msg)

	mu      sync.Mutex
	ws      *websocket.Conn
	waiting map[string]chan signal.Msg
	member  bool
	state   string
}

// WSURL turns the server address into its WebSocket URL.
func WSURL(base string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("endereço do servidor inválido: %q", base)
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("o endereço do servidor precisa começar com https://")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/v1/ws"
	return u.String(), nil
}

// ID is our device id.
func (c *Client) ID() string { return signal.DeviceID(c.Key.Public().(ed25519.PublicKey)) }

// State returns the connection state and whether we are a member.
func (c *Client) State() (state string, member bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state, c.member
}

func (c *Client) setState(s string) {
	c.mu.Lock()
	changed := c.state != s
	c.state = s
	c.mu.Unlock()
	if changed && c.Events != nil {
		c.Events(signal.Msg{Type: "state", Message: s})
	}
}

// Run connects and reconnects until ctx ends.
func (c *Client) Run(ctx context.Context) {
	wait := time.Second
	for ctx.Err() == nil {
		c.setState("connecting")
		start := time.Now()
		err := c.session(ctx)
		if ctx.Err() != nil {
			break
		}
		msg := "disconnected"
		if err != nil {
			msg += ": " + err.Error()
		}
		c.setState(msg)
		if time.Since(start) > time.Minute {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		if wait *= 2; wait > 30*time.Second {
			wait = 30 * time.Second
		}
	}
	c.setState("disconnected")
}

func (c *Client) session(ctx context.Context) error {
	u, err := WSURL(c.URL)
	if err != nil {
		return err
	}
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	ws, _, err := websocket.Dial(dctx, u, nil)
	cancel()
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	var ch signal.Msg
	if err := read(ctx, ws, &ch); err != nil {
		return err
	}
	if ch.Type != signal.TChallenge || ch.Nonce == "" {
		return errors.New("o servidor não respondeu como um servidor Tossbox")
	}
	h := c.Hello()
	pub := c.Key.Public().(ed25519.PublicKey)
	hello := signal.Msg{Type: signal.THello, Pub: signal.EncodeKey(pub), Sig: signal.Sign(c.Key, signal.HelloPayload(ch.Nonce)),
		Name: h.Name, Kind: h.Kind, LanFP: h.LanFP, Invite: h.Invite}
	if err := write(ctx, ws, hello); err != nil {
		return err
	}
	c.mu.Lock()
	c.ws = ws
	c.waiting = map[string]chan signal.Msg{}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.ws = nil
		for _, w := range c.waiting {
			close(w)
		}
		c.waiting = nil
		c.mu.Unlock()
	}()
	kctx, kcancel := context.WithCancel(ctx)
	defer kcancel()
	go func() { // keep-alive from our side too
		t := time.NewTicker(25 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-kctx.Done():
				return
			case <-t.C:
				_ = c.Send(signal.Msg{Type: signal.TPing})
			}
		}
	}()
	for {
		var m signal.Msg
		if err := read(ctx, ws, &m); err != nil {
			return err
		}
		switch m.Type {
		case signal.TWelcome:
			c.mu.Lock()
			c.member = m.Member
			c.mu.Unlock()
			if c.Events != nil {
				c.Events(m)
			}
			c.setState("connected")
			continue
		case signal.TPaired:
			c.mu.Lock()
			c.member = true
			c.mu.Unlock()
		case signal.TPong:
			continue
		}
		if m.Ref != "" {
			c.mu.Lock()
			w := c.waiting[m.Ref]
			delete(c.waiting, m.Ref)
			c.mu.Unlock()
			if w != nil {
				w <- m
				close(w)
				if m.Type != signal.TPaired {
					continue
				}
			}
		}
		if c.Events != nil {
			c.Events(m)
		}
	}
}

// Send writes a message (no reply expected).
func (c *Client) Send(m signal.Msg) error {
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()
	if ws == nil {
		return errors.New("sem conexão com o servidor")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return write(ctx, ws, m)
}

// Request sends m and waits for the reply with the same ref. A TError
// reply becomes an *Error.
func (c *Client) Request(ctx context.Context, m signal.Msg) (signal.Msg, error) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	m.Ref = hex.EncodeToString(b)
	ch := make(chan signal.Msg, 1)
	c.mu.Lock()
	if c.waiting == nil {
		c.mu.Unlock()
		return signal.Msg{}, errors.New("sem conexão com o servidor")
	}
	c.waiting[m.Ref] = ch
	c.mu.Unlock()
	if err := c.Send(m); err != nil {
		return signal.Msg{}, err
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return signal.Msg{}, errors.New("a conexão com o servidor caiu")
		}
		if r.Type == signal.TError {
			return r, &Error{Code: r.Error, Message: r.Message}
		}
		return r, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.waiting, m.Ref)
		c.mu.Unlock()
		return signal.Msg{}, ctx.Err()
	}
}

// Error is an error answer from the server.
type Error struct{ Code, Message string }

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

func read(ctx context.Context, ws *websocket.Conn, v any) error {
	_, b, err := ws.Read(ctx)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func write(ctx context.Context, ws *websocket.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return ws.Write(ctx, websocket.MessageText, b)
}
