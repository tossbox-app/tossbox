package rtc

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tossbox-app/tossbox/internal/localsend"
)

type recv struct {
	folder string
	events []string
	decide func(Proposal) Decision
	onProg func(int64)
}

func (r *recv) Decide(ctx context.Context, o Proposal) Decision { return r.decide(o) }
func (r *recv) Event(kind, fileID, fileName, path string, bytes, total int64, err string) {
	if kind != "progress" {
		r.events = append(r.events, kind)
	} else if r.onProg != nil {
		r.onProg(bytes)
	}
}

func pair(t *testing.T) (*Conn, *Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, offer, err := Offer(ctx, Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, answer, err := Answer(ctx, Options{}, offer)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetAnswer(answer); err != nil {
		t.Fatal(err)
	}
	if err := a.WaitOpen(ctx); err != nil {
		t.Fatal(err)
	}
	if err := b.WaitOpen(ctx); err != nil {
		t.Fatal(err)
	}
	return a, b
}

func TestSendOverDataChannel(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	data := make([]byte, 2<<20+123)
	rand.Read(data)
	os.WriteFile(filepath.Join(src, "foto.jpg"), data, 0o644)
	files, err := localsend.PrepareFiles([]localsend.SendItem{{Path: filepath.Join(src, "foto.jpg")}})
	if err != nil {
		t.Fatal(err)
	}
	a, b := pair(t)
	defer a.Close()
	defer b.Close()
	if p := a.Path(); p != "direct" {
		t.Fatalf("path %q", p)
	}
	r := &recv{folder: dst, decide: func(o Proposal) Decision {
		return Decision{Accept: []string{o.Files[0].ID}, Folder: dst}
	}}
	errc := make(chan error, 1)
	go func() { errc <- Receive(context.Background(), b, "SENDER", r) }()
	if err := Send(context.Background(), a, "s1", "Ana", files, func(localsend.SendProgress) {}); err != nil {
		t.Fatal(err)
	}
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dst, "foto.jpg"))
	if !bytes.Equal(got, data) {
		t.Fatal("content differs")
	}
	if len(r.events) != 2 || r.events[1] != "finished" {
		t.Fatalf("events %v", r.events)
	}
}

func TestMessageAndDecline(t *testing.T) {
	text := "Olá"
	files, _ := localsend.PrepareFiles([]localsend.SendItem{{Text: &text}})
	a, b := pair(t)
	defer a.Close()
	defer b.Close()
	gotc := make(chan string, 1)
	r := &recv{decide: func(o Proposal) Decision {
		if o.Message != nil {
			gotc <- *o.Message
		}
		return Decision{Status: 204}
	}}
	go Receive(context.Background(), b, "S", r)
	var delivered bool
	if err := Send(context.Background(), a, "s2", "Ana", files, func(p localsend.SendProgress) { delivered = p.Delivered }); err != nil {
		t.Fatal(err)
	}
	if got := <-gotc; got != "Olá" || !delivered {
		t.Fatalf("message %q delivered %v", got, delivered)
	}

	a2, b2 := pair(t)
	defer a2.Close()
	defer b2.Close()
	go Receive(context.Background(), b2, "S", &recv{decide: func(Proposal) Decision { return Decision{Status: 403} }})
	f2, _ := localsend.PrepareFiles([]localsend.SendItem{{Path: "rtc_test.go"}})
	if err := Send(context.Background(), a2, "s3", "Ana", f2, func(localsend.SendProgress) {}); err != localsend.ErrDeclined {
		t.Fatalf("want declined, got %v", err)
	}
}

func TestResumeOverNewConnection(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	data := make([]byte, 6<<20)
	rand.Read(data)
	p := filepath.Join(src, "video.mp4")
	os.WriteFile(p, data, 0o644)
	files, _ := localsend.PrepareFiles([]localsend.SendItem{{Path: p}})
	accept := func(o Proposal) Decision { return Decision{Accept: []string{o.Files[0].ID}, Folder: dst} }

	// First connection dies after ~2 MiB arrived.
	a, b := pair(t)
	r := &recv{decide: accept}
	r.onProg = func(n int64) {
		if n > 2<<20 {
			go b.Close()
		}
	}
	done := make(chan error, 1)
	go func() { done <- Receive(context.Background(), b, "SENDER", r) }()
	go Send(context.Background(), a, "s4", "Ana", files, func(localsend.SendProgress) {})
	select {
	case <-done:
	case <-time.After(40 * time.Second):
		t.Fatal("receiver did not notice the drop")
	}
	b.Close()
	parts, _ := filepath.Glob(filepath.Join(dst, ".*.tossbox-part"))
	if len(parts) != 1 {
		all, _ := os.ReadDir(dst)
		t.Fatalf("parts %v events %v dir %v", parts, r.events, all)
	}

	// Second connection resumes.
	a2, b2 := pair(t)
	defer a2.Close()
	defer b2.Close()
	go Receive(context.Background(), b2, "SENDER", &recv{decide: accept})
	var first int64 = -1
	err := Send(context.Background(), a2, "s5", "Ana", files, func(pr localsend.SendProgress) {
		if pr.State == "sending" && first < 0 && pr.Bytes > 0 {
			first = pr.Bytes
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	got, _ := os.ReadFile(filepath.Join(dst, "video.mp4"))
	if !bytes.Equal(got, data) {
		t.Fatal("content differs after resume")
	}
	if first < 1<<20 {
		t.Fatalf("did not resume (first progress %d)", first)
	}
}
