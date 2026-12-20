package core

import (
	"errors"
	"net/http"
	"strings"
)

// The host resolves a named grant only after validating the request URL. A
// script can consume the service's response but cannot read the stored value.
func (h *programHost) authorizeFetch(req *http.Request, opts map[string]any) (bool, error) {
	input, ok := opts["credential"]
	if !ok || input == nil {
		return false, nil
	}
	credential, ok := input.(map[string]any)
	if !ok {
		return false, errors.New("fetch: expected a credential reference")
	}
	name, _ := credential["name"].(string)
	if !secretPattern.MatchString(name) {
		return false, errors.New("fetch: invalid credential name")
	}
	u := req.URL
	hosts := h.program.Permissions.HTTP
	if u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") || len(hosts) != 1 || !strings.EqualFold(hosts[0], u.Hostname()) {
		return false, errors.New("fetch: credentials require HTTPS and a single exact permitted host")
	}
	header, prefix := "Authorization", "Bearer "
	switch credential["type"] {
	case nil, "bearer":
	case "apiKey":
		header, prefix = "X-API-Key", ""
	default:
		return false, errors.New("fetch: unknown credential type")
	}
	if req.Header.Get(header) != "" {
		return false, errors.New("fetch: conflicting authorization header")
	}
	value, ok, err := h.Secret(name)
	if err != nil || !ok || value == "" {
		if optional, _ := credential["optional"].(bool); optional {
			return false, nil
		}
		return false, errors.New("fetch: missing credential or version grant")
	}
	req.Header.Set(header, prefix+value)
	return true, nil
}
