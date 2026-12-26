// Package signal defines the messages between Tossbox devices and the
// Tossbox server (signaling over WebSocket), and the signatures that bind
// a WebRTC connection to a device's Ed25519 key.
//
// Every message is a JSON object with a "type". The server never sees file
// contents: it relays "signal" messages between paired devices, issues
// short-lived TURN credentials, and runs pairing.
//
//	server → device: challenge, welcome, presence, signal, turn, pair_code,
//	                 paired, unpaired, error, pong
//	device → server: hello, signal, turn_request, pair_create, pair_claim,
//	                 unpair, rename, ping
package signal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// Message types.
const (
	TChallenge   = "challenge"
	TWelcome     = "welcome"
	TPresence    = "presence"
	TSignal      = "signal"
	TTURN        = "turn"
	TPairCode    = "pair_code"
	TPaired      = "paired"
	TUnpaired    = "unpaired"
	TError       = "error"
	TPong        = "pong"
	THello       = "hello"
	TTURNRequest = "turn_request"
	TPairCreate  = "pair_create"
	TPairClaim   = "pair_claim"
	TUnpair      = "unpair"
	TRename      = "rename"
	TPing        = "ping"
)

// Error codes in TError messages.
const (
	ErrNotMember   = "not_member"  // pair or join with an invite first
	ErrBadCode     = "bad_code"    // pairing or invite code unknown/expired
	ErrTooMany     = "too_many"    // too many attempts, wait
	ErrNotPaired   = "not_paired"  // signal to a device we are not paired with
	ErrOffline     = "offline"     // the device is not connected
	ErrBadHello    = "bad_hello"   // signature did not verify
	ErrBadMessage  = "bad_message" // malformed
	ErrUnavailable = "unavailable" // e.g. TURN not configured
)

// Msg is any signaling message; unused fields are omitted.
type Msg struct {
	Type string `json:"type"`
	Ref  string `json:"ref,omitempty"` // echoes a request id

	// challenge / hello
	Nonce  string `json:"nonce,omitempty"`
	Pub    string `json:"pub,omitempty"` // base64url Ed25519 public key
	Sig    string `json:"sig,omitempty"` // base64url signature
	Name   string `json:"name,omitempty"`
	Kind   string `json:"kind,omitempty"`   // "desktop", "mobile", "web", ...
	LanFP  string `json:"lan_fp,omitempty"` // LocalSend certificate fingerprint, if any
	Invite string `json:"invite,omitempty"`

	// welcome
	ID        string     `json:"id,omitempty"`
	Member    bool       `json:"member,omitempty"`
	PublicURL string     `json:"public_url,omitempty"`
	Peers     []PeerInfo `json:"peers,omitempty"`

	// presence / paired / unpaired
	Peer   *PeerInfo `json:"peer,omitempty"`
	Online *bool     `json:"online,omitempty"`

	// signal
	To   string          `json:"to,omitempty"`
	From string          `json:"from,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`

	// pairing
	Code    string `json:"code,omitempty"`
	Expires int64  `json:"expires,omitempty"` // unix seconds

	// turn
	TURN *TURN `json:"turn,omitempty"`

	// error
	Error   string `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
}

// PeerInfo describes a paired device.
type PeerInfo struct {
	ID     string `json:"id"`
	Pub    string `json:"pub"`
	Name   string `json:"name"`
	Kind   string `json:"kind,omitempty"`
	LanFP  string `json:"lan_fp,omitempty"`
	Online bool   `json:"online"`
}

// TURN holds ICE servers with short-lived credentials (TURN REST API).
type TURN struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
	TTL        int      `json:"ttl,omitempty"`
}

var b64 = base64.RawURLEncoding

// EncodeKey / DecodeKey convert public keys for the wire.
func EncodeKey(pub ed25519.PublicKey) string { return b64.EncodeToString(pub) }

func DecodeKey(s string) (ed25519.PublicKey, error) {
	b, err := b64.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("chave pública inválida")
	}
	return ed25519.PublicKey(b), nil
}

// DeviceID is the short, stable id of a key: hex of the first 16 bytes of
// its SHA-256.
func DeviceID(pub ed25519.PublicKey) string {
	s := sha256.Sum256(pub)
	return hex.EncodeToString(s[:16])
}

// HelloPayload is what a device signs to prove its key to the server.
func HelloPayload(nonce string) []byte { return []byte("tossbox-hello-v1\n" + nonce) }

// Sign / Verify wrap Ed25519 with base64url signatures.
func Sign(priv ed25519.PrivateKey, payload []byte) string {
	return b64.EncodeToString(ed25519.Sign(priv, payload))
}

func Verify(pub ed25519.PublicKey, payload []byte, sig string) bool {
	b, err := b64.DecodeString(sig)
	return err == nil && ed25519.Verify(pub, payload, b)
}

// RTC is the "data" of a signal message carrying WebRTC negotiation. The
// signature covers the DTLS fingerprint in the SDP, so the connection can
// only be completed by the holder of the paired key: neither the server
// nor anyone in between can replace it.
type RTC struct {
	Kind    string `json:"kind"`    // "offer" | "answer" | "bye"
	Session string `json:"session"` // random id chosen by the caller
	SDP     string `json:"sdp,omitempty"`
	Sig     string `json:"sig,omitempty"`
	Reason  string `json:"reason,omitempty"` // for "bye"
}

// RTCPayload is the signed text for an offer or answer.
func RTCPayload(kind, session, from, to, dtlsFP string) []byte {
	return []byte("tossbox-webrtc-v1\n" + kind + "\n" + session + "\n" + from + "\n" + to + "\n" + dtlsFP)
}

var fpRE = regexp.MustCompile(`(?m)^a=fingerprint:(\S+) ([0-9A-Fa-f:]+)\s*$`)

// DTLSFingerprint extracts the (first) DTLS fingerprint of an SDP, as
// "sha-256 AB:CD:...". Empty when there is none.
func DTLSFingerprint(sdp string) string {
	m := fpRE.FindStringSubmatch(strings.ReplaceAll(sdp, "\r\n", "\n"))
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1]) + " " + strings.ToUpper(m[2])
}

// AllDTLSFingerprints returns every fingerprint line (to reject SDPs that
// carry more than one, which the signature would not fully cover).
func AllDTLSFingerprints(sdp string) []string {
	var out []string
	for _, m := range fpRE.FindAllStringSubmatch(strings.ReplaceAll(sdp, "\r\n", "\n"), -1) {
		out = append(out, strings.ToLower(m[1])+" "+strings.ToUpper(m[2]))
	}
	return out
}

// SignRTC fills r.Sig for an offer or answer.
func SignRTC(priv ed25519.PrivateKey, r *RTC, from, to string) error {
	fp := DTLSFingerprint(r.SDP)
	if fp == "" {
		return errors.New("SDP sem impressão digital DTLS")
	}
	r.Sig = Sign(priv, RTCPayload(r.Kind, r.Session, from, to, fp))
	return nil
}

// VerifyRTC checks an offer or answer against the paired key.
func VerifyRTC(pub ed25519.PublicKey, r RTC, from, to string) bool {
	fps := AllDTLSFingerprints(r.SDP)
	if len(fps) == 0 {
		return false
	}
	for _, f := range fps[1:] {
		if f != fps[0] {
			return false
		}
	}
	return Verify(pub, RTCPayload(r.Kind, r.Session, from, to, fps[0]), r.Sig)
}

// PairLink is the content of the pairing QR code: a link to the web app
// on the server (a phone camera opens it directly); the code and the key
// of the device showing it travel in the fragment, which is never sent to
// the server by browsers.
func PairLink(serverURL, code, pub, lanFP string) string {
	u := strings.TrimRight(serverURL, "/") + "/#pair=" + code + "&k=" + pub
	if lanFP != "" {
		u += "&f=" + lanFP
	}
	return u
}
