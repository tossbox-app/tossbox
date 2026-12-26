package localsend

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tossbox-app/tossbox/internal/identity"
)

// Peer is another device as seen by this one.
type Peer struct {
	Info        DeviceInfo
	IP          string
	Port        int
	Protocol    string // "https" | "http"
	Fingerprint string
	// Verified is true when the fingerprint comes from the peer's TLS
	// certificate, not just from what it claimed.
	Verified bool
}

// IncomingSession is a prepare-upload request waiting for a decision.
type IncomingSession struct {
	ID      string
	Peer    Peer
	Files   []FileDTO // sorted by name
	Total   int64
	Message *string // set for a text message (no upload follows)
}

// Decision answers an IncomingSession.
type Decision struct {
	// Status 0 accepts the files in Accept (none: 204, nothing to send);
	// 403 declines.
	Status int
	Accept []string
	Folder string
}

// ReceiveEvent reports progress of an accepted incoming session.
type ReceiveEvent struct {
	SessionID string
	Kind      string // "progress" | "file_done" | "file_failed" | "finished" | "canceled"
	FileID    string
	FileName  string
	Path      string
	Bytes     int64 // received so far in the session
	Total     int64
	Err       string
}

// Handler is implemented by the application (the core).
type Handler interface {
	PeerSeen(p Peer)
	// Incoming blocks until the user (or a policy) decides. ctx ends
	// when the sender disconnects or cancels.
	Incoming(ctx context.Context, s *IncomingSession) Decision
	ReceiveEvent(ev ReceiveEvent)
	// RemoteCancel: a receiver cancelled a session we are sending.
	RemoteCancel(ip, sessionID string)
}

// ServerSettings are read on every request, so changes apply live.
type ServerSettings struct {
	PIN string
}

const (
	fileWaiting = iota
	fileActive
	fileDone
	fileFailed
)

type recvFile struct {
	dto    FileDTO
	token  string
	status int
	cancel context.CancelFunc
}

type recvSession struct {
	id       string
	ip       string
	peer     Peer
	pending  bool
	folder   string
	files    map[string]*recvFile
	total    int64
	received int64
	ctx      context.Context
	cancel   context.CancelFunc
	last     time.Time
	lastEmit time.Time
}

// Server is the receiving side: the HTTP(S) API on the protocol port.
type Server struct {
	Self     func() DeviceInfo
	Settings func() ServerSettings
	Handler  Handler
	ID       *identity.Identity
	HTTPS    bool
	// IdleTimeout ends an accepted session with no upload activity.
	IdleTimeout time.Duration

	mu       sync.Mutex
	session  *recvSession
	attempts map[string]pinAttempt
	srv      *http.Server
	ln       net.Listener
	done     chan struct{}
}

type pinAttempt struct {
	count int
	since time.Time
}

const maxPINAttempts = 3

// Listen opens the TCP port. Call Serve afterwards.
func (s *Server) Listen(port int) error {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	if s.HTTPS {
		cfg := &tls.Config{
			Certificates: []tls.Certificate{s.ID.Cert},
			// LocalSend clients present their certificate (mTLS); we use
			// it to verify their fingerprint. Older clients send none.
			ClientAuth: tls.RequestClientCert,
			MinVersion: tls.VersionTLS12,
			NextProtos: []string{"h2", "http/1.1"},
		}
		ln = tls.NewListener(ln, cfg)
	}
	s.ln = ln
	if s.IdleTimeout == 0 {
		s.IdleTimeout = 2 * time.Minute
	}
	s.attempts = map[string]pinAttempt{}
	s.done = make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc(apiPrefix+"register", s.handleRegister)
	mux.HandleFunc(apiPrefix+"info", s.handleInfo)
	mux.HandleFunc(apiPrefix+"prepare-upload", s.handlePrepareUpload)
	mux.HandleFunc(apiPrefix+"upload", s.handleUpload)
	mux.HandleFunc(apiPrefix+"cancel", s.handleCancel)
	s.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 15 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	return nil
}

// Port returns the bound port.
func (s *Server) Port() int { return s.ln.Addr().(*net.TCPAddr).Port }

// Serve runs until Close.
func (s *Server) Serve() error {
	go s.watchdog()
	err := s.srv.Serve(s.ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Close stops the server and cancels any session.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.session != nil {
		s.session.cancel()
	}
	s.mu.Unlock()
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.srv.Shutdown(ctx)
}

// CancelSession cancels an incoming session by id (user action). It
// returns the peer so the caller can notify the sender.
func (s *Server) CancelSession(id string) (Peer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil || s.session.id != id {
		return Peer{}, false
	}
	p := s.session.peer
	s.endLocked("canceled", "")
	return p, true
}

func (s *Server) watchdog() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
		}
		s.mu.Lock()
		if ss := s.session; ss != nil && !ss.pending && time.Since(ss.last) > s.IdleTimeout {
			active := false
			for _, f := range ss.files {
				active = active || f.status == fileActive
			}
			if !active {
				s.endLocked("canceled", "tempo esgotado")
			}
		}
		s.mu.Unlock()
	}
}

func peerIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
	}
	return host
}

// certFingerprint returns the fingerprint of the client certificate.
func certFingerprint(r *http.Request) string {
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		return identity.Fingerprint(r.TLS.PeerCertificates[0].Raw)
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"message": msg})
}

func (s *Server) infoResponse() DeviceInfo {
	self := s.Self()
	return DeviceInfo{
		Alias:       self.Alias,
		Version:     ProtocolVersion,
		DeviceModel: self.DeviceModel,
		DeviceType:  self.DeviceType,
		Fingerprint: self.Fingerprint,
		Download:    false,
	}
}

// peerFrom builds a Peer from what a client claimed, trusting the client
// certificate over the claim. ok is false when they contradict each other.
func (s *Server) peerFrom(r *http.Request, info DeviceInfo) (Peer, bool) {
	p := Peer{Info: info, IP: peerIP(r), Port: info.Port, Protocol: info.Protocol, Fingerprint: info.Fingerprint}
	if p.Port == 0 {
		p.Port = 53317
	}
	if p.Protocol != "http" {
		p.Protocol = "https"
	}
	p.Info.DeviceType = NormalizedType(info.DeviceType)
	if fp := certFingerprint(r); fp != "" {
		if !strings.EqualFold(fp, info.Fingerprint) {
			return p, false
		}
		p.Fingerprint = fp
		p.Verified = true
	}
	return p, true
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var info DeviceInfo
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&info); err != nil || info.Alias == "" {
		writeError(w, http.StatusBadRequest, "Invalid body")
		return
	}
	if p, ok := s.peerFrom(r, info); ok && p.Fingerprint != "" && p.Fingerprint != s.Self().Fingerprint {
		s.Handler.PeerSeen(p)
	}
	writeJSON(w, http.StatusOK, s.infoResponse())
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.infoResponse())
}

func (s *Server) checkPIN(w http.ResponseWriter, r *http.Request) bool {
	pin := s.Settings().PIN
	if pin == "" {
		return true
	}
	ip := peerIP(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.attempts[ip]
	if time.Since(a.since) > 5*time.Minute {
		a = pinAttempt{}
	}
	if a.count >= maxPINAttempts {
		writeError(w, http.StatusTooManyRequests, "Too many requests")
		return false
	}
	got, has := r.URL.Query()["pin"]
	switch {
	case has && len(got) > 0 && got[0] == pin:
		delete(s.attempts, ip)
		return true
	case has:
		if a.count == 0 {
			a.since = time.Now()
		}
		a.count++
		s.attempts[ip] = a
		writeError(w, http.StatusUnauthorized, "Invalid PIN")
	default:
		writeError(w, http.StatusUnauthorized, "PIN required")
	}
	return false
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func (s *Server) handlePrepareUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if !s.checkPIN(w, r) {
		return
	}
	var req PrepareUploadRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid body")
		return
	}
	if len(req.Files) == 0 {
		writeError(w, http.StatusBadRequest, "No files provided")
		return
	}
	for id, f := range req.Files {
		if f.Size < 0 || f.FileName == "" {
			writeError(w, http.StatusBadRequest, "Invalid body")
			return
		}
		if f.ID == "" {
			f.ID = id
			req.Files[id] = f
		}
	}
	peer, ok := s.peerFrom(r, req.Info)
	if !ok {
		writeError(w, http.StatusForbidden, "Fingerprint does not match the client certificate")
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	sess := &recvSession{id: newID(), ip: peer.IP, peer: peer, pending: true, ctx: ctx, cancel: cancel, last: time.Now()}
	s.mu.Lock()
	if s.session != nil {
		s.mu.Unlock()
		cancel()
		writeError(w, http.StatusConflict, "Blocked by another session")
		return
	}
	s.session = sess
	s.mu.Unlock()

	in := &IncomingSession{ID: sess.id, Peer: peer}
	for _, f := range req.Files {
		in.Files = append(in.Files, f)
		in.Total += f.Size
	}
	sort.Slice(in.Files, func(i, j int) bool { return in.Files[i].FileName < in.Files[j].FileName })
	if msg, ok := MessageOf(req.Files); ok {
		in.Message = &msg
	}

	// The decision context ends when the sender goes away or cancels.
	dctx, dcancel := context.WithCancel(r.Context())
	go func() {
		select {
		case <-ctx.Done():
			dcancel()
		case <-dctx.Done():
		}
	}()
	dec := s.Handler.Incoming(dctx, in)
	aborted := dctx.Err() != nil
	dcancel()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != sess || aborted {
		if s.session == sess {
			s.session = nil
		}
		cancel()
		writeError(w, http.StatusForbidden, "Cancelled")
		return
	}
	if dec.Status != 0 && dec.Status != http.StatusOK {
		s.session = nil
		cancel()
		if dec.Status == http.StatusForbidden {
			writeError(w, http.StatusForbidden, "Rejected")
		} else {
			writeError(w, dec.Status, http.StatusText(dec.Status))
		}
		return
	}
	resp := PrepareUploadResponse{SessionID: sess.id, Files: map[string]string{}}
	sess.files = map[string]*recvFile{}
	for _, id := range dec.Accept {
		f, ok := req.Files[id]
		if !ok {
			continue
		}
		tok := newID()
		sess.files[id] = &recvFile{dto: f, token: tok}
		sess.total += f.Size
		resp.Files[id] = tok
	}
	if len(sess.files) == 0 {
		s.session = nil
		cancel()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	sess.pending = false
	sess.folder = dec.Folder
	sess.last = time.Now()
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) emit(ev ReceiveEvent) {
	if s.Handler != nil {
		s.Handler.ReceiveEvent(ev)
	}
}

// endLocked finishes the current session. Must hold s.mu.
func (s *Server) endLocked(kind, msg string) {
	ss := s.session
	if ss == nil {
		return
	}
	s.session = nil
	ss.cancel()
	ev := ReceiveEvent{SessionID: ss.id, Kind: kind, Bytes: ss.received, Total: ss.total, Err: msg}
	go s.emit(ev)
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	q := r.URL.Query()
	sid, fid, tok := q.Get("sessionId"), q.Get("fileId"), q.Get("token")
	if sid == "" || fid == "" || tok == "" {
		writeError(w, http.StatusBadRequest, "Missing parameters")
		return
	}
	s.mu.Lock()
	ss := s.session
	if ss == nil || ss.pending || ss.id != sid || ss.ip != peerIP(r) {
		s.mu.Unlock()
		writeError(w, http.StatusForbidden, "Invalid token or IP address")
		return
	}
	f := ss.files[fid]
	// A file that failed may be sent again with the same token: that is
	// how a dropped connection resumes within the protocol.
	if f == nil || f.token != tok || (f.status != fileWaiting && f.status != fileFailed) {
		s.mu.Unlock()
		writeError(w, http.StatusForbidden, "Invalid token or IP address")
		return
	}
	fctx, fcancel := context.WithCancel(ss.ctx)
	f.status = fileActive
	f.cancel = fcancel
	ss.last = time.Now()
	folder := ss.folder
	s.mu.Unlock()
	defer fcancel()

	path, n, err := s.receiveFile(fctx, r, folder, f.dto, ss)

	s.mu.Lock()
	defer s.mu.Unlock()
	ss.last = time.Now()
	if err != nil {
		f.status = fileFailed
		ss.received -= n
		if s.session == ss {
			go s.emit(ReceiveEvent{SessionID: sid, Kind: "file_failed", FileID: fid, FileName: f.dto.FileName, Bytes: ss.received, Total: ss.total, Err: err.Error()})
		}
		var ce checksumError
		switch {
		case errors.As(err, &ce):
			writeError(w, http.StatusUnprocessableEntity, "Checksum mismatch (sha256)")
		case fctx.Err() != nil:
			writeError(w, http.StatusConflict, "Cancelled")
		default:
			writeError(w, http.StatusInternalServerError, "Unknown error by receiver")
		}
		s.maybeFinishLocked(ss)
		return
	}
	f.status = fileDone
	go s.emit(ReceiveEvent{SessionID: sid, Kind: "file_done", FileID: fid, FileName: f.dto.FileName, Path: path, Bytes: ss.received, Total: ss.total})
	w.WriteHeader(http.StatusOK)
	s.maybeFinishLocked(ss)
}

// maybeFinishLocked ends the session when every file is done. Failed files
// keep the session open (the sender may retry) until the idle timeout.
func (s *Server) maybeFinishLocked(ss *recvSession) {
	if s.session != ss {
		return
	}
	for _, f := range ss.files {
		if f.status != fileDone {
			return
		}
	}
	s.endLocked("finished", "")
}

type checksumError struct{}

func (checksumError) Error() string { return "o conteúdo não confere com o SHA-256 anunciado" }

type progressWriter struct {
	s    *Server
	ss   *recvSession
	w    io.Writer
	n    int64
	file FileDTO
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.n += int64(n)
	p.s.mu.Lock()
	p.ss.received += int64(n)
	emit := time.Since(p.ss.lastEmit) > 150*time.Millisecond
	var ev ReceiveEvent
	if emit {
		p.ss.lastEmit = time.Now()
		ev = ReceiveEvent{SessionID: p.ss.id, Kind: "progress", FileID: p.file.ID, FileName: p.file.FileName, Bytes: p.ss.received, Total: p.ss.total}
	}
	p.s.mu.Unlock()
	if emit {
		p.s.emit(ev)
	}
	return n, err
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}

func (s *Server) receiveFile(ctx context.Context, r *http.Request, folder string, f FileDTO, ss *recvSession) (string, int64, error) {
	rel, err := SafeRelPath(f.FileName)
	if err != nil {
		return "", 0, err
	}
	target := filepath.Join(folder, rel)
	if !within(folder, target) {
		return "", 0, errors.New("caminho fora da pasta de recebimento")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tossbox-part")
	if err != nil {
		return "", 0, err
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()
	h := sha256.New()
	pw := &progressWriter{s: s, ss: ss, w: io.MultiWriter(tmp, h), file: f}
	go func() { <-ctx.Done(); r.Body.Close() }()
	n, err := io.Copy(pw, ctxReader{ctx, io.LimitReader(r.Body, f.Size+1)})
	if err != nil {
		if ctx.Err() != nil {
			return "", pw.n, ctx.Err()
		}
		return "", pw.n, err
	}
	if n != f.Size {
		return "", pw.n, fmt.Errorf("tamanho recebido %d diferente do anunciado %d", n, f.Size)
	}
	if want := f.Checksum(); want != "" && !strings.EqualFold(want, hex.EncodeToString(h.Sum(nil))) {
		return "", pw.n, checksumError{}
	}
	if err := tmp.Close(); err != nil {
		return "", pw.n, err
	}
	s.mu.Lock() // serialize name choice between parallel uploads
	final := UniquePath(folder, rel)
	err = os.Rename(tmp.Name(), final)
	s.mu.Unlock()
	if err != nil {
		return "", pw.n, err
	}
	_ = os.Chmod(final, 0o644)
	if mt, ok := f.ModifiedTime(); ok {
		_ = os.Chtimes(final, mt, mt)
	}
	return final, pw.n, nil
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	sid := r.URL.Query().Get("sessionId")
	ip := peerIP(r)
	s.mu.Lock()
	ss := s.session
	if ss != nil && (sid == "" || ss.id == sid) && ss.ip == ip {
		if ss.pending {
			ss.cancel() // Incoming() returns; prepare-upload answers 403
		} else {
			s.endLocked("canceled", "cancelado por quem enviava")
		}
		s.mu.Unlock()
		w.WriteHeader(http.StatusOK)
		return
	}
	s.mu.Unlock()
	if sid != "" {
		s.Handler.RemoteCancel(ip, sid)
	}
	w.WriteHeader(http.StatusOK)
}
