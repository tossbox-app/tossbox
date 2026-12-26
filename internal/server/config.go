// Package server is the Tossbox server: it introduces paired devices that
// are not on the same network (signaling over WebSocket), hands out
// short-lived TURN credentials for the relay (coturn), runs pairing, and
// serves the web app. It never sees file contents.
package server

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/tossbox-app/tossbox/internal/config"
)

// Deployment modes.
const (
	// ModeProxy: plain HTTP behind a reverse proxy that terminates TLS
	// (Nginx Proxy Manager, nginx, Caddy...).
	ModeProxy = "proxy"
	// ModeAutocert: the server terminates TLS itself with a Let's Encrypt
	// certificate (HTTP-01 on port 80).
	ModeAutocert = "autocert"
	// ModePlain: plain HTTP with no proxy (tests, local network only).
	ModePlain = "plain"
)

// Config is server.toml.
type Config struct {
	Mode      string
	Listen    string // proxy/plain: "127.0.0.1:8080", ":80"...
	PublicURL string // "https://share.example.com": used in pairing links
	// TrustedProxies are the addresses (CIDR or IP) whose X-Forwarded-For
	// and X-Forwarded-Proto headers are believed.
	TrustedProxies []string
	DataDir        string

	// autocert
	Domain      string
	Email       string
	ACMEStaging bool
	CacheDir    string

	// OpenRegistration lets any device become a member when it connects.
	// Off: a device joins with an invite (tossbox-server invite) or by
	// pairing with a member.
	OpenRegistration bool

	TURNSecret string
	TURNURLs   []string
	TURNTTL    time.Duration

	proxies []*net.IPNet
}

// DefaultConfig has the values used when server.toml leaves them out.
func DefaultConfig() Config {
	return Config{
		Mode:     ModeProxy,
		Listen:   "127.0.0.1:8080",
		DataDir:  "/var/lib/tossbox",
		CacheDir: "/var/lib/tossbox/acme",
		TURNTTL:  time.Hour,
	}
}

// LoadConfig reads server.toml.
func LoadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return ParseConfig(string(b))
}

// ParseConfig parses server.toml text.
func ParseConfig(src string) (Config, error) {
	c := DefaultConfig()
	doc, err := config.ParseTOML(src)
	if err != nil {
		return c, err
	}
	str := func(t, k string, dst *string) {
		if v, ok := doc[t][k].(string); ok {
			*dst = v
		}
	}
	boolean := func(t, k string, dst *bool) {
		if v, ok := doc[t][k].(bool); ok {
			*dst = v
		}
	}
	list := func(t, k string, dst *[]string) {
		if v, ok := doc[t][k].([]string); ok {
			*dst = v
		}
	}
	str("server", "mode", &c.Mode)
	str("server", "listen", &c.Listen)
	str("server", "public_url", &c.PublicURL)
	list("server", "trusted_proxies", &c.TrustedProxies)
	str("server", "data_dir", &c.DataDir)
	boolean("server", "open_registration", &c.OpenRegistration)
	str("autocert", "domain", &c.Domain)
	str("autocert", "email", &c.Email)
	boolean("autocert", "staging", &c.ACMEStaging)
	str("autocert", "cache_dir", &c.CacheDir)
	str("turn", "secret", &c.TURNSecret)
	list("turn", "urls", &c.TURNURLs)
	if v, ok := doc["turn"]["ttl"].(int64); ok {
		c.TURNTTL = time.Duration(v) * time.Second
	}
	return c, c.Validate()
}

// Validate checks the settings and prepares derived values.
func (c *Config) Validate() error {
	switch c.Mode {
	case ModeProxy, ModePlain:
		if c.Listen == "" {
			return errors.New("server.listen vazio")
		}
	case ModeAutocert:
		if c.Domain == "" {
			return errors.New("autocert.domain é obrigatório no modo autocert")
		}
		if c.PublicURL == "" {
			c.PublicURL = "https://" + c.Domain
		}
	default:
		return fmt.Errorf("server.mode desconhecido: %q (use proxy, autocert ou plain)", c.Mode)
	}
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("server.public_url inválido: %q", c.PublicURL)
		}
		c.PublicURL = strings.TrimRight(c.PublicURL, "/")
	}
	c.proxies = nil
	for _, p := range c.TrustedProxies {
		if !strings.Contains(p, "/") {
			if strings.Contains(p, ":") {
				p += "/128"
			} else {
				p += "/32"
			}
		}
		_, n, err := net.ParseCIDR(p)
		if err != nil {
			return fmt.Errorf("trusted_proxies: %q inválido", p)
		}
		c.proxies = append(c.proxies, n)
	}
	if c.TURNSecret != "" && len(c.TURNURLs) == 0 {
		return errors.New("turn.secret definido sem turn.urls")
	}
	if c.TURNTTL < time.Minute {
		c.TURNTTL = time.Minute
	}
	return nil
}

func (c *Config) trusted(ip net.IP) bool {
	for _, n := range c.proxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
