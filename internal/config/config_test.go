package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDocExample(t *testing.T) {
	// The example from docs/HOW-IT-WORKS.en.md must keep parsing.
	src := `
[device]
name = "Maria's laptop"

[receive]
folder = "~/Downloads/Tossbox"
who_can_send = "paired"   # "everyone" | "paired" | "nobody"
auto_accept = true

[server]
enabled = true
address = "https://share.example.com"
`
	c, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if c.Device.Name != "Maria's laptop" || c.Receive.WhoCanSend != WhoPaired || !c.Receive.AutoAccept {
		t.Fatalf("unexpected: %+v", c)
	}
	if !c.Server.Enabled || c.Server.Address != "https://share.example.com" {
		t.Fatalf("server: %+v", c.Server)
	}
	if c.Network.Port != 53317 || !c.Network.LocalSend {
		t.Fatalf("defaults lost: %+v", c.Network)
	}
}

func TestRoundTrip(t *testing.T) {
	c := Default()
	c.Device.Name = "Notebook \"da\" Maria\\ é"
	c.Receive.PIN = "1234"
	c.Network.MulticastPort = 40000
	c.Interface.IconTheme = "verde"
	got, err := Parse(Format(c))
	if err != nil {
		t.Fatal(err)
	}
	if got != c {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, c)
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{
		"[device\nname = \"x\"",
		"[device]\nname = \"x",
		"[device]\nname = x",
		"[receive]\nwho_can_send = \"some\"",
		"[receive]\nauto_accept = \"yes\"",
		"[device]\nname = \"\"",
		"[[x]]",
		"[device]\nname = \"\\u12\"",
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("expected error for %q", src)
		}
	}
}

func TestEscapes(t *testing.T) {
	c, err := Parse("[device]\nname = \"a\\u00e9\\tb\" # comentário\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Device.Name != "aé\tb" {
		t.Fatalf("got %q", c.Device.Name)
	}
	c, err = Parse("[device]\nname = 'C:\\pasta'\n")
	if err != nil || c.Device.Name != `C:\pasta` {
		t.Fatalf("literal: %q %v", c.Device.Name, err)
	}
}

func TestStore(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "tossbox.toml"))
	if !strings.Contains(string(data), "[receive]") {
		t.Fatal("defaults not written")
	}
	c := s.Get()
	c.Device.Name = "Notebook da Maria"
	if err := s.Update(c); err != nil {
		t.Fatal(err)
	}
	c.Device.Name = " "
	if err := s.Update(c); err == nil {
		t.Fatal("empty name accepted")
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Get().Device.Name != "Notebook da Maria" {
		t.Fatal("not persisted")
	}
	if fi, _ := os.Stat(s.Path()); fi.Mode().Perm() != 0o600 {
		t.Fatalf("perm %v", fi.Mode().Perm())
	}
}
