package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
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
