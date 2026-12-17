package core

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/cron"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
	"github.com/orbipin/orbipin/server/internal/view"
)

const (
	MaxSourceBytes = 64 * 1024
	MaxPlanNameLen = 64
)

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)
var secretPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
var hostPattern = regexp.MustCompile(`^\.?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

type Service struct {
	Store      *store.Store
	Bus        *bus.Bus
	APNs       *apns.Client
	Runtime    *runtime.Engine
	PublicURL  string
	Clock      func() int64
	HTTPClient *http.Client

	onlineMu sync.RWMutex
	online   map[string]bool
}

func New(st *store.Store, b *bus.Bus, apnsClient *apns.Client, rt *runtime.Engine, publicURL string) *Service {
	return &Service{
		Store:     st,
		Bus:       b,
		APNs:      apnsClient,
		Runtime:   rt,
		PublicURL: strings.TrimRight(publicURL, "/"),
		online:    map[string]bool{},
	}
}

func (s *Service) now() int64 {
	if s.Clock != nil {
		return s.Clock()
	}
	return model.NowMs()
}

// Events and broadcasts -------------------------------------------------------

func (s *Service) recordEvent(e model.Event) model.Event {
	if e.ID == "" {
		e.ID = store.NewID("evt")
	}
	if err := s.Store.InsertEvent(&e); err != nil {
		log.Printf("record event: %v", err)
	}
	s.Bus.Publish(map[string]any{"type": "event", "event": e})
	return e
}

func (s *Service) broadcastSurface(sf *model.Surface, ended bool) {
	typ := "surface.updated"
	if ended {
		typ = "surface.ended"
	}
	s.Bus.Publish(map[string]any{"type": typ, "surface": sf})
}

func (s *Service) broadcastProgram(p *model.ProgramDetail) {
	s.Bus.Publish(map[string]any{"type": "program.updated", "program": p})
}

func (s *Service) broadcastDevice(d *model.Device) {
	s.Bus.Publish(map[string]any{"type": "device.updated", "device": d})
}

// RecordDeviceEvent records an event attributed to a device.
func (s *Service) RecordDeviceEvent(eventType, deviceID string, data map[string]any) {
	id := deviceID
	s.recordEvent(model.Event{
		Type: eventType, Level: "info", DeviceID: &id, Message: eventType, Data: mustJSON(data),
	})
}

// Devices presence -------------------------------------------------------------

func (s *Service) DeviceConnected(deviceID string) {
	s.onlineMu.Lock()
	s.online[deviceID] = true
	s.onlineMu.Unlock()
	if d, err := s.Store.GetDevice(deviceID); err == nil {
		s.broadcastDevice(d)
	}
}

func (s *Service) DeviceDisconnected(deviceID string) {
	s.onlineMu.Lock()
	delete(s.online, deviceID)
	s.onlineMu.Unlock()
	if d, err := s.Store.GetDevice(deviceID); err == nil {
		s.broadcastDevice(d)
	}
}

func (s *Service) IsDeviceOnline(deviceID string) bool {
	s.onlineMu.RLock()
	defer s.onlineMu.RUnlock()
	return s.online[deviceID]
}

func (s *Service) ListDevices() ([]model.Device, error) {
	devices, err := s.Store.ListDevices()
	if err != nil {
		return nil, err
	}
	for i := range devices {
		if s.IsDeviceOnline(devices[i].ID) {
			devices[i].Online = true
		}
	}
	return devices, nil
}

// Programs ---------------------------------------------------------------------

func validatePermissions(p model.Permissions) (model.Permissions, error) {
	p = p.Normalize()
	for _, h := range p.HTTP {
		if h == "*" || !hostPattern.MatchString(h) {
			return p, apperr.BadRequest("invalid_permissions", "invalid http host %q (use host or .suffix, wildcards and schemes are not allowed)", h)
		}
	}
	for _, sec := range p.Secrets {
		if !secretPattern.MatchString(sec) {
			return p, apperr.BadRequest("invalid_permissions", "invalid secret name %q", sec)
		}
	}
	return p, nil
}

func (s *Service) normalizeTriggers(inputs []model.TriggerInput) ([]store.TriggerSpec, error) {
	now := s.now()
	specs := make([]store.TriggerSpec, 0, len(inputs))
	for i, in := range inputs {
		if in.Config == nil {
			in.Config = map[string]any{}
		}
		switch in.Kind {
		case "interval":
			secs, ok := numericValue(in.Config["everySeconds"])
			if !ok || secs < 1 || secs > 30*24*3600 {
				return nil, apperr.BadRequest("invalid_trigger", "triggers[%d]: interval.everySeconds must be between 1 and 2592000", i)
			}
			n := int64(secs)
			next := now + n*1000
			specs = append(specs, store.TriggerSpec{Kind: "interval", Config: map[string]any{"everySeconds": n}, Enabled: true, NextRunAtMs: &next})
		case "cron":
			expr, _ := in.Config["expr"].(string)
			expr = strings.TrimSpace(expr)
			sch, err := cron.Parse(expr)
			if err != nil {
				return nil, apperr.BadRequest("invalid_trigger", "triggers[%d]: invalid cron expression: %v", i, err)
			}
			nextT := sch.Next(time.UnixMilli(now))
			if nextT.IsZero() {
				return nil, apperr.BadRequest("invalid_trigger", "triggers[%d]: cron expression never fires", i)
			}
			next := nextT.UnixMilli()
			specs = append(specs, store.TriggerSpec{Kind: "cron", Config: map[string]any{"expr": expr}, Enabled: true, NextRunAtMs: &next})
		case "webhook":
			specs = append(specs, store.TriggerSpec{Kind: "webhook", Config: map[string]any{}, Enabled: true, WebhookKey: randomKey(18)})
		case "action":
			actionID, _ := in.Config["actionId"].(string)
			actionID = strings.TrimSpace(actionID)
			if actionID == "" || len(actionID) > 80 {
				return nil, apperr.BadRequest("invalid_trigger", "triggers[%d]: action.actionId is required", i)
			}
			specs = append(specs, store.TriggerSpec{Kind: "action", Config: map[string]any{"actionId": actionID}, Enabled: true})
		default:
			return nil, apperr.BadRequest("invalid_trigger", "triggers[%d]: unsupported kind %q", i, in.Kind)
		}
	}
	return specs, nil
}

func numericValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func randomKey(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func (s *Service) CreateProgram(in model.ProgramInput) (*model.ProgramDetail, error) {
	if in.Name == nil || !namePattern.MatchString(*in.Name) {
		return nil, apperr.BadRequest("invalid_name", "name must match [a-z0-9][a-z0-9-]{1,63}")
	}
	if in.Source == nil || strings.TrimSpace(*in.Source) == "" {
		return nil, apperr.BadRequest("invalid_source", "source is required")
	}
	if len(*in.Source) > MaxSourceBytes {
		return nil, apperr.BadRequest("invalid_source", "source exceeds %d bytes", MaxSourceBytes)
	}
	perms := model.DefaultPermissions()
	if in.Permissions != nil {
		perms = *in.Permissions
	}
	perms, err := validatePermissions(perms)
	if err != nil {
		return nil, err
	}
	var triggers []store.TriggerSpec
	if in.Triggers != nil {
		triggers, err = s.normalizeTriggers(*in.Triggers)
		if err != nil {
			return nil, err
		}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	detail, err := s.Store.CreateProgram(store.CreateProgramData{
		Name: *in.Name, Source: *in.Source, Permissions: perms, Triggers: triggers, Enabled: enabled,
	})
	if errors.Is(err, store.ErrNameTaken) {
		return nil, apperr.Conflict("name_taken", "program %q already exists", *in.Name)
	}
	if err != nil {
		return nil, err
	}
	s.broadcastProgram(detail)
	return detail, nil
}

func (s *Service) UpdateProgram(id string, in model.ProgramInput) (*model.ProgramDetail, error) {
	data := store.UpdateProgramData{Enabled: in.Enabled, Source: in.Source, Name: in.Name}
	if in.Name != nil && !namePattern.MatchString(*in.Name) {
		return nil, apperr.BadRequest("invalid_name", "name must match [a-z0-9][a-z0-9-]{1,63}")
	}
	if in.Source != nil {
		if strings.TrimSpace(*in.Source) == "" {
			return nil, apperr.BadRequest("invalid_source", "source cannot be empty")
		}
		if len(*in.Source) > MaxSourceBytes {
			return nil, apperr.BadRequest("invalid_source", "source exceeds %d bytes", MaxSourceBytes)
		}
	}
	if in.Permissions != nil {
		perms, err := validatePermissions(*in.Permissions)
		if err != nil {
			return nil, err
		}
		data.Permissions = &perms
	}
	if in.Triggers != nil {
		triggers, err := s.normalizeTriggers(*in.Triggers)
		if err != nil {
			return nil, err
		}
		data.Triggers = &triggers
	}
	detail, err := s.Store.UpdateProgram(id, data)
	if errors.Is(err, store.ErrProgramNotFound) {
		return nil, apperr.NotFound("program_not_found", "program not found")
	}
	if errors.Is(err, store.ErrNameTaken) {
		return nil, apperr.Conflict("name_taken", "program name already exists")
	}
	if err != nil {
		return nil, err
	}
	s.broadcastProgram(detail)
	return detail, nil
}

func (s *Service) DeleteProgram(id string) error {
	ended, err := s.Store.DeleteProgram(id)
	if errors.Is(err, store.ErrProgramNotFound) {
		return apperr.NotFound("program_not_found", "program not found")
	}
	if err != nil {
		return err
	}
	for i := range ended {
		sf := ended[i]
		pid := id
		s.recordEvent(model.Event{
			Type: "surface.ended", Level: "info", ProgramID: &pid, SurfaceID: &sf.ID,
			Message: sf.Title, Data: mustJSON(map[string]any{"version": sf.Version, "reason": "program_deleted"}),
		})
		s.broadcastSurface(&sf, true)
		s.NotifySurfaceEnded(&sf)
	}
	s.Bus.Publish(map[string]any{"type": "program.deleted", "programId": id})
	return nil
}

// Surfaces ---------------------------------------------------------------------

func normalizePresentations(in []string) ([]string, error) {
	if len(in) == 0 {
		return []string{"widget"}, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, p := range in {
		if p != "widget" && p != "live_activity" {
			return nil, apperr.BadRequest("invalid_presentations", "unsupported presentation %q", p)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Service) validateSurfaceView(surfaceID, title string, presentations []string, raw json.RawMessage, version int, updatedAt string) error {
	if err := view.Validate(raw); err != nil {
		return apperr.BadRequest("invalid_view", "%v", err)
	}
	if containsString(presentations, "live_activity") {
		if err := view.CheckLiveActivitySize(surfaceID, title, raw, version, updatedAt); err != nil {
			var se *view.SizeError
			if errors.As(err, &se) {
				return apperr.BadRequest("view_too_large_for_live_activity", "live activity data is %d bytes, exceeds %d byte limit", se.Bytes, se.Limit)
			}
			return apperr.BadRequest("invalid_view", "%v", err)
		}
	}
	return nil
}

func parseExpiresAt(v *string) (*int64, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, nil
	}
	ms, err := model.ParseTime(*v)
	if err != nil {
		return nil, apperr.BadRequest("invalid_expires_at", "expiresAt must be an RFC 3339 timestamp")
	}
	if ms <= model.NowMs() {
		return nil, apperr.BadRequest("invalid_expires_at", "expiresAt must be in the future")
	}
	return &ms, nil
}

func (s *Service) PublishSurface(programID *string, in model.SurfaceInput) (*model.Surface, error) {
	if in.Title == nil || strings.TrimSpace(*in.Title) == "" || len([]rune(*in.Title)) > 120 {
		return nil, apperr.BadRequest("invalid_title", "title is required and must be at most 120 characters")
	}
	pres, err := normalizePresentations(in.Presentations)
	if err != nil {
		return nil, err
	}
	expires, err := parseExpiresAt(in.ExpiresAt)
	if err != nil {
		return nil, err
	}
	if len(in.View) == 0 {
		return nil, apperr.BadRequest("invalid_view", "view is required")
	}
	placeholderID := "srf_" + strings.Repeat("0", 20)
	now := s.now()
	if err := s.validateSurfaceView(placeholderID, *in.Title, pres, in.View, 1, model.FormatMs(now)); err != nil {
		return nil, err
	}
	var key *string
	if in.Key != nil && strings.TrimSpace(*in.Key) != "" {
		k := strings.TrimSpace(*in.Key)
		if len(k) > 80 {
			return nil, apperr.BadRequest("invalid_key", "key must be at most 80 characters")
		}
		key = &k
	}
	sf, created, err := s.Store.PublishSurface(store.PublishSurfaceData{
		ProgramID: programID, Key: key, Title: *in.Title, Presentations: pres, View: in.View, ExpiresAtMs: expires,
	})
	if err != nil {
		return nil, err
	}
	evtType := "surface.updated"
	if created {
		evtType = "surface.published"
	}
	s.recordEvent(model.Event{
		Type: evtType, Level: "info", ProgramID: sf.ProgramID, SurfaceID: &sf.ID,
		Message: sf.Title,
		Data:    mustJSON(map[string]any{"version": sf.Version, "presentations": sf.Presentations}),
	})
	s.broadcastSurface(sf, false)
	s.NotifySurfaceUpdated(sf)
	return sf, nil
}

func (s *Service) UpdateSurface(id string, in model.SurfaceInput) (*model.Surface, error) {
	cur, err := s.Store.GetSurface(id)
	if errors.Is(err, store.ErrSurfaceNotFound) {
		return nil, apperr.NotFound("surface_not_found", "surface not found")
	}
	if err != nil {
		return nil, err
	}
	if cur.Status == "ended" {
		return nil, apperr.Conflict("surface_ended", "surface has ended")
	}
	title := cur.Title
	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" || len([]rune(*in.Title)) > 120 {
			return nil, apperr.BadRequest("invalid_title", "title must be 1..120 characters")
		}
		title = *in.Title
	}
	pres := cur.Presentations
	if len(in.Presentations) > 0 {
		var err error
		pres, err = normalizePresentations(in.Presentations)
		if err != nil {
			return nil, err
		}
	}
	viewRaw := cur.View
	if len(in.View) > 0 {
		viewRaw = in.View
	}
	if err := s.validateSurfaceView(cur.ID, title, pres, viewRaw, cur.Version+1, model.FormatMs(s.now())); err != nil {
		return nil, err
	}
	data := store.UpdateSurfaceData{Title: in.Title, Presentations: in.Presentations, View: in.View}
	if in.ExpiresAt != nil {
		expires, err := parseExpiresAt(in.ExpiresAt)
		if err != nil {
			return nil, err
		}
		data.ExpiresAtSet = true
		data.ExpiresAtMs = expires
	}
	sf, err := s.Store.UpdateSurface(id, data)
	if errors.Is(err, store.ErrSurfaceEnded) {
		return nil, apperr.Conflict("surface_ended", "surface has ended")
	}
	if errors.Is(err, store.ErrSurfaceNotFound) {
		return nil, apperr.NotFound("surface_not_found", "surface not found")
	}
	if err != nil {
		return nil, err
	}
	s.recordEvent(model.Event{
		Type: "surface.updated", Level: "info", ProgramID: sf.ProgramID, SurfaceID: &sf.ID,
		Message: sf.Title, Data: mustJSON(map[string]any{"version": sf.Version}),
	})
	s.broadcastSurface(sf, false)
	s.NotifySurfaceUpdated(sf)
	return sf, nil
}

func (s *Service) EndSurface(id string, finalView json.RawMessage) (*model.Surface, error) {
	if len(finalView) > 0 {
		if err := view.Validate(finalView); err != nil {
			return nil, apperr.BadRequest("invalid_view", "%v", err)
		}
	}
	sf, ended, err := s.Store.EndSurface(id, finalView)
	if errors.Is(err, store.ErrSurfaceNotFound) {
		return nil, apperr.NotFound("surface_not_found", "surface not found")
	}
	if err != nil {
		return nil, err
	}
	if !ended {
		return sf, nil
	}
	s.recordEvent(model.Event{
		Type: "surface.ended", Level: "info", ProgramID: sf.ProgramID, SurfaceID: &sf.ID,
		Message: sf.Title, Data: mustJSON(map[string]any{"version": sf.Version}),
	})
	s.broadcastSurface(sf, true)
	s.NotifySurfaceEnded(sf)
	return sf, nil
}

// Actions ----------------------------------------------------------------------

type ActionRequest struct {
	SurfaceID string            `json:"surfaceId"`
	ActionID  string            `json:"actionId"`
	Params    map[string]string `json:"params"`
	RequestID string            `json:"requestId"`
}

func (s *Service) SubmitAction(deviceID string, req ActionRequest) (model.Event, []string, bool, error) {
	req.SurfaceID = strings.TrimSpace(req.SurfaceID)
	req.ActionID = strings.TrimSpace(req.ActionID)
	if req.SurfaceID == "" || req.ActionID == "" {
		return model.Event{}, nil, false, apperr.BadRequest("invalid_action", "surfaceId and actionId are required")
	}
	if len(req.ActionID) > 80 || len(req.Params) > 16 {
		return model.Event{}, nil, false, apperr.BadRequest("invalid_action", "actionId or params exceeds limits")
	}
	for k, v := range req.Params {
		if len(k) > 64 || len(v) > 256 {
			return model.Event{}, nil, false, apperr.BadRequest("invalid_action", "params exceed limits")
		}
	}
	sf, err := s.Store.GetSurface(req.SurfaceID)
	if errors.Is(err, store.ErrSurfaceNotFound) {
		return model.Event{}, nil, false, apperr.NotFound("surface_not_found", "surface not found")
	}
	if err != nil {
		return model.Event{}, nil, false, err
	}
	if sf.Status != "active" {
		return model.Event{}, nil, false, apperr.Conflict("surface_not_active", "surface is not active")
	}
	if sf.ExpiresAt != "" {
		if ms, err := model.ParseTime(sf.ExpiresAt); err == nil && ms <= s.now() {
			return model.Event{}, nil, false, apperr.Conflict("surface_not_active", "surface has expired")
		}
	}
	requestID := strings.TrimSpace(req.RequestID)
	if requestID == "" {
		requestID = store.NewID("req")
	}
	if len(requestID) > 120 {
		requestID = requestID[:120]
	}
	evt := s.recordEvent(model.Event{
		Type: "action.received", Level: "info", ProgramID: sf.ProgramID, SurfaceID: &sf.ID, DeviceID: &deviceID,
		Message: req.ActionID,
		Data: mustJSON(map[string]any{
			"actionId": req.ActionID, "params": req.Params, "requestId": requestID,
		}),
	})
	var jobIDs []string
	if sf.ProgramID != nil {
		triggers, err := s.Store.ActionTriggers(sf.ProgramID, req.ActionID)
		if err != nil {
			return evt, nil, false, err
		}
		for _, t := range triggers {
			payload := mustJSON(map[string]any{
				"surfaceId": sf.ID, "actionId": req.ActionID, "params": req.Params,
				"deviceId": deviceID, "requestId": requestID,
			})
			triggerID := t.ID
			jobID, _, err := s.Store.EnqueueJob(store.EnqueueJobData{
				ProgramID:      *sf.ProgramID,
				TriggerID:      &triggerID,
				Kind:           "action",
				Payload:        payload,
				IdempotencyKey: fmt.Sprintf("action:%s:%s", t.ID, requestID),
				RunAtMs:        s.now(),
			})
			if err != nil {
				return evt, jobIDs, len(jobIDs) > 0, err
			}
			jobIDs = append(jobIDs, jobID)
		}
	}
	return evt, jobIDs, len(jobIDs) > 0, nil
}

func (s *Service) HandleWebhook(key string, body json.RawMessage, contentType string) error {
	if len(body) == 0 {
		body = json.RawMessage(`{}`)
	}
	if len(body) > 64*1024 {
		return apperr.BadRequest("payload_too_large", "webhook body exceeds 64 KB")
	}
	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return apperr.BadRequest("invalid_json", "webhook body must be valid JSON")
	}
	t, err := s.Store.FindWebhookTrigger(key)
	if err != nil {
		return err
	}
	if t == nil {
		return apperr.NotFound("webhook_not_found", "webhook not found")
	}
	payload := mustJSON(map[string]any{"body": parsed, "contentType": contentType})
	triggerID := t.ID
	_, _, err = s.Store.EnqueueJob(store.EnqueueJobData{
		ProgramID:      t.ProgramID,
		TriggerID:      &triggerID,
		Kind:           "webhook",
		Payload:        payload,
		IdempotencyKey: fmt.Sprintf("webhook:%s:%s", t.ID, store.NewID("wh")),
		RunAtMs:        s.now(),
	})
	return err
}

func (s *Service) ManualRun(programID string, payload map[string]any) (string, error) {
	_, _, _, _, enabled, err := s.Store.GetLatestVersion(programID)
	if errors.Is(err, store.ErrProgramNotFound) {
		return "", apperr.NotFound("program_not_found", "program not found")
	}
	if err != nil {
		return "", err
	}
	if !enabled {
		return "", apperr.Conflict("program_disabled", "program is disabled")
	}
	if payload == nil {
		payload = map[string]any{}
	}
	jobID, _, err := s.Store.EnqueueJob(store.EnqueueJobData{
		ProgramID:      programID,
		Kind:           "manual",
		Payload:        mustJSON(payload),
		IdempotencyKey: fmt.Sprintf("manual:%s:%s", programID, store.NewID("req")),
		RunAtMs:        s.now(),
	})
	return jobID, err
}

// Pairing ----------------------------------------------------------------------

type PairRequest struct {
	Code         string                   `json:"code"`
	Name         string                   `json:"name"`
	Platform     string                   `json:"platform"`
	Model        string                   `json:"model"`
	OSVersion    string                   `json:"osVersion"`
	Capabilities model.DeviceCapabilities `json:"capabilities"`
}

func (s *Service) Pair(req PairRequest) (*model.Device, string, error) {
	req.Code = strings.TrimSpace(req.Code)
	if req.Code == "" {
		return nil, "", apperr.BadRequest("invalid_code", "pairing code is required")
	}
	if len([]rune(req.Name)) > 64 {
		return nil, "", apperr.BadRequest("invalid_name", "device name is too long")
	}
	switch req.Platform {
	case "ios", "ipados", "macos":
	default:
		return nil, "", apperr.BadRequest("invalid_platform", "platform must be ios, ipados or macos")
	}
	device, token, err := s.Store.PairDevice(req.Code, req.Name, req.Platform, req.Model, req.OSVersion, req.Capabilities)
	if errors.Is(err, store.ErrPairingCodeInvalid) {
		return nil, "", apperr.BadRequest("invalid_code", "pairing code is invalid or expired")
	}
	if err != nil {
		return nil, "", err
	}
	id := device.ID
	s.recordEvent(model.Event{
		Type: "device.paired", Level: "info", DeviceID: &id, Message: device.Name,
		Data: mustJSON(map[string]any{"platform": device.Platform}),
	})
	s.broadcastDevice(&device)
	return &device, token, nil
}

// APNs / delivery helpers are in delivery.go.

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

var _ = context.Background
