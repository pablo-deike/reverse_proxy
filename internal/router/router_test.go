package router

import (
	"testing"

	"reverseproxy/internal/config"
)

func testConfig() *config.Config {
	return &config.Config{
		Routes: []config.Route{
			{Host: "api.example.com", Backends: []config.Backend{{URL: "http://127.0.0.1:9001"}}},
			{Host: "web.example.com", Backends: []config.Backend{{URL: "http://127.0.0.1:9002"}}},
		},
	}
}

func TestNew_LookupKnownHosts(t *testing.T) {
	r, err := New(testConfig())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	target, ok := r.Lookup("api.example.com")
	if !ok {
		t.Fatal("Lookup(api.example.com): ok = false, want true")
	}
	if target.String() != "http://127.0.0.1:9001" {
		t.Errorf("Lookup(api.example.com) = %q, want http://127.0.0.1:9001", target.String())
	}

	target, ok = r.Lookup("web.example.com")
	if !ok {
		t.Fatal("Lookup(web.example.com): ok = false, want true")
	}
	if target.String() != "http://127.0.0.1:9002" {
		t.Errorf("Lookup(web.example.com) = %q, want http://127.0.0.1:9002", target.String())
	}
}

func TestLookup_StripsPort(t *testing.T) {
	r, err := New(testConfig())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, ok := r.Lookup("api.example.com:8080")
	if !ok {
		t.Fatal("Lookup(api.example.com:8080): ok = false, want true")
	}
}

func TestLookup_CaseInsensitive(t *testing.T) {
	r, err := New(testConfig())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, ok := r.Lookup("API.Example.com")
	if !ok {
		t.Fatal("Lookup(API.Example.com): ok = false, want true")
	}
}

func TestLookup_UnknownHost(t *testing.T) {
	r, err := New(testConfig())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, ok := r.Lookup("unknown.example.com")
	if ok {
		t.Fatal("Lookup(unknown.example.com): ok = true, want false")
	}
}

func TestNew_MalformedBackendURL(t *testing.T) {
	cfg := &config.Config{
		Routes: []config.Route{
			{Host: "api.example.com", Backends: []config.Backend{{URL: "http://[::1"}}},
		},
	}
	_, err := New(cfg)
	if err == nil {
		t.Fatal("New: expected error for malformed backend URL, got nil")
	}
}
