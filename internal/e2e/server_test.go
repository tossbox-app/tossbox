package e2e

import (
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pion/turn/v5"

	"github.com/tossbox-app/tossbox/internal/config"
	"github.com/tossbox-app/tossbox/internal/core"
	"github.com/tossbox-app/tossbox/internal/server"
)

// hostIP returns a non-loopback IPv4 of this machine (ICE ignores
// loopback), or skips the test.
func hostIP(t *testing.T) string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			return n.IP.String()
		}
	}
	t.Skip("no network interface for WebRTC")
	return ""
}

// startTURN runs a TURN server with TURN REST API credentials, like coturn
// with use-auth-secret.
func startTURN(t *testing.T, ip, secret string) string {
	pc, err := net.ListenPacket("udp4", ip+":0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := turn.NewServer(turn.ServerConfig{
		Realm:       "tossbox-teste",
		AuthHandler: turn.LongTermTURNRESTAuthHandler(secret, nil),
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn:            pc,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{RelayAddress: net.ParseIP(ip), Address: ip},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return pc.LocalAddr().String()
}

func startTossboxServer(t *testing.T, turnAddr, secret string) (*server.Server, string) {
	cfg := server.DefaultConfig()
	cfg.Mode = server.ModePlain
	cfg.Listen = "127.0.0.1:0"
	cfg.DataDir = t.TempDir()
	if turnAddr != "" {
		cfg.TURNSecret = secret
		cfg.TURNURLs = []string{"stun:" + turnAddr, "turn:" + turnAddr + "?transport=udp"}
	}
	s, err := server.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Logf = t.Logf
	hs := httptest.NewServer(s.Handler())
	t.Cleanup(hs.Close)
	return s, hs.URL
}

// startRemote starts an instance with the local network route off, so
// everything goes through the server ("different networks").
func startRemote(t *testing.T, name string, relay bool) *instance {
	return startWith(t, name, freeUDP(t), func(o *core.Options) { o.ForceRelay = relay })
}

func (in *instance) setLAN(on bool) {
	var cfg config.Config
	in.do("GET", "/v1/config", nil, &cfg)
	cfg.Network.LocalSend = on
	in.do("PUT", "/v1/config", cfg, nil)
}

func (in *instance) waitServer(t *testing.T, ok func(core.ServerStatus) bool) core.ServerStatus {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var st core.ServerStatus
		in.do("GET", "/v1/server", nil, &st)
		if ok(st) {
			return st
		}
		time.Sleep(50 * time.Millisecond)
	}
	var st core.ServerStatus
	in.do("GET", "/v1/server", nil, &st)
	t.Fatalf("server status %+v", st)
	return st
}

func (in *instance) waitDevice(t *testing.T, fp string) core.Device {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var ds []core.Device
		in.do("GET", "/v1/devices", nil, &ds)
		for _, d := range ds {
			if d.Fingerprint == fp {
				return d
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("device %s not listed", fp)
	return core.Device{}
}

func pairThroughServer(t *testing.T, srv *server.Server, url string, a, b *instance) {
	t.Helper()
	invite, err := server.NewInvite(srv.Cfg.DataDir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code := a.do("POST", "/v1/server/join", map[string]string{"address": url, "invite": invite}, nil); code != 200 {
		t.Fatalf("join %d", code)
	}
	a.waitServer(t, func(s core.ServerStatus) bool { return s.State == "connected" && s.Member })
	b.do("POST", "/v1/server/join", map[string]string{"address": url}, nil)
	b.waitServer(t, func(s core.ServerStatus) bool { return s.State == "connected" })
	// Joining again with the same address (now with an invite) must
	// reconnect, not leave the route stopped.
	b.do("POST", "/v1/server/join", map[string]string{"address": url, "invite": "XXXX-XXXX"}, nil)
	b.waitServer(t, func(s core.ServerStatus) bool { return s.State == "connected" })

	// b is not a member yet: it cannot show a code, but it can claim one.
	if code := b.do("POST", "/v1/pair/create", nil, nil); code == 200 {
		t.Fatal("guest created a pairing code")
	}
	var pc core.PairCode
	if code := a.do("POST", "/v1/pair/create", nil, &pc); code != 200 || len(pc.Code) != 6 || len(pc.QR) < 21 {
		t.Fatalf("pair create %d %+v", code, pc)
	}
	if !strings.Contains(pc.Link, "#pair="+pc.Code) {
		t.Fatalf("link %s", pc.Link)
	}
	var peer core.PairedPeer
	if code := b.do("POST", "/v1/pair/claim", map[string]string{"code": pc.Code}, &peer); code != 200 || peer.Name != "Notebook da Maria" {
		t.Fatalf("claim %d %+v", code, peer)
	}
	a.waitServer(t, func(s core.ServerStatus) bool { return len(s.Paired) == 1 && s.Paired[0].Online })
}

func sendAndCheck(t *testing.T, a, b *instance, name string, size int, wantPath string) {
	t.Helper()
	src := t.TempDir()
	f, sum := randomFile(t, src, name, size)
	d := a.waitDevice(t, b.core.Fingerprint())
	if d.Route != "server" || !d.Remote || !d.Paired {
		t.Fatalf("device %+v", d)
	}
	var r map[string]string
	if code := a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r); code != 200 {
		t.Fatalf("send %d %v", code, r)
	}
	req := b.waitEvent("request", nil)
	if p := req["peer"].(map[string]any); p["alias"] != a.core.Config().Device.Name || p["verified"] != true {
		t.Fatalf("peer %v", p)
	}
	b.do("POST", "/v1/requests/"+req["id"].(string)+"/decision", map[string]any{"accept": true}, nil)
	done := a.waitTransfer(r["id"], core.StateDone)
	b.waitTransfer(req["id"].(string), core.StateDone)
	if done["path"] != wantPath {
		t.Fatalf("path %v, want %s", done["path"], wantPath)
	}
	if fileHash(t, filepath.Join(b.recv, name)) != sum {
		t.Fatal("content differs")
	}
}

func TestServerRouteDirect(t *testing.T) {
	ip := hostIP(t)
	turnAddr := startTURN(t, ip, "segredo")
	srv, url := startTossboxServer(t, turnAddr, "segredo")
	a := startRemote(t, "Notebook da Maria", false)
	b := startRemote(t, "Celular do João", false)
	a.setLAN(false)
	b.setLAN(false)
	pairThroughServer(t, srv, url, a, b)
	sendAndCheck(t, a, b, "relatório.pdf", 3<<20, "direct")

	// Text message through the server.
	var r map[string]string
	a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "text": "Oi pelo servidor"}, &r)
	m := b.waitEvent("message", nil)
	if m["text"] != "Oi pelo servidor" {
		t.Fatalf("message %v", m)
	}
	a.waitTransfer(r["id"], core.StateDone)

	// The other way around.
	sendAndCheck(t, b, a, "foto.jpg", 500_000, "direct")
}

func TestServerRouteRelay(t *testing.T) {
	ip := hostIP(t)
	turnAddr := startTURN(t, ip, "segredo")
	srv, url := startTossboxServer(t, turnAddr, "segredo")
	a := startRemote(t, "Notebook da Maria", true)
	b := startRemote(t, "Celular do João", true)
	a.setLAN(false)
	b.setLAN(false)
	pairThroughServer(t, srv, url, a, b)
	sendAndCheck(t, a, b, "video.mp4", 4<<20, "relay")
}

func TestServerFallbackFromLAN(t *testing.T) {
	// Paired devices on the same machine with the LAN route on: the LAN is
	// used. With b's LAN route off, a goes through the server by itself.
	hostIP(t)
	srv, url := startTossboxServer(t, "", "")
	mc := freeUDP(t)
	a := start(t, "Notebook da Maria", mc)
	b := start(t, "Celular do João", mc)
	link(t, a, b)
	pairThroughServer(t, srv, url, a, b)
	src := t.TempDir()
	f, _ := randomFile(t, src, "a.bin", 100_000)
	var r map[string]string
	a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r)
	req := b.waitEvent("request", nil)
	b.do("POST", "/v1/requests/"+req["id"].(string)+"/decision", map[string]any{"accept": true}, nil)
	if done := a.waitTransfer(r["id"], core.StateDone); done["path"] != "lan" {
		t.Fatalf("path %v", done["path"])
	}
	d := a.waitDevice(t, b.core.Fingerprint())
	if d.Route != "localsend" || !d.Paired {
		t.Fatalf("device %+v", d)
	}
}

// "Always accept from this device" for a device reached only through the
// server (it is not on the local network): from the request dialog and
// from the device menu. It must be saved and accept the next transfer.
func TestAlwaysAcceptServerOnlyDevice(t *testing.T) {
	ip := hostIP(t)
	turnAddr := startTURN(t, ip, "segredo")
	srv, url := startTossboxServer(t, turnAddr, "segredo")
	a := startRemote(t, "Celular do João", false)
	b := startRemote(t, "Notebook da Maria", false)
	a.setLAN(false)
	b.setLAN(false)
	pairThroughServer(t, srv, url, b, a)
	if d := b.waitDevice(t, a.core.Fingerprint()); d.Route != "server" || d.AutoAccept {
		t.Fatalf("device %+v", d)
	}
	src := t.TempDir()
	saved := func(want bool) {
		t.Helper()
		var favs map[string]core.DevicePrefs
		b.do("GET", "/v1/favorites", nil, &favs)
		p, ok := favs[a.core.Fingerprint()]
		if ok != want || (want && (!p.AutoAccept || p.Alias != "Celular do João")) {
			t.Fatalf("favorites %+v", favs)
		}
		raw, _ := os.ReadFile(filepath.Join(filepath.Dir(b.core.ConfigPath()), "devices.json"))
		if strings.Contains(string(raw), a.core.Fingerprint()) != want {
			t.Fatalf("devices.json: %s", raw)
		}
	}
	sendAuto := func(name string) {
		t.Helper()
		f, _ := randomFile(t, src, name, 50_000)
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r)
		a.waitTransfer(r["id"], core.StateDone)
	}

	// 1. The request dialog's switch.
	f, _ := randomFile(t, src, "primeiro.bin", 50_000)
	var r map[string]string
	a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r)
	req := b.waitEvent("request", nil)
	b.do("POST", "/v1/requests/"+req["id"].(string)+"/decision", map[string]any{"accept": true, "always": true}, nil)
	a.waitTransfer(r["id"], core.StateDone)
	saved(true)
	sendAuto("segundo.bin") // no request this time: it would time out

	// 2. The device menu: off, then on again.
	if code := b.do("PUT", "/v1/devices/"+a.core.Fingerprint()+"/favorite", map[string]bool{"favorite": false, "auto_accept": false}, nil); code != 200 {
		t.Fatalf("unset %d", code)
	}
	saved(false)
	if code := b.do("PUT", "/v1/devices/"+a.core.Fingerprint()+"/favorite", map[string]bool{"favorite": true, "auto_accept": true}, nil); code != 200 {
		t.Fatalf("set %d", code)
	}
	saved(true)
	if d := b.waitDevice(t, a.core.Fingerprint()); !d.AutoAccept || !d.Favorite {
		t.Fatalf("device %+v", d)
	}
	sendAuto("terceiro.bin")
}
