// Package core ties the routes (LocalSend today, the Tossbox server from
// alpha 0.2), the settings, the device list, transfers and history
// together, and exposes them to the user interface through events.
package core

import (
	"context"
	"time"
)

// Version of the Tossbox core.
const Version = "0.4.0-alpha"

// Device is a nearby device.
type Device struct {
	Fingerprint string `json:"fingerprint"`
	Alias       string `json:"alias"`
	DeviceModel string `json:"device_model"`
	DeviceType  string `json:"device_type"`
	IP          string `json:"ip"`
	Port        int    `json:"port"`
	Protocol    string `json:"protocol"`
	Verified    bool   `json:"verified"`
	Route       string `json:"route"` // "localsend" (0.1); "server" from 0.2
	// Features are the Tossbox extensions the device announced (empty for
	// LocalSend apps), e.g. "resume".
	Features   []string  `json:"features,omitempty"`
	LastSeen   time.Time `json:"last_seen"`
	Favorite   bool      `json:"favorite"`
	AutoAccept bool      `json:"auto_accept"`
	// Paired: paired through the Tossbox server. Remote: reachable through
	// the server right now (used when it is not on the local network).
	Paired bool `json:"paired,omitempty"`
	Remote bool `json:"remote,omitempty"`
}

// DevicePrefs is what we remember about a device across runs.
type DevicePrefs struct {
	Alias      string `json:"alias"`
	DeviceType string `json:"device_type"`
	Favorite   bool   `json:"favorite"`
	AutoAccept bool   `json:"auto_accept"`
}

// PeerRef identifies the other side of a transfer.
type PeerRef struct {
	Fingerprint string `json:"fingerprint"`
	Alias       string `json:"alias"`
	DeviceType  string `json:"device_type"`
	DeviceModel string `json:"device_model"`
	IP          string `json:"ip"`
	Verified    bool   `json:"verified"`
}

// FileInfo describes a file in a request or transfer.
type FileInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Type string `json:"type"`
	Path string `json:"path,omitempty"`
}

// Request is an incoming transfer waiting for the user.
type Request struct {
	ID      string     `json:"id"`
	Peer    PeerRef    `json:"peer"`
	Files   []FileInfo `json:"files"`
	Total   int64      `json:"total"`
	Created time.Time  `json:"created"`
}

// Transfer states.
const (
	StateAsking      = "asking"  // incoming, waiting for the user
	StateWaiting     = "waiting" // outgoing, waiting for the receiver
	StateRunning     = "running"
	StateDone        = "done"
	StateFailed      = "failed"
	StateCanceled    = "canceled"
	StateDeclined    = "declined"
	StatePINRequired = "pin_required"
	StateBusy        = "busy"
)

// Transfer is an incoming or outgoing transfer.
type Transfer struct {
	ID        string     `json:"id"`
	Direction string     `json:"direction"` // "in" | "out"
	Peer      PeerRef    `json:"peer"`
	State     string     `json:"state"`
	Bytes     int64      `json:"bytes"`
	Total     int64      `json:"total"`
	Files     int        `json:"files"`
	FilesDone int        `json:"files_done"`
	Current   string     `json:"current"`
	Error     string     `json:"error,omitempty"`
	Text      bool       `json:"text"`
	Received  []FileInfo `json:"received,omitempty"`
	// Path is how it travels: "lan", or through the server "direct"
	// (WebRTC peer to peer) or "relay" (TURN).
	Path    string    `json:"path,omitempty"`
	Started time.Time `json:"started"`
	Updated time.Time `json:"updated"`
}

// Finished reports a final state.
func (t *Transfer) Finished() bool {
	switch t.State {
	case StateDone, StateFailed, StateCanceled, StateDeclined, StatePINRequired, StateBusy:
		return true
	}
	return false
}

// HistoryEntry is a finished transfer or a received message.
type HistoryEntry struct {
	ID        string     `json:"id"`
	Time      time.Time  `json:"time"`
	Direction string     `json:"direction"`
	Peer      PeerRef    `json:"peer"`
	Files     []FileInfo `json:"files,omitempty"`
	Text      string     `json:"text,omitempty"`
	State     string     `json:"state"`
}

// Event is pushed to the user interface.
type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// SendItem is a file/folder path or a text to send.
type SendItem struct {
	Path string
	Text *string
}

// Progress is reported by a route while sending.
type Progress struct {
	State     string
	SessionID string
	Bytes     int64
	Total     int64
	FileName  string
	FilesDone int
	Files     int
	Delivered bool
	Path      string
}

// Route is a way to reach devices. Alpha 0.1 has one, the local network
// (LocalSend protocol); alpha 0.2 adds the Tossbox server route, which plugs
// in here without changes to the interface or the control API.
type Route interface {
	Name() string
	Start() error
	Stop()
	// Refresh looks for devices again.
	Refresh()
	// Probe checks one address ("host" or "host:port") for a device.
	Probe(ctx context.Context, addr string) (Device, error)
	// Alive re-checks a device that has not been heard from recently.
	Alive(ctx context.Context, d Device) bool
	Send(ctx context.Context, d Device, items []SendItem, pin string, progress func(Progress)) error
	// CancelIncoming stops an incoming session we accepted.
	CancelIncoming(id string)
}
