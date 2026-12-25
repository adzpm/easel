// Command parfait-web serves the built parfait site (web/dist) in the
// container image (docker/Dockerfile).
//
//	parfait-web [serve] [-listen :8080] [-root web/dist]
//	parfait-web healthcheck [-listen :8080]
//
// serve, the default, runs the server until SIGTERM or SIGINT, then lets the
// requests in flight finish. healthcheck exits 0 if the server on -listen
// answers /healthz: the image has no shell or curl for Docker's HEALTHCHECK.
// -listen defaults to $LISTEN and -root to $WEB_DIR when they are set. The
// server uses the standard library only and writes nothing to disk.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "parfait-web:", err)
		os.Exit(1)
	}
}

const (
	cmdServe       = "serve"
	cmdHealthcheck = "healthcheck"
)

var (
	errUsage     = errors.New("unexpected argument (commands: serve, healthcheck)")
	errUnhealthy = errors.New("unhealthy")
)

func run(ctx context.Context, args []string, stderr io.Writer) error {
	cmd := cmdServe
	if len(args) > 0 && (args[0] == cmdServe || args[0] == cmdHealthcheck) {
		cmd, args = args[0], args[1:]
	}

	fs := flag.NewFlagSet("parfait-web "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", envOr("LISTEN", ":8080"), "address to listen on (env LISTEN)")

	var root *string
	if cmd == cmdServe {
		root = fs.String("root", envOr("WEB_DIR", "web/dist"), "directory with the built site (env WEB_DIR)")
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() > 0 {
		return fmt.Errorf("%w: %q", errUsage, fs.Arg(0))
	}

	if cmd == cmdHealthcheck {
		return healthcheck(ctx, *listen)
	}

	// SIGTERM is how Kubernetes and Docker stop the container.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewTextHandler(stderr, nil))

	return serve(ctx, *listen, *root, log, shutdownGrace, nil)
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}

	return fallback
}

const (
	// shutdownGrace is how long the requests in flight get to finish after
	// SIGTERM; Kubernetes kills the container 30 s after it.
	shutdownGrace = 10 * time.Second

	// What one client may take of the server: 10 s to send its request
	// headers, 30 s for the whole request (a GET has no body), 60 s idle
	// between two requests. The write timeout bounds a whole answer: the
	// largest file, the Markdown renderer, is about 7 MB, which takes 5
	// minutes at 24 KB/s.
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 5 * time.Minute
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 32 << 10

	healthcheckTimeout = 3 * time.Second
)

// serve runs the site from the directory root on addr until ctx is done, then
// shuts down gracefully within grace. ready, if not nil, is told the address
// once the server listens.
func serve(ctx context.Context, addr, root string, log *slog.Logger, grace time.Duration, ready func(net.Addr)) error {
	s, err := newSite(root)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()

	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           s,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	log.Info("listening", "addr", ln.Addr().String(), "root", root)

	if ready != nil {
		ready(ln.Addr())
	}

	errc := make(chan error, 1)

	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		if !errors.Is(err, context.DeadlineExceeded) {
			return err
		}

		// Stopping is what was asked for: a download still running when the
		// grace is over is cut, and that is a clean exit.
		log.Warn("shutdown grace is over, closing the connections still open")

		_ = srv.Close()
	}

	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

// healthcheck asks the server on listen for /healthz, on loopback.
func healthcheck(ctx context.Context, listen string) error {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return err
	}

	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}

	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+healthPath, http.NoBody)
	if err != nil {
		return err
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s answered %s", errUnhealthy, healthPath, res.Status)
	}

	return nil
}
