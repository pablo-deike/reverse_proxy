// Package proxy implements the http.Handler that resolves a backend for
// each request and proxies it via httputil.ReverseProxy.
package proxy

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// Router resolves an inbound Host header to a backend target URL.
type Router interface {
	Lookup(host string) (*url.URL, bool)
}

type ctxKey struct{}

// Handler proxies requests to the backend resolved by Router, based on
// the request's Host header.
type Handler struct {
	router Router
	proxy  *httputil.ReverseProxy
	logger *slog.Logger
}

// NewHandler builds a Handler backed by router, logging via logger.
func NewHandler(router Router, logger *slog.Logger) *Handler {
	h := &Handler{router: router, logger: logger}
	h.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			target := pr.Out.Context().Value(ctxKey{}).(*url.URL)
			pr.SetURL(target)
			// Preserve the client's original Host header rather than
			// rewriting it to the backend's host:port (SetURL's default).
			pr.Out.Host = pr.In.Host
			pr.SetXForwarded()
		},
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.Error("backend unreachable", "host", r.Host, "err", err)
			http.Error(w, "bad gateway", http.StatusBadGateway)
		},
	}
	return h
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	target, ok := h.router.Lookup(r.Host)
	if !ok {
		h.logger.Warn("unknown host", "host", r.Host)
		http.NotFound(w, r)
		return
	}

	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	ctx := context.WithValue(r.Context(), ctxKey{}, target)
	h.proxy.ServeHTTP(rec, r.WithContext(ctx))

	h.logger.Info("proxied request",
		"host", r.Host,
		"method", r.Method,
		"path", r.URL.Path,
		"status", rec.status,
		"backend", target.String(),
	)
}

// statusRecorder wraps an http.ResponseWriter to capture the status code
// written, since httputil.ReverseProxy writes directly to the
// ResponseWriter it's given.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.status = status
		r.wroteHeader = true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wroteHeader = true
	return r.ResponseWriter.Write(b)
}
