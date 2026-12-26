package tbcore

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParsePairLink(t *testing.T) {
	good := []struct{ in, server, code, key string }{
		{"https://share.example.com/#pair=123456&k=AbC_d-1&f=ABCDEF", "https://share.example.com", "123456", "AbC_d-1"},
		{"https://share.example.com:8443/tossbox/#pair=123 456&k=K", "https://share.example.com:8443/tossbox", "123456", "K"},
		{"  http://192.0.2.10:8080/#pair=654321  ", "http://192.0.2.10:8080", "654321", ""},
	}
	for _, g := range good {
		s, err := ParsePairLink(g.in)
		if err != nil {
			t.Fatalf("%q: %v", g.in, err)
		}
		var p pairInfo
		_ = json.Unmarshal([]byte(s), &p)
		if p.Server != g.server || p.Code != g.code || p.Key != g.key {
			t.Errorf("%q: got %+v", g.in, p)
		}
	}
	for _, bad := range []string{"", "123456", "ftp://x/#pair=123456", "https://share.example.com/", "https://share.example.com/#pair=12", "https:///#pair=123456"} {
		if _, err := ParsePairLink(bad); err == nil || !strings.HasPrefix(err.Error(), "bad_link") {
			t.Errorf("%q: want bad_link, got %v", bad, err)
		}
	}
}

type events struct{ ch chan [2]string }

func (e *events) OnEvent(kind, data string) {
	select {
	case e.ch <- [2]string{kind, data}:
	default:
	}
}

func (e *events) wait(t *testing.T, kind string, match func(string) bool) string {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for {
		select {
		case ev := <-e.ch:
			if ev[0] == kind && (match == nil || match(ev[1])) {
				return ev[1]
			}
		case <-deadline:
			t.Fatalf("no %s event", kind)
		}
	}
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func open(t *testing.T, name string, mcast int) (*Node, *events, string) {
	t.Helper()
	base := t.TempDir()
	o := NewOptions()
	o.ConfigDir, o.DataDir, o.ReceiveDir = filepath.Join(base, "cfg"), filepath.Join(base, "data"), filepath.Join(base, "in")
	o.Name, o.Model = name, "Pixel Test"
	o.IncludeLoopback, o.NoScan = true, true
	o.Port, o.MulticastPort = freePort(t), mcast
	n, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	ev := &events{ch: make(chan [2]string, 1024)}
	if err := n.Start(ev); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	return n, ev, o.ReceiveDir
}

func TestOpenDefaults(t *testing.T) {
	n, _, recv := open(t, "Celular da Maria", 1)
	var cfg struct {
		Device  struct{ Name, Type, Model string }
		Receive struct{ Folder string }
	}
	_ = json.Unmarshal([]byte(n.Config()), &cfg)
	if cfg.Device.Name != "Celular da Maria" || cfg.Device.Type != "mobile" || cfg.Device.Model != "Pixel Test" || cfg.Receive.Folder != recv {
		t.Fatalf("defaults: %+v", cfg)
	}
	// The receive folder cannot be moved out of the app.
	if err := n.SetConfig(`{"receive":{"folder":"/sdcard/x","pin":"1234"}}`); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal([]byte(n.Config()), &cfg)
	if cfg.Receive.Folder != recv {
		t.Fatalf("folder changed to %q", cfg.Receive.Folder)
	}
	if !strings.Contains(n.Snapshot(), `"pin":"1234"`) {
		t.Fatal("snapshot without the new PIN")
	}
}

// Two Android cores on loopback: probe, send a file, accept, receive.
func TestSendReceive(t *testing.T) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	mcast := c.LocalAddr().(*net.UDPAddr).Port
	c.Close()
	a, _, _ := open(t, "A", mcast)
	b, evB, recvB := open(t, "B", mcast)

	var st struct{ Port int }
	_ = json.Unmarshal([]byte(b.Status()), &st)
	dj, err := a.Probe("127.0.0.1:" + strconv.Itoa(st.Port))
	if err != nil {
		t.Fatal(err)
	}
	var dev struct{ Fingerprint string }
	_ = json.Unmarshal([]byte(dj), &dev)

	src := filepath.Join(t.TempDir(), "foto.jpg")
	data := []byte(strings.Repeat("tossbox ", 50000))
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	paths, _ := json.Marshal([]string{src})
	if _, err := a.Send(dev.Fingerprint, string(paths), "", false, ""); err != nil {
		t.Fatal(err)
	}
	req := evB.wait(t, "request", nil)
	var r struct{ ID string }
	_ = json.Unmarshal([]byte(req), &r)
	if err := b.Decide(r.ID, true, "", false); err != nil {
		t.Fatal(err)
	}
	evB.wait(t, "transfer", func(s string) bool { return strings.Contains(s, `"state":"done"`) })
	got, err := os.ReadFile(filepath.Join(recvB, "foto.jpg"))
	if err != nil || string(got) != string(data) {
		t.Fatalf("received file: %v (%d bytes)", err, len(got))
	}

	// A text message arrives as a "message" event.
	if _, err := a.Send(dev.Fingerprint, "[]", "https://example.com", true, ""); err != nil {
		t.Fatal(err)
	}
	msg := evB.wait(t, "message", nil)
	if !strings.Contains(msg, "https://example.com") {
		t.Fatalf("message: %s", msg)
	}
}

// A registered descriptor is sent under its own name, without a real file
// at that path, and can be read again (resume reopens it).
func TestRegisteredFile(t *testing.T) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	mcast := c.LocalAddr().(*net.UDPAddr).Port
	c.Close()
	a, _, _ := open(t, "A", mcast)
	b, evB, recvB := open(t, "B", mcast)

	src := filepath.Join(t.TempDir(), "escondido.bin")
	data := []byte(strings.Repeat("0123456789", 100000))
	_ = os.WriteFile(src, data, 0o600)
	f, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	virtual := "/content/1/Foto da praia.jpg"
	if err := RegisterFile(virtual, int(f.Fd()), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	f.Close() // the core keeps its own copy of the descriptor
	defer ReleaseFile(virtual)

	var st struct{ Port int }
	_ = json.Unmarshal([]byte(b.Status()), &st)
	dj, err := a.Probe("127.0.0.1:" + strconv.Itoa(st.Port))
	if err != nil {
		t.Fatal(err)
	}
	var dev struct{ Fingerprint string }
	_ = json.Unmarshal([]byte(dj), &dev)
	paths, _ := json.Marshal([]string{virtual})
	if _, err := a.Send(dev.Fingerprint, string(paths), "", false, ""); err != nil {
		t.Fatal(err)
	}
	req := evB.wait(t, "request", nil)
	var r struct{ ID string }
	_ = json.Unmarshal([]byte(req), &r)
	_ = b.Decide(r.ID, true, "", false)
	evB.wait(t, "transfer", func(s string) bool { return strings.Contains(s, `"state":"done"`) })
	got, err := os.ReadFile(filepath.Join(recvB, "Foto da praia.jpg"))
	if err != nil || string(got) != string(data) {
		t.Fatalf("received: %v (%d bytes)", err, len(got))
	}
}
