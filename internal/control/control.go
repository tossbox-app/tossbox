// Package control is the local API the user interface uses to drive the
// core: HTTP over a unix socket in $XDG_RUNTIME_DIR/tossbox, readable only
// by the user, plus a random token stored next to it. Events are streamed
// as Server-Sent Events on /v1/events.
package control

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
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
	"strings"
	"time"

	"github.com/tossbox-app/tossbox/internal/core"
	"github.com/tossbox-app/tossbox/internal/remote"
)

// RuntimeDir is $TOSSBOX_RUNTIME_DIR or $XDG_RUNTIME_DIR/tossbox.
func RuntimeDir() string {
	if d := os.Getenv("TOSSBOX_RUNTIME_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(d) {
		return filepath.Join(d, "tossbox")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("tossbox-%d", os.Getuid()))
}

// Server serves the control API.
type Server struct {
	Core *core.Core
	Dir  string
	// Quit is called by POST /v1/quit.
	Quit func()

	token string
	srv   *http.Server
	ln    net.Listener
}

// SocketPath and TokenPath inside dir.
func SocketPath(dir string) string { return filepath.Join(dir, "control.sock") }
func TokenPath(dir string) string  { return filepath.Join(dir, "token") }

// ErrRunning means another tossboxd already answers on the socket.
var ErrRunning = errors.New("o Tossbox já está em execução")

// Listen creates the socket and token.
func (s *Server) Listen() error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(s.Dir, 0o700)
	sock := SocketPath(s.Dir)
	if c, err := net.DialTimeout("unix", sock, time.Second); err == nil {
		c.Close()
		return ErrRunning
	}
	_ = os.Remove(sock)
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	s.token = hex.EncodeToString(b)
	if err := os.WriteFile(TokenPath(s.Dir), []byte(s.token+"\n"), 0o600); err != nil {
		return err
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	_ = os.Chmod(sock, 0o600)
	s.ln = ln
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", s.status)
	mux.HandleFunc("GET /v1/config", s.getConfig)
	mux.HandleFunc("PUT /v1/config", s.putConfig)
	mux.HandleFunc("GET /v1/devices", s.devices)
	mux.HandleFunc("POST /v1/devices/refresh", s.refresh)
	mux.HandleFunc("POST /v1/devices/probe", s.probe)
	mux.HandleFunc("GET /v1/favorites", s.favorites)
	mux.HandleFunc("PUT /v1/devices/{fp}/favorite", s.setFavorite)
	mux.HandleFunc("POST /v1/send", s.send)
	mux.HandleFunc("GET /v1/transfers", s.transfers)
	mux.HandleFunc("POST /v1/transfers/{id}/cancel", s.cancel)
	mux.HandleFunc("GET /v1/requests", s.requests)
	mux.HandleFunc("POST /v1/requests/{id}/decision", s.decide)
	mux.HandleFunc("GET /v1/history", s.history)
	mux.HandleFunc("DELETE /v1/history", s.clearHistory)
	mux.HandleFunc("GET /v1/events", s.events)
	mux.HandleFunc("POST /v1/quit", s.quit)
	mux.HandleFunc("GET /v1/receiving", s.getReceiving)
	mux.HandleFunc("PUT /v1/receiving", s.putReceiving)
	mux.HandleFunc("POST /v1/transfers/{id}/pin", s.retryPIN)
	mux.HandleFunc("GET /v1/server", s.serverStatus)
	mux.HandleFunc("POST /v1/server/join", s.serverJoin)
	mux.HandleFunc("POST /v1/pair/create", s.pairCreate)
	mux.HandleFunc("POST /v1/pair/claim", s.pairClaim)
	mux.HandleFunc("DELETE /v1/paired/{id}", s.unpair)
	s.srv = &http.Server{Handler: s.auth(mux), ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	return nil
}

// Serve runs until Close.
func (s *Server) Serve() error {
	err := s.srv.Serve(s.ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Close removes the socket and token.
func (s *Server) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
	os.Remove(SocketPath(s.Dir))
	os.Remove(TokenPath(s.Dir))
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeErr(w, http.StatusUnauthorized, "token inválido")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// writeRemoteErr keeps the server's error code (bad_code, too_many,
// not_member...) so the interface can show it in its own language.
func writeRemoteErr(w http.ResponseWriter, code int, err error) {
	body := map[string]string{"error": err.Error()}
	var re *remote.Error
	if errors.As(err, &re) {
		body["code"] = re.Code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Core.Status()) }

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Core.Config()) }

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	// Partial update: start from the current settings.
	cfg := s.Core.Config()
	if err := readJSON(r, &cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Core.UpdateConfig(cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, s.Core.Config())
}

func (s *Server) devices(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Core.Devices()) }

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	s.Core.Refresh()
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) probe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
	}
	if err := readJSON(r, &body); err != nil || body.Address == "" {
		writeErr(w, http.StatusBadRequest, "informe o endereço")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	d, err := s.Core.Probe(ctx, body.Address)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, d)
}

func (s *Server) favorites(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Core.Favorites()) }

func (s *Server) setFavorite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Favorite   bool `json:"favorite"`
		AutoAccept bool `json:"auto_accept"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Core.SetFavorite(r.PathValue("fp"), body.Favorite, body.AutoAccept); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Device string   `json:"device"`
		Files  []string `json:"files"`
		Text   *string  `json:"text"`
		PIN    string   `json:"pin"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := s.Core.Send(body.Device, body.Files, body.Text, body.PIN)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

func (s *Server) transfers(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Core.Transfers()) }

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	if err := s.Core.Cancel(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) requests(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Core.Requests()) }

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Accept bool     `json:"accept"`
		Files  []string `json:"files"`
		Always bool     `json:"always"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Core.Decide(r.PathValue("id"), body.Accept, body.Files, body.Always); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Core.History()) }

func (s *Server) clearHistory(w http.ResponseWriter, r *http.Request) {
	s.Core.ClearHistory()
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) quit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]bool{"ok": true})
	if s.Quit != nil {
		go func() {
			time.Sleep(100 * time.Millisecond)
			s.Quit()
		}()
	}
}

// events streams core events as SSE. The first events are a snapshot so a
// freshly connected interface has the full state.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming indisponível")
		return
	}
	ch, stop := s.Core.Subscribe()
	defer stop()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	send := func(ev core.Event) error {
		b, err := json.Marshal(ev.Data)
		if err != nil {
			return nil
		}
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, b)
		fl.Flush()
		return err
	}
	snapshot := []core.Event{
		{Type: "status", Data: s.Core.Status()},
		{Type: "config", Data: s.Core.Config()},
		{Type: "devices", Data: s.Core.Devices()},
		{Type: "favorites", Data: s.Core.Favorites()},
		{Type: "server", Data: s.Core.ServerStatus()},
	}
	for _, t := range s.Core.Transfers() {
		snapshot = append(snapshot, core.Event{Type: "transfer", Data: t})
	}
	for _, rq := range s.Core.Requests() {
		snapshot = append(snapshot, core.Event{Type: "request", Data: rq})
	}
	for _, ev := range snapshot {
		if send(ev) != nil {
			return
		}
	}
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if send(ev) != nil {
				return
			}
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func (s *Server) serverStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.Core.ServerStatus())
}

func (s *Server) serverJoin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
		Invite  string `json:"invite"`
	}
	if err := readJSON(r, &body); err != nil || body.Address == "" {
		writeErr(w, http.StatusBadRequest, "informe o endereço do servidor")
		return
	}
	if err := s.Core.JoinServer(body.Address, body.Invite); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, s.Core.ServerStatus())
}

func (s *Server) pairCreate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	pc, err := s.Core.PairCreate(ctx)
	if err != nil {
		writeRemoteErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, pc)
}

func (s *Server) pairClaim(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSON(r, &body); err != nil || body.Code == "" {
		writeErr(w, http.StatusBadRequest, "informe o código")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	p, err := s.Core.PairClaim(ctx, body.Code)
	if err != nil {
		writeRemoteErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, p)
}

func (s *Server) unpair(w http.ResponseWriter, r *http.Request) {
	if err := s.Core.Unpair(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) getReceiving(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"enabled": s.Core.Status().Receiving, "who_can_send": s.Core.Config().Receive.WhoCanSend})
}

func (s *Server) putReceiving(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &body); err != nil || body.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "informe enabled: true ou false")
		return
	}
	if err := s.Core.SetReceiving(*body.Enabled); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.getReceiving(w, r)
}

func (s *Server) retryPIN(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"`
	}
	if err := readJSON(r, &body); err != nil || body.PIN == "" {
		writeErr(w, http.StatusBadRequest, "informe o PIN")
		return
	}
	id, err := s.Core.RetryWithPIN(r.PathValue("id"), body.PIN)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, map[string]string{"id": id})
}
