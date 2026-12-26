// Package transfer holds what both routes (local network and server) need
// to receive files safely: clean relative paths, unique names, and
// resumable partial files.
//
// A file being received is written to ".<name>.<key>.tossbox-part" next to
// its destination, with a sidecar ".tossbox-part.json" recording who sends
// it, which file it is, how many bytes arrived (offset) and the SHA-256 of
// those bytes. The key depends on the sender and the file, so a later
// session for the same file finds the part and continues it.
package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Suffix marks partial files.
const Suffix = ".tossbox-part"

// StaleAge is how long an abandoned partial file is kept.
const StaleAge = 7 * 24 * time.Hour

// Meta identifies a file from a sender.
type Meta struct {
	Sender       string    `json:"fingerprint"`
	FileName     string    `json:"fileName"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256,omitempty"`
	Modified     string    `json:"modified,omitempty"`
	Offset       int64     `json:"offset"`
	PrefixSHA256 string    `json:"prefixSha256,omitempty"`
	Updated      time.Time `json:"updated"`
}

// NewMeta normalizes the identifying fields.
func NewMeta(sender, fileName string, size int64, sha, modified string) Meta {
	return Meta{Sender: strings.ToUpper(sender), FileName: fileName, Size: size, SHA256: strings.ToLower(sha), Modified: modified}
}

func (m Meta) same(o Meta) bool {
	return m.Sender == o.Sender && m.FileName == o.FileName && m.Size == o.Size && m.SHA256 == o.SHA256 && m.Modified == o.Modified
}

// Resume tells how much of a file is already here.
type Resume struct {
	Offset int64  `json:"offset"`
	SHA256 string `json:"sha256,omitempty"`
}

// ErrResumeMismatch: the part on disk does not match the requested offset.
var ErrResumeMismatch = errors.New("a parte já recebida não confere; recomeçando")

// ErrChecksum: the received content does not match the expected SHA-256.
var ErrChecksum = errors.New("o conteúdo não confere com o SHA-256 anunciado")

// Paths names the part and sidecar for a file whose destination is
// folder/rel.
func Paths(folder, rel string, m Meta) (part, side string) {
	target := filepath.Join(folder, rel)
	k := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%s\x00%s", m.Sender, m.FileName, m.Size, m.SHA256, m.Modified)))
	part = filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+"."+hex.EncodeToString(k[:8])+Suffix)
	return part, part + ".json"
}

func readMeta(side string) (Meta, error) {
	var m Meta
	b, err := os.ReadFile(side)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

func writeMeta(side string, m Meta) {
	m.Updated = time.Now().UTC()
	b, _ := json.Marshal(m)
	tmp := side + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, side)
	}
}

func remove(part, side string) {
	os.Remove(part)
	os.Remove(side)
}

// hashPrefix feeds the first n bytes of path into h.
func hashPrefix(path string, n int64, h hash.Hash) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	got, err := io.CopyN(h, f, n)
	if err == nil && got != n {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// Query returns how much of the file at folder/rel from m.Sender is
// already here (zero when nothing usable). It trusts the sidecar when it
// agrees with the file on disk and hashes the part otherwise (e.g. after a
// crash).
func Query(folder, rel string, m Meta) Resume {
	part, side := Paths(folder, rel, m)
	r, err := existing(part, side, m)
	if err != nil {
		return Resume{}
	}
	return r
}

func existing(part, side string, want Meta) (Resume, error) {
	m, err := readMeta(side)
	if err != nil || !m.same(want) {
		return Resume{}, errors.New("no matching part")
	}
	fi, err := os.Stat(part)
	if err != nil || fi.IsDir() {
		return Resume{}, errors.New("no part")
	}
	size := fi.Size()
	if size > want.Size {
		return Resume{}, errors.New("part larger than file")
	}
	if m.Offset == size && m.PrefixSHA256 != "" {
		return Resume{Offset: size, SHA256: m.PrefixSHA256}, nil
	}
	h := sha256.New()
	if err := hashPrefix(part, size, h); err != nil {
		return Resume{}, err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	m.Offset, m.PrefixSHA256 = size, sum
	writeMeta(side, m)
	return Resume{Offset: size, SHA256: sum}, nil
}

// CleanStale removes abandoned partial files in dir.
func CleanStale(dir string, maxAge time.Duration) {
	matches, _ := filepath.Glob(filepath.Join(dir, ".*"+Suffix))
	for _, p := range matches {
		if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > maxAge {
			remove(p, p+".json")
		}
	}
}

// nameMu serializes the choice of final names between parallel receives.
var nameMu sync.Mutex

// Writer receives one file into its part.
type Writer struct {
	folder, rel string
	part, side  string
	meta        Meta
	keep        bool
	offset      int64
	n           int64
	f           *os.File
	h           hash.Hash
	closed      bool
}

// Create opens the part for folder/rel. offset > 0 continues an existing
// part (ErrResumeMismatch if it is not there). keep: when the transfer
// fails, keep the part so the sender can come back for the rest.
func Create(folder, rel string, m Meta, offset int64, keep bool) (*Writer, error) {
	target := filepath.Join(folder, rel)
	if !Within(folder, target) {
		return nil, errors.New("caminho fora da pasta de recebimento")
	}
	if offset < 0 || offset > m.Size {
		return nil, ErrResumeMismatch
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	w := &Writer{folder: folder, rel: rel, meta: m, keep: keep, offset: offset, h: sha256.New()}
	w.part, w.side = Paths(folder, rel, m)
	var err error
	if offset > 0 {
		got, err := existing(w.part, w.side, m)
		if err != nil || got.Offset < offset {
			return nil, ErrResumeMismatch
		}
		if os.Truncate(w.part, offset) != nil || hashPrefix(w.part, offset, w.h) != nil {
			return nil, ErrResumeMismatch
		}
		if w.f, err = os.OpenFile(w.part, os.O_WRONLY|os.O_APPEND, 0o600); err != nil {
			return nil, err
		}
		return w, nil
	}
	if w.f, err = os.OpenFile(w.part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err != nil {
		return nil, err
	}
	if keep {
		writeMeta(w.side, m)
	}
	return w, nil
}

// Write appends to the part. Writing past the announced size fails.
func (w *Writer) Write(b []byte) (int, error) {
	if w.offset+w.n+int64(len(b)) > w.meta.Size {
		return 0, fmt.Errorf("recebido mais do que os %d bytes anunciados", w.meta.Size)
	}
	n, err := w.f.Write(b)
	w.h.Write(b[:n])
	w.n += int64(n)
	return n, err
}

// Offset is where this writer started; Received counts from the start of
// the file.
func (w *Writer) Offset() int64   { return w.offset }
func (w *Writer) Received() int64 { return w.offset + w.n }

// Sum is the SHA-256 of everything received so far (hex).
func (w *Writer) Sum() string { return hex.EncodeToString(w.h.Sum(nil)) }

// Finish checks size and checksum (want may be empty) and moves the file
// into place under a unique name. It returns the final path.
func (w *Writer) Finish(want string, modified time.Time) (string, error) {
	if w.Received() != w.meta.Size {
		w.Abort(true)
		return "", fmt.Errorf("tamanho recebido %d diferente do anunciado %d", w.Received(), w.meta.Size)
	}
	if want != "" && !strings.EqualFold(want, w.Sum()) {
		w.Abort(false) // start over next time
		return "", ErrChecksum
	}
	w.closed = true
	if err := w.f.Close(); err != nil {
		remove(w.part, w.side)
		return "", err
	}
	nameMu.Lock()
	final := UniquePath(w.folder, w.rel)
	err := os.Rename(w.part, final)
	nameMu.Unlock()
	if err != nil {
		return "", err
	}
	os.Remove(w.side)
	_ = os.Chmod(final, 0o644)
	if !modified.IsZero() {
		_ = os.Chtimes(final, modified, modified)
	}
	return final, nil
}

// Abort stops receiving. With resumable true (and keep set at Create),
// the part stays with a sidecar recording how far it got; otherwise it is
// deleted.
func (w *Writer) Abort(resumable bool) {
	if w.closed {
		return
	}
	w.closed = true
	w.f.Close()
	if w.keep && resumable {
		m := w.meta
		m.Offset = w.Received()
		m.PrefixSHA256 = w.Sum()
		writeMeta(w.side, m)
		return
	}
	remove(w.part, w.side)
}
