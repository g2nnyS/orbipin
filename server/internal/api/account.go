package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/appleid"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
)

type AppleVerifier interface {
	Verify(context.Context, appleid.Proof) (appleid.Identity, error)
}
type AppleRevoker interface {
	Revoke(context.Context, appleid.Identity, appleid.Proof) error
}

// A process restart discards pending challenges. No challenge survives login,
// failed verification, deletion, expiry or a service restart.
type challenges struct {
	mu     sync.Mutex
	issued map[string]time.Time
	budget window
}

func (c *challenges) new(now time.Time) string {
	if !c.budget.allow(now, 300) {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.issued == nil {
		c.issued = map[string]time.Time{}
	}
	for k, expiry := range c.issued {
		if !expiry.After(now) {
			delete(c.issued, k)
		}
	}
	var b [32]byte
	rand.Read(b[:])
	nonce := base64.RawURLEncoding.EncodeToString(b[:])
	c.issued[nonce] = now.Add(5 * time.Minute)
	return nonce
}
func (c *challenges) consume(nonce string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	expires := c.issued[nonce]
	delete(c.issued, nonce)
	return expires.After(now)
}

func (h *Hosted) challenge(w http.ResponseWriter, r *http.Request) {
	nonce := h.challenges.new(time.Now())
	if nonce == "" {
		h.writeErr(w, apperr.New(429, "rate_limited", "please try again shortly"))
		return
	}
	h.writeJSON(w, 200, map[string]string{"nonce": nonce})
}

func (h *Hosted) verify(w http.ResponseWriter, r *http.Request, p appleid.Proof) (appleid.Identity, bool) {
	if h.challenges.consume(p.Nonce, time.Now()) {
		id, err := h.apple.Verify(r.Context(), p)
		if err == nil && id.Subject != "" {
			return id, true
		}
		if errors.Is(err, appleid.ErrUnavailable) {
			h.writeErr(w, apperr.New(503, "temporarily_unavailable", "please sign in again later"))
			return appleid.Identity{}, false
		}
	}
	h.writeErr(w, apperr.New(401, "invalid_identity", "please sign in with Apple again"))
	return appleid.Identity{}, false
}

func (h *Hosted) signIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		appleid.Proof
		Device core.PairRequest `json:"device"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := decodeJSON(r, &body); err != nil {
		h.writeErr(w, err)
		return
	}
	d := body.Device
	if len([]rune(d.Name)) > 64 || len(d.OSVersion) > 80 || len(d.Model) > 256 || (d.Platform != "ios" && d.Platform != "ipados" && d.Platform != "macos") {
		h.writeErr(w, apperr.BadRequest("invalid_device", "invalid device details"))
		return
	}
	id, ok := h.verify(w, r, body.Proof)
	if !ok {
		return
	}
	st, err := h.db.AppleWorkspace(r.Context(), id.Subject)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	session, err := st.RegisterDevice(model.Device{Name: strings.TrimSpace(d.Name), Platform: d.Platform, Model: d.Model, OSVersion: d.OSVersion, Capabilities: d.Capabilities})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	if srv, err := h.scope(r.Context(), st.WorkspaceID()); err == nil {
		srv.svc.RecordDeviceEvent("device.signed_in", session.Device.ID, map[string]any{"platform": d.Platform})
		srv.svc.Bus.Publish(map[string]any{"type": "device.updated", "device": session.Device})
	}
	h.writeJSON(w, 200, session)
}

func (h *Hosted) deleteAccount(w http.ResponseWriter, r *http.Request, s *Server, a *authInfo) {
	var p appleid.Proof
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := decodeJSON(r, &p); err != nil {
		h.writeErr(w, err)
		return
	}
	id, ok := h.verify(w, r, p)
	if !ok {
		return
	}
	if err := h.db.DeleteAccount(r.Context(), a.WorkspaceID, id.Subject); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = apperr.New(403, "account_mismatch", "sign in with the same Apple account")
		}
		h.writeErr(w, err)
		return
	}
	h.mu.Lock()
	s.stop()
	delete(h.accounts, s.workspaceID)
	h.mu.Unlock()
	s.sockets.revalidate(s.svc.Store)
	// Account erasure must still succeed when Apple's revoke endpoint is down.
	if h.revoke != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 12*time.Second)
		defer cancel()
		if err := h.revoke.Revoke(ctx, id, p); err != nil {
			log.Print("Apple revocation unavailable after account deletion")
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
