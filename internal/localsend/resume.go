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
	"net/http"

	"github.com/tossbox-app/tossbox/internal/transfer"
)

// FeatureResume is the capability name for resuming partial files.
const FeatureResume = "resume"

// TrailerSHA256 carries the SHA-256 of the whole file at the end of an
// upload between Tossbox devices.
const TrailerSHA256 = "X-Tossbox-Sha256"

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
type ResumeInfo = transfer.Resume

// partMeta identifies an offered file from a sender for transfer.
func partMeta(fp string, f FileDTO) transfer.Meta {
	mod := ""
	if f.Metadata != nil {
		mod = f.Metadata.Modified
	}
	return transfer.NewMeta(fp, f.FileName, f.Size, f.Checksum(), mod)
}

type resumeMismatch struct{}

func (resumeMismatch) Error() string { return transfer.ErrResumeMismatch.Error() }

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
		info = transfer.Query(folder, rel, partMeta(fp, dto))
	}
	writeJSON(w, http.StatusOK, info)
}
