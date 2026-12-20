// Regression expectations for OrbiPin 4fd7b93. Run alongside server_test.go and examples_test.go.
package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

func executePending(t *testing.T, e *testEnv) {
	t.Helper()
	if n, err := e.svc.ExecuteDueJobs(context.Background(), 10); err != nil || n != 1 {
		t.Fatalf("expected one job, got %d, %v", n, err)
	}
}

func TestReviewSavePreservesPendingWork(t *testing.T) {
	e := newTestEnv(t)
	token := e.newAgentToken("review")
	_, phone := e.pairDevice()
	trig := []map[string]any{{"kind": "webhook", "config": map[string]any{}}, {"kind": "action", "config": map[string]any{"actionId": "inc"}}}
	prog := e.mustStatus(201, "POST", "/api/v1/programs", token, map[string]any{"name": "review-counter", "source": counterSource, "triggers": trig})
	id := prog["id"].(string)
	path := "/api/v1/programs/" + id
	hook := func(out map[string]any) string {
		for _, raw := range out["triggers"].([]any) {
			row := raw.(map[string]any)
			if row["kind"] == "webhook" {
				return row["webhookUrl"].(string)
			}
		}
		t.Fatal("expected a webhook")
		return ""
	}
	oldURL := hook(prog)
	e.mustStatus(202, "POST", path+"/run", token, nil)
	executePending(t, e)
	surfaces, err := e.store.ActiveSurfacesForProgram(id)
	if err != nil || len(surfaces) != 1 {
		t.Fatalf("surface setup %d %v", len(surfaces), err)
	}
	manual := e.mustStatus(202, "POST", path+"/run", token, nil)
	act := e.mustStatus(202, "POST", "/api/v1/actions", phone, map[string]any{"surfaceId": surfaces[0].ID, "actionId": "inc", "requestId": "request-a"})
	pending := map[string]map[string]any{"manual": manual, "action": act}
	for kind, o := range pending {
		j, err := e.store.GetJob(o["jobId"].(string))
		if err != nil || j == nil || j.Status != "pending" {
			t.Fatalf("%s missing before edit", kind)
		}
	}
	edited := e.mustStatus(200, "PUT", path, token, map[string]any{"source": counterSource + "\n// only a comment changed", "permissions": prog["permissions"], "triggers": trig})
	if oldURL != hook(edited) {
		t.Errorf("unchanged webhook URL rotated after editing a comment")
	}
	for kind, o := range pending {
		j, err := e.store.GetJob(o["jobId"].(string))
		if err != nil {
			t.Fatal(err)
		}
		if j == nil {
			t.Errorf("accepted %s job disappeared after edit", kind)
		}
	}
}

func createReviewCounter(t *testing.T, e *testEnv, url string) string {
	t.Helper()
	src := fmt.Sprintf(`export function run(ctx) {
  const n = (orbipin.state.get('count') || 0) + 1;
  const response = orbipin.fetch(%q);
  orbipin.state.set('count', n);
  if (response.status !== 200) throw new Error('temporary failure');
}`, url)
	prog := e.mustStatus(201, "POST", "/api/v1/programs", e.newAgentToken("review"), map[string]any{"name": "review-state", "source": src, "permissions": map[string]any{"state": true, "http": []string{"127.0.0.1"}}})
	return prog["id"].(string)
}

func TestReviewRetryDoesNotDoubleCount(t *testing.T) {
	e := newTestEnv(t)
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(503)
		} else {
			w.WriteHeader(200)
		}
	}))
	defer upstream.Close()
	id := createReviewCounter(t, e, upstream.URL)
	job, err := e.svc.ManualRun(id, nil)
	if err != nil {
		t.Fatal(err)
	}
	executePending(t, e)
	e.now += 2000
	executePending(t, e)
	j, err := e.store.GetJob(job)
	if err != nil || j == nil || j.Status != "done" || j.Attempts != 2 {
		t.Fatalf("bad retry setup: %v %v", j, err)
	}
	n, _, err := e.store.StateGet(id, "count")
	if err != nil {
		t.Fatal(err)
	}
	if string(n) != "1" {
		t.Errorf("one job, first attempt failed after state write, second succeeded: count=%s, want 1", n)
	}
}

func TestReviewTwoConcurrentJobsPreserveBothWrites(t *testing.T) {
	e := newTestEnv(t)
	barrier := make(chan struct{})
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 2 {
			close(barrier)
		}
		select {
		case <-barrier:
		case <-time.After(1500 * time.Millisecond):
		}
		w.WriteHeader(200)
	}))
	defer upstream.Close()
	id := createReviewCounter(t, e, upstream.URL)
	var ids []string
	for i := 0; i < 2; i++ {
		job, err := e.svc.ManualRun(id, nil)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, job)
	}
	// Exercise the same worker loop as main, rather than the synchronous test helper.
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { defer close(stopped); e.svc.Run(ctx) }()
	defer func() { cancel(); <-stopped }()
	deadline := time.Now().Add(8 * time.Second)
	for {
		count := 0
		for _, job := range ids {
			final, err := e.store.GetJob(job)
			if err != nil || final == nil {
				t.Fatalf("unexpected job status: %v", err)
			}
			if final.Status == "done" {
				count++
			}
		}
		if count == 2 {
			records, err := e.store.ListEvents(model.EventFilter{Type: "program.run"})
			if err != nil {
				t.Fatal(err)
			}
			if len(records) >= 2 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("two jobs did not complete")
		}
		time.Sleep(40 * time.Millisecond)
	}
	n, _, err := e.store.StateGet(id, "count")
	if err != nil {
		t.Fatal(err)
	}
	if string(n) != "2" {
		t.Errorf("two successful jobs for same program overlapped: count=%s, want 2", n)
	}
}

func TestReviewScheduleSurvivesInterval(t *testing.T) {
	e := newTestEnv(t)
	start, err := parseISO("2026-12-17T13:52:00+08:00")
	if err != nil {
		t.Fatal(err)
	}
	e.now = start
	data, source := readExample(t, "campus-schedule")
	data["source"] = source
	prog := e.mustStatus(201, "POST", "/api/v1/programs", e.newAgentToken("review"), data)
	id := prog["id"].(string)
	cfg := map[string]any{"courses": []map[string]any{{
		"id": "course1", "title": "Algorithms", "location": "B205",
		"start": "2026-12-17T14:00:00+08:00", "end": "2026-12-17T14:45:00+08:00",
	}}}
	if _, err := e.svc.ManualRun(id, map[string]any{"config": cfg}); err != nil {
		t.Fatal(err)
	}
	executePending(t, e)
	before, err := e.store.ActiveSurfacesForProgram(id)
	if err != nil || len(before) != 2 {
		t.Fatalf("bad setup: %d surfaces, err=%v", len(before), err)
	}
	e.now += (5 * time.Minute).Milliseconds()
	if err := e.svc.EnqueueDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	executePending(t, e)
	after, err := e.store.ActiveSurfacesForProgram(id)
	if err != nil {
		t.Fatal(err)
	}
	config, ok, err := e.store.StateGet(id, "config")
	if err != nil || !ok {
		t.Fatalf("course config missing: %v", err)
	}
	var saved struct{ Courses []struct{ ID string } }
	if err := json.Unmarshal(config, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Courses) != 1 || saved.Courses[0].ID != "course1" {
		t.Errorf("stored courses after interval = %d, want 1", len(saved.Courses))
	}
	if len(after) != 2 {
		t.Errorf("first real interval before class: active surfaces went from %d to %d, expected 2", len(before), len(after))
	}
}

// No APNs connection. A skipped record represents an intended push in this fixture.
// Simulate a successful first start by recording its receipt in the test store.
func TestReviewNewActivityCanStartAgain(t *testing.T) {
	e := newTestEnv(t)
	device, phone := e.pairDevice()
	e.mustStatus(204, "POST", "/api/v1/device/push-tokens", phone, map[string]any{"kind": "live_activity_start", "token": "0000000000000000"})
	token := e.newAgentToken("review")
	const endpoint = "/api/v1/surfaces"
	publish := func(title string) string {
		out := e.mustStatus(201, "POST", endpoint, token, map[string]any{
			"title": title, "key": "live", "presentations": []string{"live_activity"},
			"view": map[string]any{"version": 2, "root": map[string]any{"type": "text", "text": title}},
		})
		return out["id"].(string)
	}
	starts := func() int {
		count := 0
		for _, row := range e.events("type=delivery") {
			if row["message"] == "liveactivity_start skipped" {
				count++
			}
		}
		return count
	}
	first := publish("First class")
	if starts() != 1 {
		t.Fatal("first start not attempted")
	}
	if err := e.store.InsertDelivery(device, first, "liveactivity_start", "0000000000000000", "sent", "", 100); err != nil {
		t.Fatal(err)
	}
	e.mustStatus(200, "POST", endpoint+"/"+first+"/end", token, map[string]any{})
	second := publish("Second class")
	if got := starts(); got != 2 {
		t.Errorf("offline start attempts over two lifecycles=%d, want 2; same surface id=%v", got, first == second)
	}
}
