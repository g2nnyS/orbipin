package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/orbipin/orbipin/server/internal/apperr"
)

func bearerFromHeader(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func (srv *Server) auth(allow []string, next func(http.ResponseWriter, *http.Request, *authInfo)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, err := srv.resolveToken(bearerFromHeader(r))
		if err != nil {
			srv.writeErr(w, err)
			return
		}
		if a == nil {
			srv.writeErr(w, apperr.New(401, "unauthorized", "missing or invalid token"))
			return
		}
		if !slices.Contains(allow, a.Role) {
			srv.writeErr(w, apperr.New(403, "forbidden", "token kind is not allowed for this endpoint"))
			return
		}
		next(w, r, a)
	}
}
