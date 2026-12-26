package localsend

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/tossbox-app/tossbox/internal/identity"
)

// Errors returned by the client, mapped from the protocol status codes.
var (
	ErrPINRequired = errors.New("pin required")
	ErrPINInvalid  = errors.New("invalid pin")
	ErrDeclined    = errors.New("declined")
	ErrBusy        = errors.New("receiver busy")
	ErrTooMany     = errors.New("too many requests")
	ErrFingerprint = errors.New("certificate fingerprint mismatch")
)

// StatusError is an unexpected HTTP status.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("HTTP %d %s", e.Code, strings.TrimSpace(e.Body))
}

// Client talks to other devices' servers.
type Client struct {
	ID   *identity.Identity
	Self func() DeviceInfo // includes our port and protocol

	mu         sync.Mutex
	transports map[string]*http.Transport
}

func (c *Client) transport(expectedFP string) *http.Transport {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.transports == nil {
		c.transports = map[string]*http.Transport{}
	}
	key := strings.ToUpper(expectedFP)
	if t, ok := c.transports[key]; ok {
		return t
	}
	cert := c.ID.Cert
	tlsCfg := &tls.Config{
		// Self-signed certificates: trust is the pinned fingerprint.
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS12,
		// Always present our certificate, whatever CA names the server
		// hints at: LocalSend servers require it (mTLS) and check that it
		// matches the fingerprint we claim.
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return &cert, nil
		},
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return ErrFingerprint
			}
			if expectedFP != "" && !strings.EqualFold(identity.Fingerprint(cs.PeerCertificates[0].Raw), expectedFP) {
				return ErrFingerprint
			}
			return nil
		},
	}
	t := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   8 * time.Second,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 0, // prepare-upload waits for a human
	}
	if expectedFP != "" {
		c.transports[key] = t
	}
	return t
}

func baseURL(protocol, ip string, port int) string {
	if protocol != "http" {
		protocol = "https"
	}
	return protocol + "://" + net.JoinHostPort(ip, fmt.Sprint(port)) + apiPrefix
}

func (c *Client) selfInfo() DeviceInfo {
	d := c.Self()
	d.Version = ProtocolVersion
	d.Announce, d.Announcement = nil, nil
	return d
}

// Register sends our info to ip:port and returns the peer's answer. With
// HTTPS, the peer fingerprint is the one of its certificate.
func (c *Client) Register(ctx context.Context, protocol, ip string, port int, expectedFP string) (Peer, error) {
	body, _ := json.Marshal(c.selfInfo())
	var leafFP string
	tr := c.transport(expectedFP)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL(protocol, ip, port)+"register", bytes.NewReader(body))
	if err != nil {
		return Peer{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Transport: tr, Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return Peer{}, err
	}
	defer resp.Body.Close()
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		leafFP = identity.Fingerprint(resp.TLS.PeerCertificates[0].Raw)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return Peer{}, &StatusError{resp.StatusCode, string(b)}
	}
	var info DeviceInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&info); err != nil {
		return Peer{}, err
	}
	p := Peer{Info: info, IP: ip, Port: port, Protocol: protocol, Fingerprint: info.Fingerprint}
	if p.Protocol != "http" {
		p.Protocol = "https"
	}
	p.Info.DeviceType = NormalizedType(info.DeviceType)
	if leafFP != "" {
		p.Fingerprint = leafFP
		p.Verified = true
	}
	return p, nil
}

// PrepareUpload asks the peer to accept files. A nil response with nil
// error means 204: nothing to upload (e.g. a text message was shown).
func (c *Client) PrepareUpload(ctx context.Context, p Peer, files map[string]FileDTO, pin string) (*PrepareUploadResponse, error) {
	body, _ := json.Marshal(PrepareUploadRequest{Info: c.selfInfo(), Files: files})
	u := baseURL(p.Protocol, p.IP, p.Port) + "prepare-upload"
	if pin != "" {
		u += "?pin=" + url.QueryEscape(pin)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Transport: c.transport(p.Fingerprint)}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		var r PrepareUploadResponse
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
			return nil, err
		}
		return &r, nil
	case http.StatusNoContent:
		return nil, nil
	case http.StatusUnauthorized:
		if pin == "" {
			return nil, ErrPINRequired
		}
		return nil, ErrPINInvalid
	case http.StatusForbidden:
		return nil, ErrDeclined
	case http.StatusConflict:
		return nil, ErrBusy
	case http.StatusTooManyRequests:
		return nil, ErrTooMany
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return nil, &StatusError{resp.StatusCode, string(b)}
}

// Upload sends one file's bytes.
func (c *Client) Upload(ctx context.Context, p Peer, sessionID, fileID, token string, body io.Reader, size int64) error {
	q := url.Values{"sessionId": {sessionID}, "fileId": {fileID}, "token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL(p.Protocol, p.IP, p.Port)+"upload?"+q.Encode(), body)
	if err != nil {
		return err
	}
	req.ContentLength = size
	if size == 0 {
		req.Body = http.NoBody
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := (&http.Client{Transport: c.transport(p.Fingerprint)}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return &StatusError{resp.StatusCode, string(b)}
}

// Cancel tells the peer we stopped sending.
func (c *Client) Cancel(ctx context.Context, p Peer, sessionID string) error {
	u := baseURL(p.Protocol, p.IP, p.Port) + "cancel?sessionId=" + url.QueryEscape(sessionID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Transport: c.transport(p.Fingerprint), Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// isTLSMismatch reports an error that means "this port speaks plain HTTP".
func isTLSMismatch(err error) bool {
	var rh tls.RecordHeaderError
	if errors.As(err, &rh) {
		return true
	}
	return strings.Contains(err.Error(), "first record does not look like a TLS handshake")
}
