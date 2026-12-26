package tbcore

import (
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tossbox-app/tossbox/internal/server"
)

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

func waitServer(t *testing.T, n *Node, ok func(string) bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ok(n.ServerStatus()) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("server status %s", n.ServerStatus())
}

// The phone pairs from the QR link of a desktop (key checked), then both
// send through the server with the local network route off.
func TestPairLinkAndServerRoute(t *testing.T) {
	hostIP(t)
	cfg := server.DefaultConfig()
	cfg.Mode = server.ModePlain
	cfg.Listen = "127.0.0.1:0"
	cfg.DataDir = t.TempDir()
	srv, err := server.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()

	desk, evDesk, recvDesk := open(t, "Notebook", 1)
	phone, evPhone, recvPhone := open(t, "Celular", 2)
	for _, n := range []*Node{desk, phone} {
		if err := n.SetConfig(`{"network":{"localsend":false}}`); err != nil {
			t.Fatal(err)
		}
	}
	invite, err := server.NewInvite(cfg.DataDir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := desk.JoinServer(hs.URL, invite); err != nil {
		t.Fatal(err)
	}
	waitServer(t, desk, func(s string) bool {
		return strings.Contains(s, `"state":"connected"`) && strings.Contains(s, `"member":true`)
	})

	pcJSON, err := desk.PairCreate()
	if err != nil {
		t.Fatal(err)
	}
	var pc struct{ Code, Link string }
	_ = json.Unmarshal([]byte(pcJSON), &pc)

	// A link whose key is not the desktop's is refused and undone.
	bad := strings.Replace(pc.Link, "&k=", "&k=x", 1)
	if _, err := phone.PairLink(bad); err == nil || !strings.HasPrefix(err.Error(), "wrong_key") {
		t.Fatalf("bad key: %v", err)
	}
	if strings.Contains(phone.ServerStatus(), `"name":"Notebook"`) {
		t.Fatal("pairing with the wrong key was kept")
	}
	pcJSON, _ = desk.PairCreate()
	_ = json.Unmarshal([]byte(pcJSON), &pc)
	pj, err := phone.PairLink(pc.Link)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pj, `"name":"Notebook"`) {
		t.Fatalf("paired: %s", pj)
	}
	waitServer(t, desk, func(s string) bool { return strings.Contains(s, `"online":true`) })

	// Phone → desktop through the server.
	var devs []struct {
		Fingerprint, Route string
		Paired             bool
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(devs) == 0 {
		_ = json.Unmarshal([]byte(phone.Devices()), &devs)
		time.Sleep(50 * time.Millisecond)
	}
	if len(devs) != 1 || devs[0].Route != "server" || !devs[0].Paired {
		t.Fatalf("devices: %+v", devs)
	}
	src := filepath.Join(t.TempDir(), "nota.txt")
	_ = os.WriteFile(src, []byte(strings.Repeat("pelo servidor\n", 20000)), 0o600)
	paths, _ := json.Marshal([]string{src})
	if _, err := phone.Send(devs[0].Fingerprint, string(paths), "", false, ""); err != nil {
		t.Fatal(err)
	}
	// Paired devices are favourites, but auto-accept is off by default.
	req := evDesk.wait(t, "request", nil)
	var r struct{ ID string }
	_ = json.Unmarshal([]byte(req), &r)
	_ = desk.Decide(r.ID, true, "[]", false)
	evPhone.wait(t, "transfer", func(s string) bool {
		return strings.Contains(s, `"state":"done"`) && strings.Contains(s, `"path":"direct"`)
	})
	if b, err := os.ReadFile(filepath.Join(recvDesk, "nota.txt")); err != nil || len(b) != 20000*14 {
		t.Fatalf("desktop got %d bytes, %v", len(b), err)
	}

	// Desktop → phone: a text message.
	var dd []struct{ Fingerprint string }
	_ = json.Unmarshal([]byte(desk.Devices()), &dd)
	if _, err := desk.Send(dd[0].Fingerprint, "", "Oi do notebook", true, ""); err != nil {
		t.Fatal(err)
	}
	if m := evPhone.wait(t, "message", nil); !strings.Contains(m, "Oi do notebook") {
		t.Fatalf("message %s", m)
	}
	_ = recvPhone
}
