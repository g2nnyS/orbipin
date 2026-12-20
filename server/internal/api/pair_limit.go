package api

import (
	"net/http"
	"sync"
	"time"

	"github.com/orbipin/orbipin/server/internal/apperr"
)

// Pairing is the one public endpoint with a human-typed short code. A bounded
// budget per workspace also works behind proxies, without trusting client IP
// headers or retaining an unbounded address map. Long setup keys have a separate
// budget so failed ordinary pairing cannot lock the operator out of recovery.
type pairBudget struct {
	mu    sync.Mutex
	next  time.Time
	count int
}

func (b *pairBudget) accept(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !now.Before(b.next) {
		b.next = now.Add(time.Minute)
		b.count = 0
	}
	if b.count >= 12 {
		return false
	}
	b.count++
	return true
}

func (srv *Server) allowPair(w http.ResponseWriter, setup bool) bool {
	budget := &srv.invitationBudget
	if setup {
		budget = &srv.setupBudget
	}
	if budget.accept(time.Now()) {
		return true
	}
	w.Header().Set("Retry-After", "60")
	srv.writeErr(w, apperr.New(429, "pair_limited", "too many pairing attempts, try again in one minute"))
	return false
}
