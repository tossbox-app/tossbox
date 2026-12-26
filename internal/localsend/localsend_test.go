package localsend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tossbox-app/tossbox/internal/identity"
)

// fakeHandler records events and answers requests with a function.
type fakeHandler struct {
	mu      sync.Mutex
	peers   map[string]Peer
	decide  func(s *IncomingSession) Decision
	events  []ReceiveEvent
	cancels []string
	seen    chan *IncomingSession
}

func newFake() *fakeHandler {
	return &fakeHandler{peers: map[string]Peer{}, seen: make(chan *IncomingSession, 10)}
}

func (f *fakeHandler) PeerSeen(p Peer) {
	f.mu.Lock()
	f.peers[p.Fingerprint] = p
	f.mu.Unlock()
}

func (f *fakeHandler) Incoming(ctx context.Context, s *IncomingSession) Decision {
	f.seen <- s
	if f.decide == nil {
		<-ctx.Done()
		return Decision{Status: 403}
	}
	return f.decide(s)
}

func (f *fakeHandler) ReceiveEvent(ev ReceiveEvent) {
	f.mu.Lock()
	f.events = append(f.events, ev)
	f.mu.Unlock()
}

func (f *fakeHandler) RemoteCancel(ip, id string) {
	f.mu.Lock()
	f.cancels = append(f.cancels, id)
	f.mu.Unlock()
}

func (f *fakeHandler) waitEvent(t *testing.T, kind string) ReceiveEvent {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for _, e := range f.events {
			if e.Kind == kind {
				f.mu.Unlock()
				return e
			}
		}
		f.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no %s event", kind)
	return ReceiveEvent{}
}

func newNode(t *testing.T, alias string, h Handler, pin string) *Node {
	t.Helper()
	id, err := identity.Ephemeral()
	if err != nil {
		t.Fatal(err)
	}
	n := &Node{
		Opts:     Options{Port: 0, MulticastPort: freeUDPPort(t), MulticastGroup: "224.0.0.167", HTTPS: true, IncludeLoopback: true},
		ID:       id,
		Alias:    func() string { return alias },
		Settings: func() ServerSettings { return ServerSettings{PIN: pin} },
		Handler:  h,
	}
	if err := n.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Stop)
	return n
}

func freeUDPPort(t *testing.T) int {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func peerOf(n *Node) Peer {
	return Peer{IP: "127.0.0.1", Port: n.Server.Port(), Protocol: "https", Fingerprint: n.ID.Fingerprint}
}

func TestSpecExamplesParse(t *testing.T) {
	// JSON examples from the protocol README (comments removed).
	announce := `{"alias":"Nice Orange","version":"2.0","deviceModel":"Samsung","deviceType":"mobile","fingerprint":"random string","port":53317,"protocol":"https","download":true,"announce":true}`
	var d DeviceInfo
	if err := json.Unmarshal([]byte(announce), &d); err != nil || !d.IsAnnouncement() || d.Port != 53317 {
		t.Fatalf("announce: %+v %v", d, err)
	}
	legacy := `{"alias":"Old","version":"1.0","fingerprint":"x","announcement":true}`
	d = DeviceInfo{}
	if err := json.Unmarshal([]byte(legacy), &d); err != nil || !d.IsAnnouncement() {
		t.Fatalf("legacy announcement not recognized")
	}
	response := `{"alias":"Secret Banana","version":"2.0","deviceModel":"Windows","deviceType":"desktop","fingerprint":"random string","port":53317,"protocol":"https","download":true,"announce":false}`
	d = DeviceInfo{}
	if err := json.Unmarshal([]byte(response), &d); err != nil || d.IsAnnouncement() {
		t.Fatalf("response treated as announcement")
	}
	prep := `{"info":{"alias":"Nice Orange","version":"2.0","deviceModel":"Samsung","deviceType":"mobile","fingerprint":"random string","port":53317,"protocol":"https","download":true},
	"files":{"some file id":{"id":"some file id","fileName":"my image.png","size":324242,"fileType":"image/jpeg","sha256":"*sha256 hash*","preview":"*preview data*","metadata":{"modified":"2021-01-01T12:34:56Z","accessed":"2021-01-01T12:34:56Z"}},
	"another file id":{"id":"another file id","fileName":"another image.jpg","size":1234,"fileType":"image/jpeg","sha256":"*sha256 hash*","preview":"*preview data*"}}}`
	var pr PrepareUploadRequest
	if err := json.Unmarshal([]byte(prep), &pr); err != nil {
		t.Fatal(err)
	}
	f := pr.Files["some file id"]
	if f.Size != 324242 || f.Checksum() != "*sha256 hash*" || f.Metadata == nil {
		t.Fatalf("file: %+v", f)
	}
	if mt, ok := f.ModifiedTime(); !ok || mt.Year() != 2021 {
		t.Fatal("metadata.modified not parsed")
	}
	if _, ok := MessageOf(pr.Files); ok {
		t.Fatal("two images are not a message")
	}
	var resp PrepareUploadResponse
	if err := json.Unmarshal([]byte(`{"sessionId":"mySessionId","files":{"someFileId":"someFileToken"}}`), &resp); err != nil || resp.Files["someFileId"] != "someFileToken" {
		t.Fatal("response")
	}
	if NormalizedType("toaster") != "desktop" || NormalizedType("mobile") != "mobile" {
		t.Fatal("device type fallback")
	}
	// What we send must carry the fields the spec requires.
	b, _ := json.Marshal(DeviceInfo{Alias: "a", Version: ProtocolVersion, DeviceModel: "Linux", DeviceType: "desktop", Fingerprint: "F", Port: 53317, Protocol: "https"})
	for _, k := range []string{`"alias"`, `"version"`, `"deviceModel"`, `"deviceType"`, `"fingerprint"`, `"port"`, `"protocol"`, `"download"`} {
		if !bytes.Contains(b, []byte(k)) {
			t.Errorf("missing %s in %s", k, b)
		}
	}
}

func TestSafeRelPath(t *testing.T) {
	cases := map[string]string{
		"foto.jpg":          "foto.jpg",
		"pasta/sub/a.txt":   "pasta/sub/a.txt",
		"../../etc/passwd":  "etc/passwd",
		"/etc/passwd":       "etc/passwd",
		"a\\..\\..\\b.txt":  "a/b.txt",
		"x/./y/../z":        "x/y/z",
		"bad\x00name\n.txt": "badname.txt",
		"...":               "",
		"  espaço .txt ":    "espaço .txt",
	}
	for in, want := range cases {
		got, err := SafeRelPath(in)
		if want == "" {
			if err == nil {
				t.Errorf("%q: expected error, got %q", in, got)
			}
			continue
		}
		if err != nil || got != filepath.FromSlash(want) {
			t.Errorf("%q: got %q %v want %q", in, got, err, want)
		}
	}
}

func TestUniquePath(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "a (1).txt"), nil, 0o644)
	if got := UniquePath(dir, "a.txt"); got != filepath.Join(dir, "a (2).txt") {
		t.Fatal(got)
	}
	if got := UniquePath(dir, "b.txt"); got != filepath.Join(dir, "b.txt") {
		t.Fatal(got)
	}
	os.WriteFile(filepath.Join(dir, ".bashrc"), nil, 0o644)
	if got := UniquePath(dir, ".bashrc"); got != filepath.Join(dir, ".bashrc (1)") {
		t.Fatal(got)
	}
}

func acceptAll(folder string) func(s *IncomingSession) Decision {
	return func(s *IncomingSession) Decision {
		var ids []string
		for _, f := range s.Files {
			ids = append(ids, f.ID)
		}
		if s.Message != nil {
			return Decision{}
		}
		return Decision{Accept: ids, Folder: folder}
	}
}

func TestRegisterVerifiesCertificate(t *testing.T) {
	ha, hb := newFake(), newFake()
	a := newNode(t, "Notebook da Maria", ha, "")
	b := newNode(t, "Computador do João", hb, "")
	p, err := a.Client.Register(context.Background(), "https", "127.0.0.1", b.Server.Port(), "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Info.Alias != "Computador do João" || p.Fingerprint != b.ID.Fingerprint || !p.Verified {
		t.Fatalf("peer %+v", p)
	}
	// b learned about a through the register request, verified by mTLS.
	hb.mu.Lock()
	got, ok := hb.peers[a.ID.Fingerprint]
	hb.mu.Unlock()
	if !ok || !got.Verified || got.Info.Alias != "Notebook da Maria" {
		t.Fatalf("b did not see a verified: %+v", got)
	}
	// Pinning: a wrong expected fingerprint fails.
	_, err = a.Client.Register(context.Background(), "https", "127.0.0.1", b.Server.Port(), strings.Repeat("0", 64))
	if err == nil {
		t.Fatal("fingerprint pinning not enforced")
	}
}

func TestSendFilesAndFolder(t *testing.T) {
	ha, hb := newFake(), newFake()
	a := newNode(t, "A", ha, "")
	b := newNode(t, "B", hb, "")
	dest := t.TempDir()
	hb.decide = acceptAll(dest)

	src := t.TempDir()
	big := bytes.Repeat([]byte("tossbox-"), 200000) // 1.6 MB
	os.WriteFile(filepath.Join(src, "grande.bin"), big, 0o644)
	os.MkdirAll(filepath.Join(src, "álbum", "sub"), 0o755)
	os.WriteFile(filepath.Join(src, "álbum", "sub", "nota.txt"), []byte("olá"), 0o644)
	os.WriteFile(filepath.Join(dest, "grande.bin"), []byte("já existia"), 0o644)

	var last SendProgress
	err := a.Client.Send(context.Background(), peerOf(b),
		[]SendItem{{Path: filepath.Join(src, "grande.bin")}, {Path: filepath.Join(src, "álbum")}}, "",
		func(p SendProgress) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if last.State != "done" || last.Bytes != last.Total || last.FilesDone != 2 {
		t.Fatalf("progress %+v", last)
	}
	got, _ := os.ReadFile(filepath.Join(dest, "grande (1).bin"))
	if !bytes.Equal(got, big) {
		t.Fatal("big file differs (or name collision not handled)")
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "álbum", "sub", "nota.txt")); string(b) != "olá" {
		t.Fatal("folder structure not kept")
	}
	hb.waitEvent(t, "finished")
	s := <-hb.seen
	if s.Peer.Fingerprint != a.ID.Fingerprint || !s.Peer.Verified || s.Peer.Info.DeviceType != "desktop" {
		t.Fatalf("sender identity: %+v", s.Peer)
	}
}

func TestTextMessage(t *testing.T) {
	ha, hb := newFake(), newFake()
	a := newNode(t, "A", ha, "")
	b := newNode(t, "B", hb, "")
	hb.decide = acceptAll(t.TempDir())
	text := "Olá! Link: https://example.com"
	var last SendProgress
	if err := a.Client.Send(context.Background(), peerOf(b), []SendItem{{Text: &text}}, "", func(p SendProgress) { last = p }); err != nil {
		t.Fatal(err)
	}
	s := <-hb.seen
	if s.Message == nil || *s.Message != text {
		t.Fatalf("message not recognized: %+v", s)
	}
	if !last.Delivered {
		t.Fatal("204 not reported as delivered")
	}
	if !strings.HasSuffix(s.Files[0].FileName, ".txt") || s.Files[0].FileType != "text/plain" {
		t.Fatalf("message shape: %+v", s.Files[0])
	}
}

func TestDecline(t *testing.T) {
	ha, hb := newFake(), newFake()
	a := newNode(t, "A", ha, "")
	b := newNode(t, "B", hb, "")
	hb.decide = func(*IncomingSession) Decision { return Decision{Status: 403} }
	f := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	err := a.Client.Send(context.Background(), peerOf(b), []SendItem{{Path: f}}, "", func(SendProgress) {})
	if !errors.Is(err, ErrDeclined) {
		t.Fatalf("got %v", err)
	}
}

func TestPIN(t *testing.T) {
	ha, hb := newFake(), newFake()
	a := newNode(t, "A", ha, "")
	b := newNode(t, "B", hb, "4321")
	dest := t.TempDir()
	hb.decide = acceptAll(dest)
	f := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	send := func(pin string) error {
		return a.Client.Send(context.Background(), peerOf(b), []SendItem{{Path: f}}, pin, func(SendProgress) {})
	}
	if err := send(""); !errors.Is(err, ErrPINRequired) {
		t.Fatalf("no pin: %v", err)
	}
	if err := send("0000"); !errors.Is(err, ErrPINInvalid) {
		t.Fatalf("bad pin: %v", err)
	}
	if err := send("4321"); err != nil {
		t.Fatalf("good pin: %v", err)
	}
	send("1")
	send("2")
	send("3")
	if err := send("4321"); !errors.Is(err, ErrTooMany) {
		t.Fatalf("after 3 wrong attempts: %v", err)
	}
}

func TestBusyAndCancelWhileWaiting(t *testing.T) {
	ha, hb, hc := newFake(), newFake(), newFake()
	a := newNode(t, "A", ha, "")
	b := newNode(t, "B", hb, "")
	c := newNode(t, "C", hc, "")
	// b never decides (fake waits for ctx).
	f := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		errc <- a.Client.Send(ctx, peerOf(b), []SendItem{{Path: f}}, "", func(SendProgress) {})
	}()
	<-hb.seen
	err := c.Client.Send(context.Background(), peerOf(b), []SendItem{{Path: f}}, "", func(SendProgress) {})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("second sender: %v", err)
	}
	cancel()
	if err := <-errc; err == nil {
		t.Fatal("cancelled send returned nil")
	}
	// The slot is free again.
	deadline := time.Now().Add(3 * time.Second)
	for {
		b.Server.mu.Lock()
		free := b.Server.session == nil
		b.Server.mu.Unlock()
		if free {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("session slot not released")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestChecksumMismatch(t *testing.T) {
	ha, hb := newFake(), newFake()
	a := newNode(t, "A", ha, "")
	b := newNode(t, "B", hb, "")
	dest := t.TempDir()
	hb.decide = acceptAll(dest)
	data := []byte("conteúdo")
	good := sha256.Sum256(data)
	files := map[string]FileDTO{
		"ok":  {ID: "ok", FileName: "ok.txt", Size: int64(len(data)), FileType: "text/plain", SHA256: hex.EncodeToString(good[:])},
		"bad": {ID: "bad", FileName: "bad.txt", Size: int64(len(data)), FileType: "text/plain", SHA256: strings.Repeat("a", 64)},
	}
	resp, err := a.Client.PrepareUpload(context.Background(), peerOf(b), files, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Client.Upload(context.Background(), peerOf(b), resp.SessionID, "ok", resp.Files["ok"], bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	err = a.Client.Upload(context.Background(), peerOf(b), resp.SessionID, "bad", resp.Files["bad"], bytes.NewReader(data), int64(len(data)))
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 422 {
		t.Fatalf("expected 422, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "bad.txt")); err == nil {
		t.Fatal("corrupt file kept")
	}
	// Wrong token is refused.
	err = a.Client.Upload(context.Background(), peerOf(b), resp.SessionID, "bad", "nope", bytes.NewReader(data), int64(len(data)))
	if !errors.As(err, &se) || se.Code != 403 {
		t.Fatalf("expected 403, got %v", err)
	}
	entries, _ := os.ReadDir(dest)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tossbox-part") {
			t.Fatal("partial file left behind")
		}
	}
}

func TestReceiverCancelNotifiesSender(t *testing.T) {
	ha, hb := newFake(), newFake()
	a := newNode(t, "A", ha, "")
	b := newNode(t, "B", hb, "")
	// b receives a cancel for a session it does not own: it is ours (a sends to b).
	if err := b.Client.Cancel(context.Background(), peerOf(a), "remote-session"); err != nil {
		t.Fatal(err)
	}
	ha.mu.Lock()
	defer ha.mu.Unlock()
	if len(ha.cancels) != 1 || ha.cancels[0] != "remote-session" {
		t.Fatalf("cancels %v", ha.cancels)
	}
}

func TestMulticastDiscoveryLoopback(t *testing.T) {
	ha, hb := newFake(), newFake()
	port := freeUDPPort(t)
	mk := func(alias string, h *fakeHandler) *Node {
		id, _ := identity.Ephemeral()
		n := &Node{
			Opts:     Options{Port: 0, MulticastPort: port, MulticastGroup: "224.0.0.167", HTTPS: true, IncludeLoopback: true},
			ID:       id,
			Alias:    func() string { return alias },
			Settings: func() ServerSettings { return ServerSettings{} },
			Handler:  h,
		}
		if err := n.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(n.Stop)
		return n
	}
	a := mk("A", ha)
	b := mk("B", hb)
	if !a.MulticastOK() || !b.MulticastOK() {
		t.Skip("multicast not available here")
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		ha.mu.Lock()
		pa, okA := ha.peers[b.ID.Fingerprint]
		ha.mu.Unlock()
		hb.mu.Lock()
		pb, okB := hb.peers[a.ID.Fingerprint]
		hb.mu.Unlock()
		if okA && okB && pa.Verified && pb.Verified {
			if pa.Port != b.Server.Port() {
				t.Fatalf("wrong port for b: %d", pa.Port)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("devices did not find each other over multicast")
}

// holdPorts listens on n consecutive TCP ports and returns the first.
func holdPorts(t *testing.T, n int) int {
	t.Helper()
	for try := 0; try < 50; try++ {
		l, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		base := l.Addr().(*net.TCPAddr).Port
		held := []net.Listener{l}
		for p := base + 1; p < base+n && p <= 65535; p++ {
			l, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
			if err != nil {
				break
			}
			held = append(held, l)
		}
		if len(held) == n {
			t.Cleanup(func() {
				for _, l := range held {
					l.Close()
				}
			})
			return base
		}
		for _, l := range held {
			l.Close()
		}
	}
	t.Skip("no run of free ports")
	return 0
}

func TestPortFallbackAnnouncesRealPort(t *testing.T) {
	taken := holdPorts(t, 1)
	ha, hb := newFake(), newFake()
	id, _ := identity.Ephemeral()
	a := &Node{
		Opts:     Options{Port: taken, MulticastPort: freeUDPPort(t), MulticastGroup: "224.0.0.167", HTTPS: true, IncludeLoopback: true},
		ID:       id,
		Alias:    func() string { return "A" },
		Settings: func() ServerSettings { return ServerSettings{} },
		Handler:  ha,
	}
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Stop)
	got := a.Server.Port()
	if got <= taken || got > taken+PortFallback || !a.PortFallback() {
		t.Fatalf("port %d (taken %d), fallback %v", got, taken, a.PortFallback())
	}
	if a.Self().Port != got {
		t.Fatalf("announces %d, listens on %d", a.Self().Port, got)
	}
	if err := a.Start(); err == nil {
		t.Fatal("second Start bound again")
	}
	// Our register request (the answer to an announcement) carries the
	// real port, so the other side connects back to it.
	b := newNode(t, "B", hb, "")
	if _, err := a.Client.Register(context.Background(), "https", "127.0.0.1", b.Server.Port(), b.ID.Fingerprint); err != nil {
		t.Fatal(err)
	}
	hb.mu.Lock()
	seen := hb.peers[a.ID.Fingerprint]
	hb.mu.Unlock()
	if seen.Port != got {
		t.Fatalf("b learned port %d, want %d", seen.Port, got)
	}
	// And b reaches a there (the info endpoint answers).
	resp, err := b.Client.transport(a.ID.Fingerprint).RoundTrip(mustReq(t, "https://127.0.0.1:"+fmt.Sprint(got)+apiPrefix+"info"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var info DeviceInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil || info.Fingerprint != a.ID.Fingerprint {
		t.Fatalf("info %+v %v", info, err)
	}
}

func mustReq(t *testing.T, u string) *http.Request {
	r, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPortBusyEverywhere(t *testing.T) {
	base := holdPorts(t, PortFallback+1)
	id, _ := identity.Ephemeral()
	n := &Node{
		Opts:     Options{Port: base, MulticastPort: freeUDPPort(t), MulticastGroup: "224.0.0.167", HTTPS: true, IncludeLoopback: true},
		ID:       id,
		Alias:    func() string { return "A" },
		Settings: func() ServerSettings { return ServerSettings{} },
		Handler:  newFake(),
	}
	err := n.Start()
	var pb *PortBusyError
	if !errors.As(err, &pb) || pb.Port != base || !strings.HasPrefix(err.Error(), "port_busy:") {
		t.Fatalf("err %v", err)
	}
	n.Stop() // must not panic
}

func TestStopFreesPortRightAway(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	for i := 0; i < 20; i++ {
		id, _ := identity.Ephemeral()
		n := &Node{
			Opts:     Options{Port: port, MulticastPort: freeUDPPort(t), MulticastGroup: "224.0.0.167", HTTPS: i%2 == 0},
			ID:       id,
			Alias:    func() string { return "A" },
			Settings: func() ServerSettings { return ServerSettings{} },
			Handler:  newFake(),
		}
		if err := n.Start(); err != nil {
			t.Fatal(err)
		}
		if n.Server.Port() != port {
			t.Fatalf("round %d: port %d, want %d (old listener still open)", i, n.Server.Port(), port)
		}
		n.Stop()
	}
}

// The official LocalSend app binds the multicast port with SO_REUSEADDR
// (Dart's default). Both must bind it and both must hear announcements.
func TestMulticastSharedWithAnotherApp(t *testing.T) {
	port := freeUDPPort(t)
	lc := net.ListenConfig{Control: reuseAddrOnly}
	other, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		t.Skip("SO_REUSEADDR not available: ", err)
	}
	defer other.Close()
	oc := other.(*net.UDPConn)
	joined := false
	for _, ip := range localIPv4(true) {
		if joinGroup(oc, net.ParseIP("224.0.0.167"), ip) == nil {
			joined = true
		}
	}
	if !joined {
		t.Skip("multicast not available here")
	}
	ha, hb := newFake(), newFake()
	mk := func(alias string, h *fakeHandler) *Node {
		id, _ := identity.Ephemeral()
		n := &Node{
			Opts:     Options{Port: 0, MulticastPort: port, MulticastGroup: "224.0.0.167", HTTPS: true, IncludeLoopback: true},
			ID:       id,
			Alias:    func() string { return alias },
			Settings: func() ServerSettings { return ServerSettings{} },
			Handler:  h,
		}
		if err := n.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(n.Stop)
		return n
	}
	a := mk("A", ha)
	if !a.MulticastOK() {
		t.Fatal("multicast port not shared with the other app")
	}
	b := mk("B", hb)
	// The other app hears our announcement.
	oc.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 64<<10)
	heard := false
	for !heard {
		n, _, err := oc.ReadFrom(buf)
		if err != nil {
			t.Fatal("the other app heard nothing: ", err)
		}
		var d DeviceInfo
		if json.Unmarshal(buf[:n], &d) == nil && (d.Fingerprint == a.ID.Fingerprint || d.Fingerprint == b.ID.Fingerprint) {
			heard = true
		}
	}
	// And we still hear each other.
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		ha.mu.Lock()
		_, ok := ha.peers[b.ID.Fingerprint]
		ha.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("A did not hear B while sharing the port")
}
