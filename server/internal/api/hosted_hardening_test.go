package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/appleid"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

func TestPresenceHubEvictsIdleRooms(t *testing.T) {
	hub := newPresenceHub()
	const ws = "ws_idle"
	if hub.RoomCount() != 0 {
		t.Fatal("expected empty hub")
	}
	// Publishing to an idle workspace must not allocate a room.
	hub.Publish(ws, map[string]any{"type": "cards.changed"})
	if hub.RoomCount() != 0 || hub.IsDeviceOnline(ws, "dev_1") {
		t.Fatal("idle workspace retained room")
	}
	hub.DeviceConnected(ws, "dev_1")
	if hub.RoomCount() != 1 || !hub.IsDeviceOnline(ws, "dev_1") {
		t.Fatal("device should be online")
	}
	hub.DeviceDisconnected(ws, "dev_1")
	if hub.RoomCount() != 0 || hub.IsDeviceOnline(ws, "dev_1") {
		t.Fatal("room not evicted after last disconnect")
	}
}

type fakeTouchWriter struct {
	mu      sync.Mutex
	devices int
	agents  int
}

func (f *fakeTouchWriter) TouchDeviceDirect(_ context.Context, _, _ string, _ int64) error {
	f.mu.Lock()
	f.devices++
	f.mu.Unlock()
	return nil
}

func (f *fakeTouchWriter) TouchAgentDirect(_ context.Context, _, _ string, _ int64) error {
	f.mu.Lock()
	f.agents++
	f.mu.Unlock()
	return nil
}

func TestTouchFlusherDebounces(t *testing.T) {
	w := &fakeTouchWriter{}
	flusher := newTouchFlusher(w)
	flusher.Record("ws_1", "device", "dev_1", 100_000)
	flusher.Record("ws_1", "device", "dev_1", 110_000)
	flusher.Record("ws_1", "agent", "tok_1", 100_000)
	flusher.Flush(t.Context())
	if w.devices != 1 || w.agents != 1 {
		t.Fatalf("expected 1 device + 1 agent touch, got %d/%d", w.devices, w.agents)
	}
	flusher.Record("ws_1", "device", "dev_1", 150_000)
	flusher.Flush(t.Context())
	if w.devices != 2 {
		t.Fatalf("expected second touch after debounce window, got %d", w.devices)
	}
}

func TestWriteLimitsSweep(t *testing.T) {
	limits := newWriteLimits()
	now := time.Unix(1_700_000_000, 0)
	if !limits.allow("ws_1", now, 120) {
		t.Fatal("expected allow")
	}
	limits.sweep(now.Add(30 * time.Second))
	if len(limits.buckets) != 1 {
		t.Fatal("active bucket evicted early")
	}
	limits.sweep(now.Add(2 * time.Minute))
	if len(limits.buckets) != 0 {
		t.Fatal("expired bucket not evicted")
	}
}

type stubApple struct{}

func (stubApple) Verify(_ context.Context, p appleid.Proof) (appleid.Identity, error) {
	return appleid.Identity{Subject: p.IdentityToken, ClientID: "com.orbipin.app"}, nil
}

func TestHostedReadOnlyAuthNoAccountLockAndCronLimit(t *testing.T) {
	dsn := os.Getenv("ORBIPIN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("requires temporary Postgres")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pg, err := store.OpenPostgres(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	v, err := store.NewVault(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	pg.UseVault(v)
	push, _ := apns.New(apns.Config{})
	app := NewHosted(pg, stubApple{}, nil, push, runtime.New(), "https://orbipin.oines.dev")
	srv := httptest.NewServer(app)
	defer srv.Close()

	// Create an account and register a device.
	sub := store.NewID("locktest")
	st, err := pg.AppleWorkspace(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.DeleteAccount(context.Background(), st.WorkspaceID(), sub)
	session, err := st.RegisterDevice(model.Device{Name: "Phone", Platform: "ios"})
	if err != nil {
		t.Fatal(err)
	}

	// Hold FOR NO KEY UPDATE on the account row using a separate connection.
	// A read-only GET must complete immediately without blocking on the lock.
	connPG, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer connPG.Close(context.Background())
	lockTx, err := connPG.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var locked string
	if err := lockTx.QueryRow(ctx, "SELECT workspace_id FROM accounts WHERE workspace_id=$1 FOR NO KEY UPDATE", st.WorkspaceID()).Scan(&locked); err != nil {
		lockTx.Rollback(ctx)
		t.Fatal(err)
	}

	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/device/state", nil)
	req.Header.Set("Authorization", "Bearer "+session.Token)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		lockTx.Rollback(ctx)
		t.Fatalf("read-only GET blocked on account write lock: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		lockTx.Rollback(ctx)
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	// Also verify lock-free TouchDeviceDirect does not block on FOR NO KEY UPDATE.
	touchCtx, touchCancel := context.WithTimeout(ctx, 2*time.Second)
	err = pg.TouchDeviceDirect(touchCtx, st.WorkspaceID(), session.Device.ID, model.NowMs())
	touchCancel()
	if err != nil {
		lockTx.Rollback(ctx)
		t.Fatalf("TouchDeviceDirect blocked on account write lock: %v", err)
	}
	_ = lockTx.Rollback(ctx)

	// Verify WebSocket connect creates a room and disconnect evicts it to 0.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Authorization": {"Bearer " + session.Token}})
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	var hello map[string]any
	if err := conn.ReadJSON(&hello); err != nil || hello["type"] != "hello" {
		t.Fatalf("missing hello: %v, %v", hello, err)
	}
	if app.hub.RoomCount() != 1 {
		t.Fatalf("expected 1 active room, got %d", app.hub.RoomCount())
	}
	conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && app.hub.RoomCount() != 0 {
		time.Sleep(20 * time.Millisecond)
	}
	if app.hub.RoomCount() != 0 {
		t.Fatalf("room survived ws disconnect: %d", app.hub.RoomCount())
	}

	// Verify rapid cron (* * * * *) is rejected in hosted mode while */5 is allowed.
	postProgram := func(name, expr string) int {
		body := `{"name":"` + name + `","source":"export function run(){}","triggers":[{"kind":"cron","config":{"expr":"` + expr + `"}}]}`
		r, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/v1/programs", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+session.ManagementToken)
		r.Header.Set("Content-Type", "application/json")
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if code := postProgram("too-fast", "* * * * *"); code != 400 {
		t.Fatalf("expected 400 for 1-minute cron, got %d", code)
	}
	if code := postProgram("ok-cron", "*/5 * * * *"); code != 201 {
		t.Fatalf("expected 201 for 5-minute cron, got %d", code)
	}

	// Verify DueScheduleWorkspaces prioritizes interactive action workspace ahead of earlier trigger.
	sub2 := store.NewID("priotest")
	st2, err := pg.AppleWorkspace(ctx, sub2)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.DeleteAccount(context.Background(), st2.WorkspaceID(), sub2)
	p1, err := st.CreateProgram(store.CreateProgramData{Name: "bg-only", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := st2.CreateProgram(store.CreateProgramData{Name: "tap-only", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.EnqueueJob(store.EnqueueJobData{ProgramID: p1.ID, Kind: "trigger", IdempotencyKey: "t:1", RunAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st2.EnqueueJob(store.EnqueueJobData{ProgramID: p2.ID, Kind: "action", IdempotencyKey: "a:1", RunAtMs: 2000}); err != nil {
		t.Fatal(err)
	}
	due, err := pg.DueScheduleWorkspaces(ctx, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) < 2 || due[0] != st2.WorkspaceID() {
		t.Fatalf("expected action workspace %s first, got %v", st2.WorkspaceID(), due)
	}

	// Verify GET /api/v1/surfaces supports cardId and programId filters including ended surfaces.
	pubBody := `{"cardKey":"sched","key":"w","title":"Next","presentations":["widget"],"view":{"version":2,"root":{"type":"text","text":"Next"}}}`
	pubReq, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/v1/surfaces", strings.NewReader(pubBody))
	pubReq.Header.Set("Authorization", "Bearer "+session.ManagementToken)
	pubReq.Header.Set("Content-Type", "application/json")
	pubRes, err := client.Do(pubReq)
	if err != nil {
		t.Fatal(err)
	}
	pubRes.Body.Close()
	if pubRes.StatusCode != 201 {
		t.Fatalf("publish widget: %d", pubRes.StatusCode)
	}
	liveBody := `{"cardKey":"sched","key":"la","title":"Countdown","presentations":["live_activity"],"view":{"version":2,"root":{"type":"text","text":"Soon"}}}`
	liveReq, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/v1/surfaces", strings.NewReader(liveBody))
	liveReq.Header.Set("Authorization", "Bearer "+session.ManagementToken)
	liveReq.Header.Set("Content-Type", "application/json")
	liveRes, err := client.Do(liveReq)
	if err != nil {
		t.Fatal(err)
	}
	var liveObj struct {
		ID     string `json:"id"`
		CardID string `json:"cardId"`
	}
	if err := json.NewDecoder(liveRes.Body).Decode(&liveObj); err != nil {
		liveRes.Body.Close()
		t.Fatal(err)
	}
	liveRes.Body.Close()
	if liveRes.StatusCode != 201 || liveObj.CardID == "" {
		t.Fatalf("publish live: %d %+v", liveRes.StatusCode, liveObj)
	}
	endReq, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/v1/surfaces/"+liveObj.ID+"/end", strings.NewReader(`{}`))
	endReq.Header.Set("Authorization", "Bearer "+session.ManagementToken)
	endReq.Header.Set("Content-Type", "application/json")
	endRes, err := client.Do(endReq)
	if err != nil {
		t.Fatal(err)
	}
	endRes.Body.Close()
	if endRes.StatusCode != 200 {
		t.Fatalf("end live: %d", endRes.StatusCode)
	}
	filterReq, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/surfaces?cardId="+liveObj.CardID+"&limit=20", nil)
	filterReq.Header.Set("Authorization", "Bearer "+session.ManagementToken)
	filterRes, err := client.Do(filterReq)
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Surfaces []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			CardID string `json:"cardId"`
		} `json:"surfaces"`
	}
	if err := json.NewDecoder(filterRes.Body).Decode(&listed); err != nil {
		filterRes.Body.Close()
		t.Fatal(err)
	}
	filterRes.Body.Close()
	if filterRes.StatusCode != 200 || len(listed.Surfaces) != 2 {
		t.Fatalf("expected 2 surfaces (active widget + ended live) for cardId, got %d (%+v)", filterRes.StatusCode, listed.Surfaces)
	}
	for _, s := range listed.Surfaces {
		if s.CardID != liveObj.CardID {
			t.Fatalf("returned foreign cardId %q", s.CardID)
		}
	}
}
