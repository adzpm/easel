package main

import (
	"io"
	"log/slog"
	"net/http"
	"time"
)

// The liveness listener (-health-listen, :8081 by default) answers /healthz
// and nothing else, outside the site's connection cap: while slow or idle
// clients hold every slot of the site, the site's own /healthz waits in the
// queue, but the process is fine and must not be restarted for it. It is
// meant for the kubelet and Docker's HEALTHCHECK only.
const (
	healthReadHeaderTimeout = 2 * time.Second
	healthTimeout           = 2 * time.Second
	healthIdleTimeout       = 5 * time.Second
	healthMaxHeaderBytes    = 4 << 10
)

func healthServer(log *slog.Logger) *http.Server {
	return &http.Server{
		Handler:                      http.HandlerFunc(healthz),
		ReadHeaderTimeout:            healthReadHeaderTimeout,
		ReadTimeout:                  healthTimeout,
		WriteTimeout:                 healthTimeout,
		IdleTimeout:                  healthIdleTimeout,
		MaxHeaderBytes:               healthMaxHeaderBytes,
		DisableGeneralOptionsHandler: true,
		ErrorLog:                     slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// healthz answers GET and HEAD /healthz with "ok", anything else with 404.
func healthz(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != healthPath || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)

		return
	}

	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, "ok\n")
	}
}
