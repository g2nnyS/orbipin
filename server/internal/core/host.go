package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

const (
	maxFetchResponseBytes = 1 << 20
	fetchTimeout          = 12 * time.Second
)

type programHost struct {
	svc       *Service
	programID string
	perms     model.Permissions
}

func (s *Service) newProgramHost(programID string, perms model.Permissions) *programHost {
	return &programHost{svc: s, programID: programID, perms: perms}
}

func (h *programHost) Fetch(ctx context.Context, rawURL string, opts map[string]any) (map[string]any, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("fetch: invalid url")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("fetch: only http and https are allowed")
	}
	if !hostAllowed(h.perms.HTTP, u.Hostname()) {
		return nil, fmt.Errorf("fetch: host %q is not allowed by program permissions", u.Hostname())
	}
	method := http.MethodGet
	if m, ok := opts["method"].(string); ok && m != "" {
		method = strings.ToUpper(m)
	}
	var body io.Reader
	if b, ok := opts["body"]; ok && b != nil {
		switch v := b.(type) {
		case string:
			body = strings.NewReader(v)
		default:
			jb, err := json.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("fetch: body: %w", err)
			}
			body = strings.NewReader(string(jb))
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if hdr, ok := opts["headers"].(map[string]any); ok {
		for k, v := range hdr {
			req.Header.Set(k, fmt.Sprint(v))
		}
	}
	client := &http.Client{Timeout: fetchTimeout}
	if h.svc.HTTPClient != nil {
		clone := *h.svc.HTTPClient
		client = &clone
	}
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("fetch: too many redirects")
		}
		if r.URL.Scheme != "https" && r.URL.Scheme != "http" {
			return errors.New("fetch: unsupported redirect scheme")
		}
		if !hostAllowed(h.perms.HTTP, r.URL.Hostname()) {
			return fmt.Errorf("fetch: redirect host %q is not allowed", r.URL.Hostname())
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close()
	limited := io.LimitReader(resp.Body, maxFetchResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("fetch: read body: %w", err)
	}
	if len(data) > maxFetchResponseBytes {
		return nil, fmt.Errorf("fetch: response exceeds %d bytes", maxFetchResponseBytes)
	}
	headers := map[string]string{}
	for k, vals := range resp.Header {
		headers[k] = strings.Join(vals, ", ")
	}
	return map[string]any{"status": resp.StatusCode, "headers": headers, "body": string(data)}, nil
}

func hostAllowed(patterns []string, host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if p == host {
			return true
		}
		if strings.HasPrefix(p, ".") && strings.HasSuffix(host, p) && len(host) > len(p) {
			return true
		}
	}
	return false
}

func validStateKey(key string) error {
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return fmt.Errorf("state key must be 1..128 characters")
	}
	return nil
}

func (h *programHost) StateGet(key string) (any, error) {
	if !h.perms.State {
		return nil, errors.New("state permission denied")
	}
	if err := validStateKey(key); err != nil {
		return nil, err
	}
	raw, ok, err := h.svc.Store.StateGet(h.programID, key)
	if err != nil || !ok {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return v, nil
}

func (h *programHost) StateSet(key string, value any) error {
	if !h.perms.State {
		return errors.New("state permission denied")
	}
	if err := validStateKey(key); err != nil {
		return err
	}
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("state value: %w", err)
	}
	if len(b) > 256*1024 {
		return errors.New("state value exceeds 256 KB")
	}
	return h.svc.Store.StateSet(h.programID, key, b)
}

func (h *programHost) StateDelete(key string) error {
	if !h.perms.State {
		return errors.New("state permission denied")
	}
	return h.svc.Store.StateDelete(h.programID, key)
}

func (h *programHost) StateList(prefix string) (map[string]any, error) {
	if !h.perms.State {
		return nil, errors.New("state permission denied")
	}
	raw, err := h.svc.Store.StateList(h.programID, prefix)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for k, v := range raw {
		var parsed any
		if err := json.Unmarshal(v, &parsed); err == nil {
			out[k] = parsed
		}
	}
	return out, nil
}

func (h *programHost) SurfacePublish(input map[string]any) (map[string]any, error) {
	if !h.perms.Surfaces {
		return nil, errors.New("surface permission denied")
	}
	in, err := parseSurfaceInput(input, true)
	if err != nil {
		return nil, err
	}
	pid := h.programID
	sf, err := h.svc.PublishSurface(&pid, in)
	if err != nil {
		return nil, err
	}
	return surfaceToMap(sf)
}

func (h *programHost) SurfaceUpdate(id string, input map[string]any) (map[string]any, error) {
	if !h.perms.Surfaces {
		return nil, errors.New("surface permission denied")
	}
	if err := h.checkOwnership(id); err != nil {
		return nil, err
	}
	in, err := parseSurfaceInput(input, false)
	if err != nil {
		return nil, err
	}
	sf, err := h.svc.UpdateSurface(id, in)
	if err != nil {
		return nil, err
	}
	return surfaceToMap(sf)
}

func (h *programHost) SurfaceEnd(id string, input map[string]any) (map[string]any, error) {
	if !h.perms.Surfaces {
		return nil, errors.New("surface permission denied")
	}
	if err := h.checkOwnership(id); err != nil {
		return nil, err
	}
	var finalView json.RawMessage
	if v, ok := input["view"]; ok && v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		finalView = b
	}
	sf, err := h.svc.EndSurface(id, finalView)
	if err != nil {
		return nil, err
	}
	return surfaceToMap(sf)
}

func (h *programHost) SurfaceGet(id string) (any, error) {
	if !h.perms.Surfaces {
		return nil, errors.New("surface permission denied")
	}
	sf, err := h.svc.Store.GetSurface(id)
	if err != nil {
		if errors.Is(err, store.ErrSurfaceNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if sf.ProgramID == nil || *sf.ProgramID != h.programID {
		return nil, nil
	}
	return surfaceToMap(sf)
}

func (h *programHost) SurfaceList() ([]map[string]any, error) {
	if !h.perms.Surfaces {
		return nil, errors.New("surface permission denied")
	}
	surfaces, err := h.svc.Store.ActiveSurfacesForProgram(h.programID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(surfaces))
	for i := range surfaces {
		m, err := surfaceToMap(&surfaces[i])
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (h *programHost) checkOwnership(id string) error {
	sf, err := h.svc.Store.GetSurface(id)
	if errors.Is(err, store.ErrSurfaceNotFound) {
		return errors.New("surface not found")
	}
	if err != nil {
		return err
	}
	if sf.ProgramID == nil || *sf.ProgramID != h.programID {
		return errors.New("surface not found")
	}
	return nil
}

func (h *programHost) Secret(name string) (string, bool, error) {
	allowed := false
	for _, s := range h.perms.Secrets {
		if s == name {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", false, fmt.Errorf("secret %q is not allowed by program permissions", name)
	}
	return h.svc.Store.GetSecret(name)
}

func (h *programHost) Log(message string, data any) error {
	if len([]rune(message)) > 1000 {
		message = string([]rune(message)[:1000])
	}
	payload := map[string]any{}
	if data != nil {
		b, err := json.Marshal(data)
		if err == nil && len(b) <= 16*1024 {
			payload["data"] = json.RawMessage(b)
		}
	}
	pid := h.programID
	h.svc.recordEvent(model.Event{
		Type: "program.log", Level: "info", ProgramID: &pid, Message: message, Data: mustJSON(payload),
	})
	return nil
}

func parseSurfaceInput(input map[string]any, requireTitle bool) (model.SurfaceInput, error) {
	var in model.SurfaceInput
	if v, ok := input["key"]; ok && v != nil {
		if s, ok := v.(string); ok {
			in.Key = &s
		} else {
			return in, errors.New("surface.key must be a string")
		}
	}
	if v, ok := input["title"]; ok && v != nil {
		s, ok := v.(string)
		if !ok {
			return in, errors.New("surface.title must be a string")
		}
		in.Title = &s
	} else if requireTitle {
		return in, errors.New("surface.publish requires title")
	}
	if v, ok := input["presentations"]; ok && v != nil {
		arr, ok := v.([]any)
		if !ok {
			return in, errors.New("surface.presentations must be an array")
		}
		for _, item := range arr {
			s, ok := item.(string)
			if !ok {
				return in, errors.New("surface.presentations must contain strings")
			}
			in.Presentations = append(in.Presentations, s)
		}
	}
	if v, ok := input["view"]; ok && v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			return in, err
		}
		in.View = b
	} else if requireTitle {
		return in, errors.New("surface.publish requires view")
	}
	if v, ok := input["expiresAt"]; ok && v != nil {
		s, ok := v.(string)
		if !ok {
			return in, errors.New("surface.expiresAt must be a string")
		}
		in.ExpiresAt = &s
	}
	return in, nil
}

func surfaceToMap(sf *model.Surface) (map[string]any, error) {
	b, err := json.Marshal(sf)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}
