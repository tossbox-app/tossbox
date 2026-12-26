package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Device is a registered device (public data only).
type Device struct {
	ID       string    `json:"id"`
	Pub      string    `json:"pub"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind,omitempty"`
	LanFP    string    `json:"lan_fp,omitempty"`
	Member   bool      `json:"member"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"last_seen"`
}

type state struct {
	Devices map[string]*Device `json:"devices"`
	Pairs   []string           `json:"pairs"` // "a|b" with a < b
}

// store keeps devices and pairings in DataDir/state.json, and invites as
// files in DataDir/invites (so `tossbox-server invite` works while the
// server runs).
type store struct {
	dir   string
	mu    sync.Mutex
	devs  map[string]*Device
	pairs map[string]bool
}

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "invites"), 0o700); err != nil {
		return nil, err
	}
	s := &store{dir: dir, devs: map[string]*Device{}, pairs: map[string]bool{}}
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err == nil {
		var st state
		if err := json.Unmarshal(b, &st); err != nil {
			return nil, err
		}
		if st.Devices != nil {
			s.devs = st.Devices
		}
		for _, p := range st.Pairs {
			s.pairs[p] = true
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

func pairKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}

// saveLocked writes state.json. Must hold s.mu.
func (s *store) saveLocked() error {
	st := state{Devices: s.devs}
	for p := range s.pairs {
		st.Pairs = append(st.Pairs, p)
	}
	sort.Strings(st.Pairs)
	b, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "state.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "state.json"))
}

func (s *store) get(id string) (Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devs[id]
	if !ok {
		return Device{}, false
	}
	return *d, true
}

// upsert records a device that connected. Guests (not members) are not
// written to disk.
func (s *store) upsert(d Device) Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if old, ok := s.devs[d.ID]; ok {
		old.Name, old.Kind, old.LanFP, old.LastSeen = d.Name, d.Kind, d.LanFP, now
		old.Member = old.Member || d.Member
		_ = s.saveLocked()
		return *old
	}
	if !d.Member {
		return d
	}
	d.Created, d.LastSeen = now, now
	s.devs[d.ID] = &d
	_ = s.saveLocked()
	return d
}

func (s *store) rename(id, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.devs[id]; ok {
		d.Name = name
		_ = s.saveLocked()
	}
}

func (s *store) paired(a, b string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pairs[pairKey(a, b)]
}

// pair makes both members and pairs them.
func (s *store) pair(a, b Device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for _, d := range []Device{a, b} {
		if old, ok := s.devs[d.ID]; ok {
			old.Member = true
		} else {
			d.Member, d.Created, d.LastSeen = true, now, now
			dd := d
			s.devs[d.ID] = &dd
		}
	}
	s.pairs[pairKey(a.ID, b.ID)] = true
	_ = s.saveLocked()
}

func (s *store) unpair(a, b string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := pairKey(a, b)
	if !s.pairs[k] {
		return false
	}
	delete(s.pairs, k)
	_ = s.saveLocked()
	return true
}

// peersOf lists the devices paired with id.
func (s *store) peersOf(id string) []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Device
	for k := range s.pairs {
		a, b, _ := strings.Cut(k, "|")
		other := ""
		switch id {
		case a:
			other = b
		case b:
			other = a
		default:
			continue
		}
		if d, ok := s.devs[other]; ok {
			out = append(out, *d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *store) makeMember(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.devs[id]; ok && !d.Member {
		d.Member = true
		_ = s.saveLocked()
	}
}

// ---- invites ----

const inviteAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// NewInvite creates an invite code valid for ttl and returns it.
func NewInvite(dataDir string, ttl time.Duration) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	code := make([]byte, 0, 9)
	for i, c := range b {
		if i == 4 {
			code = append(code, '-')
		}
		code = append(code, inviteAlphabet[int(c)%len(inviteAlphabet)])
	}
	dir := filepath.Join(dataDir, "invites")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	exp := time.Now().Add(ttl).UTC().Format(time.RFC3339)
	file := filepath.Join(dir, string(code))
	if err := os.WriteFile(file, []byte(exp+"\n"), 0o600); err != nil {
		return "", err
	}
	// "sudo tossbox-server invite": the file must belong to the service
	// user that owns the data folder, or the server cannot read it.
	matchOwner(dataDir, dir, file)
	return string(code), nil
}

func normalizeInvite(code string) string {
	code = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), " ", ""))
	code = strings.ReplaceAll(code, "-", "")
	if len(code) != 8 {
		return ""
	}
	for _, c := range code {
		if !strings.ContainsRune(inviteAlphabet, c) {
			return ""
		}
	}
	return code[:4] + "-" + code[4:]
}

// redeemInvite consumes an invite code. It is single-use.
func (s *store) redeemInvite(code string) bool {
	code = normalizeInvite(code)
	if code == "" {
		return false
	}
	p := filepath.Join(s.dir, "invites", code)
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	os.Remove(p)
	exp, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	return err == nil && time.Now().Before(exp)
}
