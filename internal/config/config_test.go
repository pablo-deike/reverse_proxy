package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "routes.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoad_Valid(t *testing.T) {
	path := writeConfig(t, `
server:
  listen_addr: ":9090"
  read_header_timeout: "2s"
routes:
  - host: api.example.com
    backends:
      - url: "http://127.0.0.1:9001"
  - host: web.example.com
    backends:
      - url: "http://127.0.0.1:9002"
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Server.ListenAddr != ":9090" {
		t.Errorf("ListenAddr = %q, want :9090", cfg.Server.ListenAddr)
	}
	if time.Duration(cfg.Server.ReadHeaderTimeout) != 2*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 2s", time.Duration(cfg.Server.ReadHeaderTimeout))
	}
	// Unset durations should fall back to defaults.
	if time.Duration(cfg.Server.ReadTimeout) != defaultReadTimeout {
		t.Errorf("ReadTimeout = %v, want default %v", time.Duration(cfg.Server.ReadTimeout), defaultReadTimeout)
	}
	if time.Duration(cfg.Server.WriteTimeout) != defaultWriteTimeout {
		t.Errorf("WriteTimeout = %v, want default %v", time.Duration(cfg.Server.WriteTimeout), defaultWriteTimeout)
	}
	if time.Duration(cfg.Server.IdleTimeout) != defaultIdleTimeout {
		t.Errorf("IdleTimeout = %v, want default %v", time.Duration(cfg.Server.IdleTimeout), defaultIdleTimeout)
	}

	if len(cfg.Routes) != 2 {
		t.Fatalf("len(Routes) = %d, want 2", len(cfg.Routes))
	}
	if cfg.Routes[0].Host != "api.example.com" {
		t.Errorf("Routes[0].Host = %q, want api.example.com", cfg.Routes[0].Host)
	}
	if cfg.Routes[0].Backends[0].URL != "http://127.0.0.1:9001" {
		t.Errorf("Routes[0].Backends[0].URL = %q, want http://127.0.0.1:9001", cfg.Routes[0].Backends[0].URL)
	}
}

func TestLoad_Defaults(t *testing.T) {
	path := writeConfig(t, `
routes:
  - host: api.example.com
    backends:
      - url: "http://127.0.0.1:9001"
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Server.ListenAddr != defaultListenAddr {
		t.Errorf("ListenAddr = %q, want default %q", cfg.Server.ListenAddr, defaultListenAddr)
	}
	if time.Duration(cfg.Server.ReadHeaderTimeout) != defaultReadHeaderTimeout {
		t.Errorf("ReadHeaderTimeout = %v, want default %v", time.Duration(cfg.Server.ReadHeaderTimeout), defaultReadHeaderTimeout)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
	if err == nil {
		t.Fatal("Load: expected error for missing file, got nil")
	}
}

func TestLoad_MalformedYAML(t *testing.T) {
	path := writeConfig(t, "routes: [this is not valid yaml: :::")
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load: expected error for malformed YAML, got nil")
	}
}

func TestLoad_UnknownField(t *testing.T) {
	path := writeConfig(t, `
routes:
  - host: api.example.com
    backends:
      - url: "http://127.0.0.1:9001"
    typo_field: "oops"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load: expected error for unknown field, got nil")
	}
}

func TestLoad_DuplicateHost(t *testing.T) {
	path := writeConfig(t, `
routes:
  - host: api.example.com
    backends:
      - url: "http://127.0.0.1:9001"
  - host: API.Example.com
    backends:
      - url: "http://127.0.0.1:9002"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load: expected error for case-insensitive duplicate host, got nil")
	}
}

func TestLoad_EmptyRoutes(t *testing.T) {
	path := writeConfig(t, "routes: []\n")
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load: expected error for empty routes, got nil")
	}
}

func TestLoad_NoBackends(t *testing.T) {
	path := writeConfig(t, `
routes:
  - host: api.example.com
    backends: []
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load: expected error for route with no backends, got nil")
	}
}

func TestLoad_MultipleBackends(t *testing.T) {
	path := writeConfig(t, `
routes:
  - host: api.example.com
    backends:
      - url: "http://127.0.0.1:9001"
      - url: "http://127.0.0.1:9002"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load: expected error for multiple backends, got nil")
	}
}

func TestLoad_InvalidBackendURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{"empty", ""},
		{"bad scheme", "ftp://127.0.0.1:9001"},
		{"unparsable", "http://[::1"},
		{"missing host", "http://"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, `
routes:
  - host: api.example.com
    backends:
      - url: "`+tt.url+`"
`)
			_, err := Load(path)
			if err == nil {
				t.Fatalf("Load: expected error for backend url %q, got nil", tt.url)
			}
		})
	}
}
