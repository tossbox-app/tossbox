// Package localsend implements the LocalSend protocol v2 (see
// docs/PROTOCOLO-LOCALSEND.md): multicast discovery, the HTTP register
// fallback, and the upload API (prepare-upload, upload, cancel), over HTTPS
// with mutual self-signed certificates identified by their SHA-256
// fingerprint.
package localsend

import (
	"strings"
	"time"
)

// ProtocolVersion is the protocol version (major.minor) we announce.
const ProtocolVersion = "2.2"

const apiPrefix = "/api/localsend/v2/"

// MaxMessageBytes is the largest text sent inline as a "message" (the
// preview of a single text/plain file), like the official apps.
const MaxMessageBytes = 16 * 1024

// DeviceInfo is the device description used by multicast, register,
// info and prepare-upload.
type DeviceInfo struct {
	Alias       string `json:"alias"`
	Version     string `json:"version"`
	DeviceModel string `json:"deviceModel,omitempty"`
	DeviceType  string `json:"deviceType,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Port        int    `json:"port,omitempty"`
	Protocol    string `json:"protocol,omitempty"`
	Download    bool   `json:"download"`
	// Announce is only present in multicast messages. "announcement" is
	// the protocol v1 name of the same flag, still sent by older apps.
	Announce     *bool `json:"announce,omitempty"`
	Announcement *bool `json:"announcement,omitempty"`
	// Tossbox is our extension (ignored by LocalSend apps): it tells
	// another Tossbox which extra features we support.
	Tossbox *TossboxInfo `json:"tossbox,omitempty"`
}

// IsAnnouncement reports whether a multicast message asks for a response.
func (d DeviceInfo) IsAnnouncement() bool {
	return (d.Announce != nil && *d.Announce) || (d.Announcement != nil && *d.Announcement)
}

// NormalizedType maps unknown device types to "desktop", as the official
// implementation does.
func NormalizedType(t string) string {
	switch t {
	case "mobile", "desktop", "web", "headless", "server":
		return t
	}
	return "desktop"
}

// FileMetadata carries optional timestamps (RFC 3339).
type FileMetadata struct {
	Modified string `json:"modified,omitempty"`
	Accessed string `json:"accessed,omitempty"`
}

// FileDTO describes one offered file.
type FileDTO struct {
	ID       string `json:"id"`
	FileName string `json:"fileName"`
	Size     int64  `json:"size"`
	FileType string `json:"fileType"`
	SHA256   string `json:"sha256,omitempty"`
	// Hash is the name the Flutter app used for the checksum; read only.
	Hash     string        `json:"hash,omitempty"`
	Preview  *string       `json:"preview,omitempty"`
	Metadata *FileMetadata `json:"metadata,omitempty"`
}

// Checksum returns the announced SHA-256, if any.
func (f FileDTO) Checksum() string {
	if f.SHA256 != "" {
		return f.SHA256
	}
	return f.Hash
}

// IsText reports whether the file type is text (MIME or legacy enum).
func (f FileDTO) IsText() bool {
	return strings.HasPrefix(f.FileType, "text/") || f.FileType == "text"
}

// ModifiedTime parses metadata.modified.
func (f FileDTO) ModifiedTime() (time.Time, bool) {
	if f.Metadata == nil || f.Metadata.Modified == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, f.Metadata.Modified)
	return t, err == nil
}

// MessageOf returns the text of a "message request": a single text file
// with its preview included and within the inline limit.
func MessageOf(files map[string]FileDTO) (string, bool) {
	if len(files) != 1 {
		return "", false
	}
	for _, f := range files {
		if f.IsText() && f.Preview != nil && f.Size <= MaxMessageBytes && len(*f.Preview) <= MaxMessageBytes {
			return *f.Preview, true
		}
	}
	return "", false
}

// PrepareUploadRequest is the body of POST prepare-upload.
type PrepareUploadRequest struct {
	Info  DeviceInfo         `json:"info"`
	Files map[string]FileDTO `json:"files"`
}

// PrepareUploadResponse maps accepted file ids to upload tokens.
type PrepareUploadResponse struct {
	SessionID string            `json:"sessionId"`
	Files     map[string]string `json:"files"`
}
