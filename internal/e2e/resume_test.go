package e2e

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tossbox-app/tossbox/internal/core"
)

// cutProxy forwards TCP to a Tossbox instance and can drop a connection in
// the middle of an upload, the way a Wi-Fi hiccup does.
type cutProxy struct {
	ln        net.Listener
	target    string
	forwarded atomic.Int64 // client -> server bytes, all connections

	mu         sync.Mutex
	cutAfter   int64         // drop the connection that crosses this many bytes since arm (0: never)
	refuseFor  time.Duration // after the cut, refuse new connections this long
	refuseTill time.Time
}

func newCutProxy(t *testing.T, targetPort int) *cutProxy {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &cutProxy{ln: ln, target: fmt.Sprintf("127.0.0.1:%d", targetPort)}
	t.Cleanup(func() { ln.Close() })
	go p.serve()
	return p
}

func (p *cutProxy) port() int { return p.ln.Addr().(*net.TCPAddr).Port }

func (p *cutProxy) arm(cutAfter int64, refuseFor time.Duration) {
	p.mu.Lock()
	p.cutAfter, p.refuseFor = cutAfter, refuseFor
	p.mu.Unlock()
	p.forwarded.Store(0)
}

func (p *cutProxy) serve() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		refuse := time.Now().Before(p.refuseTill)
		p.mu.Unlock()
		if refuse {
			c.Close()
			continue
		}
		go p.pipe(c)
	}
}

func (p *cutProxy) pipe(c net.Conn) {
	s, err := net.Dial("tcp", p.target)
	if err != nil {
		c.Close()
		return
	}
	go func() { io.Copy(c, s); c.Close() }()
	buf := make([]byte, 32<<10)
	for {
		k, err := c.Read(buf)
		if k > 0 {
			p.mu.Lock()
			cut := p.cutAfter > 0 && p.forwarded.Load()+int64(k) > p.cutAfter
			if cut {
				p.cutAfter = 0
				p.refuseTill = time.Now().Add(p.refuseFor)
			}
			p.mu.Unlock()
			if cut {
				break
			}
			p.forwarded.Add(int64(k))
			if _, err := s.Write(buf[:k]); err != nil {
				break
			}
		}
		if err != nil {
			break
		}
	}
	c.Close()
	s.Close()
}

func randomFile(t *testing.T, dir, name string, size int) (string, [32]byte) {
	b := make([]byte, size)
	rand.Read(b)
	p := filepath.Join(dir, name)
	os.WriteFile(p, b, 0o644)
	return p, sha256.Sum256(b)
}

func fileHash(t *testing.T, p string) [32]byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(b)
}

// linkVia makes a see b at the proxy's address.
func linkVia(t *testing.T, a, b *instance, port int) {
	t.Helper()
	var d core.Device
	if code := a.do("POST", "/v1/devices/probe", map[string]string{"address": fmt.Sprintf("127.0.0.1:%d", port)}, &d); code != 200 {
		t.Fatalf("probe status %d", code)
	}
	if d.Fingerprint != b.core.Fingerprint() {
		t.Fatalf("probe got %+v", d)
	}
}

func parts(dir string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, ".*.tossbox-part"))
	return m
}

func TestResumeAfterDrop(t *testing.T) {
	const size = 3 << 20
	// Three quick tries: enough to ride out a single drop, short enough
	// that a 3 s outage makes the transfer fail.
	fast := func(o *core.Options) { o.RetryDelay = 100 * time.Millisecond; o.ResumeAttempts = 3 }
	a := startWith(t, "Notebook da Maria", freeUDP(t), fast)
	b := startWith(t, "Computador do João", freeUDP(t), fast)
	proxy := newCutProxy(t, b.port)
	linkVia(t, a, b, proxy.port())
	src := t.TempDir()

	accept := func() string {
		req := b.waitEvent("request", nil)
		b.do("POST", "/v1/requests/"+req["id"].(string)+"/decision", map[string]any{"accept": true}, nil)
		return req["id"].(string)
	}

	t.Run("same session", func(t *testing.T) {
		f, sum := randomFile(t, src, "vídeo.mp4", size)
		proxy.arm(1<<20, 0)
		var r map[string]string
		if code := a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r); code != 200 {
			t.Fatalf("send %d", code)
		}
		in := accept()
		a.waitTransfer(r["id"], core.StateDone)
		b.waitTransfer(in, core.StateDone)
		if fileHash(t, filepath.Join(b.recv, "vídeo.mp4")) != sum {
			t.Fatal("content differs after resume")
		}
		// Starting over would send 1 MiB + 3 MiB; resuming about 3 MiB.
		if got := proxy.forwarded.Load(); got > size+size/6 {
			t.Fatalf("sent %d bytes for a %d byte file: did not resume", got, size)
		}
		if p := parts(b.recv); len(p) != 0 {
			t.Fatalf("partial files left: %v", p)
		}
	})

	t.Run("new session", func(t *testing.T) {
		f, sum := randomFile(t, src, "backup.tar", size)
		// Drop, then stay unreachable longer than the sender's retries.
		proxy.arm(2<<20, 3*time.Second)
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r)
		in := accept()
		a.waitTransfer(r["id"], core.StateFailed)
		// The receiver gives up on the session too (as its idle timer would).
		b.do("POST", "/v1/transfers/"+in+"/cancel", nil, nil)
		b.waitTransfer(in, core.StateCanceled)
		p := parts(b.recv)
		if len(p) != 1 {
			t.Fatalf("want one partial file, got %v", p)
		}
		side, err := os.ReadFile(p[0] + ".json")
		if err != nil || !bytes.Contains(side, []byte(`"prefixSha256"`)) {
			t.Fatalf("sidecar %s %v", side, err)
		}
		time.Sleep(3 * time.Second) // network is back

		proxy.arm(0, 0)
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r)
		in = accept()
		a.waitTransfer(r["id"], core.StateDone)
		b.waitTransfer(in, core.StateDone)
		if fileHash(t, filepath.Join(b.recv, "backup.tar")) != sum {
			t.Fatal("content differs after resume in a new session")
		}
		if got := proxy.forwarded.Load(); got > size/2 {
			t.Fatalf("second session sent %d bytes: did not resume", got)
		}
		if p := parts(b.recv); len(p) != 0 {
			t.Fatalf("partial files left: %v", p)
		}
	})

	t.Run("changed file starts over", func(t *testing.T) {
		f, _ := randomFile(t, src, "planilha.ods", size)
		proxy.arm(1<<20, 3*time.Second)
		var r map[string]string
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r)
		in := accept()
		a.waitTransfer(r["id"], core.StateFailed)
		b.do("POST", "/v1/transfers/"+in+"/cancel", nil, nil)
		b.waitTransfer(in, core.StateCanceled)
		time.Sleep(3 * time.Second)
		// Same name, size and date, different bytes: the prefix hash
		// differs, so the sender starts from zero.
		fi, _ := os.Stat(f)
		_, sum := randomFile(t, src, "planilha.ods", size)
		os.Chtimes(f, fi.ModTime(), fi.ModTime())
		proxy.arm(0, 0)
		a.do("POST", "/v1/send", map[string]any{"device": b.core.Fingerprint(), "files": []string{f}}, &r)
		in = accept()
		a.waitTransfer(r["id"], core.StateDone)
		b.waitTransfer(in, core.StateDone)
		if fileHash(t, filepath.Join(b.recv, "planilha.ods")) != sum {
			t.Fatal("content differs")
		}
		if got := proxy.forwarded.Load(); got < size {
			t.Fatalf("sent only %d bytes of a changed file", got)
		}
	})
	_ = strings.TrimSpace
}
