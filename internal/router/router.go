// Package router resolves an inbound Host header to a backend target URL.
package router

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"reverseproxy/internal/config"
)

// Router is an immutable, concurrency-safe host -> backend lookup table.
//
// It is built once at startup from a validated Config and never mutated.
// Health checks (Days 10-12) will need to make this mutable at runtime
// (e.g. via sync.RWMutex or an atomic snapshot swap).
type Router struct {
	routes map[string]*url.URL
}

// New builds a Router from cfg. cfg is assumed to already be validated
// (config.Load enforces exactly one backend per route with a parseable URL).
func New(cfg *config.Config) (*Router, error) {
	routes := make(map[string]*url.URL, len(cfg.Routes))
	for _, r := range cfg.Routes {
		target, err := url.Parse(r.Backends[0].URL)
		if err != nil {
			return nil, fmt.Errorf("router: route %q: %w", r.Host, err)
		}
		routes[strings.ToLower(r.Host)] = target
	}
	return &Router{routes: routes}, nil
}

// Lookup returns the backend target for host, ignoring any port and
// matching case-insensitively. ok is false if no route matches.
func (r *Router) Lookup(host string) (*url.URL, bool) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	target, ok := r.routes[strings.ToLower(host)]
	return target, ok
}
