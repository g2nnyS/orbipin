package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
)

func readExample(t *testing.T, name string) (map[string]any, string) {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "examples", name)
	mBytes, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(mBytes, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	sourceFile, _ := manifest["sourceFile"].(string)
	src, err := os.ReadFile(filepath.Join(dir, sourceFile))
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	delete(manifest, "sourceFile")
	return manifest, string(src)
}

func walkView(v any, fn func(map[string]any)) {
	switch node := v.(type) {
	case map[string]any:
		fn(node)
		for _, child := range node {
			walkView(child, fn)
		}
	case []any:
		for _, child := range node {
			walkView(child, fn)
		}
	}
}

func viewText(sf map[string]any, want string) bool {
	found := false
	walkView(sf["view"], func(n map[string]any) {
		for _, key := range []string{"text", "label", "name"} {
			if s, ok := n[key].(string); ok && s == want {
				found = true
			}
		}
	})
	return found
}

func viewAction(sf map[string]any, actionID string) bool {
	found := false
	walkView(sf["view"], func(n map[string]any) {
		if n["type"] == "button" && n["actionId"] == actionID {
			found = true
		}
	})
	return found
}

func viewNodeTypeCount(sf map[string]any, nodeType string) int {
	count := 0
	walkView(sf["view"], func(n map[string]any) {
		if n["type"] == nodeType {
			count++
		}
	})
	return count
}

func TestCampusScheduleExample(t *testing.T) {
	e := newTestEnv(t)
	agentTok := e.newAgentToken("agent")
	_, deviceTok := e.pairDevice()

	manifest, source := readExample(t, "campus-schedule")
	manifest["source"] = source
	created := e.mustStatus(201, "POST", "/api/v1/programs", agentTok, manifest)
	programID, _ := created["id"].(string)

	runWith := func(nowISO string, config map[string]any) {
		t.Helper()
		ms, err := parseISO(nowISO)
		if err != nil {
			t.Fatalf("parse %s: %v", nowISO, err)
		}
		e.now = ms
		body := map[string]any{}
		if config != nil {
			body["payload"] = map[string]any{"config": config}
		}
		e.mustStatus(202, "POST", "/api/v1/programs/"+programID+"/run", agentTok, body)
		if n, err := e.svc.ExecuteDueJobs(context.Background(), 10); err != nil || n != 1 {
			t.Fatalf("execute jobs n=%d err=%v", n, err)
		}
	}
	activeSurfaces := func() map[string]map[string]any {
		t.Helper()
		out := e.mustStatus(200, "GET", "/api/v1/surfaces?status=active", agentTok, nil)
		res := map[string]map[string]any{}
		for _, item := range out["surfaces"].([]any) {
			sf := item.(map[string]any)
			key, _ := sf["key"].(string)
			res[key] = sf
		}
		return res
	}

	cfg := map[string]any{
		"courses": []map[string]any{{
			"id": "ai", "title": "人工智能技术基础", "shortTitle": "人工智能", "location": "A302",
			"start": "2026-12-17T14:00:00+08:00", "end": "2026-12-17T14:45:00+08:00",
		}},
		"earlyMinutes": 10,
	}

	// 13:52 — inside the 10 minute lead window: widget and live activity appear.
	runWith("2026-12-17T13:52:00+08:00", cfg)
	surfaces := activeSurfaces()
	widget, okW := surfaces["widget"]
	live, okL := surfaces["live"]
	if !okW || !okL {
		for _, ev := range e.events("limit=20") {
			t.Logf("EVENT %v %v %v %v", ev["type"], ev["level"], ev["message"], ev["data"])
		}
		t.Fatalf("expected widget and live surfaces, got keys=%v", keysOf(surfaces))
	}
	if !viewText(live, "A302") || viewText(live, "距下课") {
		t.Fatalf("unexpected pre-class live view")
	}
	if !viewAction(widget, "mark-arrived") {
		t.Fatalf("widget should include 我到了 button during lead window")
	}
	if viewNodeTypeCount(live, "timer") == 0 {
		t.Fatalf("live view should use native timer")
	}

	// Action: mark arrived via device token.
	liveID, _ := live["id"].(string)
	act := e.mustStatus(202, "POST", "/api/v1/actions", deviceTok, map[string]any{
		"surfaceId": liveID, "actionId": "mark-arrived", "params": map[string]string{"courseId": "ai"}, "requestId": "arrive-1",
	})
	if act["triggered"] != true {
		t.Fatalf("arrival action should trigger program: %v", act)
	}
	if _, err := e.svc.ExecuteDueJobs(context.Background(), 10); err != nil {
		t.Fatalf("execute action job: %v", err)
	}
	surfaces = activeSurfaces()
	if !viewText(surfaces["live"], "已到") || viewAction(surfaces["widget"], "mark-arrived") {
		for _, ev := range e.events("limit=20") {
			t.Logf("EVENT %v %v %v %v", ev["type"], ev["level"], ev["message"], ev["data"])
		}
		t.Logf("LIVE=%v", surfaces["live"])
		t.Fatalf("arrival state should show 已到 and hide 我到了")
	}

	// 13:54 — classroom changes to B205; same live activity updates and remembers previous room.
	cfg["courses"] = []map[string]any{{
		"id": "ai", "title": "人工智能技术基础", "shortTitle": "人工智能", "location": "B205",
		"start": "2026-12-17T14:00:00+08:00", "end": "2026-12-17T14:45:00+08:00",
	}}
	runWith("2026-12-17T13:54:00+08:00", cfg)
	surfaces = activeSurfaces()
	live = surfaces["live"]
	if !viewText(live, "B205") || !viewText(live, "原教室 A302") {
		t.Fatalf("classroom change not reflected in live activity")
	}
	if live["version"].(float64) < 2 {
		t.Fatalf("live version should increment on update")
	}

	// 14:00 — class starts: countdown to end.
	runWith("2026-12-17T14:00:00+08:00", nil)
	surfaces = activeSurfaces()
	live = surfaces["live"]
	if !viewText(live, "距下课") {
		t.Fatalf("class start should switch live activity to end countdown")
	}

	// 14:46 — class ends: live activity ends, widget stays active and shows no more classes today.
	runWith("2026-12-17T14:46:00+08:00", nil)
	surfaces = activeSurfaces()
	if _, exists := surfaces["live"]; exists {
		t.Fatalf("live activity surface should be ended after class")
	}
	widget, ok := surfaces["widget"]
	if !ok {
		t.Fatalf("widget should remain active")
	}
	if !viewText(widget, "今日无课") {
		t.Fatalf("widget should show 今日无课 after the last class")
	}
}

func TestCampusScheduleICSSyncFailure(t *testing.T) {
	e := newTestEnv(t)
	agentTok := e.newAgentToken("agent")

	var fail atomic.Bool
	ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:ics-1\r\nSUMMARY:操作系统\r\nLOCATION:C101\r\nDTSTART:20261217T060000Z\r\nDTEND:20261217T064500Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "down", 503)
			return
		}
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte(ics))
	}))
	defer upstream.Close()

	manifest, source := readExample(t, "campus-schedule")
	manifest["source"] = source
	manifest["permissions"] = map[string]any{"http": []string{"127.0.0.1"}, "state": true, "surfaces": true, "secrets": []string{}}
	manifest["triggers"] = []map[string]any{}
	created := e.mustStatus(201, "POST", "/api/v1/programs", agentTok, manifest)
	programID, _ := created["id"].(string)

	runAt := func(iso string) {
		ms, _ := parseISO(iso)
		e.now = ms
		e.mustStatus(202, "POST", "/api/v1/programs/"+programID+"/run", agentTok, map[string]any{
			"payload": map[string]any{"config": map[string]any{
				"icsUrl": upstream.URL + "/cal.ics", "utcOffsetMinutes": 480,
			}},
		})
		if _, err := e.svc.ExecuteDueJobs(context.Background(), 10); err != nil {
			t.Fatalf("execute: %v", err)
		}
	}
	runAt("2026-12-17T13:52:00+08:00")
	surfaces := e.mustStatus(200, "GET", "/api/v1/surfaces?status=active", agentTok, nil)["surfaces"].([]any)
	if len(surfaces) == 0 {
		t.Fatalf("expected surfaces from ICS data")
	}
	widget := surfaces[0].(map[string]any)
	if !viewText(widget, "操作系统") || !viewText(widget, "C101") {
		t.Fatalf("ICS course not parsed into widget")
	}

	fail.Store(true)
	runAt("2026-12-17T13:53:00+08:00")
	surfaces = e.mustStatus(200, "GET", "/api/v1/surfaces?status=active", agentTok, nil)["surfaces"].([]any)
	var widgetOut map[string]any
	for _, item := range surfaces {
		sf := item.(map[string]any)
		if sf["key"] == "widget" {
			widgetOut = sf
		}
	}
	if widgetOut == nil || !viewText(widgetOut, "同步中断") || !viewText(widgetOut, "操作系统") {
		t.Fatalf("sync failure should keep cached course and show 同步中断")
	}
}

func TestGitHubReleaseExample(t *testing.T) {
	e := newTestEnv(t)
	agentTok := e.newAgentToken("agent")
	_, deviceTok := e.pairDevice()

	var status atomic.Int32 // 0 in_progress, 1 failed, 2 success
	var reruns atomic.Int32
	var updated atomic.Value
	updated.Store("2026-12-17T06:00:00Z")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/actions/workflows/release.yml/runs"):
			run := map[string]any{
				"id": 101, "status": "in_progress", "conclusion": nil,
				"html_url": "https://github.com/oines/astral/actions/runs/101", "updated_at": updated.Load().(string),
			}
			switch status.Load() {
			case 1:
				run["status"] = "completed"
				run["conclusion"] = "failure"
			case 2:
				run["status"] = "completed"
				run["conclusion"] = "success"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []any{run}})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/actions/runs/101/jobs"):
			jobs := []map[string]any{
				{"name": "build", "status": "completed", "conclusion": "success", "steps": []any{}},
			}
			switch status.Load() {
			case 0:
				jobs = append(jobs, map[string]any{
					"name": "release", "status": "in_progress", "conclusion": nil,
					"steps": []any{
						map[string]any{"name": "Build binary", "status": "in_progress", "conclusion": nil},
					},
				})
			case 1:
				jobs = append(jobs, map[string]any{
					"name": "release", "status": "completed", "conclusion": "failure",
					"steps": []any{
						map[string]any{"name": "Build binary", "status": "completed", "conclusion": "success"},
						map[string]any{"name": "Run goreleaser", "status": "completed", "conclusion": "failure"},
					},
				})
			default:
				jobs = append(jobs, map[string]any{"name": "release", "status": "completed", "conclusion": "success", "steps": []any{}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jobs": jobs})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/rerun-failed-jobs"):
			reruns.Add(1)
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	manifest, source := readExample(t, "github-release")
	manifest["source"] = source
	manifest["permissions"] = map[string]any{"http": []string{"127.0.0.1"}, "state": true, "surfaces": true, "secrets": []string{}}
	created := e.mustStatus(201, "POST", "/api/v1/programs", agentTok, manifest)
	programID, _ := created["id"].(string)

	run := func() {
		t.Helper()
		e.mustStatus(202, "POST", "/api/v1/programs/"+programID+"/run", agentTok, map[string]any{
			"payload": map[string]any{"config": map[string]any{
				"repo": "oines/astral", "workflow": "release.yml", "apiBaseUrl": upstream.URL, "tokenSecret": "",
			}},
		})
		if _, err := e.svc.ExecuteDueJobs(context.Background(), 10); err != nil {
			t.Fatalf("execute: %v", err)
		}
	}
	onlySurface := func() map[string]any {
		t.Helper()
		out := e.mustStatus(200, "GET", "/api/v1/surfaces?status=active", agentTok, nil)["surfaces"].([]any)
		if len(out) != 1 {
			t.Fatalf("expected 1 active surface, got %d", len(out))
		}
		return out[0].(map[string]any)
	}

	run()
	actSurfaces := e.mustStatus(200, "GET", "/api/v1/surfaces?status=active", agentTok, nil)["surfaces"].([]any)
	if len(actSurfaces) != 1 {
		for _, ev := range e.events("limit=20") {
			t.Logf("EVENT %v %v %v %v", ev["type"], ev["level"], ev["message"], ev["data"])
		}
	}
	sf := onlySurface()
	if sf["title"] != "astral" {
		t.Fatalf("unexpected title: %v", sf["title"])
	}
	if !viewText(sf, "release · Build binary") || !viewText(sf, "Jobs 1/2") {
		t.Fatalf("in-progress view missing stage or job count")
	}
	if !strings.Contains(fmt.Sprint(sf["presentations"]), "live_activity") {
		t.Fatalf("release surface should include live_activity")
	}

	// Failed state with failing job/step and retry button.
	status.Store(1)
	updated.Store("2026-12-17T06:05:00Z")
	run()
	sf = onlySurface()
	if !viewText(sf, "失败") || !viewText(sf, "release · Run goreleaser") || !viewAction(sf, "retry-failed") {
		t.Fatalf("failed view missing failure info or retry button")
	}
	if !viewText(sf, "查看日志") {
		t.Fatalf("failed view should include log link")
	}
	surfaceID, _ := sf["id"].(string)
	versionBefore := sf["version"]

	// Retrying failed jobs calls GitHub and does not churn the surface version when state is unchanged.
	e.mustStatus(202, "POST", "/api/v1/actions", deviceTok, map[string]any{
		"surfaceId": surfaceID, "actionId": "retry-failed", "requestId": "retry-1",
	})
	if _, err := e.svc.ExecuteDueJobs(context.Background(), 10); err != nil {
		t.Fatalf("execute retry: %v", err)
	}
	if reruns.Load() != 1 {
		t.Fatalf("expected 1 rerun request, got %d", reruns.Load())
	}
	sf = onlySurface()
	if sf["version"] != versionBefore {
		t.Fatalf("unchanged failure state should keep version, got %v -> %v", versionBefore, sf["version"])
	}

	// Success ends the card.
	status.Store(2)
	updated.Store("2026-12-17T06:10:00Z")
	run()
	active := e.mustStatus(200, "GET", "/api/v1/surfaces?status=active", agentTok, nil)["surfaces"].([]any)
	for _, item := range active {
		if item.(map[string]any)["id"] == surfaceID {
			t.Fatalf("surface should be ended after successful release")
		}
	}
}

func keysOf(m map[string]map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func parseISO(s string) (int64, error) {
	return model.ParseTime(s)
}
