// Package interop tests Tossbox against the official LocalSend CLI
// (github.com/localsend/localsend releases, "LocalSend-CLI-*-linux-*").
// It is skipped unless TOSSBOX_LOCALSEND_CLI points to that binary;
// scripts/interop.sh downloads it, checks its SHA-256 and runs this test.
package interop

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/tossbox-app/tossbox/internal/config"
	"github.com/tossbox-app/tossbox/internal/core"
)

func freeTCP(t *testing.T) int {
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

func waitFor(t *testing.T, what string, timeout time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func TestLocalSendCLI(t *testing.T) {
	cli := os.Getenv("TOSSBOX_LOCALSEND_CLI")
	if cli == "" {
		t.Skip("TOSSBOX_LOCALSEND_CLI not set (see scripts/interop.sh)")
	}
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("needs `script` (util-linux) to give the CLI a terminal")
	}
	base := t.TempDir()
	tbRecv := filepath.Join(base, "tossbox-recv")
	lsRecv := filepath.Join(base, "localsend-recv")
	lsCfg := filepath.Join(base, "ls-config")
	src := filepath.Join(base, "src")
	for _, d := range []string{tbRecv, lsRecv, filepath.Join(lsCfg, "localsend-cli"), filepath.Join(src, "álbum")} {
		os.MkdirAll(d, 0o755)
	}
	big := make([]byte, 3<<20)
	rand.Read(big)
	os.WriteFile(filepath.Join(src, "dados.bin"), big, 0o644)
	os.WriteFile(filepath.Join(src, "álbum", "nota.txt"), []byte("olá, LocalSend"), 0o644)

	// Tossbox instance.
	tbPort := freeTCP(t)
	cfg := config.Default()
	cfg.Device.Name = "Tossbox Interop"
	cfg.Receive.Folder = tbRecv
	cfg.Network.Port = tbPort
	cfg.Network.MulticastPort = freeUDP(t) // stay off the real network
	os.MkdirAll(filepath.Join(base, "tb"), 0o700)
	os.WriteFile(filepath.Join(base, "tb", "tossbox.toml"), []byte(config.Format(cfg)), 0o600)
	tb, err := core.New(core.Options{ConfigDir: filepath.Join(base, "tb"), DataDir: filepath.Join(base, "tbdata"), NoScan: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := tb.Start(); err != nil {
		t.Fatal(err)
	}
	defer tb.Close()
	events, stop := tb.Subscribe()
	defer stop()

	// The CLI trusts (auto-accepts) the devices in paired-v2.json and also
	// probes their channels, so it finds Tossbox on its test port.
	paired := map[string]any{"version": 1, "devices": map[string]any{
		tb.Fingerprint(): map[string]any{"alias": "Tossbox Interop", "channels": []any{
			map[string]any{"host": "127.0.0.1", "port": tbPort, "protocol": "HTTPS"}}},
	}}
	pb, _ := json.Marshal(paired)
	os.WriteFile(filepath.Join(lsCfg, "localsend-cli", "paired-v2.json"), pb, 0o600)
	lsPort := freeTCP(t)
	env := append(os.Environ(), "XDG_CONFIG_HOME="+lsCfg, "TERM=xterm")

	t.Run("Tossbox sends to LocalSend", func(t *testing.T) {
		cmdline := fmt.Sprintf("%q --alias %q --port %d --destination %q", cli, "LocalSend CLI", lsPort, lsRecv)
		recv := exec.Command("script", "-qfec", cmdline, "/dev/null")
		recv.Env = env
		var out bytes.Buffer
		recv.Stdout, recv.Stderr = &out, &out
		if err := recv.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			recv.Process.Kill()
			recv.Wait()
			exec.Command("pkill", "-P", fmt.Sprint(recv.Process.Pid)).Run()
		}()
		var dev core.Device
		waitFor(t, "LocalSend CLI answering register", 10*time.Second, func() bool {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			d, err := tb.Probe(ctx, fmt.Sprintf("127.0.0.1:%d", lsPort))
			dev = d
			return err == nil
		})
		if !dev.Verified || dev.Alias != "LocalSend CLI" {
			t.Fatalf("device %+v", dev)
		}
		id, err := tb.Send(dev.Fingerprint, []string{filepath.Join(src, "dados.bin"), filepath.Join(src, "álbum")}, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		waitTransfer(t, events, id, core.StateDone)
		got, _ := os.ReadFile(filepath.Join(lsRecv, "dados.bin"))
		if !bytes.Equal(got, big) {
			t.Fatalf("LocalSend received different bytes (%d)", len(got))
		}
		text := "Mensagem do Tossbox para o LocalSend"
		id, err = tb.Send(dev.Fingerprint, nil, &text, "")
		if err != nil {
			t.Fatal(err)
		}
		waitTransfer(t, events, id, core.StateDone)
	})

	t.Run("LocalSend sends to Tossbox", func(t *testing.T) {
		go func() {
			for ev := range events {
				if ev.Type == "request" {
					rq := ev.Data.(core.Request)
					tb.Decide(rq.ID, true, nil, false)
				}
			}
		}()
		send := exec.Command(cli, "--alias", "LocalSend CLI", "--port", fmt.Sprint(lsPort), "--destination", lsRecv,
			"send", "--to", "Tossbox Interop", filepath.Join(src, "dados.bin"), filepath.Join(src, "álbum"))
		send.Env = env
		out, err := send.CombinedOutput()
		if err != nil {
			t.Fatalf("localsend-cli send: %v\n%s", err, out)
		}
		got, _ := os.ReadFile(filepath.Join(tbRecv, "dados.bin"))
		if !bytes.Equal(got, big) {
			t.Fatalf("Tossbox received different bytes (%d)\n%s", len(got), out)
		}
		if b, _ := os.ReadFile(filepath.Join(tbRecv, "álbum", "nota.txt")); string(b) != "olá, LocalSend" {
			t.Fatal("folder not received")
		}
		msg := exec.Command(cli, "--alias", "LocalSend CLI", "--port", fmt.Sprint(lsPort), "--destination", lsRecv,
			"send", "--to", "Tossbox Interop", "--text", "Olá do LocalSend")
		msg.Env = env
		if out, err := msg.CombinedOutput(); err != nil {
			t.Fatalf("text: %v\n%s", err, out)
		}
		waitFor(t, "message in history", 5*time.Second, func() bool {
			for _, h := range tb.History() {
				if h.Direction == "in" && h.Text == "Olá do LocalSend" {
					return true
				}
			}
			return false
		})
	})
}

func waitTransfer(t *testing.T, events <-chan core.Event, id, state string) {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Type != "transfer" {
				continue
			}
			tr := ev.Data.(core.Transfer)
			if tr.ID != id {
				continue
			}
			if tr.State == state {
				return
			}
			if tr.Finished() {
				t.Fatalf("transfer ended as %s: %s", tr.State, tr.Error)
			}
		case <-timeout:
			t.Fatalf("timeout waiting for %s", state)
		}
	}
}
