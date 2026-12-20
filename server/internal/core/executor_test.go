package core

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

func testExecutionService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "execution.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db, bus.New(), nil, runtime.New(), "")
}

type testTransport func(*http.Request) (*http.Response, error)

func (fn testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestIndependentProgramsCanWaitForHTTPConcurrently(t *testing.T) {
	s := testExecutionService(t)
	entered := make(chan string, 2)
	s.HTTPClient = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		entered <- req.URL.Path
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	perms := model.DefaultPermissions()
	perms.HTTP = []string{"example.test"}
	for _, name := range []string{"one", "two"} {
		source := "export function run() { orbipin.fetch('https://example.test/" + name + "'); }"
		p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source, Permissions: &perms})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.ManualRun(p.ID, nil); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		s.Run(ctx)
	}()
	defer func() { cancel(); <-stopped }()
	// Both must reach the HTTP boundary before either request is released.
	for range 2 {
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal("a different program was blocked during an HTTP request")
		}
	}
}

func TestFailedExternalWriteDoesNotReplayOrCommit(t *testing.T) {
	s := testExecutionService(t)
	name := "test-write"
	source := `export function run() {
        orbipin.state.set("n",1);
        orbipin.surface.publish({title:"pending",view:{version:2,root:{type:"text",text:"pending"}}});
        orbipin.fetch("https://example.test/resource",{method:"POST"});
    }`
	perms := model.DefaultPermissions()
	perms.HTTP = []string{"example.test"}
	p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source, Permissions: &perms})
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	s.HTTPClient = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		return nil, errors.New("connection lost")
	})}
	id, err := s.ManualRun(p.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.ExecuteDueJobs(t.Context(), 4); err != nil || n != 1 {
		t.Fatalf("execution count %d, %v", n, err)
	}
	j, err := s.Store.GetJob(id)
	if err != nil || j == nil || j.Status != "failed" || requests != 1 || !strings.Contains(j.LastError, "automatic retry disabled") {
		t.Fatalf("unexpected write result %v (%d requests): %v", j, requests, err)
	}
	if _, ok, err := s.Store.StateGet(p.ID, "n"); err != nil || ok {
		t.Fatalf("uncommitted state leaked: %v %v", ok, err)
	}
	if surfaces, err := s.Store.ActiveSurfacesForProgram(p.ID); err != nil || len(surfaces) != 0 {
		t.Fatalf("uncommitted surfaces leaked: %v %v", surfaces, err)
	}
}

func TestInvocationReadsItsOwnStateAndSurfaceChanges(t *testing.T) {
	s := testExecutionService(t)
	name := "test-read"
	source := `export function run() {
        orbipin.state.set("temporary",true);
        orbipin.state.delete("temporary");
        orbipin.state.set("ticks",5);
        const list=orbipin.state.list("t");
        if (list.temporary !== undefined || list.ticks !== 5 || orbipin.state.get("temporary") !== null) throw new Error("stale state");
        const sf=orbipin.surface.publish({title:"draft",cardKey:"course",cardTitle:"Course",cardSymbol:"book",view:{version:2,root:{type:"text",text:"summary"}}});
        orbipin.surface.update(sf.id,{title:"final"});
        if (orbipin.surface.get(sf.id).title !== "final" || orbipin.surface.list().length !== 1) throw new Error("stale surface");
        orbipin.state.set("ticks",orbipin.state.get("ticks")+1);
    }`
	p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.ManualRun(p.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.ExecuteDueJobs(t.Context(), 1); err != nil || n != 1 {
		t.Fatalf("execution count %d, %v", n, err)
	}
	if j, err := s.Store.GetJob(id); err != nil || j == nil || j.Status != "done" {
		t.Fatalf("job %v: %v", j, err)
	}
	if v, ok, err := s.Store.StateGet(p.ID, "ticks"); err != nil || !ok || string(v) != "6" {
		t.Fatalf("state %s: %v", v, err)
	}
	views, err := s.Store.ActiveSurfacesForProgram(p.ID)
	if err != nil || len(views) != 1 || views[0].Title != "final" || views[0].CardKey != "course" || views[0].CardSymbol != "book" || views[0].CardTitle != "Course" {
		t.Fatalf("unexpected surface %v, %v", views, err)
	}
}

func TestTriggerReconciliationAndScheduledInput(t *testing.T) {
	s := testExecutionService(t)
	now := int64(1_700_000_000_000)
	s.Clock = func() int64 { return now }
	name := "test-schedule"
	source := `export function run(ctx) {
        if (ctx.trigger.kind !== "interval" || ctx.trigger.config.everySeconds !== 10) throw new Error("trigger config");
        if (ctx.event.payload.config !== undefined || ctx.event.payload.scheduledAtMs !== 1700000010000) throw new Error("payload");
    }`
	interval := model.TriggerInput{Kind: "interval", Config: map[string]any{"everySeconds": 10}}
	webhook := model.TriggerInput{Kind: "webhook"}
	action := model.TriggerInput{Kind: "action", Config: map[string]any{"actionId": "old"}}
	triggers := []model.TriggerInput{webhook, interval, action}
	perms := model.DefaultPermissions()
	perms.HTTP = []string{"a.test", "b.test"}
	p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source, Triggers: &triggers, Permissions: &perms})
	if err != nil {
		t.Fatal(err)
	}
	old := map[string]model.Trigger{}
	for _, trigger := range p.Triggers {
		old[trigger.Kind] = trigger
	}
	now += 5000
	action.Config["actionId"] = "new"
	triggers = []model.TriggerInput{action, interval, webhook}
	perms.HTTP = []string{"b.test", "a.test"}
	q, err := s.UpdateProgram(p.ID, model.ProgramInput{Triggers: &triggers, Permissions: &perms})
	if err != nil {
		t.Fatal(err)
	}
	if q.LatestVersion != p.LatestVersion || len(q.Triggers) != 3 {
		t.Fatalf("unexpected version %d or trigger count %d", q.LatestVersion, len(q.Triggers))
	}
	for _, trigger := range q.Triggers {
		prev := old[trigger.Kind]
		if trigger.Kind == "action" {
			if trigger.ID == prev.ID {
				t.Fatalf("changed action not replaced")
			}
		} else if trigger.ID != prev.ID || trigger.WebhookKey != prev.WebhookKey {
			t.Fatalf("replaced unchanged trigger %s", trigger.Kind)
		}
	}
	now += 5000
	if err := s.EnqueueDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n, err := s.ExecuteDueJobs(t.Context(), 4); err != nil || n != 1 {
		t.Fatalf("schedule moved: n=%d %v", n, err)
	}
	events, err := s.Store.ListEvents(model.EventFilter{Type: "program.run"})
	if err != nil || len(events) != 1 || events[0].Message != "completed" {
		t.Fatalf("input validation failed: %v %v", events, err)
	}
}

func TestSecretReadsDoNotLeakIntoDiagnosticHistory(t *testing.T) {
	s := testExecutionService(t)
	perms := model.DefaultPermissions()
	perms.Secrets = []string{"API_KEY"}
	name := "log-guard"
	source := `export function run() {
 const key=orbipin.secret("API_KEY");
 orbipin.log("status", {ok:true});
 orbipin.log("debug: "+key,{headers:{"Authorization":"Bearer "+key}});
 throw new Error("failure "+key);
 }`
	p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source, Permissions: &perms})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Store.SetSecret("API_KEY", `sample-sensitive-"&-value`); err != nil {
		t.Fatal(err)
	}
	if err = s.Store.GrantSecrets(p.ID, p.LatestVersion, perms.Secrets); err != nil {
		t.Fatal(err)
	}
	id, err := s.ManualRun(p.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.ExecuteDueJobs(t.Context(), 1); err != nil || n != 1 {
		t.Fatalf("run: %d %v", n, err)
	}
	j, err := s.Store.GetJob(id)
	if err != nil || j == nil || !strings.Contains(j.LastError, "[redacted]") || strings.Contains(j.LastError, "sample-sensitive") {
		t.Fatal("unexpected stored failure")
	}
	events, err := s.Store.ListEvents(model.EventFilter{ProgramID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	safe, hidden := false, false
	for _, e := range events {
		if strings.Contains(e.Message+string(e.Data), "sample-sensitive") {
			t.Fatal("sensitive value in event")
		}
		if e.Type == "program.log" {
			if e.Message == "status" && strings.Contains(string(e.Data), "true") {
				safe = true
			}
			if e.Message == "[redacted]" && string(e.Data) == "{}" {
				hidden = true
			}
		}
	}
	if !safe || !hidden {
		t.Fatal("expected one useful log and one redacted log")
	}
}
