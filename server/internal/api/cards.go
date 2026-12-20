package api

import (
	"net/http"

	"github.com/orbipin/orbipin/server/internal/apperr"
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
	deleting := r.Method == http.MethodDelete
	if deleting {
		removed := true
		body.Removed = &removed
	} else if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if body.Removed != nil && !*body.Removed && a.Role != "admin" {
		srv.writeErr(w, apperr.New(http.StatusForbidden, "forbidden", "only an administrator can restore a removed card"))
		return
	}
	if err := srv.svc.PatchCard(r.PathValue("id"), body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if deleting {
		w.WriteHeader(204)
		return
	}
	srv.writeJSON(w, 200, map[string]bool{"ok": true})
}

func (srv *Server) handleRemovedCards(w http.ResponseWriter, _ *http.Request, _ *authInfo) {
	list, err := srv.svc.Store.RemovedSurfaces()
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"surfaces": list})
}
