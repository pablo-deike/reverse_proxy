// Package config loads and validates the reverse proxy's static YAML configuration.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	defaultListenAddr        = ":8080"
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 15 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 120 * time.Second
)

// Duration wraps time.Duration to support YAML strings like "5s".
type Duration time.Duration

// UnmarshalYAML implements yaml.Unmarshaler by parsing the node's string
// value with time.ParseDuration.
func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var s string
	if err := value.Decode(&s); err != nil {
		return fmt.Errorf("duration: %w", err)
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("duration: %w", err)
	}
	*d = Duration(parsed)
	return nil
}

// Backend is a single upstream target for a route.
type Backend struct {
	URL string `yaml:"url"`
}

// Route maps an inbound Host header to a set of backends.
//
// Backends is a list to keep the schema forward-compatible with load
// balancing (Days 4-6); Days 1-3 require exactly one entry.
type Route struct {
	Host     string    `yaml:"host"`
	Backends []Backend `yaml:"backends"`
}

// ServerConfig holds http.Server tuning parameters.
type ServerConfig struct {
	ListenAddr        string   `yaml:"listen_addr"`
	ReadHeaderTimeout Duration `yaml:"read_header_timeout"`
	ReadTimeout       Duration `yaml:"read_timeout"`
	WriteTimeout      Duration `yaml:"write_timeout"`
	IdleTimeout       Duration `yaml:"idle_timeout"`
}

// Config is the fully parsed and validated proxy configuration.
type Config struct {
	Server ServerConfig `yaml:"server"`
	Routes []Route      `yaml:"routes"`
}

// Load reads, parses, defaults, and validates the config file at path.
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("config: open %s: %w", path, err)
	}
	defer f.Close()

	var cfg Config
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}

	cfg.applyDefaults()

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}

	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Server.ListenAddr == "" {
		c.Server.ListenAddr = defaultListenAddr
	}
	if c.Server.ReadHeaderTimeout == 0 {
		c.Server.ReadHeaderTimeout = Duration(defaultReadHeaderTimeout)
	}
	if c.Server.ReadTimeout == 0 {
		c.Server.ReadTimeout = Duration(defaultReadTimeout)
	}
	if c.Server.WriteTimeout == 0 {
		c.Server.WriteTimeout = Duration(defaultWriteTimeout)
	}
	if c.Server.IdleTimeout == 0 {
		c.Server.IdleTimeout = Duration(defaultIdleTimeout)
	}
}

func (c *Config) validate() error {
	if len(c.Routes) == 0 {
		return errors.New("no routes defined")
	}

	seenHosts := make(map[string]bool, len(c.Routes))
	for i, r := range c.Routes {
		if r.Host == "" {
			return fmt.Errorf("route %d: host is empty", i)
		}
		host := strings.ToLower(r.Host)
		if seenHosts[host] {
			return fmt.Errorf("route %d: duplicate host %q", i, r.Host)
		}
		seenHosts[host] = true

		if len(r.Backends) == 0 {
			return fmt.Errorf("route %q: no backends defined", r.Host)
		}
		if len(r.Backends) > 1 {
			return fmt.Errorf("route %q: multiple backends not yet supported (coming in load-balancing phase)", r.Host)
		}

		if err := validateBackendURL(r.Backends[0].URL); err != nil {
			return fmt.Errorf("route %q: %w", r.Host, err)
		}
	}

	return nil
}

func validateBackendURL(raw string) error {
	if raw == "" {
		return errors.New("backend url is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("backend url %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("backend url %q: scheme must be http or https", raw)
	}
	if u.Host == "" {
		return fmt.Errorf("backend url %q: missing host", raw)
	}
	return nil
}
