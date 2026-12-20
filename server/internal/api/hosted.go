package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

// Hosted is the only HTTP entry point in production. Look up a scope with a
// credential, then let that scope's normal authentication verify it again.
type Hosted struct {
	*Server    // public, stateless handlers only
	db         *store.Postgres
	apple      AppleVerifier
	revoke     AppleRevoker
	challenges challenges
	mu         sync.Mutex
	accounts   map[string]*Server
	wake       chan string
	lastScan   atomic.Int64
}

func NewHosted(db *store.Postgres, apple AppleVerifier, revoke AppleRevoker, push *apns.Client, rt *runtime.Engine, base string) *Hosted {
	h := &Hosted{
		Server: &Server{svc: &core.Service{PublicURL: base, APNs: push, Runtime: rt}, mux: http.NewServeMux()},
		db:     db, apple: apple, revoke: revoke, accounts: make(map[string]*Server), wake: make(chan string, 256),
	}
	h.mux.HandleFunc("GET /privacy", publicPage("privacy", "隐私政策", "Privacy Policy"))
	h.mux.HandleFunc("GET /support", publicPage("support", "使用帮助", "Support"))
	h.mux.HandleFunc("GET /api/v1/health", h.handleHealth)
	h.mux.HandleFunc("GET /skill.md", h.handleSkill)
	h.mux.HandleFunc("GET /SKILL.md", h.handleSkill)
	h.mux.HandleFunc("GET /api/v1/skill", h.handleSkillJSON)
	h.mux.HandleFunc("POST /api/v1/auth/apple/challenge", h.challenge)
	h.mux.HandleFunc("POST /api/v1/auth/apple", h.signIn)
	h.mux.HandleFunc("GET /s/{key}/SKILL.md", h.route)
	h.mux.HandleFunc("POST /api/v1/hooks/{key}", h.route)
	h.mux.HandleFunc("/api/v1/", h.route)
	return h
}

func (h *Hosted) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Do not redirect a URL containing a credential to a normalized path.
	if r.URL.RawPath != "" && strings.Contains(strings.ToLower(r.URL.RawPath), "%2f") || strings.Contains(r.URL.Path, "//") || strings.Contains(r.URL.Path, "/../") || strings.Contains(r.URL.Path, "/./") {
		http.NotFound(w, r)
		return
	}
	h.mux.ServeHTTP(w, r)
}

func (h *Hosted) scope(ctx context.Context, id string) (*Server, error) {
	h.mu.Lock()
	s := h.accounts[id]
	h.mu.Unlock()
	if s != nil {
		return s, nil
	}
	db, err := h.db.Workspace(ctx, id)
	if err != nil {
		return nil, err
	}
	svc := core.New(db, bus.New(), h.svc.APNs, h.svc.Runtime, h.svc.PublicURL)
	srv, err := New(svc)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if existing := h.accounts[id]; existing != nil {
		return existing, nil
	}
	srv.tools = h.tools
	srv.active, srv.stop = context.WithCancel(context.Background())
	srv.mux.HandleFunc("DELETE /api/v1/account", srv.auth(adminOnly, func(w http.ResponseWriter, r *http.Request, a *authInfo) { h.deleteAccount(w, r, srv, a) }))
	h.accounts[id] = srv
	return srv, nil
}

func (h *Hosted) route(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/v1/pair", "/api/v1/pairing-codes":
		h.writeErr(w, apperr.NotFound("not_found", "unknown API endpoint"))
		return
	}
	key := r.PathValue("key")
	var id string
	var err error
	if key != "" && strings.HasPrefix(r.URL.Path, "/api/v1/hooks/") {
		if len(key) > 256 {
			http.NotFound(w, r)
			return
		}
		id, err = h.db.HookWorkspace(r.Context(), key)
	} else {
		raw := bearerFromHeader(r)
		if key != "" {
			raw = key
		}
		if len(raw) < 32 || len(raw) > 256 {
			err = sql.ErrNoRows
		} else {
			id, err = h.db.TokenWorkspace(r.Context(), store.HashToken(raw))
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		if key != "" {
			http.NotFound(w, r)
			return
		}
		h.writeErr(w, apperr.New(401, "unauthorized", "missing or invalid token"))
		return
	}
	if err != nil {
		h.writeErr(w, err)
		return
	}
	srv, err := h.scope(r.Context(), id)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if !srv.writes.allow(time.Now(), 120) {
			h.writeErr(w, apperr.New(429, "rate_limited", "too many changes, try again shortly"))
			return
		}
		// A request can delete its own workspace. Never queue it again.
		defer func() {
			if srv.active.Err() == nil {
				h.notify(id)
			}
		}()

	}
	srv.Handler().ServeHTTP(w, r)
}

type window struct {
	mu    sync.Mutex
	end   time.Time
	count int
}

func (b *window) allow(now time.Time, maxCount int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !now.Before(b.end) {
		b.end = now.Add(time.Minute)
		b.count = 0
	}
	if b.count >= maxCount {
		return false
	}
	b.count++
	return true
}
