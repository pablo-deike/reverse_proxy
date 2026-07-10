package app

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	return ln
}

func TestServe_GracefulShutdown(t *testing.T) {
	inFlight := make(chan struct{})
	release := make(chan struct{})
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(inFlight)
			<-release
			w.WriteHeader(http.StatusOK)
		}),
	}

	ln := listen(t)
	addr := ln.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	logger := discardLogger()

	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, ln, srv, logger, 5*time.Second)
	}()

	// Fire a request that blocks inside the handler until we release it.
	reqDone := make(chan error, 1)
	go func() {
		resp, err := http.Get("http://" + addr)
		if err == nil {
			resp.Body.Close()
		}
		reqDone <- err
	}()

	select {
	case <-inFlight:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for in-flight request to start")
	}

	// Cancel while the request is still in flight; Serve must wait for it.
	cancel()

	select {
	case err := <-done:
		t.Fatalf("Serve returned before in-flight request finished: %v", err)
	case <-time.After(200 * time.Millisecond):
	}

	close(release)

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Serve to return after shutdown")
	}

	if err := <-reqDone; err != nil {
		t.Errorf("in-flight request failed: %v", err)
	}

	// Port should be released after shutdown.
	if l, err := net.Listen("tcp", addr); err == nil {
		l.Close()
	} else {
		t.Errorf("port %s not released after shutdown: %v", addr, err)
	}
}

func TestServe_ListenerClosedExternally(t *testing.T) {
	srv := &http.Server{Handler: http.NotFoundHandler()}
	ln := listen(t)
	logger := discardLogger()

	// Closing the listener directly (not via ctx cancellation + Shutdown)
	// must surface as a real error, not be swallowed as a clean shutdown.
	ln.Close()

	err := Serve(context.Background(), ln, srv, logger, time.Second)
	if err == nil {
		t.Fatal("Serve: expected error from externally-closed listener, got nil")
	}
}
