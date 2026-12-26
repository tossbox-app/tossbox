// Package config reads and writes ~/.config/tossbox/tossbox.toml.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Who can send values. "paired" means, in alpha 0.1, the devices the user
// marked as favorites; pairing proper arrives with the server in 0.2.
const (
	WhoEveryone = "everyone"
	WhoPaired   = "paired"
	WhoNobody   = "nobody"
)

// IconThemes lists the accepted [interface] icon_theme values.
var IconThemes = []string{"auto", "azul", "laranja", "verde", "roxo", "rosa", "grafite", "claro", "mono"}

// Config mirrors tossbox.toml. JSON tags are used by the control API.
type Config struct {
	Device    Device    `json:"device"`
	Receive   Receive   `json:"receive"`
	Network   Network   `json:"network"`
	Server    Server    `json:"server"`
	Interface Interface `json:"interface"`
}

type Device struct {
	Name string `json:"name"`
	// Type and Model are what other devices show (LocalSend deviceType and
	// deviceModel). Advanced: not in the settings window.
	Type  string `json:"type"`
	Model string `json:"model"`
}

type Receive struct {
	Folder     string `json:"folder"`
	WhoCanSend string `json:"who_can_send"`
	AutoAccept bool   `json:"auto_accept"`
	PIN        string `json:"pin"`
}

type Network struct {
	LocalSend bool `json:"localsend"`
	Port      int  `json:"port"`
	// MulticastPort is normally the same as Port (53317); tests change it so
	// they never announce themselves on the real network.
	MulticastPort  int    `json:"multicast_port"`
	MulticastGroup string `json:"multicast_group"`
	HTTPS          bool   `json:"https"`
}

type Server struct {
	Enabled bool   `json:"enabled"`
	Address string `json:"address"`
}

type Interface struct {
	IconTheme  string `json:"icon_theme"`
	Autostart  bool   `json:"autostart"`
	Language   string `json:"language"`
	Appearance string `json:"appearance"` // auto | light | dark
}

const DefaultPort = 53317
const DefaultMulticastGroup = "224.0.0.167"

// Default returns the settings used when there is no file yet.
func Default() Config {
	name := "Tossbox"
	if h, err := os.Hostname(); err == nil && h != "" {
		name = h
	}
	return Config{
		Device:    Device{Name: name, Type: "desktop", Model: "Linux"},
		Receive:   Receive{Folder: "~/Downloads/Tossbox", WhoCanSend: WhoEveryone, AutoAccept: false},
		Network:   Network{LocalSend: true, Port: DefaultPort, MulticastPort: DefaultPort, MulticastGroup: DefaultMulticastGroup, HTTPS: true},
		Server:    Server{Enabled: false, Address: ""},
		Interface: Interface{IconTheme: "auto", Autostart: false, Language: "pt-BR", Appearance: "auto"},
	}
}

// Validate normalizes values and rejects the ones that make no sense.
func (c *Config) Validate() error {
	c.Device.Name = strings.TrimSpace(c.Device.Name)
	if c.Device.Name == "" {
		return fmt.Errorf("o nome do aparelho não pode ficar vazio")
	}
	if len([]rune(c.Device.Name)) > 64 {
		return fmt.Errorf("o nome do aparelho pode ter no máximo 64 caracteres")
	}
	switch c.Device.Type {
	case "mobile", "desktop", "web", "headless", "server":
	default:
		c.Device.Type = "desktop"
	}
	c.Device.Model = strings.TrimSpace(c.Device.Model)
	if len(c.Device.Model) > 40 {
		c.Device.Model = c.Device.Model[:40]
	}
	switch c.Receive.WhoCanSend {
	case WhoEveryone, WhoPaired, WhoNobody:
	case "favorites":
		c.Receive.WhoCanSend = WhoPaired
	default:
		return fmt.Errorf("who_can_send inválido: %q", c.Receive.WhoCanSend)
	}
	if strings.TrimSpace(c.Receive.Folder) == "" {
		return fmt.Errorf("escolha uma pasta de recebimento")
	}
	c.Receive.PIN = strings.TrimSpace(c.Receive.PIN)
	if len(c.Receive.PIN) > 32 {
		return fmt.Errorf("o PIN pode ter no máximo 32 caracteres")
	}
	if c.Network.Port <= 0 || c.Network.Port > 65535 {
		return fmt.Errorf("porta inválida: %d", c.Network.Port)
	}
	if c.Network.MulticastPort <= 0 || c.Network.MulticastPort > 65535 {
		c.Network.MulticastPort = c.Network.Port
	}
	if c.Network.MulticastGroup == "" {
		c.Network.MulticastGroup = DefaultMulticastGroup
	}
	ok := false
	for _, t := range IconThemes {
		ok = ok || t == c.Interface.IconTheme
	}
	if !ok {
		c.Interface.IconTheme = "auto"
	}
	switch c.Interface.Language {
	case "pt-BR", "en":
	default:
		c.Interface.Language = "pt-BR"
	}
	switch c.Interface.Appearance {
	case "auto", "light", "dark":
	default:
		c.Interface.Appearance = "auto"
	}
	c.Server.Address = strings.TrimSpace(c.Server.Address)
	return nil
}

// ReceiveFolder expands "~" in the download folder.
func (c *Config) ReceiveFolder() string {
	return ExpandHome(c.Receive.Folder)
}

// ExpandHome replaces a leading "~" with the home folder.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

// Parse reads a tossbox.toml text over the defaults. Unknown keys are kept
// out (and ignored) so old files keep working.
func Parse(src string) (Config, error) {
	c := Default()
	doc, err := parseTOML(src)
	if err != nil {
		return c, err
	}
	get := func(table, key string, dst any) error {
		v, ok := doc[table][key]
		if !ok {
			return nil
		}
		switch d := dst.(type) {
		case *string:
			s, ok := v.(string)
			if !ok {
				return fmt.Errorf("[%s] %s: esperado texto", table, key)
			}
			*d = s
		case *bool:
			b, ok := v.(bool)
			if !ok {
				return fmt.Errorf("[%s] %s: esperado true ou false", table, key)
			}
			*d = b
		case *int:
			i, ok := v.(int64)
			if !ok {
				return fmt.Errorf("[%s] %s: esperado número", table, key)
			}
			*d = int(i)
		}
		return nil
	}
	fields := []struct {
		table, key string
		dst        any
	}{
		{"device", "name", &c.Device.Name},
		{"device", "type", &c.Device.Type},
		{"device", "model", &c.Device.Model},
		{"receive", "folder", &c.Receive.Folder},
		{"receive", "who_can_send", &c.Receive.WhoCanSend},
		{"receive", "auto_accept", &c.Receive.AutoAccept},
		{"receive", "pin", &c.Receive.PIN},
		{"network", "localsend", &c.Network.LocalSend},
		{"network", "port", &c.Network.Port},
		{"network", "multicast_port", &c.Network.MulticastPort},
		{"network", "multicast_group", &c.Network.MulticastGroup},
		{"network", "https", &c.Network.HTTPS},
		{"server", "enabled", &c.Server.Enabled},
		{"server", "address", &c.Server.Address},
		{"interface", "icon_theme", &c.Interface.IconTheme},
		{"interface", "autostart", &c.Interface.Autostart},
		{"interface", "language", &c.Interface.Language},
		{"interface", "appearance", &c.Interface.Appearance},
	}
	for _, f := range fields {
		if err := get(f.table, f.key, f.dst); err != nil {
			return c, err
		}
	}
	return c, c.Validate()
}

// Format writes the configuration as commented TOML.
func Format(c Config) string {
	b := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	var s strings.Builder
	s.WriteString("# Tossbox: ajustes do aplicativo. Pode editar à mão com o app fechado.\n")
	s.WriteString("# Tossbox settings. You can edit this by hand while the app is closed.\n\n")
	s.WriteString("[device]\n")
	s.WriteString("name = " + quote(c.Device.Name) + "\n")
	if c.Device.Type != "desktop" {
		s.WriteString("type = " + quote(c.Device.Type) + "   # mobile | desktop | web | headless | server\n")
	}
	if c.Device.Model != "Linux" {
		s.WriteString("model = " + quote(c.Device.Model) + "\n")
	}
	s.WriteString("\n")
	s.WriteString("[receive]\n")
	s.WriteString("folder = " + quote(c.Receive.Folder) + "\n")
	s.WriteString("who_can_send = " + quote(c.Receive.WhoCanSend) + "   # \"everyone\" | \"paired\" (favoritos) | \"nobody\"\n")
	s.WriteString("auto_accept = " + b(c.Receive.AutoAccept) + "   # aceitar sozinho dos aparelhos favoritos\n")
	s.WriteString("pin = " + quote(c.Receive.PIN) + "   # vazio = sem PIN\n\n")
	s.WriteString("[network]\n")
	s.WriteString("localsend = " + b(c.Network.LocalSend) + "   # compatibilidade com o LocalSend (rede local)\n")
	fmt.Fprintf(&s, "port = %d\n", c.Network.Port)
	if c.Network.MulticastPort != c.Network.Port {
		fmt.Fprintf(&s, "multicast_port = %d\n", c.Network.MulticastPort)
	}
	if c.Network.MulticastGroup != DefaultMulticastGroup {
		s.WriteString("multicast_group = " + quote(c.Network.MulticastGroup) + "\n")
	}
	if !c.Network.HTTPS {
		s.WriteString("https = false\n")
	}
	s.WriteString("\n[server]   # em breve (alpha 0.2)\n")
	s.WriteString("enabled = " + b(c.Server.Enabled) + "\n")
	s.WriteString("address = " + quote(c.Server.Address) + "   # ex.: \"https://share.example.com\"\n\n")
	s.WriteString("[interface]\n")
	s.WriteString("icon_theme = " + quote(c.Interface.IconTheme) + "   # auto, azul, laranja, verde, roxo, rosa, grafite, claro, mono\n")
	s.WriteString("appearance = " + quote(c.Interface.Appearance) + "   # auto | light | dark\n")
	s.WriteString("language = " + quote(c.Interface.Language) + "   # pt-BR | en\n")
	s.WriteString("autostart = " + b(c.Interface.Autostart) + "\n")
	return s.String()
}

// Store keeps the configuration in memory and on disk.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// DefaultDir is $XDG_CONFIG_HOME/tossbox (or ~/.config/tossbox).
func DefaultDir() string {
	if d := os.Getenv("TOSSBOX_CONFIG_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "tossbox")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "tossbox")
}

// Open loads dir/tossbox.toml, creating it with defaults when missing.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "tossbox.toml")}
	data, err := os.ReadFile(s.path)
	switch {
	case os.IsNotExist(err):
		s.cfg = Default()
		if err := s.save(); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		cfg, err := Parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.path, err)
		}
		s.cfg = cfg
	}
	return s, nil
}

// Path is the file location.
func (s *Store) Path() string { return s.path }

// Get returns a copy of the current configuration.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Update validates and saves a new configuration.
func (s *Store) Update(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.cfg
	s.cfg = c
	if err := s.save(); err != nil {
		s.cfg = old
		return err
	}
	return nil
}

func (s *Store) save() error {
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(Format(s.cfg)), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
