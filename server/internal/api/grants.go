package api

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/store"
)

type grants struct {
	Secrets []string `json:"secrets"`
	Version int      `json:"version"`
}

func (srv *Server) handleGrants(w http.ResponseWriter, r *http.Request, _ *authInfo) {
	id := r.PathValue("id")
	var body grants
	var err error
	if r.Method == http.MethodPut {
		if err = decodeJSON(r, &body); err != nil {
			srv.writeErr(w, err)
			return
		}
		if body.Secrets == nil || body.Version <= 0 {
			srv.writeErr(w, apperr.BadRequest("invalid_grant", "version and secrets are required"))
			return
		}
		seen := map[string]bool{}
		for _, name := range body.Secrets {
			if seen[name] || !secretNameRe.MatchString(name) {
				srv.writeErr(w, apperr.BadRequest("invalid_grant", "invalid or duplicate credential name"))
				return
			}
			seen[name] = true
		}
		err = srv.svc.Store.GrantSecrets(id, body.Version, body.Secrets)
	} else {
		body.Secrets, body.Version, err = srv.svc.Store.GrantedSecrets(id)
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = apperr.NotFound("program_not_found", "program not found")
	case errors.Is(err, store.ErrGrantConflict):
		err = apperr.Conflict("version_changed", "the program changed, review the latest version")
	case errors.Is(err, store.ErrSecretDenied):
		err = apperr.BadRequest("invalid_grant", "credential must be saved and declared by this version")
	}
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, body)
}
