package proxy

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// stubRouter implements Router with a fixed host -> target map for tests.
type stubRouter struct {
	routes map[string]*url.URL
}

func (s *stubRouter) Lookup(host string) (*url.URL, bool) {
	t, ok := s.routes[host]
	return t, ok
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", raw, err)
	}
	return u
}

func TestServeHTTP_RoutesToCorrectBackend(t *testing.T) {
	var gotHost, gotPath string
	backendA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		gotPath = r.URL.Path
		w.Write([]byte("backend-a"))
	}))
	defer backendA.Close()

	backendB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("backend-b"))
	}))
	defer backendB.Close()

	router := &stubRouter{routes: map[string]*url.URL{
		"host-a.test": mustParseURL(t, backendA.URL),
		"host-b.test": mustParseURL(t, backendB.URL),
	}}
	h := NewHandler(router, discardLogger())

	req := httptest.NewRequest(http.MethodGet, "/some/path?x=1", nil)
	req.Host = "host-a.test"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "backend-a" {
		t.Errorf("body = %q, want backend-a", rec.Body.String())
	}
	if gotHost != "host-a.test" {
		t.Errorf("backend saw Host = %q, want host-a.test (original client host preserved)", gotHost)
	}
	if gotPath != "/some/path" {
		t.Errorf("backend saw path = %q, want /some/path", gotPath)
	}

	// Second host must route to backend B, not backend A.
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.Host = "host-b.test"
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Body.String() != "backend-b" {
		t.Errorf("body = %q, want backend-b", rec2.Body.String())
	}
}

func TestServeHTTP_SetsForwardedHeaders(t *testing.T) {
	var gotHeaders http.Header
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
	}))
	defer backend.Close()

	router := &stubRouter{routes: map[string]*url.URL{
		"host-a.test": mustParseURL(t, backend.URL),
	}}
	h := NewHandler(router, discardLogger())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "host-a.test"
	req.RemoteAddr = "10.0.0.1:12345"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if gotHeaders.Get("X-Forwarded-For") == "" {
		t.Error("X-Forwarded-For header not set")
	}
	if gotHeaders.Get("X-Forwarded-Host") != "host-a.test" {
		t.Errorf("X-Forwarded-Host = %q, want host-a.test", gotHeaders.Get("X-Forwarded-Host"))
	}
	if gotHeaders.Get("X-Forwarded-Proto") == "" {
		t.Error("X-Forwarded-Proto header not set")
	}
}

func TestServeHTTP_UnknownHost(t *testing.T) {
	requests := 0
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer backend.Close()

	router := &stubRouter{routes: map[string]*url.URL{
		"host-a.test": mustParseURL(t, backend.URL),
	}}
	h := NewHandler(router, discardLogger())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "unknown.test"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	if requests != 0 {
		t.Errorf("backend received %d requests, want 0", requests)
	}
}

func TestServeHTTP_BackendUnreachable(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	backendURL := mustParseURL(t, backend.URL)
	backend.Close() // closed immediately: connections to it will be refused

	router := &stubRouter{routes: map[string]*url.URL{
		"host-a.test": backendURL,
	}}
	h := NewHandler(router, discardLogger())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "host-a.test"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
}

func TestStatusRecorder_DefaultsTo200(t *testing.T) {
	rec := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rec, status: http.StatusOK}
	sr.Write([]byte("hello"))

	if sr.status != http.StatusOK {
		t.Errorf("status = %d, want 200", sr.status)
	}
}

func TestStatusRecorder_CapturesWriteHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rec, status: http.StatusOK}
	sr.WriteHeader(http.StatusTeapot)
	sr.Write([]byte("hello"))

	if sr.status != http.StatusTeapot {
		t.Errorf("status = %d, want 418", sr.status)
	}
	if rec.Code != http.StatusTeapot {
		t.Errorf("underlying recorder code = %d, want 418 (pass-through)", rec.Code)
	}
}
