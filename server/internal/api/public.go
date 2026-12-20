package api

import (
	"io"
	"net/http"
	"strings"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
	"github.com/orbipin/orbipin/skills"
)

func (srv *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	srv.writeJSON(w, 200, map[string]any{"ok": true, "time": model.FormatMs(model.NowMs()), "skillRevision": skills.Revision})
}

func (srv *Server) handleSkill(w http.ResponseWriter, r *http.Request) {
	writeSkill(w, skills.Render(srv.baseURL(r)))
}

func writeSkill(w http.ResponseWriter, md string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = io.WriteString(w, md)
}

func (srv *Server) handleSkillRefresh(w http.ResponseWriter, r *http.Request, _ *authInfo) {
	writeSkill(w, skills.RenderPrivate(srv.baseURL(r), bearerFromHeader(r)))
}

func (srv *Server) handlePrivateSkill(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	raw := r.PathValue("key")
	a, err := srv.resolveToken(raw)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	if a == nil || a.Role != "agent" || raw != strings.TrimSpace(raw) {
		http.NotFound(w, r)
		return
	}
	writeSkill(w, skills.RenderPrivate(srv.baseURL(r), raw))
}

func (srv *Server) handleSkillJSON(w http.ResponseWriter, r *http.Request) {
	base := srv.baseURL(r)
	srv.writeJSON(w, 200, map[string]any{"url": base + "/skill.md", "markdown": skills.Render(base)})
}

func (srv *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	var req core.PairRequest
	if err := decodeJSON(r, &req); err != nil {
		srv.writeErr(w, err)
		return
	}
	if !srv.allowPair(w, strings.HasPrefix(strings.TrimSpace(req.Code), store.SetupCodePrefix)) {
		return
	}
	pair, err := srv.svc.Pair(req)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	if pair.Recovered {
		// Recovery has committed. Existing administrator sockets include legacy
		// non-device tokens as well as privileged connections from the app.
		srv.sockets.revalidate(srv.svc.Store)
	}
	srv.writeJSON(w, 200, pair)
}

func (srv *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 64*1024+1))
	if err != nil {
		srv.writeErr(w, apperr.BadRequest("invalid_body", "could not read body"))
		return
	}
	if len(body) > 64*1024 {
		srv.writeErr(w, apperr.BadRequest("payload_too_large", "webhook body exceeds 64 KB"))
		return
	}
	jobID, err := srv.svc.HandleWebhook(key, body, r.Header.Get("Content-Type"))
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	recordJobs(w, jobID)
	srv.writeJSON(w, 202, map[string]any{"accepted": true})
}
