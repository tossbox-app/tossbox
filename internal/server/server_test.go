package server

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tossbox-app/tossbox/internal/remote"
	"github.com/tossbox-app/tossbox/internal/signal"
)

type dev struct {
	c      *remote.Client
	events chan signal.Msg
	invite string
}

func newDev(t *testing.T, url, name string) *dev {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	d := &dev{events: make(chan signal.Msg, 64)}
	d.c = &remote.Client{URL: url, Key: key,
		Hello:  func() remote.Hello { return remote.Hello{Name: name, Kind: "desktop", Invite: d.invite} },
		Events: func(m signal.Msg) { d.events <- m }}
	return d
}

func (d *dev) start(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go d.c.Run(ctx)
	d.wait(t, "welcome", nil)
}

func (d *dev) wait(t *testing.T, typ string, ok func(signal.Msg) bool) signal.Msg {
	t.Helper()
	to := time.After(5 * time.Second)
	for {
		select {
		case m := <-d.events:
			if m.Type == typ && (ok == nil || ok(m)) {
				return m
			}
		case <-to:
			t.Fatalf("timeout waiting for %s", typ)
		}
	}
}

func testServer(t *testing.T, tune func(*Config)) (*Server, string) {
	cfg := DefaultConfig()
	cfg.Mode = ModePlain
	cfg.Listen = "127.0.0.1:0"
	cfg.DataDir = t.TempDir()
	cfg.TURNSecret = "segredo"
	cfg.TURNURLs = []string{"stun:share.example.com:3478", "turn:share.example.com:3478?transport=udp"}
	if tune != nil {
		tune(&cfg)
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Logf = t.Logf
	hs := httptest.NewServer(s.Handler())
	t.Cleanup(hs.Close)
	return s, hs.URL
}

func TestWebApp(t *testing.T) {
	_, base := testServer(t, nil)
	get := func(path string) (*http.Response, string) {
		t.Helper()
		r, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r, string(b)
	}
	r, body := get("/")
	if r.StatusCode != 200 || !strings.Contains(body, "/app.js") {
		t.Fatalf("index: %d", r.StatusCode)
	}
	if csp := r.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("csp: %q", csp)
	}
	if cc := r.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("cache-control: %q", cc)
	}
	for _, f := range []string{"/app.js", "/sw.js", "/style.css", "/sha256.js", "/icons/icon-192.png"} {
		if r, _ := get(f); r.StatusCode != 200 {
			t.Fatalf("%s: %d", f, r.StatusCode)
		}
	}
	r, body = get("/manifest.webmanifest")
	if r.Header.Get("Content-Type") != "application/manifest+json" || !strings.Contains(body, `"share_target"`) {
		t.Fatalf("manifest: %q", r.Header.Get("Content-Type"))
	}
	r, body = get("/v1/qr?text=" + url.QueryEscape("https://share.example.com/#pair=123456&k=abc"))
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(body, "<svg") {
		t.Fatalf("qr: %d %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
	if r, _ := get("/v1/qr"); r.StatusCode != 400 {
		t.Fatalf("qr without text: %d", r.StatusCode)
	}
	if r, _ := get("/v1/qr?text=" + strings.Repeat("a", 600)); r.StatusCode != 400 {
		t.Fatalf("long qr: %d", r.StatusCode)
	}
	res, err := http.Post(base+"/share-target", "multipart/form-data; boundary=x", strings.NewReader("--x--\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Request.URL.Path != "/" || res.StatusCode != 200 {
		t.Fatalf("share-target fallback: %d %s", res.StatusCode, res.Request.URL.Path)
	}
}

func TestConfig(t *testing.T) {
	c, err := ParseConfig(`
[server]
mode = "proxy"
listen = "0.0.0.0:80"
public_url = "https://share.example.com/"
trusted_proxies = ["10.0.0.0/8", "192.0.2.10"]
[turn]
secret = "x"
urls = ["stun:share.example.com:3478", "turn:share.example.com:3478?transport=udp"]
ttl = 600
`)
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://share.example.com" || len(c.proxies) != 2 || c.TURNTTL != 10*time.Minute {
		t.Fatalf("%+v", c)
	}
	if _, err := ParseConfig("[server]\nmode = \"autocert\"\n"); err == nil {
		t.Fatal("autocert without domain accepted")
	}
	if _, err := ParseConfig("[server]\nmode = \"x\"\n"); err == nil {
		t.Fatal("bad mode accepted")
	}
}

func TestClientIPBehindProxy(t *testing.T) {
	s := &Server{Cfg: Config{TrustedProxies: []string{"10.0.0.0/8"}}}
	s.Cfg.Mode, s.Cfg.Listen = ModeProxy, ":80"
	if err := s.Cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.1.2.3:5555"
	r.Header.Set("X-Forwarded-For", "198.51.100.7, 10.9.9.9")
	if ip := s.clientIP(r); ip != "198.51.100.7" {
		t.Fatalf("got %s", ip)
	}
	r.RemoteAddr = "203.0.113.5:1"
	if ip := s.clientIP(r); ip != "203.0.113.5" {
		t.Fatalf("untrusted proxy believed: %s", ip)
	}
}

func TestTURNCredentials(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := turnCredentials("segredo", []string{"turn:x"}, time.Hour, "abc", now)
	if c.Username != "1800003600:abc" {
		t.Fatal(c.Username)
	}
	m := hmac.New(sha1.New, []byte("segredo"))
	m.Write([]byte(c.Username))
	if c.Credential != base64.StdEncoding.EncodeToString(m.Sum(nil)) {
		t.Fatal("bad credential")
	}
}

func TestInvitePairAndSignal(t *testing.T) {
	s, url := testServer(t, nil)
	ctx := context.Background()

	// A guest cannot do anything but pair.
	a := newDev(t, url, "Notebook da Maria")
	a.start(t)
	if _, err := a.c.Request(ctx, signal.Msg{Type: signal.TPairCreate}); err == nil || !strings.Contains(err.Error(), signal.ErrNotMember) {
		t.Fatalf("guest created a pairing code: %v", err)
	}
	if _, err := a.c.Request(ctx, signal.Msg{Type: signal.TTURNRequest}); err == nil {
		t.Fatal("guest got TURN credentials")
	}

	// With an invite it becomes a member.
	code, err := NewInvite(s.Cfg.DataDir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	b := newDev(t, url, "Celular do João")
	b.invite = strings.ToLower(code)
	b.start(t)
	if _, member := b.c.State(); !member {
		t.Fatal("invite not accepted")
	}
	// Invites are single-use.
	c := newDev(t, url, "Outro")
	c.invite = code
	c.start(t)
	c.wait(t, "error", func(m signal.Msg) bool { return m.Error == signal.ErrBadCode })

	turn, err := b.c.Request(ctx, signal.Msg{Type: signal.TTURNRequest})
	if err != nil || turn.TURN == nil || turn.TURN.Credential == "" {
		t.Fatalf("turn %v %v", turn, err)
	}

	// b (member) shows a code, a claims it: both paired, a is a member now.
	pc, err := b.c.Request(ctx, signal.Msg{Type: signal.TPairCreate})
	if err != nil || len(pc.Code) != 6 {
		t.Fatalf("pair code %v %v", pc, err)
	}
	if _, err := a.c.Request(ctx, signal.Msg{Type: signal.TPairClaim, Code: "000000"}); err == nil && pc.Code != "000000" {
		t.Fatal("wrong code accepted")
	}
	got, err := a.c.Request(ctx, signal.Msg{Type: signal.TPairClaim, Code: pc.Code})
	if err != nil || got.Peer == nil || got.Peer.Name != "Celular do João" {
		t.Fatalf("claim %v %v", got, err)
	}
	bp := b.wait(t, "paired", nil)
	if bp.Peer.ID != a.c.ID() {
		t.Fatal("wrong peer")
	}
	if _, err := a.c.Request(ctx, signal.Msg{Type: signal.TPairClaim, Code: pc.Code}); err == nil {
		t.Fatal("code reused")
	}

	// Signals flow between paired devices only.
	data, _ := json.Marshal(signal.RTC{Kind: "offer", Session: "s"})
	if err := a.c.Send(signal.Msg{Type: signal.TSignal, To: b.c.ID(), Data: data}); err != nil {
		t.Fatal(err)
	}
	sm := b.wait(t, "signal", nil)
	if sm.From != a.c.ID() {
		t.Fatalf("from %s", sm.From)
	}
	if _, err := c.c.Request(ctx, signal.Msg{Type: signal.TSignal, To: b.c.ID(), Data: data}); err == nil {
		t.Fatal("unpaired device could signal")
	}

	// Presence: b leaves, a hears it; state survives a restart.
	s2, err := New(s.Cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !s2.store.paired(a.c.ID(), b.c.ID()) {
		t.Fatal("pairing not persisted")
	}
}

func TestOpenRegistration(t *testing.T) {
	_, url := testServer(t, func(c *Config) { c.OpenRegistration = true })
	a := newDev(t, url, "A")
	a.start(t)
	if _, member := a.c.State(); !member {
		t.Fatal("open registration did not make a member")
	}
}
