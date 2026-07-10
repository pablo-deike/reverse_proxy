package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"reverseproxy/internal/config"
)

// TestIntegration_EndToEnd exercises the full config -> router -> proxy ->
// server chain: two fake backends, a real routes.yaml on disk, an ephemeral
// listener, and real HTTP requests distinguished by Host header.
func TestIntegration_EndToEnd(t *testing.T) {
	backendA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("backend-a"))
	}))
	defer backendA.Close()

	backendB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("backend-b"))
	}))
	defer backendB.Close()

	yamlContent := `
routes:
  - host: host-a.test
    backends:
      - url: "` + backendA.URL + `"
  - host: host-b.test
    backends:
      - url: "` + backendB.URL + `"
`
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "routes.yaml")
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}

	logger := discardLogger()
	srv, err := BuildServer(cfg, logger)
	if err != nil {
		t.Fatalf("BuildServer: %v", err)
	}

	ln := listen(t)
	addr := ln.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, ln, srv, logger, 5*time.Second)
	}()

	get := func(host string) (int, string) {
		req, err := http.NewRequest(http.MethodGet, "http://"+addr, nil)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request to %s: %v", host, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		return resp.StatusCode, string(body)
	}

	if status, body := get("host-a.test"); status != http.StatusOK || body != "backend-a" {
		t.Errorf("host-a.test: status=%d body=%q, want 200/backend-a", status, body)
	}
	if status, body := get("host-b.test"); status != http.StatusOK || body != "backend-b" {
		t.Errorf("host-b.test: status=%d body=%q, want 200/backend-b", status, body)
	}
	if status, _ := get("unknown.test"); status != http.StatusNotFound {
		t.Errorf("unknown.test: status=%d, want 404", status)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for clean shutdown")
	}
}
