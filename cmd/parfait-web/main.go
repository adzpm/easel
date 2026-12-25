// Command parfait-web serves the built parfait site (web/dist) in the
// container image (docker/Dockerfile).
//
//	parfait-web [serve] [-listen :8080] [-health-listen :8081] [-root web/dist] [-max-conns 128]
//	parfait-web healthcheck [-health-listen :8081]
//	parfait-web hashed [-root web/dist]
//
// serve, the default, runs the site on -listen and a liveness listener on
// -health-listen until SIGTERM or SIGINT, then lets the requests in flight
// finish; it does not start without a readable index.html in -root. The site
// serves at most -max-conns connections at once; the liveness listener
// answers only /healthz and is outside that cap, so a full site is not taken
// for a dead process. healthcheck exits 0 if the liveness listener answers
// /healthz: the image has no shell or curl for Docker's HEALTHCHECK. hashed
// prints the files serve caches for good (those whose names carry a hash of
// their content, see hashedFiles) and fails as serve would on a build whose
// hashes do not hold; the image build runs it. The
// flags default to $LISTEN, $HEALTH_LISTEN, $WEB_DIR and $MAX_CONNS when they
// are set. The server uses the standard library only and writes nothing to
// disk.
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
	"sort"
	"strconv"
	"sync"
	"syscall"
	"time"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "parfait-web:", err)
		os.Exit(1)
	}
}

const (
	cmdServe       = "serve"
	cmdHealthcheck = "healthcheck"
	cmdHashed      = "hashed"
)

var (
	errUsage     = errors.New("unexpected argument (commands: serve, healthcheck, hashed)")
	errUnhealthy = errors.New("unhealthy")
	errMaxConns  = errors.New("max-conns must be 1 or more")
)

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	cmd := cmdServe
	if len(args) > 0 && (args[0] == cmdServe || args[0] == cmdHealthcheck || args[0] == cmdHashed) {
		cmd, args = args[0], args[1:]
	}

	fs := flag.NewFlagSet("parfait-web "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	healthListen := fs.String("health-listen", envOr("HEALTH_LISTEN", ":8081"),
		"address of the liveness listener, outside the connection cap (env HEALTH_LISTEN)")

	var (
		listen, root *string
		maxConns     *int
	)

	if cmd == cmdServe || cmd == cmdHashed {
		root = fs.String("root", envOr("WEB_DIR", "web/dist"), "directory with the built site (env WEB_DIR)")
	}

	if cmd == cmdServe {
		listen = fs.String("listen", envOr("LISTEN", ":8080"), "address of the site (env LISTEN)")

		n, err := strconv.Atoi(envOr("MAX_CONNS", strconv.Itoa(defaultMaxConns)))
		if err != nil {
			return fmt.Errorf("MAX_CONNS: %w", err)
		}

		maxConns = fs.Int("max-conns", n, "connections served at once (env MAX_CONNS)")
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() > 0 {
		return fmt.Errorf("%w: %q", errUsage, fs.Arg(0))
	}

	if cmd == cmdHealthcheck {
		return healthcheck(ctx, *healthListen)
	}

	if cmd == cmdHashed {
		return printHashed(*root, stdout, stderr)
	}

	if *maxConns < 1 {
		return errMaxConns
	}

	// SIGTERM is how Kubernetes and Docker stop the container.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewTextHandler(stderr, nil))
	opts := options{listen: *listen, healthListen: *healthListen, root: *root, maxConns: *maxConns, grace: shutdownGrace}

	return serve(ctx, opts, log, nil)
}

// printHashed prints the paths of the files of root that serve caches for
// good, one a line.
func printHashed(root string, stdout, stderr io.Writer) error {
	s, err := newSite(root, slog.New(slog.NewTextHandler(stderr, nil)))
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()

	list := make([]string, 0, len(s.hashed))
	for p := range s.hashed {
		list = append(list, p)
	}

	sort.Strings(list)

	for _, p := range list {
		if _, err := fmt.Fprintln(stdout, p); err != nil {
			return err
		}
	}

	return nil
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
	// headers, 30 s for the whole request (a GET has no body), 15 s idle
	// between two requests (an idle keep-alive connection holds a slot of
	// the cap). The write timeout bounds a whole answer: the
	// largest file, the Markdown renderer, is about 7 MB, which takes 5
	// minutes at 24 KB/s. The page sends no cookies: 8 KB of request line
	// and headers is plenty (net/http reads 4 KB beyond it before it answers
	// 431).
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 5 * time.Minute
	idleTimeout       = 15 * time.Second
	maxHeaderBytes    = 8 << 10

	// defaultMaxConns caps the connections served at once; more wait in the
	// kernel's accept queue until one closes. A client that stops reading a
	// download holds about 125 KiB (buffers, its goroutine, the socket's
	// kernel buffers), so 128 of them stay well inside a small container's
	// memory, and the timeouts above free their slots.
	defaultMaxConns = 128

	healthcheckTimeout = 3 * time.Second
)

// options are what serve needs from the command line.
type options struct {
	listen, healthListen, root string
	maxConns                   int
	grace                      time.Duration
}

// serve runs the site from opts.root on opts.listen and the liveness
// listener on opts.healthListen until ctx is done, then shuts both down
// gracefully within opts.grace. If either cannot listen, or either server
// stops on its own, serve stops both and returns the error. ready, if not
// nil, is told both addresses once the servers listen.
func serve(ctx context.Context, opts options, log *slog.Logger, ready func(site, health net.Addr)) error {
	s, err := newSite(opts.root, log)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()

	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", opts.listen)
	if err != nil {
		return err
	}

	hln, err := new(net.ListenConfig).Listen(ctx, "tcp", opts.healthListen)
	if err != nil {
		_ = ln.Close()

		return fmt.Errorf("health listener: %w", err)
	}

	ln = limitConns(ln, opts.maxConns)
	srvs := []*http.Server{newServer(s, log), healthServer(log)}

	log.Info("listening", "addr", ln.Addr().String(), "health_addr", hln.Addr().String(),
		"root", opts.root, "max_conns", opts.maxConns)

	if ready != nil {
		ready(ln.Addr(), hln.Addr())
	}

	errc := make(chan error, len(srvs))

	go func() { errc <- srvs[0].Serve(ln) }()
	go func() { errc <- srvs[1].Serve(hln) }()

	select {
	case err := <-errc:
		for _, srv := range srvs {
			_ = srv.Close()
		}

		// the other one ends with http.ErrServerClosed, from Close
		if other := <-errc; !errors.Is(other, http.ErrServerClosed) {
			err = errors.Join(err, other)
		}

		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), opts.grace)
	defer cancel()

	for _, srv := range srvs {
		if err := srv.Shutdown(shutdownCtx); err != nil {
			if !errors.Is(err, context.DeadlineExceeded) {
				return err
			}

			// Stopping is what was asked for: a download still running when
			// the grace is over is cut, and that is a clean exit.
			log.Warn("shutdown grace is over, closing the connections still open")

			_ = srv.Close()
		}
	}

	for range srvs {
		if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}

	return nil
}

// newServer is the server with its limits on what one client may take of it.
// OPTIONS * goes to the handler too, which answers it 405 with the site's
// headers, like any other method but GET and HEAD.
func newServer(h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler:                      h,
		ReadHeaderTimeout:            readHeaderTimeout,
		ReadTimeout:                  readTimeout,
		WriteTimeout:                 writeTimeout,
		IdleTimeout:                  idleTimeout,
		MaxHeaderBytes:               maxHeaderBytes,
		DisableGeneralOptionsHandler: true,
		ErrorLog:                     slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// limitConns lets ln hand out at most n connections at a time: Accept waits
// for one of them to close. Closing ln ends a waiting Accept.
func limitConns(ln net.Listener, n int) net.Listener {
	return &limitListener{Listener: ln, sem: make(chan struct{}, n), done: make(chan struct{})}
}

type limitListener struct {
	net.Listener
	sem       chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func (l *limitListener) Accept() (net.Conn, error) {
	select {
	case l.sem <- struct{}{}:
	case <-l.done:
		return nil, net.ErrClosed
	}

	c, err := l.Listener.Accept()
	if err != nil {
		<-l.sem

		return nil, err
	}

	return &limitConn{Conn: c, release: func() { <-l.sem }}, nil
}

func (l *limitListener) Close() error {
	err := l.Listener.Close()
	l.closeOnce.Do(func() { close(l.done) })

	return err
}

// limitConn gives its slot back when it is closed, once.
type limitConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *limitConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)

	return err
}

// CloseWrite keeps net/http's half-close of a connection it answers early.
func (c *limitConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}

	return nil
}

// ReadFrom keeps net/http's sendfile path for whole files.
func (c *limitConn) ReadFrom(r io.Reader) (int64, error) {
	if rf, ok := c.Conn.(io.ReaderFrom); ok {
		return rf.ReadFrom(r)
	}

	return io.Copy(c.Conn, r)
}

// healthcheck asks the liveness listener on listen for /healthz, on loopback.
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
