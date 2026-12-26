package server

import (
	"context"
	"crypto/tls"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
	"rsc.io/qr"
)

// Version of the server.
var Version = "0.4.0-alpha"

//go:embed web
var webFS embed.FS

// Server is a running Tossbox server.
type Server struct {
	Cfg  Config
	Logf func(string, ...any)
	// Web overrides the embedded web app (tests, development).
	Web fs.FS

	hub   *hub
	store *store
}

// New opens the data directory.
func New(cfg Config) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	st, err := openStore(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	s := &Server{Cfg: cfg, store: st, Logf: log.Printf}
	return s, nil
}

// Handler is the HTTP API and web app.
func (s *Server) Handler() http.Handler {
	if s.hub == nil {
		s.hub = newHub(&s.Cfg, s.store, s.Logf)
	}
	web := s.Web
	if web == nil {
		web, _ = fs.Sub(webFS, "web")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /v1/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"name": "Tossbox", "version": Version, "public_url": s.Cfg.PublicURL,
			"turn": s.Cfg.TURNSecret != "", "open_registration": s.Cfg.OpenRegistration,
		})
	})
	mux.HandleFunc("GET /v1/ws", s.handleWS)
	mux.HandleFunc("GET /v1/qr", handleQR)
	// Without the service worker yet (first visit), a share from the
	// system lands here: just open the app.
	mux.HandleFunc("POST /share-target", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	files := http.FileServerFS(web)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; connect-src 'self' wss: ws:; style-src 'self' 'unsafe-inline'; worker-src 'self'; manifest-src 'self'; frame-ancestors 'none'")
		// Small files, always checked (the service worker keeps an offline copy).
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasSuffix(r.URL.Path, ".webmanifest") {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		files.ServeHTTP(w, r)
	})
	return mux
}

// clientIP believes X-Forwarded-For only from trusted proxies.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !s.Cfg.trusted(ip) {
		return host
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		p := net.ParseIP(strings.TrimSpace(parts[i]))
		if p == nil {
			continue
		}
		if !s.Cfg.trusted(p) {
			return p.String()
		}
	}
	return host
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	opts := &websocket.AcceptOptions{}
	if s.Cfg.PublicURL != "" {
		if u, err := url.Parse(s.Cfg.PublicURL); err == nil {
			opts.OriginPatterns = []string{u.Host}
		}
	}
	ws, err := websocket.Accept(w, r, opts)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	s.hub.serve(r.Context(), ws, s.clientIP(r))
}

// Run serves until ctx ends, in the configured mode.
func (s *Server) Run(ctx context.Context) error {
	h := s.Handler()
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 120 * time.Second}
	errc := make(chan error, 2)
	switch s.Cfg.Mode {
	case ModeProxy, ModePlain:
		srv.Addr = s.Cfg.Listen
		go func() { errc <- srv.ListenAndServe() }()
		s.Logf("tossbox-server %s no ar em http://%s (modo %s, endereço público %s)", Version, s.Cfg.Listen, s.Cfg.Mode, s.Cfg.PublicURL)
	case ModeAutocert:
		m := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(s.Cfg.Domain),
			Cache:      autocert.DirCache(s.Cfg.CacheDir),
			Email:      s.Cfg.Email,
		}
		if s.Cfg.ACMEStaging {
			m.Client = &acme.Client{DirectoryURL: "https://acme-staging-v02.api.letsencrypt.org/directory"}
		}
		srv.Addr = ":443"
		srv.TLSConfig = m.TLSConfig()
		srv.TLSConfig.MinVersion = tls.VersionTLS12
		redirect := &http.Server{Addr: ":80", Handler: m.HTTPHandler(nil), ReadHeaderTimeout: 15 * time.Second}
		go func() { errc <- redirect.ListenAndServe() }()
		go func() { errc <- srv.ListenAndServeTLS("", "") }()
		defer redirect.Close()
		s.Logf("tossbox-server %s no ar em https://%s (Let's Encrypt%s)", Version, s.Cfg.Domain, map[bool]string{true: " staging", false: ""}[s.Cfg.ACMEStaging])
	}
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
		return nil
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// handleQR draws a QR code as SVG, for the web app's pairing screen.
func handleQR(w http.ResponseWriter, r *http.Request) {
	text := r.URL.Query().Get("text")
	if text == "" || len(text) > 512 {
		http.Error(w, "text", http.StatusBadRequest)
		return
	}
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	const quiet = 4
	n := code.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write([]byte(b.String()))
}
