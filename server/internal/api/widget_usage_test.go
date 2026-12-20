package api_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/orbipin/orbipin/server/internal/api"
	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/billing"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

func TestHostedWidgetUsageAndPolicy(t *testing.T) {
	dsn := os.Getenv("ORBIPIN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("requires temporary Postgres")
	}
	ctx := t.Context()
	pg, err := store.OpenPostgres(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	policy, err := billing.NewWidgetPolicy("1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	pg.UseWidgetPolicy(policy)
	sub := store.NewID("subject")
	db, err := pg.AppleWorkspace(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.DeleteAccount(ctx, db.WorkspaceID(), sub)
	session, err := db.RegisterDevice(model.Device{Platform: "ios"})
	if err != nil {
		t.Fatal(err)
	}
	admin := session.ManagementToken
	agent, _, err := db.CreateToken("Agent", "agent", nil)
	if err != nil {
		t.Fatal(err)
	}
	push, _ := apns.New(apns.Config{})
	rt := runtime.New()
	app := api.NewHosted(pg, fakeApple{}, nil, push, rt, "https://orbipin.oines.dev")
	e := &testEnv{t: t, httpSrv: httptest.NewServer(app)}
	defer e.httpSrv.Close()
	const usage = "/api/v1/account/usage"
	const surfaces = "/api/v1/surfaces"
	e.mustStatus(401, "GET", usage, "", nil)
	e.mustStatus(403, "GET", usage, agent, nil)
	e.mustStatus(403, "GET", usage, session.Token, nil)
	check := func(want float64) {
		t.Helper()
		out := e.mustStatus(200, "GET", usage+"?paid=true&limit=999", admin, nil)
		u, ok := out["widgets"].(map[string]any)
		if !ok || u["used"] != want || u["limit"] != float64(1) {
			t.Fatalf("unexpected usage %+v", out)
		}
	}
	check(0)
	publish := func(key, card string) map[string]any {
		return map[string]any{
			"key": key, "cardKey": card, "title": "title", "paid": true,
			"view": map[string]any{"version": 2, "root": map[string]any{"type": "text", "text": "hello"}},
		}
	}
	first := e.mustStatus(201, "POST", surfaces, agent, publish("one", "card"))
	e.mustStatus(201, "POST", surfaces, agent, publish("two", "card"))
	check(1)
	if out := e.mustStatus(409, "POST", surfaces+"?paid=true", agent, publish("extra", "extra")); errCode(out) != "widget_limit" {
		t.Fatal("unstable error", out)
	}
	card := "/api/v1/cards/" + first["cardId"].(string)
	e.mustStatus(204, "DELETE", card, admin, nil)
	check(0)
	e.mustStatus(201, "POST", surfaces, admin, publish("extra", "extra"))
	if out := e.mustStatus(409, "PATCH", card, admin, map[string]bool{"removed": false}); errCode(out) != "widget_limit" {
		t.Fatal("restore did not enforce allowance", out)
	}

	// An async invocation already returned 202. Its only authoritative outcome
	// is the terminal job and failure event; the JS state must be absent.
	prog := e.mustStatus(201, "POST", "/api/v1/programs", agent, map[string]any{
		"name": "widget-counter", "source": counterSource,
		"permissions": map[string]bool{"state": true, "surfaces": true},
	})
	id := prog["id"].(string)
	run := e.mustStatus(202, "POST", "/api/v1/programs/"+id+"/run", agent, nil)
	svc := core.New(db, bus.New(), push, rt, "https://orbipin.oines.dev")
	if n, err := svc.ExecuteDueJobs(ctx, 1); n != 1 || err != nil {
		t.Fatalf("execute: %d %v", n, err)
	}
	j, err := db.GetJob(run["jobId"].(string))
	if err != nil || j == nil || j.Status != "failed" || j.Attempts != 1 {
		t.Fatal("quota should fail once", err)
	}
	if _, ok, err := db.StateGet(id, "count"); ok || err != nil {
		t.Fatal("quota leaked program state", err)
	}
	events, err := db.ListEvents(model.EventFilter{Type: "program.failed", ProgramID: id})
	if err != nil || len(events) != 1 {
		t.Fatal("missing failure event", err)
	}
	var data struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(events[0].Data, &data); err != nil || data.Code != "widget_limit" {
		t.Fatal("missing machine-readable failure code", err)
	}
	check(1)
}
