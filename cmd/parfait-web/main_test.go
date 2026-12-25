package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// startServe runs serve on a free loopback port and returns its address and
// a function that stops it and returns serve's error.
func startServe(t *testing.T, root string) (string, func() error) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	addrc := make(chan string, 1)
	errc := make(chan error, 1)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	go func() {
		errc <- serve(ctx, "127.0.0.1:0", root, log, time.Second, func(a net.Addr) { addrc <- a.String() })
	}()

	select {
	case addr := <-addrc:
		return addr, func() error {
			cancel()

			select {
			case err := <-errc:
				return err
			case <-time.After(5 * time.Second):
				return errors.New("serve did not return after the context was cancelled")
			}
		}
	case err := <-errc:
		cancel()
		t.Fatalf("serve: %v", err)
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("serve did not start")
	}

	return "", nil
}

func TestServeAndHealthcheck(t *testing.T) {
	_, dir := newTestSite(t)
	addr, stop := startServe(t, dir)

	res, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}

	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()

	if res.StatusCode != http.StatusOK || string(body) != builtFiles["index.html"] {
		t.Fatalf("GET /: %d %q", res.StatusCode, body)
	}

	if err := run(context.Background(), []string{"healthcheck", "-listen", addr}, io.Discard); err != nil {
		t.Fatalf("healthcheck of a running server: %v", err)
	}

	if err := stop(); err != nil {
		t.Fatalf("serve after a graceful stop: %v", err)
	}

	if err := healthcheck(context.Background(), addr); err == nil {
		t.Fatal("healthcheck of a stopped server: no error")
	}
}

// A stop while an answer is being read ends cleanly, and the answer arrives
// whole.
func TestGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	big := bytes.Repeat([]byte("x"), 8<<20)

	if err := os.WriteFile(filepath.Join(dir, "big.txt"), big, 0o644); err != nil {
		t.Fatal(err)
	}

	addr, stop := startServe(t, dir)

	res, err := http.Get("http://" + addr + "/big.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	stopped := make(chan error, 1)

	go func() { stopped <- stop() }()

	n, err := io.Copy(io.Discard, res.Body)
	if err != nil || n != int64(len(big)) {
		t.Fatalf("read %d of %d bytes during the shutdown: %v", n, len(big), err)
	}

	if err := <-stopped; err != nil {
		t.Fatalf("serve: %v", err)
	}
}

func TestHealthcheckUnhealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	err := healthcheck(context.Background(), strings.TrimPrefix(srv.URL, "http://"))
	if !errors.Is(err, errUnhealthy) {
		t.Fatalf("healthcheck of a 503: %v, want errUnhealthy", err)
	}
}

func TestRunArguments(t *testing.T) {
	if err := run(context.Background(), []string{"serve", "extra"}, io.Discard); !errors.Is(err, errUsage) {
		t.Errorf("serve extra: %v, want errUsage", err)
	}

	if err := run(context.Background(), []string{"-root", filepath.Join(t.TempDir(), "missing"), "-listen", "127.0.0.1:0"}, io.Discard); err == nil {
		t.Error("serve of a missing root: no error")
	}

	if err := run(context.Background(), []string{"healthcheck", "-listen", "no-port"}, io.Discard); err == nil {
		t.Error("healthcheck -listen without a port: no error")
	}

	if err := run(context.Background(), []string{"-nope"}, io.Discard); err == nil {
		t.Error("an unknown flag: no error")
	}
}

func TestEnvOr(t *testing.T) {
	t.Setenv("PARFAIT_WEB_TEST", "")

	if got := envOr("PARFAIT_WEB_TEST", "fallback"); got != "fallback" {
		t.Errorf("empty: %q", got)
	}

	t.Setenv("PARFAIT_WEB_TEST", "set")

	if got := envOr("PARFAIT_WEB_TEST", "fallback"); got != "set" {
		t.Errorf("set: %q", got)
	}
}
