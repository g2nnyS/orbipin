package api

import (
	"net/http"
	"strconv"

	"github.com/orbipin/orbipin/server/internal/model"
)

func (srv *Server) handleListEvents(w http.ResponseWriter, r *http.Request, a *authInfo) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	events, err := srv.svc.Store.ListEvents(model.EventFilter{
		Limit: limit, BeforeID: q.Get("before"), Type: q.Get("type"),
		ProgramID: q.Get("programId"), SurfaceID: q.Get("surfaceId"),
	})
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"events": events})
}
