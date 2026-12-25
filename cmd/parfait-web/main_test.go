package main

import (
	"bufio"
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
func startServe(t *testing.T, root string, maxConns int) (string, func() error) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	addrc := make(chan string, 1)
	errc := make(chan error, 1)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	go func() {
		opts := options{listen: "127.0.0.1:0", root: root, maxConns: maxConns, grace: time.Second}
		errc <- serve(ctx, opts, log, func(a net.Addr) { addrc <- a.String() })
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
	addr, stop := startServe(t, dir, defaultMaxConns)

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

	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	addr, stop := startServe(t, dir, defaultMaxConns)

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

	if err := run(context.Background(), []string{"-max-conns", "0"}, io.Discard); !errors.Is(err, errMaxConns) {
		t.Errorf("-max-conns 0: %v, want errMaxConns", err)
	}

	t.Setenv("MAX_CONNS", "many")

	if err := run(context.Background(), nil, io.Discard); err == nil || !strings.Contains(err.Error(), "MAX_CONNS") {
		t.Errorf("MAX_CONNS=many: %v", err)
	}
}

// The limits on what one client may take are those of the constants.
func TestServerLimits(t *testing.T) {
	srv := newServer(http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, c := range []struct {
		name      string
		got, want time.Duration
	}{
		{"ReadHeaderTimeout", srv.ReadHeaderTimeout, 10 * time.Second},
		{"ReadTimeout", srv.ReadTimeout, 30 * time.Second},
		{"WriteTimeout", srv.WriteTimeout, 5 * time.Minute},
		{"IdleTimeout", srv.IdleTimeout, 30 * time.Second},
	} {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}

	if srv.MaxHeaderBytes != 8<<10 {
		t.Errorf("MaxHeaderBytes = %d, want 8 KiB", srv.MaxHeaderBytes)
	}

	if !srv.DisableGeneralOptionsHandler {
		t.Error("DisableGeneralOptionsHandler is off: OPTIONS * would bypass the handler")
	}
}

// Over a real connection: OPTIONS * reaches the handler (405 with the
// headers), and a request line and headers over 8 KiB (and the 4 KiB net/http
// allows beyond it) are refused with 431.
func TestServerOverTheWire(t *testing.T) {
	_, dir := newTestSite(t)
	addr, stop := startServe(t, dir, defaultMaxConns)

	defer func() {
		if err := stop(); err != nil {
			t.Error(err)
		}
	}()

	for _, tc := range []struct {
		name, request string
		status        int
	}{
		{"OPTIONS *", "OPTIONS * HTTP/1.1\r\nHost: x\r\n\r\n", http.StatusMethodNotAllowed},
		{"a 13 KiB path", "GET /" + strings.Repeat("a", 13<<10) + " HTTP/1.1\r\nHost: x\r\n\r\n", http.StatusRequestHeaderFieldsTooLarge},
		{"a 300-byte name", "GET /" + strings.Repeat("a", 300) + " HTTP/1.1\r\nHost: x\r\n\r\n", http.StatusNotFound},
	} {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := io.WriteString(c, tc.request); err != nil {
			t.Fatal(err)
		}

		res, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}

		_ = res.Body.Close()
		_ = c.Close()

		if res.StatusCode != tc.status {
			t.Errorf("%s: status %d, want %d", tc.name, res.StatusCode, tc.status)
		}

		if tc.status != http.StatusRequestHeaderFieldsTooLarge {
			checkSecurityHeaders(t, tc.name, res.Header)
		}
	}
}

// With the cap full, a new connection waits until one closes.
func TestConnectionCap(t *testing.T) {
	_, dir := newTestSite(t)
	addr, stop := startServe(t, dir, 1)

	defer func() {
		if err := stop(); err != nil {
			t.Error(err)
		}
	}()

	// The one slot, held by a connection that has sent nothing yet.
	held, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 300 * time.Millisecond}

	if res, err := client.Get("http://" + addr + "/healthz"); err == nil {
		_ = res.Body.Close()
		t.Fatal("a second connection was served while the only slot was held")
	}

	_ = held.Close()

	client.Timeout = 5 * time.Second

	res, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("after the slot was freed: %v", err)
	}

	_ = res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("after the slot was freed: status %d", res.StatusCode)
	}
}

// Closing the listener ends an Accept that waits for a slot.
func TestLimitListenerClose(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	l := limitConns(ln, 1)
	l.(*limitListener).sem <- struct{}{} // the slot is taken

	errc := make(chan error, 1)

	go func() {
		_, err := l.Accept()
		errc <- err
	}()

	time.Sleep(50 * time.Millisecond)
	_ = l.Close()

	select {
	case err := <-errc:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Accept after Close: %v, want net.ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Accept still waits after Close")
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
