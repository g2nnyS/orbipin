package api

import (
	"net/http"

	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
)

func (srv *Server) handleAction(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var req core.ActionRequest
	if err := decodeJSON(r, &req); err != nil {
		srv.writeErr(w, err)
		return
	}
	deviceID := ""
	if a.Role == "device" {
		deviceID = *a.DeviceID
	} else {
		req.SurfaceID = r.PathValue("id")
	}
	evt, jobIDs, triggered, err := srv.svc.SubmitAction(deviceID, req)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	resp := map[string]any{"eventId": evt.ID, "triggered": triggered}
	if len(jobIDs) > 0 {
		recordJobs(w, jobIDs...)
		resp["jobId"] = jobIDs[0]
	}
	srv.writeJSON(w, 202, resp)
}

func (srv *Server) handleCard(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body model.CardPatch
	if r.Method == http.MethodDelete {
		if err := srv.svc.DeleteCard(r.PathValue("id")); err != nil {
			srv.writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if err := srv.svc.PatchCard(r.PathValue("id"), body); err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]bool{"ok": true})
}
