package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
	"github.com/orbipin/orbipin/server/internal/view"
	"github.com/orbipin/orbipin/server/internal/webui"
	"github.com/orbipin/orbipin/skills"
)

const apiVersion = "1.0.0"

type Server struct {
	svc       *core.Service
	mux       *http.ServeMux
	webFS     fs.FS
	indexHTML []byte
	upgrader  websocket.Upgrader
}

type authInfo struct {
	TokenID  string
	Kind     string
	DeviceID *string
}

func New(svc *core.Service) (*Server, error) {
	webFS, err := webui.Dist()
	if err != nil {
		return nil, err
	}
	var index []byte
	if b, err := fs.ReadFile(webFS, "index.html"); err == nil {
		index = b
	}
	srv := &Server{
		svc:       svc,
		mux:       http.NewServeMux(),
		webFS:     webFS,
		indexHTML: index,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}
	srv.routes()
	return srv, nil
}

func (srv *Server) Handler() http.Handler { return srv.mux }

var agentOrAdmin = []string{"admin", "agent"}
var adminOnly = []string{"admin"}

func (srv *Server) routes() {
	m := srv.mux
	m.HandleFunc("GET /api/v1/health", srv.handleHealth)
	m.HandleFunc("GET /skill.md", srv.handleSkill)
	m.HandleFunc("GET /SKILL.md", srv.handleSkill)
	m.HandleFunc("GET /api/v1/skill", srv.handleSkillJSON)
	m.HandleFunc("POST /api/v1/pair", srv.handlePair)
	m.HandleFunc("POST /api/v1/hooks/{key}", srv.handleWebhook)
	m.HandleFunc("GET /api/v1/ws", srv.handleWS)

	m.HandleFunc("GET /api/v1/programs", srv.auth(agentOrAdmin, srv.handleListPrograms))
	m.HandleFunc("POST /api/v1/programs", srv.auth(agentOrAdmin, srv.handleCreateProgram))
	m.HandleFunc("GET /api/v1/programs/{id}", srv.auth(agentOrAdmin, srv.handleGetProgram))
	m.HandleFunc("PUT /api/v1/programs/{id}", srv.auth(agentOrAdmin, srv.handleUpdateProgram))
	m.HandleFunc("PATCH /api/v1/programs/{id}", srv.auth(agentOrAdmin, srv.handlePatchProgram))
	m.HandleFunc("DELETE /api/v1/programs/{id}", srv.auth(agentOrAdmin, srv.handleDeleteProgram))
	m.HandleFunc("POST /api/v1/programs/{id}/run", srv.auth(agentOrAdmin, srv.handleRunProgram))

	m.HandleFunc("GET /api/v1/surfaces", srv.auth(agentOrAdmin, srv.handleListSurfaces))
	m.HandleFunc("POST /api/v1/surfaces", srv.auth(agentOrAdmin, srv.handlePublishSurface))
	m.HandleFunc("GET /api/v1/surfaces/{id}", srv.auth(agentOrAdmin, srv.handleGetSurface))
	m.HandleFunc("PUT /api/v1/surfaces/{id}", srv.auth(agentOrAdmin, srv.handleUpdateSurface))
	m.HandleFunc("POST /api/v1/surfaces/{id}/end", srv.auth(agentOrAdmin, srv.handleEndSurface))

	m.HandleFunc("GET /api/v1/events", srv.auth(agentOrAdmin, srv.handleListEvents))

	m.HandleFunc("POST /api/v1/pairing-codes", srv.auth(agentOrAdmin, srv.handleCreatePairingCode))
	m.HandleFunc("GET /api/v1/devices", srv.auth(agentOrAdmin, srv.handleListDevices))
	m.HandleFunc("PATCH /api/v1/devices/{id}", srv.auth(agentOrAdmin, srv.handlePatchDevice))
	m.HandleFunc("DELETE /api/v1/devices/{id}", srv.auth(agentOrAdmin, srv.handleDeleteDevice))

	m.HandleFunc("GET /api/v1/device/state", srv.auth([]string{"device"}, srv.handleDeviceState))
	m.HandleFunc("POST /api/v1/device/push-tokens", srv.auth([]string{"device"}, srv.handleDevicePushTokens))
	m.HandleFunc("POST /api/v1/device/live-activities", srv.auth([]string{"device"}, srv.handleLiveActivityCreate))
	m.HandleFunc("DELETE /api/v1/device/live-activities/{activityId}", srv.auth([]string{"device"}, srv.handleLiveActivityDelete))
	m.HandleFunc("POST /api/v1/actions", srv.auth([]string{"device"}, srv.handleAction))

	m.HandleFunc("GET /api/v1/settings", srv.auth(adminOnly, srv.handleSettings))
	m.HandleFunc("GET /api/v1/tokens", srv.auth(adminOnly, srv.handleListTokens))
	m.HandleFunc("POST /api/v1/tokens", srv.auth(adminOnly, srv.handleCreateToken))
	m.HandleFunc("DELETE /api/v1/tokens/{id}", srv.auth(adminOnly, srv.handleRevokeToken))
	m.HandleFunc("GET /api/v1/secrets", srv.auth(adminOnly, srv.handleListSecrets))
	m.HandleFunc("PUT /api/v1/secrets/{name}", srv.auth(adminOnly, srv.handlePutSecret))
	m.HandleFunc("DELETE /api/v1/secrets/{name}", srv.auth(adminOnly, srv.handleDeleteSecret))

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		srv.writeErr(w, apperr.NotFound("not_found", "unknown API endpoint"))
	})
	m.HandleFunc("/", srv.serveSPA)
}

// JSON helpers ---------------------------------------------------------------

func (srv *Server) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func (srv *Server) writeErr(w http.ResponseWriter, err error) {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		srv.writeJSON(w, ae.Status, map[string]any{"error": map[string]string{"code": ae.Code, "message": ae.Message}})
		return
	}
	log.Printf("internal error: %v", err)
	srv.writeJSON(w, 500, map[string]any{"error": map[string]string{"code": "internal_error", "message": "internal error"}})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return apperr.BadRequest("invalid_json", "invalid JSON body: %v", err)
	}
	return nil
}

func decodeOptionalJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return apperr.BadRequest("invalid_json", "could not read body")
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return apperr.BadRequest("invalid_json", "invalid JSON body: %v", err)
	}
	return nil
}

func (srv *Server) baseURL(r *http.Request) string {
	if srv.svc.PublicURL != "" {
		return srv.svc.PublicURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if xf := r.Header.Get("X-Forwarded-Proto"); xf != "" {
		scheme = strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	host := r.Host
	if xh := r.Header.Get("X-Forwarded-Host"); xh != "" {
		host = strings.TrimSpace(strings.Split(xh, ",")[0])
	}
	return scheme + "://" + host
}

// Auth -----------------------------------------------------------------------

func (srv *Server) resolveToken(raw string) (*authInfo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	tok, err := srv.svc.Store.FindToken(store.HashToken(raw))
	if err != nil {
		return nil, err
	}
	if tok == nil || tok.RevokedAt != nil {
		return nil, nil
	}
	a := &authInfo{TokenID: tok.ID, Kind: tok.Kind, DeviceID: tok.DeviceID}
	if a.Kind == "device" {
		if a.DeviceID == nil {
			return nil, nil
		}
		d, err := srv.svc.Store.GetDevice(*a.DeviceID)
		if err != nil || d.RevokedAt != nil {
			return nil, nil
		}
		_ = srv.svc.Store.TouchDevice(*a.DeviceID)
	}
	return a, nil
}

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
		allowed := false
		for _, k := range allow {
			if a.Kind == k {
				allowed = true
				break
			}
		}
		if !allowed {
			srv.writeErr(w, apperr.New(403, "forbidden", "token kind is not allowed for this endpoint"))
			return
		}
		next(w, r, a)
	}
}

// Public endpoints -------------------------------------------------------------

func (srv *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	srv.writeJSON(w, 200, map[string]any{"ok": true, "time": model.FormatMs(model.NowMs())})
}

func (srv *Server) handleSkill(w http.ResponseWriter, r *http.Request) {
	base := srv.baseURL(r)
	md := skills.Render(base)
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(md))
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
	device, token, err := srv.svc.Pair(req)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"device": device, "token": token})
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
	if err := srv.svc.HandleWebhook(key, body, r.Header.Get("Content-Type")); err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 202, map[string]any{"accepted": true})
}

func (srv *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	raw := bearerFromHeader(r)
	if raw == "" {
		raw = r.URL.Query().Get("token")
	}
	a, err := srv.resolveToken(raw)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	if a == nil {
		srv.writeErr(w, apperr.New(401, "unauthorized", "missing or invalid token"))
		return
	}
	conn, err := srv.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(4096)
	if a.Kind == "device" && a.DeviceID != nil {
		srv.svc.DeviceConnected(*a.DeviceID)
		defer srv.svc.DeviceDisconnected(*a.DeviceID)
	}
	ch, unsub := srv.svc.Bus.Subscribe()
	defer unsub()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	_ = conn.WriteJSON(map[string]any{"type": "hello", "serverTime": model.FormatMs(model.NowMs())})
	for {
		select {
		case <-done:
			return
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		}
	}
}

// Programs ---------------------------------------------------------------------

func (srv *Server) decorateSummary(p *model.ProgramSummary, base string) {
	for i := range p.Triggers {
		if p.Triggers[i].Kind == "webhook" && p.Triggers[i].WebhookKey != "" {
			p.Triggers[i].WebhookURL = base + "/api/v1/hooks/" + p.Triggers[i].WebhookKey
		}
	}
}

func (srv *Server) decorateDetail(p *model.ProgramDetail, base string) {
	srv.decorateSummary(&p.ProgramSummary, base)
}

func (srv *Server) handleListPrograms(w http.ResponseWriter, r *http.Request, a *authInfo) {
	programs, err := srv.svc.Store.ListPrograms()
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	base := srv.baseURL(r)
	for i := range programs {
		srv.decorateSummary(&programs[i], base)
	}
	srv.writeJSON(w, 200, map[string]any{"programs": programs})
}

func (srv *Server) handleCreateProgram(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var in model.ProgramInput
	if err := decodeJSON(r, &in); err != nil {
		srv.writeErr(w, err)
		return
	}
	detail, err := srv.svc.CreateProgram(in)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.decorateDetail(detail, srv.baseURL(r))
	srv.writeJSON(w, 201, detail)
}

func (srv *Server) handleGetProgram(w http.ResponseWriter, r *http.Request, a *authInfo) {
	detail, err := srv.svc.Store.GetProgramDetail(r.PathValue("id"))
	if errors.Is(err, store.ErrProgramNotFound) {
		srv.writeErr(w, apperr.NotFound("program_not_found", "program not found"))
		return
	}
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.decorateDetail(detail, srv.baseURL(r))
	srv.writeJSON(w, 200, detail)
}

func (srv *Server) handleUpdateProgram(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var in model.ProgramInput
	if err := decodeJSON(r, &in); err != nil {
		srv.writeErr(w, err)
		return
	}
	detail, err := srv.svc.UpdateProgram(r.PathValue("id"), in)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.decorateDetail(detail, srv.baseURL(r))
	srv.writeJSON(w, 200, detail)
}

func (srv *Server) handlePatchProgram(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var in model.ProgramInput
	if err := decodeJSON(r, &in); err != nil {
		srv.writeErr(w, err)
		return
	}
	if in.Name == nil && in.Enabled == nil {
		srv.writeErr(w, apperr.BadRequest("invalid_patch", "only name and enabled can be patched"))
		return
	}
	patch := model.ProgramInput{Name: in.Name, Enabled: in.Enabled}
	detail, err := srv.svc.UpdateProgram(r.PathValue("id"), patch)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.decorateDetail(detail, srv.baseURL(r))
	srv.writeJSON(w, 200, detail)
}

func (srv *Server) handleDeleteProgram(w http.ResponseWriter, r *http.Request, a *authInfo) {
	if err := srv.svc.DeleteProgram(r.PathValue("id")); err != nil {
		srv.writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (srv *Server) handleRunProgram(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body struct {
		Payload map[string]any `json:"payload"`
	}
	if err := decodeOptionalJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	jobID, err := srv.svc.ManualRun(r.PathValue("id"), body.Payload)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 202, map[string]any{"jobId": jobID})
}

// Surfaces ---------------------------------------------------------------------

func (srv *Server) handleListSurfaces(w http.ResponseWriter, r *http.Request, a *authInfo) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	surfaces, err := srv.svc.Store.ListSurfaces(r.URL.Query().Get("status"), limit)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"surfaces": surfaces})
}

func (srv *Server) handlePublishSurface(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var in model.SurfaceInput
	if err := decodeJSON(r, &in); err != nil {
		srv.writeErr(w, err)
		return
	}
	sf, err := srv.svc.PublishSurface(nil, in)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 201, sf)
}

func (srv *Server) handleGetSurface(w http.ResponseWriter, r *http.Request, a *authInfo) {
	sf, err := srv.svc.Store.GetSurface(r.PathValue("id"))
	if errors.Is(err, store.ErrSurfaceNotFound) {
		srv.writeErr(w, apperr.NotFound("surface_not_found", "surface not found"))
		return
	}
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, sf)
}

func (srv *Server) handleUpdateSurface(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var in model.SurfaceInput
	if err := decodeJSON(r, &in); err != nil {
		srv.writeErr(w, err)
		return
	}
	sf, err := srv.svc.UpdateSurface(r.PathValue("id"), in)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, sf)
}

func (srv *Server) handleEndSurface(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body struct {
		View json.RawMessage `json:"view"`
	}
	if err := decodeOptionalJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	sf, err := srv.svc.EndSurface(r.PathValue("id"), body.View)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, sf)
}

// Events -----------------------------------------------------------------------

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

// Devices ----------------------------------------------------------------------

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
		Name *string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if body.Name == nil || strings.TrimSpace(*body.Name) == "" || len([]rune(*body.Name)) > 64 {
		srv.writeErr(w, apperr.BadRequest("invalid_name", "name must be 1..64 characters"))
		return
	}
	id := r.PathValue("id")
	if err := srv.svc.Store.RenameDevice(id, strings.TrimSpace(*body.Name)); errors.Is(err, store.ErrDeviceNotFound) {
		srv.writeErr(w, apperr.NotFound("device_not_found", "device not found"))
		return
	} else if err != nil {
		srv.writeErr(w, err)
		return
	}
	d, err := srv.svc.Store.GetDevice(id)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.svc.Bus.Publish(map[string]any{"type": "device.updated", "device": d})
	srv.writeJSON(w, 200, d)
}

func (srv *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request, a *authInfo) {
	id := r.PathValue("id")
	if err := srv.svc.Store.RevokeDevice(id); errors.Is(err, store.ErrDeviceNotFound) {
		srv.writeErr(w, apperr.NotFound("device_not_found", "device not found"))
		return
	} else if err != nil {
		srv.writeErr(w, err)
		return
	}
	if d, err := srv.svc.Store.GetDevice(id); err == nil {
		srv.svc.Bus.Publish(map[string]any{"type": "device.updated", "device": d})
	}
	w.WriteHeader(204)
}

func (srv *Server) handleDeviceState(w http.ResponseWriter, r *http.Request, a *authInfo) {
	d, err := srv.svc.Store.GetDevice(*a.DeviceID)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	surfaces, err := srv.svc.Store.ActiveSurfaces(model.NowMs())
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"device": d, "surfaces": surfaces, "serverTime": model.FormatMs(model.NowMs())})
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
	if body.Kind != "app" && body.Kind != "widget" && body.Kind != "live_activity_start" {
		srv.writeErr(w, apperr.BadRequest("invalid_kind", "kind must be app, widget or live_activity_start"))
		return
	}
	if len(body.Token) == 0 || len(body.Token) > 512 {
		srv.writeErr(w, apperr.BadRequest("invalid_token", "token is required"))
		return
	}
	if err := srv.svc.Store.UpdateDevicePushToken(*a.DeviceID, body.Kind, body.Token); err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.svc.RecordDeviceEvent("device.token_updated", *a.DeviceID, map[string]any{"kind": body.Kind})
	if d, err := srv.svc.Store.GetDevice(*a.DeviceID); err == nil {
		srv.svc.Bus.Publish(map[string]any{"type": "device.updated", "device": d})
	}
	w.WriteHeader(204)
}

func (srv *Server) handleLiveActivityCreate(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body struct {
		SurfaceID  string `json:"surfaceId"`
		ActivityID string `json:"activityId"`
		PushToken  string `json:"pushToken"`
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if body.SurfaceID == "" || len(body.ActivityID) > 200 || len(body.PushToken) > 512 {
		srv.writeErr(w, apperr.BadRequest("invalid_request", "surfaceId is required"))
		return
	}
	sf, err := srv.svc.Store.GetSurface(body.SurfaceID)
	if errors.Is(err, store.ErrSurfaceNotFound) {
		srv.writeErr(w, apperr.NotFound("surface_not_found", "surface not found"))
		return
	}
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	if sf.Status != "active" {
		srv.writeErr(w, apperr.Conflict("surface_not_active", "surface is not active"))
		return
	}
	if err := srv.svc.Store.UpsertLiveActivity(*a.DeviceID, body.SurfaceID, body.ActivityID, body.PushToken); err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.svc.RecordDeviceEvent("live_activity.started", *a.DeviceID, map[string]any{"surfaceId": body.SurfaceID})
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

func (srv *Server) handleAction(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var req core.ActionRequest
	if err := decodeJSON(r, &req); err != nil {
		srv.writeErr(w, err)
		return
	}
	evt, jobIDs, triggered, err := srv.svc.SubmitAction(*a.DeviceID, req)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	resp := map[string]any{"eventId": evt.ID, "triggered": triggered}
	if len(jobIDs) > 0 {
		resp["jobId"] = jobIDs[0]
	}
	srv.writeJSON(w, 202, resp)
}

// Settings, tokens, secrets ------------------------------------------------------

func (srv *Server) handleSettings(w http.ResponseWriter, r *http.Request, a *authInfo) {
	svc := srv.svc
	srv.writeJSON(w, 200, map[string]any{
		"version":    apiVersion,
		"serverTime": model.FormatMs(model.NowMs()),
		"publicUrl":  srv.baseURL(r),
		"apns": map[string]any{
			"configured":  svc.APNs.Configured(),
			"environment": svc.APNs.Environment(),
			"topic":       svc.APNs.Topic(),
		},
		"limits": map[string]any{
			"programTimeoutMs":     svc.Runtime.TimeoutMs,
			"memoryLimitBytes":     svc.Runtime.MemoryLimit,
			"liveActivityMaxBytes": view.MaxLiveActivityBytes,
			"maxViewBytes":         view.MaxViewBytes,
		},
	})
}

func (srv *Server) handleListTokens(w http.ResponseWriter, r *http.Request, a *authInfo) {
	tokens, err := srv.svc.Store.ListTokens()
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"tokens": tokens})
}

func (srv *Server) handleCreateToken(w http.ResponseWriter, r *http.Request, a *authInfo) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 64 {
		srv.writeErr(w, apperr.BadRequest("invalid_name", "name must be 1..64 characters"))
		return
	}
	raw, meta, err := srv.svc.Store.CreateToken(name, "agent", nil)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 201, map[string]any{
		"id": meta.ID, "name": meta.Name, "kind": meta.Kind, "token": raw, "createdAt": meta.CreatedAt,
	})
}

func (srv *Server) handleRevokeToken(w http.ResponseWriter, r *http.Request, a *authInfo) {
	if err := srv.svc.Store.RevokeToken(r.PathValue("id")); errors.Is(err, sql.ErrNoRows) {
		srv.writeErr(w, apperr.NotFound("token_not_found", "token not found"))
		return
	} else if err != nil {
		srv.writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

var secretNameRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

func (srv *Server) handleListSecrets(w http.ResponseWriter, r *http.Request, a *authInfo) {
	secrets, err := srv.svc.Store.ListSecrets()
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	srv.writeJSON(w, 200, map[string]any{"secrets": secrets})
}

func (srv *Server) handlePutSecret(w http.ResponseWriter, r *http.Request, a *authInfo) {
	name := r.PathValue("name")
	if !secretNameRe.MatchString(name) {
		srv.writeErr(w, apperr.BadRequest("invalid_name", "secret name must match [A-Za-z0-9_]{1,64}"))
		return
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := decodeJSON(r, &body); err != nil {
		srv.writeErr(w, err)
		return
	}
	if len(body.Value) > 8192 {
		srv.writeErr(w, apperr.BadRequest("invalid_value", "secret value is too long"))
		return
	}
	if err := srv.svc.Store.SetSecret(name, body.Value); err != nil {
		srv.writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (srv *Server) handleDeleteSecret(w http.ResponseWriter, r *http.Request, a *authInfo) {
	if err := srv.svc.Store.DeleteSecret(r.PathValue("name")); err != nil {
		srv.writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

// SPA fallback -----------------------------------------------------------------

func (srv *Server) serveSPA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		srv.writeErr(w, apperr.NotFound("not_found", "not found"))
		return
	}
	clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if clean != "" && clean != "." {
		if f, err := srv.webFS.Open(clean); err == nil {
			st, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !st.IsDir() {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/" + clean
				http.FileServer(http.FS(srv.webFS)).ServeHTTP(w, r2)
				return
			}
		}
	}
	if len(srv.indexHTML) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(srv.indexHTML)
}
