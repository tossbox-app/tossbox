// Package e2e runs two complete Tossbox instances (core + control API) on
// loopback, on different ports, and drives them the way the interface
// does: over the unix-socket control API with its token, and the event
// stream.
package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tossbox-app/tossbox/internal/config"
	"github.com/tossbox-app/tossbox/internal/control"
	"github.com/tossbox-app/tossbox/internal/core"
)

type instance struct {
	t      *testing.T
	core   *core.Core
	ctl    *control.Server
	http   *http.Client
	token  string
	recv   string
	port   int
	events chan core.Event
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func freeUDP(t *testing.T) int {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func start(t *testing.T, name string, mcast int) *instance {
	t.Helper()
	return startWith(t, name, mcast, nil)
}

func startWith(t *testing.T, name string, mcast int, tune func(*core.Options)) *instance {
	t.Helper()
	return startOn(t, name, mcast, freePort(t), tune)
}

// startOn starts an instance configured for the TCP port port; in.port is
// the port it really uses (another one when port is taken).
func startOn(t *testing.T, name string, mcast, port int, tune func(*core.Options)) *instance {
	t.Helper()
	base := t.TempDir()
	recv := filepath.Join(base, "Recebidos")
	cfg := config.Default()
	cfg.Device.Name = name
	cfg.Receive.Folder = recv
	cfg.Network.Port = port
	cfg.Network.MulticastPort = mcast
	os.MkdirAll(filepath.Join(base, "cfg"), 0o700)
	os.WriteFile(filepath.Join(base, "cfg", "tossbox.toml"), []byte(config.Format(cfg)), 0o600)
	opts := core.Options{ConfigDir: filepath.Join(base, "cfg"), DataDir: filepath.Join(base, "data"),
		IncludeLoopback: true, NoScan: true, RequestTimeout: 20 * time.Second}
	if tune != nil {
		tune(&opts)
	}
	c, err := core.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	// Short path: unix sockets are limited to ~108 bytes.
	rdir, _ := os.MkdirTemp("", "tbx")
	ctl := &control.Server{Core: c, Dir: rdir}
	if err := ctl.Listen(); err != nil {
		t.Fatal(err)
	}
	go ctl.Serve()
	tok, _ := os.ReadFile(control.TokenPath(rdir))
	sock := control.SocketPath(rdir)
	in := &instance{
		t: t, core: c, ctl: ctl, recv: recv, port: port, token: strings.TrimSpace(string(tok)),
		http: &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}}},
		events: make(chan core.Event, 512),
	}
	t.Cleanup(func() {
		ctl.Close()
		c.Close()
		os.RemoveAll(rdir)
	})
	if p := c.Status().Port; p != 0 {
		in.port = p
	}
	go in.readEvents()
	return in
}

func (in *instance) do(method, path string, body any, out any) int {
	in.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://tossbox"+path, r)
	req.Header.Set("Authorization", "Bearer "+in.token)
	resp, err := in.http.Do(req)
	if err != nil {
		in.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func (in *instance) readEvents() {
	req, _ := http.NewRequest("GET", "http://tossbox/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+in.token)
	resp, err := in.http.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var typ string
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			typ = line[7:]
		case strings.HasPrefix(line, "data: "):
			var data any
			json.Unmarshal([]byte(line[6:]), &data)
			select {
			case in.events <- core.Event{Type: typ, Data: data}:
			default:
			}
		}
	}
}

// waitEvent waits for an event of type typ for which match returns true.
func (in *instance) waitEvent(typ string, match func(map[string]any) bool) map[string]any {
	in.t.Helper()
	timeout := time.After(15 * time.Second)
	for {
		select {
		case ev := <-in.events:
			if ev.Type != typ {
				continue
			}
			m, _ := ev.Data.(map[string]any)
			if match == nil || match(m) {
				return m
			}
		case <-timeout:
			in.t.Fatalf("timeout waiting for %s event", typ)
		}
	}
}

func (in *instance) waitTransfer(id, state string) map[string]any {
	in.t.Helper()
	return in.waitEvent("transfer", func(m map[string]any) bool { return m["id"] == id && m["state"] == state })
}

func link(t *testing.T, a, b *instance) {
	t.Helper()
	var d core.Device
	if code := a.do("POST", "/v1/devices/probe", map[string]string{"address": fmt.Sprintf("127.0.0.1:%d", b.port)}, &d); code != 200 {
		t.Fatalf("probe status %d", code)
	}
	if d.Fingerprint != b.core.Fingerprint() || !d.Verified {
		t.Fatalf("probe got %+v", d)
	}
}

func writeFile(t *testing.T, dir, name string, size int) string {
	p := filepath.Join(dir, name)
	b := bytes.Repeat([]byte{'t', 'b', 'x', '\n'}, size/4)
	os.WriteFile(p, b, 0o644)
	return p
}

func TestTwoInstancesLoopback(t *testing.T) {
	mc := freeUDP(t)
	a := start(t, "Notebook da Maria", mc)
	b := start(t, "Computador do João", mc)
	link(t, a, b)
	src := t.TempDir()
	f1 := writeFile(t, src, "relatório.pdf", 3<<20)
	f2 := writeFile(t, src, "foto.jpg", 1000)

	t.Run("token required", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "http://tossbox/v1/status", nil)
		resp, err := a.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("status without token: %d", resp.StatusCode)
		}
	})

	t.Run("send and accept", func(t *testing.T) {
		var r map[string]string
		if code := a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f1, f2}}, &r); code != 200 {
			t.Fatalf("send: %d %v", code, r)
		}
		req := b.waitEvent("request", nil)
		peer := req["peer"].(map[string]any)
		if peer["alias"] != "Notebook da Maria" || peer["verified"] != true {
			t.Fatalf("request peer %v", peer)
		}
		if len(req["files"].([]any)) != 2 {
			t.Fatalf("files %v", req["files"])
		}
		b.do("POST", "/v1/requests/"+req["id"].(string)+"/decision", map[string]any{"accept": true}, nil)
		a.waitTransfer(r["id"], core.StateDone)
		done := b.waitTransfer(req["id"].(string), core.StateDone)
		if len(done["received"].([]any)) != 2 {
			t.Fatalf("received %v", done["received"])
		}
		got, _ := os.ReadFile(filepath.Join(b.recv, "relatório.pdf"))
		want, _ := os.ReadFile(f1)
		if !bytes.Equal(got, want) {
			t.Fatal("content differs")
		}
		var hist []core.HistoryEntry
		b.do("GET", "/v1/history", nil, &hist)
		if len(hist) == 0 || hist[0].Direction != "in" || len(hist[0].Files) != 2 || hist[0].Files[0].Path == "" {
			t.Fatalf("history %+v", hist)
		}
	})

	t.Run("decline", func(t *testing.T) {
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f2}}, &r)
		req := b.waitEvent("request", nil)
		b.do("POST", "/v1/requests/"+req["id"].(string)+"/decision", map[string]any{"accept": false}, nil)
		a.waitTransfer(r["id"], core.StateDeclined)
	})

	t.Run("text message", func(t *testing.T) {
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "text": "Olá, João!"}, &r)
		m := b.waitEvent("message", nil)
		if m["text"] != "Olá, João!" {
			t.Fatalf("message %v", m)
		}
		a.waitTransfer(r["id"], core.StateDone)
	})

	t.Run("always accept from this device", func(t *testing.T) {
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f2}}, &r)
		req := b.waitEvent("request", nil)
		b.do("POST", "/v1/requests/"+req["id"].(string)+"/decision", map[string]any{"accept": true, "always": true}, nil)
		a.waitTransfer(r["id"], core.StateDone)
		// Next time: no request, straight to done.
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f2}}, &r)
		a.waitTransfer(r["id"], core.StateDone)
		if _, err := os.Stat(filepath.Join(b.recv, "foto (2).jpg")); err != nil {
			t.Fatal("auto-accepted file missing")
		}
		var favs map[string]core.DevicePrefs
		b.do("GET", "/v1/favorites", nil, &favs)
		if !favs[a.core.Fingerprint()].AutoAccept {
			t.Fatalf("favorites %+v", favs)
		}
		b.do("PUT", "/v1/devices/"+a.core.Fingerprint()+"/favorite", map[string]bool{"favorite": false, "auto_accept": false}, nil)
	})

	t.Run("who can send: favorites only and nobody", func(t *testing.T) {
		var cfg config.Config
		b.do("PUT", "/v1/config", map[string]any{"receive": map[string]any{"who_can_send": "paired", "folder": b.recv}}, &cfg)
		if cfg.Receive.WhoCanSend != "paired" || cfg.Device.Name != "Computador do João" {
			t.Fatalf("partial config update: %+v", cfg)
		}
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f2}}, &r)
		a.waitTransfer(r["id"], core.StateDeclined)
		b.do("PUT", "/v1/config", map[string]any{"receive": map[string]any{"who_can_send": "nobody", "folder": b.recv}}, nil)
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "text": "oi"}, &r)
		a.waitTransfer(r["id"], core.StateDeclined)
		b.do("PUT", "/v1/config", map[string]any{"receive": map[string]any{"who_can_send": "everyone", "folder": b.recv}}, nil)
	})

	t.Run("receiving off and back on", func(t *testing.T) {
		b.do("PUT", "/v1/config", map[string]any{"receive": map[string]any{"who_can_send": "paired", "folder": b.recv}}, nil)
		var rc map[string]any
		b.do("PUT", "/v1/receiving", map[string]bool{"enabled": false}, &rc)
		if rc["enabled"] != false || rc["who_can_send"] != "nobody" {
			t.Fatalf("off: %v", rc)
		}
		var st core.Status
		b.do("GET", "/v1/status", nil, &st)
		if st.Receiving || !st.LocalSend {
			t.Fatalf("status %+v", st)
		}
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "text": "oi"}, &r)
		a.waitTransfer(r["id"], core.StateDeclined)
		// b can still send while not receiving.
		b.do("POST", "/v1/send", map[string]any{"device": a.core.Fingerprint(), "text": "ainda envio"}, &r)
		a.waitEvent("message", func(m map[string]any) bool { return m["text"] == "ainda envio" })
		b.do("PUT", "/v1/receiving", map[string]bool{"enabled": true}, &rc)
		if rc["enabled"] != true || rc["who_can_send"] != "paired" {
			t.Fatalf("on: %v", rc)
		}
		b.do("PUT", "/v1/config", map[string]any{"receive": map[string]any{"who_can_send": "everyone", "folder": b.recv}}, nil)
	})

	t.Run("pin", func(t *testing.T) {
		b.do("PUT", "/v1/config", map[string]any{"receive": map[string]any{"pin": "2468", "folder": b.recv, "who_can_send": "everyone"}}, nil)
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "text": "com pin"}, &r)
		tr := a.waitTransfer(r["id"], core.StatePINRequired)
		if tr["error"] != "pin_required" {
			t.Fatalf("error %v", tr["error"])
		}
		// Any client can answer with the PIN for a transfer it did not start.
		var bad map[string]string
		a.do("POST", "/v1/transfers/"+r["id"]+"/pin", map[string]string{"pin": "1111"}, &bad)
		tr = a.waitTransfer(bad["id"], core.StatePINRequired)
		if tr["error"] != "pin_invalid" {
			t.Fatalf("error %v", tr["error"])
		}
		if code := a.do("POST", "/v1/transfers/"+r["id"]+"/pin", map[string]string{"pin": "2468"}, nil); code != 409 {
			t.Fatalf("retry of an already retried transfer: %d", code)
		}
		a.do("POST", "/v1/transfers/"+bad["id"]+"/pin", map[string]string{"pin": "2468"}, &r)
		a.waitTransfer(r["id"], core.StateDone)
		b.do("PUT", "/v1/config", map[string]any{"receive": map[string]any{"pin": "", "folder": b.recv, "who_can_send": "everyone"}}, nil)
	})

	t.Run("sender cancels while asking", func(t *testing.T) {
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f2}}, &r)
		req := b.waitEvent("request", nil)
		a.do("POST", "/v1/transfers/"+r["id"]+"/cancel", nil, nil)
		a.waitTransfer(r["id"], core.StateCanceled)
		closed := b.waitEvent("request_closed", func(m map[string]any) bool { return m["id"] == req["id"] })
		if closed["reason"] != "canceled_by_sender" {
			t.Fatalf("reason %v", closed["reason"])
		}
	})

	t.Run("rename is announced", func(t *testing.T) {
		b.do("PUT", "/v1/config", map[string]any{"device": map[string]any{"name": "Mesa do João"}}, nil)
		link(t, a, b)
		a.waitEvent("devices", func(m map[string]any) bool { return true })
		found := false
		for _, d := range a.core.Devices() {
			found = found || d.Alias == "Mesa do João"
		}
		if !found {
			t.Fatal("new name not seen")
		}
	})
}

func TestMulticastFindsEachOther(t *testing.T) {
	mc := freeUDP(t)
	a := start(t, "A", mc)
	b := start(t, "B", mc)
	if !a.core.Status().Multicast {
		t.Skip("no multicast here")
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		da, db := a.core.Devices(), b.core.Devices()
		if len(da) > 0 && len(db) > 0 && da[0].Fingerprint == b.core.Fingerprint() && db[0].Fingerprint == a.core.Fingerprint() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("instances did not discover each other")
}

// The configured port is taken (by the official LocalSend app, say): the
// core falls back to a free port right after it, says so in the status,
// announces the real port, and others still find it and send to it.
func TestPortTakenFallsBack(t *testing.T) {
	busy, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	taken := busy.Addr().(*net.TCPAddr).Port
	mc := freeUDP(t)
	a := startOn(t, "Celular", mc, taken, nil)
	st := a.core.Status()
	if st.Error != "" || !st.LocalSend {
		t.Fatalf("status %+v", st)
	}
	if st.Port == taken || st.Port < taken+1 || st.Port > taken+10 || st.PreferredPort != taken {
		t.Fatalf("port %d preferred %d (taken %d)", st.Port, st.PreferredPort, taken)
	}
	b := start(t, "Notebook", mc)
	if b.core.Status().PreferredPort != 0 {
		t.Fatal("free port reported as a fallback")
	}
	if !b.core.Status().Multicast {
		link(t, b, a)
	} else {
		deadline := time.Now().Add(8 * time.Second)
		for len(b.core.Devices()) == 0 && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}
	}
	devs := b.core.Devices()
	if len(devs) == 0 || devs[0].Fingerprint != a.core.Fingerprint() || devs[0].Port != st.Port {
		t.Fatalf("b sees %+v, want port %d", devs, st.Port)
	}
	var r map[string]string
	if code := b.do("POST", "/v1/send", map[string]any{"device": a.core.Fingerprint(), "text": "oi"}, &r); code != 200 {
		t.Fatalf("send: %d %v", code, r)
	}
	a.waitEvent("message", nil)
}

// Changing the settings restarts the local network: the new server must
// bind the same port again, not fall back because the old one lingers.
func TestRestartKeepsPort(t *testing.T) {
	a := start(t, "A", freeUDP(t))
	for i := 0; i < 5; i++ {
		cfg := a.core.Config()
		cfg.Network.HTTPS = !cfg.Network.HTTPS
		if err := a.core.UpdateConfig(cfg); err != nil {
			t.Fatal(err)
		}
		if st := a.core.Status(); st.Port != a.port || st.PreferredPort != 0 {
			t.Fatalf("restart %d: port %d preferred %d, want %d", i, st.Port, st.PreferredPort, a.port)
		}
	}
}
