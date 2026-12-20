package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbipin/orbipin/server/internal/api"
)

// Capture only the access logger. Restore the process logger before serving.
func logged(next http.Handler, out io.Writer) http.Handler {
	previous := log.Writer()
	log.SetOutput(out)
	defer log.SetOutput(previous)
	return api.WithLogging(next)
}

type accessRecord struct {
	JobIDs    []string `json:"job_ids"`
	RequestID string   `json:"request_id"`
	Route     string   `json:"route"`
	Status    int      `json:"status"`
	Duration  *float64 `json:"duration_ms"`
}

func readAccess(t *testing.T, logs *bytes.Buffer, id, route string, status int) accessRecord {
	t.Helper()
	var got accessRecord
	if err := json.Unmarshal(logs.Bytes(), &got); err != nil {
		t.Fatalf("expected one JSON record: %v", err)
	}
	if id == "" || got.RequestID != id || got.Status != status || got.Route != route || got.Duration == nil || *got.Duration < 0 {
		t.Fatalf("request metadata mismatch: %+v", got)
	}
	if bytes.Contains(logs.Bytes(), []byte("sensitive")) {
		t.Fatal("access log contains request data")
	}
	logs.Reset()
	return got
}

func TestRequestIDsAndSafeRoutes(t *testing.T) {
	var logs bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("GET /s/{key}/SKILL.md", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Request-ID") != w.Header().Get("X-Request-ID") {
			t.Error("downstream ID differs from response")
		}
		http.NotFound(w, r)
	})
	h := logged(mux, &logs)
	for _, tc := range []struct{ url, route string }{
		{"/s/sensitive-path/SKILL.md?token=sensitive-query", "GET /s/{key}/SKILL.md"},
		{"/sensitive-unmatched", "unmatched"},
	} {
		req := httptest.NewRequest("GET", tc.url, strings.NewReader("sensitive-body"))
		req.Header.Set("Authorization", "Bearer sensitive-credential")
		req.Header.Set("X-Request-ID", "sensitive-forged")
		req.Header.Set("User-Agent", "sensitive-user-agent")
		req.RemoteAddr = "sensitive-address"
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		id := res.Header().Get("X-Request-ID")
		if id == "sensitive-forged" {
			t.Fatal("reflected client request ID")
		}
		readAccess(t, &logs, id, tc.route, 404)
	}
}

func TestWebSocketHandshakeLoggedOnce(t *testing.T) {
	e := newTestEnv(t)
	var logs bytes.Buffer
	srv := httptest.NewServer(logged(e.srv.Handler(), &logs))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws?token=sensitive-query"
	conn, res, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer " + testAdminToken}, "X-Request-ID": {"sensitive-forged"}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var hello struct{ Type string }
	if err := conn.ReadJSON(&hello); err != nil || hello.Type != "hello" {
		t.Fatalf("missing hello: %v", err)
	}
	id := res.Header.Get("X-Request-ID")
	if res.StatusCode != 101 || id == "sensitive-forged" {
		t.Fatal("incorrect handshake response")
	}
	readAccess(t, &logs, id, "GET /api/v1/ws", 101)
	conn.Close()
	_, rejected, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil || rejected == nil || rejected.StatusCode != 401 {
		t.Fatal("expected unauthorized WebSocket")
	}
	defer rejected.Body.Close()
	other := rejected.Header.Get("X-Request-ID")
	if id == other {
		t.Fatal("reused an ID")
	}
	readAccess(t, &logs, other, "GET /api/v1/ws", 401)
}

func TestRequestLogsCorrelateOnlyCommittedJobs(t *testing.T) {
	e := newTestEnv(t)
	_, device := e.pairDevice()
	trigger := map[string]any{"kind": "action", "config": map[string]string{"actionId": "inc"}}
	p := e.mustStatus(201, "POST", "/api/v1/programs", testAdminToken, map[string]any{
		"name": "counter", "source": counterSource, "permissions": map[string]bool{"state": true, "surfaces": true},
		"triggers": []any{trigger, trigger, map[string]string{"kind": "webhook"}},
	})
	var hook string
	for _, raw := range p["triggers"].([]any) {
		if t := raw.(map[string]any); t["kind"] == "webhook" {
			hook = strings.TrimPrefix(t["webhookUrl"].(string), e.httpSrv.URL)
		}
	}
	var logs bytes.Buffer
	h := logged(e.srv.Handler(), &logs)
	post := func(path, pattern, token, body string, status int) accessRecord {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("status for %s: %d", pattern, res.Code)
		}
		if strings.Contains(logs.String(), testAdminToken) || strings.Contains(logs.String(), device) || strings.Contains(logs.String(), hook) {
			t.Fatal("credential in access log")
		}
		rec := readAccess(t, &logs, res.Header().Get("X-Request-ID"), pattern, status)
		var result struct {
			JobID string `json:"jobId"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.JobID != "" && !slices.Contains(rec.JobIDs, result.JobID) {
			t.Fatal("job ID from response missing in log")
		}
		for _, id := range rec.JobIDs {
			job, err := e.store.GetJob(id)
			if err != nil || job == nil || job.ProgramID != p["id"] {
				t.Fatalf("wrong job: %v", err)
			}
		}
		return rec
	}
	manual := post("/api/v1/programs/"+p["id"].(string)+"/run", "POST /api/v1/programs/{id}/run", testAdminToken, `{"payload":{"secret":"sensitive-body"}}`, 202)
	if len(manual.JobIDs) != 1 {
		t.Fatal("missing manual job")
	}
	executePending(t, e)
	rows, err := e.store.ActiveSurfacesForProgram(p["id"].(string))
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected one surface: %v", err)
	}
	action := fmt.Sprintf(`{"surfaceId":%q,"actionId":"inc","requestId":"sensitive-client-id"}`, rows[0].ID)
	first := post("/api/v1/actions", "POST /api/v1/actions", device, action, 202)
	retry := post("/api/v1/actions", "POST /api/v1/actions", device, action, 202)
	if len(first.JobIDs) != 2 || first.JobIDs[0] == first.JobIDs[1] || !slices.Equal(first.JobIDs, retry.JobIDs) || first.RequestID == retry.RequestID {
		t.Fatal("one tap should map two transport attempts to the same two jobs")
	}
	hooked := post(hook, "POST /api/v1/hooks/{key}", "", `{"payload":"sensitive-body"}`, 202)
	if len(hooked.JobIDs) != 1 || slices.Contains(first.JobIDs, hooked.JobIDs[0]) {
		t.Fatal("wrong webhook job")
	}
	rejected := post(hook, "POST /api/v1/hooks/{key}", "", "sensitive-invalid-body", 400)
	if len(rejected.JobIDs) != 0 {
		t.Fatal("invalid webhook must never report a queued job")
	}
}
