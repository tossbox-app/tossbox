// Package tbcore is the Tossbox core for the Android app, compiled with
// "gomobile bind" into an AAR. It is a thin layer over internal/core (the
// same engine as tossboxd on Linux): every protocol detail (LocalSend v2,
// the resume extension, the server route with WebRTC) stays in one place.
//
// gomobile only passes simple types, so lists and objects travel as JSON
// strings with the same fields as the desktop's local API (/v1/...).
package tbcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tossbox-app/tossbox/internal/config"
	"github.com/tossbox-app/tossbox/internal/core"
	"github.com/tossbox-app/tossbox/internal/remote"
)

// Version of the Android core binding (the app's version).
const Version = "0.4.0-alpha"

// CoreVersion is the version of the shared Go core.
func CoreVersion() string { return core.Version }

// Listener receives core events: kind is the event type ("devices",
// "transfer", "request", "message", "server"...) and data its JSON.
type Listener interface {
	OnEvent(kind string, data string)
}

// Options to open a node. Folders are absolute paths inside the app.
type Options struct {
	ConfigDir  string
	DataDir    string
	ReceiveDir string
	// Name is the device name used the first time (no settings yet).
	Name  string
	Model string
	// IncludeLoopback is for tests on a computer.
	IncludeLoopback bool
	NoScan          bool
	// MulticastPort and Port change the LocalSend ports (tests); 0 keeps
	// what the settings say.
	Port          int
	MulticastPort int
}

// NewOptions returns empty options (gomobile cannot build structs from
// Kotlin otherwise).
func NewOptions() *Options { return &Options{} }

// Node is a running Tossbox core.
type Node struct {
	c    *core.Core
	opts Options

	mu   sync.Mutex
	stop func()
}

// Open loads (or creates) the settings and identity. Call Start next.
func Open(o *Options) (*Node, error) {
	if o == nil || o.ConfigDir == "" || o.DataDir == "" || o.ReceiveDir == "" {
		return nil, errors.New("faltam as pastas do app")
	}
	if err := prepareConfig(o); err != nil {
		return nil, err
	}
	c, err := core.New(core.Options{ConfigDir: o.ConfigDir, DataDir: o.DataDir, IncludeLoopback: o.IncludeLoopback, NoScan: o.NoScan})
	if err != nil {
		return nil, err
	}
	return &Node{c: c, opts: *o}, nil
}

// prepareConfig writes the Android defaults the first time and keeps the
// receive folder pointing inside the app (the app moves finished files to
// Downloads/Tossbox; partial files stay here so transfers can resume).
func prepareConfig(o *Options) error {
	_, statErr := os.Stat(filepath.Join(o.ConfigDir, "tossbox.toml"))
	fresh := os.IsNotExist(statErr)
	st, err := config.Open(o.ConfigDir)
	if err != nil {
		return err
	}
	cfg := st.Get()
	if fresh {
		cfg.Device.Type = "mobile"
		cfg.Device.Model = "Android"
		if m := strings.TrimSpace(o.Model); m != "" {
			cfg.Device.Model = m
		}
		if n := strings.TrimSpace(o.Name); n != "" {
			cfg.Device.Name = n
		}
	}
	cfg.Receive.Folder = o.ReceiveDir
	if o.Port > 0 {
		cfg.Network.Port = o.Port
	}
	if o.MulticastPort > 0 {
		cfg.Network.MulticastPort = o.MulticastPort
	}
	return st.Update(cfg)
}

// Start goes online and sends every event to l.
func (n *Node) Start(l Listener) error {
	ch, stop := n.c.Subscribe()
	n.mu.Lock()
	n.stop = stop
	n.mu.Unlock()
	if l != nil {
		go func() {
			for ev := range ch {
				b, err := json.Marshal(ev.Data)
				if err != nil {
					continue
				}
				l.OnEvent(ev.Type, string(b))
			}
		}()
	}
	return n.c.Start()
}

// Close stops the core.
func (n *Node) Close() {
	n.mu.Lock()
	stop := n.stop
	n.stop = nil
	n.mu.Unlock()
	n.c.Close()
	if stop != nil {
		stop()
	}
}

func js(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

// Snapshot returns the full state, as the first events of /v1/events.
func (n *Node) Snapshot() string {
	return js(map[string]any{
		"status":    n.c.Status(),
		"config":    n.c.Config(),
		"devices":   n.c.Devices(),
		"favorites": n.c.Favorites(),
		"server":    n.c.ServerStatus(),
		"transfers": n.c.Transfers(),
		"requests":  n.c.Requests(),
		"history":   n.c.History(),
	})
}

func (n *Node) Status() string       { return js(n.c.Status()) }
func (n *Node) Config() string       { return js(n.c.Config()) }
func (n *Node) Devices() string      { return js(n.c.Devices()) }
func (n *Node) Transfers() string    { return js(n.c.Transfers()) }
func (n *Node) Requests() string     { return js(n.c.Requests()) }
func (n *Node) History() string      { return js(n.c.History()) }
func (n *Node) ServerStatus() string { return js(n.c.ServerStatus()) }
func (n *Node) Refresh()             { n.c.Refresh() }
func (n *Node) ClearHistory()        { n.c.ClearHistory() }

// SetConfig applies a partial update (JSON with the fields to change, as
// PUT /v1/config). The receive folder always stays inside the app.
func (n *Node) SetConfig(partial string) error {
	cfg := n.c.Config()
	if err := json.Unmarshal([]byte(partial), &cfg); err != nil {
		return err
	}
	cfg.Receive.Folder = n.opts.ReceiveDir
	return n.c.UpdateConfig(cfg)
}

// SetReceiving turns receiving on or off (who_can_send "nobody").
func (n *Node) SetReceiving(on bool) error { return n.c.SetReceiving(on) }

// Probe adds a device by address ("192.0.2.5" or "host:port").
func (n *Node) Probe(addr string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	d, err := n.c.Probe(ctx, addr)
	if err != nil {
		return "", err
	}
	return js(d), nil
}

// SetFavorite marks a device as favorite and/or always accepted.
func (n *Node) SetFavorite(fp string, favorite, autoAccept bool) error {
	return n.c.SetFavorite(fp, favorite, autoAccept)
}

// Send starts a transfer. paths is a JSON list of file paths (may be
// "[]"); text is sent when hasText is true. Returns the transfer id.
func (n *Node) Send(fp, paths, text string, hasText bool, pin string) (string, error) {
	var list []string
	if strings.TrimSpace(paths) != "" {
		if err := json.Unmarshal([]byte(paths), &list); err != nil {
			return "", err
		}
	}
	var t *string
	if hasText {
		t = &text
	}
	return n.c.Send(fp, list, t, pin)
}

// RetryWithPIN repeats a transfer that stopped asking for a PIN.
func (n *Node) RetryWithPIN(id, pin string) (string, error) { return n.c.RetryWithPIN(id, pin) }

// Cancel stops a transfer or declines a request.
func (n *Node) Cancel(id string) error { return n.c.Cancel(id) }

// Decide answers an incoming request. files is a JSON list of file ids to
// accept ("[]" or "" = all).
func (n *Node) Decide(id string, accept bool, files string, always bool) error {
	var list []string
	if strings.TrimSpace(files) != "" {
		if err := json.Unmarshal([]byte(files), &list); err != nil {
			return err
		}
	}
	return n.c.Decide(id, accept, list, always)
}

// ---- server ----

// codeErr keeps the server's error code first ("bad_code: ...") so the
// app can show it in its own language.
func codeErr(err error) error {
	var re *remote.Error
	if errors.As(err, &re) && re.Code != "" {
		return fmt.Errorf("%s: %s", re.Code, re.Message)
	}
	return err
}

// JoinServer turns the server route on (invite only the first time).
func (n *Node) JoinServer(address, invite string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return errors.New("informe o endereço do servidor")
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	return n.c.JoinServer(address, invite)
}

// LeaveServer turns the server route off (pairings are kept).
func (n *Node) LeaveServer() error {
	cfg := n.c.Config()
	cfg.Server.Enabled = false
	return n.c.UpdateConfig(cfg)
}

// waitConnected waits for the server connection after a join.
func (n *Node) waitConnected(ctx context.Context) error {
	for {
		st := n.c.ServerStatus()
		if st.State == "connected" {
			return nil
		}
		select {
		case <-ctx.Done():
			if st.Error != "" {
				return errors.New(st.Error)
			}
			return errors.New("unavailable: sem conexão com o servidor")
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// PairCreate asks the server for a code (and QR) to show. JSON PairCode.
func (n *Node) PairCreate() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := n.waitConnected(ctx); err != nil {
		return "", codeErr(err)
	}
	pc, err := n.c.PairCreate(ctx)
	if err != nil {
		return "", codeErr(err)
	}
	return js(pc), nil
}

// PairClaim pairs with the device showing code. JSON PairedPeer.
func (n *Node) PairClaim(code string) (string, error) {
	p, err := n.claim(code, "")
	if err != nil {
		return "", err
	}
	return js(p), nil
}

func (n *Node) claim(code, key string) (core.PairedPeer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := n.waitConnected(ctx); err != nil {
		return core.PairedPeer{}, codeErr(err)
	}
	p, err := n.c.PairClaim(ctx, digits(code))
	if err != nil {
		return core.PairedPeer{}, codeErr(err)
	}
	// The QR carries the key of the device that shows it: a server that
	// answers with another device is not trusted.
	if key != "" && p.Pub != key {
		_ = n.c.Unpair(context.Background(), p.ID)
		return core.PairedPeer{}, errors.New("wrong_key: o aparelho pareado não é o do QR")
	}
	return p, nil
}

// PairLink pairs from a scanned QR (or pasted link): it configures the
// server from the link, then claims the code and checks the key.
func (n *Node) PairLink(link string) (string, error) {
	pl, err := parsePairLink(link)
	if err != nil {
		return "", err
	}
	st := n.c.ServerStatus()
	if !st.Enabled || !sameServer(st.Address, pl.Server) {
		if err := n.JoinServer(pl.Server, ""); err != nil {
			return "", err
		}
	}
	p, err := n.claim(pl.Code, pl.Key)
	if err != nil {
		return "", err
	}
	return js(p), nil
}

// Unpair forgets a paired device.
func (n *Node) Unpair(id string) error { return n.c.Unpair(context.Background(), id) }

// PairInfo is what a pairing link carries.
type pairInfo struct {
	Server string `json:"server"`
	Code   string `json:"code"`
	Key    string `json:"key"`
	LanFP  string `json:"lan_fp,omitempty"`
}

// ParsePairLink reads "https://SERVER/#pair=CODE&k=KEY&f=LAN_FP" (the QR
// of the desktop app and of the web app). Returns JSON {server, code, key}.
func ParsePairLink(link string) (string, error) {
	pl, err := parsePairLink(link)
	if err != nil {
		return "", err
	}
	return js(pl), nil
}

func parsePairLink(link string) (pairInfo, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return pairInfo{}, errors.New("bad_link: não é um link de pareamento do Tossbox")
	}
	frag, err := url.ParseQuery(u.Fragment)
	if err != nil {
		return pairInfo{}, errors.New("bad_link: não é um link de pareamento do Tossbox")
	}
	code := digits(frag.Get("pair"))
	if len(code) != 6 {
		return pairInfo{}, errors.New("bad_link: o link não tem um código de 6 dígitos")
	}
	srv := u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/")
	return pairInfo{Server: srv, Code: code, Key: frag.Get("k"), LanFP: frag.Get("f")}, nil
}

func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func sameServer(a, b string) bool {
	norm := func(s string) string { return strings.ToLower(strings.TrimRight(strings.TrimSpace(s), "/")) }
	return norm(a) == norm(b)
}
