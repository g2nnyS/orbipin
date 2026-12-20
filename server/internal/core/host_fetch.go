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
)

const (
	maxFetchResponseBytes = 1 << 20
	fetchTimeout          = 12 * time.Second
)

func (h *programHost) Fetch(ctx context.Context, rawURL string, opts map[string]any) (map[string]any, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, errors.New("fetch: invalid URL")
	}
	if err := validateFetchURL(u, h.program.Permissions.HTTP); err != nil {
		return nil, err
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
	authenticated, err := h.authorizeFetch(req, opts)
	if err != nil {
		return nil, err
	}
	base := h.client
	if base == nil {
		base = publicFetchClient
	}
	client := *base
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if authenticated {
			return http.ErrUseLastResponse
		}
		return checkFetchRedirect(next, via, h.program.Permissions.HTTP)
	}
	// A remote write can succeed even when the client never sees the reply.
	if !readMethod(method) {
		if err := h.data.BeginExternalWrite(h.job, h.program.VersionID); err != nil {
			return nil, err
		}
		h.externalWrite = true
	}
	resp, err := client.Do(req)
	if err != nil {
		if authenticated {
			return nil, errors.New("fetch: authenticated request failed")
		}
		// URL paths and query strings can contain credentials. Preserve the
		// failure cause without copying the URL into the job history.
		var requestError *url.Error
		if errors.As(err, &requestError) {
			err = requestError.Err
		}
		return nil, fmt.Errorf("fetch: %s %s: %w", method, u.Hostname(), err)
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
	if authenticated && h.containsSecret(string(data)) {
		return nil, errors.New("fetch: credential in upstream response")
	}
	headers := map[string]string{}
	for k, vals := range resp.Header {
		if !authenticated || (!h.containsSecret(k) && !h.containsSecret(strings.Join(vals, ", "))) {
			headers[k] = strings.Join(vals, ", ")
		}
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
