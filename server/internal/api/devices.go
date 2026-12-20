package api

import (
	"net/http"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/model"
)

func (srv *Server) handleCreatePairingCode(w http.ResponseWriter, r *http.Request, a *authInfo) {
	code, expiresAt, err := srv.svc.Store.CreatePairingCode()
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 201, map[string]any{"code": code, "expiresAt": model.FormatMs(expiresAt)})
}

func (srv *Server) handleListDevices(w http.ResponseWriter, r *http.Request, a *authInfo) {
	devices, err := srv.svc.ListDevices()
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"devices": devices})
}

func (srv *Server) handlePatchDevice(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body struct {
		Name    *string `json:"name"`
		IsAdmin *bool   `json:"isAdmin"`
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	id := r.PathValue("id")
	if body.IsAdmin != nil && srv.svc.Store.Hosted() {
		srv.writeErr(w, apperr.BadRequest("invalid_patch", "account devices have a fixed role"))
		return
	}
	if (body.Name == nil) == (body.IsAdmin == nil) {
		srv.writeErr(w, apperr.BadRequest("invalid_patch", "specify either name or isAdmin"))
		return
	}
	var d *model.Device
	var err error
	if body.Name != nil {
		d, err = srv.svc.RenameDevice(id, *body.Name)
	} else {
		if a.DeviceID != nil && id == *a.DeviceID {
			srv.writeErr(w, apperr.Conflict("self_management", "manage your own role from another administrator device"))
			return
		}
		d, err = srv.svc.SetDeviceAdmin(id, *body.IsAdmin)
		if err == nil && !*body.IsAdmin {
			srv.sockets.revalidate(srv.svc.Store)
		}
	}
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, d)
}

func (srv *Server) handleLeave(w http.ResponseWriter, r *http.Request, a *authInfo) {
	srv.unpair(w, *a.DeviceID)
}

func (srv *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request, a *authInfo) {
	id := r.PathValue("id")
	if a.DeviceID != nil && id == *a.DeviceID {
		srv.writeErr(w, apperr.Conflict("self_management", "use device sign-out to remove this device"))
		return
	}
	srv.unpair(w, id)
}
func (srv *Server) unpair(w http.ResponseWriter, id string) {
	if err := srv.svc.RevokeDevice(id); err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.sockets.revoke("device", id)
	w.WriteHeader(204)
}

func (srv *Server) handleDeviceState(w http.ResponseWriter, r *http.Request, a *authInfo) {
	d, err := srv.svc.Store.GetDevice(*a.DeviceID)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	surfaces, err := srv.svc.DeviceSurfaces()
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"workspaceId": srv.workspaceID, "device": d, "surfaces": surfaces, "serverTime": model.FormatMs(model.NowMs())})
}

func (srv *Server) handleDevicePushTokens(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body struct {
		Kind  string `json:"kind"`
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if err := srv.svc.RegisterPushToken(*a.DeviceID, body.Kind, body.Token); err != nil {
		srv.writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (srv *Server) handleLiveActivityCreate(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body struct {
		SurfaceID  string `json:"surfaceId"`
		ActivityID string `json:"activityId"`
		PushToken  string `json:"pushToken"`
		Origin     string `json:"origin"`
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if body.SurfaceID == "" || body.ActivityID == "" || len(body.ActivityID) > 200 || len(body.PushToken) > 512 {
		srv.writeErr(w, apperr.BadRequest("invalid_request", "surfaceId is required"))
		return
	}
	if err := srv.svc.RegisterActivity(*a.DeviceID, body.SurfaceID, body.ActivityID, body.PushToken, body.Origin); err != nil {
		srv.writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (srv *Server) handleLiveActivityDelete(w http.ResponseWriter, r *http.Request, a *authInfo) {
	activityID := r.PathValue("activityId")
	if err := srv.svc.Store.EndLiveActivity(*a.DeviceID, activityID); err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.svc.RecordDeviceEvent("live_activity.ended", *a.DeviceID, map[string]any{"activityId": activityID})
	w.WriteHeader(204)
}
