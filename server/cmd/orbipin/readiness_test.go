package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadiness(t *testing.T) {
	const local = "127.0.0.1:8787"
	failure := errors.New("sample-sensitive-data")
	for _, tc := range []struct {
		name             string
		dbErr, workerErr error
		lag              bool
		scanAge          time.Duration
		want             string
	}{
		{name: "ready", want: `{"failed":[],"ok":true}`},
		{name: "scheduler", scanAge: time.Minute, want: `{"failed":["scheduler"],"ok":false}`},
		{name: "queue", lag: true, want: `{"failed":["queue"],"ok":false}`},
		{name: "dependencies", dbErr: failure, workerErr: failure, want: `{"failed":["database","sandbox"],"ok":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := readiness{address: local, lastScan: func() time.Time { return time.Now().Add(-tc.scanAge) },
				queue: func(ctx context.Context, _ time.Time) (bool, error) {
					if _, ok := ctx.Deadline(); !ok {
						t.Fatal("missing DB deadline")
					}
					return tc.lag, tc.dbErr
				},
				sandbox: func(ctx context.Context) error {
					if _, ok := ctx.Deadline(); !ok {
						t.Fatal("missing worker deadline")
					}
					return tc.workerErr
				},
			}
			req := httptest.NewRequest("GET", "http://"+local+"/readyz", nil)
			req.RemoteAddr = "127.0.0.1:4480"
			w := httptest.NewRecorder()
			check.wrap(http.NotFoundHandler()).ServeHTTP(w, req)
			wantStatus := http.StatusServiceUnavailable
			if tc.name == "ready" {
				wantStatus = http.StatusOK
			}
			if w.Code != wantStatus || strings.TrimSpace(w.Body.String()) != tc.want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status %d response %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestReadinessReachability(t *testing.T) {
	const local = "127.0.0.1:8787"
	// All paths here must avoid probing the database or sandbox.
	h := readiness{address: local}.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		host, peer, header, path string
		status                   int
	}{
		{local, "127.0.0.1:1234", "", "/api/v1/health", 204},
		{local, "192.0.2.4:1234", "", "/readyz", 404},
		{"orbipin.oines.dev", "127.0.0.1:1234", "", "/readyz", 404},
		{local, "127.0.0.1:1234", "X-Forwarded-For", "/readyz", 404},
		{local, "127.0.0.1:1234", "X-Forwarded-Proto", "/readyz", 404},
		{local, "127.0.0.1:1234", "Forwarded", "/readyz", 404},
	} {
		req := httptest.NewRequest("GET", "http://"+tc.host+tc.path, nil)
		req.RemoteAddr = tc.peer
		if tc.header != "" {
			req.Header.Set(tc.header, "sample")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%+v: got %d", tc, w.Code)
		}
	}
}
