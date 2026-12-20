package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"time"
)

type readiness struct {
	address  string
	queue    func(context.Context, time.Time) (bool, error)
	sandbox  func(context.Context) error
	lastScan func() time.Time
}

func (p readiness) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		r.Pattern = "GET /readyz"
		w.Header().Set("Cache-Control", "no-store")
		// Caddy also connects from loopback. Only allow a direct request to
		// the bound address, without proxy headers, even during proxy upgrades.
		from, err := netip.ParseAddrPort(r.RemoteAddr)
		if r.Method != "GET" || err != nil || !from.Addr().IsLoopback() || r.Host != p.address ||
			r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Forwarded-Proto") != "" || r.Header.Get("Forwarded") != "" {
			http.NotFound(w, r)
			return
		}
		failed := p.check(r.Context())
		w.Header().Set("Content-Type", "application/json")
		if len(failed) > 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": len(failed) == 0, "failed": failed})
	})
}

func (p readiness) check(ctx context.Context) []string {
	failed := []string{}
	now := time.Now()
	if now.Sub(p.lastScan()) > 30*time.Second {
		failed = append(failed, "scheduler")
	}
	queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	lag, err := p.queue(queryCtx, now)
	cancel()
	if err != nil {
		failed = append(failed, "database")
	} else if lag {
		failed = append(failed, "queue")
	}
	// Ready waits for an empty worker. It does not consume it or run a script.
	workerCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if p.sandbox(workerCtx) != nil {
		failed = append(failed, "sandbox")
	}
	return failed
}
