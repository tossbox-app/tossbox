package localsend

// Resuming partial files: a Tossbox extension to the LocalSend protocol.
//
// LocalSend v2 has no way to continue a file that stopped halfway. Between
// two Tossbox devices (both announce the "resume" feature in the extra
// "tossbox" field of their device info, which LocalSend apps ignore):
//
//   - the receiver keeps the partial file (".name.<key>.tossbox-part") and a
//     sidecar (".tossbox-part.json") with the offset and the SHA-256 of the
//     bytes received so far, instead of deleting them;
//   - before (re)sending a file, the sender asks
//     POST /api/localsend/v2/tossbox/resume?sessionId=&fileId=&token=
//     and gets {"offset": n, "sha256": "<hash of the first n bytes>"};
//   - if its own first n bytes have the same hash, it uploads only the rest
//     with "&offset=n" on the upload URL;
//   - the SHA-256 of the whole file goes in the HTTP trailer
//     "X-Tossbox-Sha256", and the receiver checks it before keeping the file.
//
// With LocalSend peers nothing changes: no offset, partial files deleted.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FeatureResume is the capability name for resuming partial files.
const FeatureResume = "resume"

// TrailerSHA256 carries the SHA-256 of the whole file at the end of an
// upload between Tossbox devices.
const TrailerSHA256 = "X-Tossbox-Sha256"

// partSuffix marks partial files in the receive folder.
const partSuffix = ".tossbox-part"

// StalePartAge is how long an abandoned partial file is kept.
const StalePartAge = 7 * 24 * time.Hour

// TossboxInfo is the extra "tossbox" field in DeviceInfo. LocalSend apps
// ignore unknown fields, so it is safe to always send it.
type TossboxInfo struct {
	Version  string   `json:"version"`
	Features []string `json:"features,omitempty"`
}

// HasFeature reports whether the device announced a Tossbox feature.
func (d DeviceInfo) HasFeature(name string) bool {
	if d.Tossbox == nil {
		return false
	}
	for _, f := range d.Features() {
		if f == name {
			return true
		}
	}
	return false
}

// Features lists the announced Tossbox features (nil for other apps).
func (d DeviceInfo) Features() []string {
	if d.Tossbox == nil {
		return nil
	}
	return d.Tossbox.Features
}

// ResumeInfo is the answer of the resume endpoint.
type ResumeInfo struct {
	Offset int64  `json:"offset"`
	SHA256 string `json:"sha256,omitempty"`
}

type partMeta struct {
	Fingerprint  string    `json:"fingerprint"`
	FileName     string    `json:"fileName"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256,omitempty"`
	Modified     string    `json:"modified,omitempty"`
	Offset       int64     `json:"offset"`
	PrefixSHA256 string    `json:"prefixSha256,omitempty"`
	Updated      time.Time `json:"updated"`
}

func metaFor(fp string, f FileDTO) partMeta {
	m := partMeta{Fingerprint: strings.ToUpper(fp), FileName: f.FileName, Size: f.Size, SHA256: strings.ToLower(f.Checksum())}
	if f.Metadata != nil {
		m.Modified = f.Metadata.Modified
	}
	return m
}

func (m partMeta) sameFile(o partMeta) bool {
	return m.Fingerprint == o.Fingerprint && m.FileName == o.FileName && m.Size == o.Size &&
		m.SHA256 == o.SHA256 && m.Modified == o.Modified
}

// partPaths names the partial file and its sidecar for one offered file.
// The name depends on the sender and the file, so a new session for the
// same file finds the old part.
func partPaths(dir, base string, m partMeta) (part, side string) {
	k := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%s\x00%s", m.Fingerprint, m.FileName, m.Size, m.SHA256, m.Modified)))
	part = filepath.Join(dir, "."+base+"."+hex.EncodeToString(k[:8])+partSuffix)
	return part, part + ".json"
}

func readMeta(side string) (partMeta, error) {
	var m partMeta
	b, err := os.ReadFile(side)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

func writeMeta(side string, m partMeta) {
	m.Updated = time.Now().UTC()
	b, _ := json.Marshal(m)
	tmp := side + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, side)
	}
}

func removePart(part, side string) {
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

// existingPart returns how much of a file is already here and the hash of
// those bytes. It uses the sidecar when it agrees with the file on disk and
// otherwise hashes the file (for example after a crash).
func existingPart(part, side string, want partMeta) (ResumeInfo, error) {
	m, err := readMeta(side)
	if err != nil || !m.sameFile(want) {
		return ResumeInfo{}, errors.New("no matching part")
	}
	fi, err := os.Stat(part)
	if err != nil || fi.IsDir() {
		return ResumeInfo{}, errors.New("no part")
	}
	size := fi.Size()
	if size > want.Size {
		return ResumeInfo{}, errors.New("part larger than file")
	}
	if m.Offset == size && m.PrefixSHA256 != "" {
		return ResumeInfo{Offset: size, SHA256: m.PrefixSHA256}, nil
	}
	h := sha256.New()
	if err := hashPrefix(part, size, h); err != nil {
		return ResumeInfo{}, err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	m.Offset, m.PrefixSHA256 = size, sum
	writeMeta(side, m)
	return ResumeInfo{Offset: size, SHA256: sum}, nil
}

// cleanStaleParts removes abandoned partial files in dir.
func cleanStaleParts(dir string, maxAge time.Duration) {
	matches, _ := filepath.Glob(filepath.Join(dir, ".*"+partSuffix))
	for _, p := range matches {
		if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > maxAge {
			removePart(p, p+".json")
		}
	}
}

type resumeMismatch struct{}

func (resumeMismatch) Error() string { return "a parte já recebida não confere; recomeçando" }

// handleResume answers how much of a file we already have.
func (s *Server) handleResume(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	q := r.URL.Query()
	ss, f, ok := s.claimFile(r, q.Get("sessionId"), q.Get("fileId"), q.Get("token"))
	if !ok {
		writeError(w, http.StatusForbidden, "Invalid token or IP address")
		return
	}
	folder, dto, fp := ss.folder, f.dto, ss.peer.Fingerprint
	s.mu.Unlock()

	info := ResumeInfo{}
	if rel, err := SafeRelPath(dto.FileName); err == nil {
		target := filepath.Join(folder, rel)
		part, side := partPaths(filepath.Dir(target), filepath.Base(target), metaFor(fp, dto))
		if got, err := existingPart(part, side, metaFor(fp, dto)); err == nil {
			info = got
		}
	}
	writeJSON(w, http.StatusOK, info)
}
