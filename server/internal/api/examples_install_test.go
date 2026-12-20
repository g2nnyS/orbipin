package api_test

import (
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

const examplePath = "/api/v1/examples/"

func TestExamplesRequireManagementAndOnlyAcceptCatalogSelections(t *testing.T) {
	e := newTestEnv(t)
	_, device := e.pairDevice()
	agent := e.newAgentToken("agent")
	const path = examplePath + "counter"
	const body = `{"language":"en"}`
	e.mustStatus(401, "POST", path, "", body)
	e.mustStatus(403, "POST", path, device, body)
	e.mustStatus(403, "POST", path, agent, body)
	for _, input := range []string{`{}`, `{"language":"ja"}`, `{"language":"en","source":"replacement"}`, `{"language":2}`} {
		if code := errCode(e.mustStatus(400, "POST", path, testAdminToken, input)); code != "invalid_language" {
			t.Fatal(code)
		}
	}
	e.mustStatus(404, "POST", examplePath+"other", testAdminToken, body)
	if programs, err := e.store.ListPrograms(); err != nil || len(programs) != 0 {
		t.Fatal(programs, err)
	}
}

func TestExamplesInstallAndRestart(t *testing.T) {
	for _, name := range []string{"focus", "counter", "checklist"} {
		t.Run(name, func(t *testing.T) {
			e := newTestEnv(t)
			install := func(status int, lang string) map[string]any {
				t.Helper()
				return e.mustStatus(status, "POST", examplePath+name, testAdminToken, map[string]string{"language": lang})
			}
			first := install(202, "en")
			pid, job := first["programId"].(string), first["jobId"].(string)
			e.restart()
			if again := install(202, "zh"); again["jobId"] != job || again["programId"] != pid {
				t.Fatalf("duplicate queued job: %v", again)
			}
			executePending(t, e)
			active := func() model.Surface {
				t.Helper()
				items, err := e.store.ActiveSurfacesForProgram(pid)
				if err != nil || len(items) != 1 {
					t.Fatal("expected one active card", err, e.events("programId="+pid))
				}
				return items[0]
			}
			initial := active()
			if initial.Key == nil || *initial.Key != name {
				t.Fatalf("wrong example key: %v", initial.Key)
			}
			if again := install(200, "zh"); again["jobId"] != nil || again["programId"] != pid {
				t.Fatal("restarted a visible example")
			}
			if n, err := e.svc.ExecuteDueJobs(t.Context(), 10); n != 0 || err != nil {
				t.Fatal("extra work", n, err)
			}
			if name == "focus" {
				e.now += (26 * time.Minute).Milliseconds()
				second := install(202, "zh")
				if second["programId"] != pid || second["jobId"] == job {
					t.Fatal("incorrect timer restart")
				}
				if err := e.svc.EnqueueDue(t.Context()); err != nil {
					t.Fatal(err)
				}
				executePending(t, e)
				sf := active()
				if sf.ID != initial.ID || sf.Title != initial.Title || sf.Cycle <= initial.Cycle || sf.ExpiresAt <= initial.ExpiresAt {
					t.Fatal("timer restart lost identity, language, or cycle")
				}
			} else {
				action, params := "increment", map[string]string{}
				if name == "checklist" {
					action = "toggle"
					params["item"] = "keys"
				}
				e.mustStatus(202, "POST", "/api/v1/surfaces/"+initial.ID+"/actions", testAdminToken, map[string]any{"actionId": action, "params": params})
				executePending(t, e)
				next := active()
				if next.ID != initial.ID || next.Version <= initial.Version || string(next.View) == string(initial.View) {
					t.Fatal("button did not update example")
				}
				install(200, "en")
				if active().Version != next.Version {
					t.Fatal("progress reset")
				}
			}
			path := "/api/v1/cards/" + initial.CardID
			e.mustStatus(200, "PATCH", path, testAdminToken, `{"paused":true}`)
			if code := errCode(install(409, "en")); code != "card_paused" {
				t.Fatal(code)
			}
			if code := errCode(e.mustStatus(409, "DELETE", path, testAdminToken, nil)); code != "program_card" {
				t.Fatal(code)
			}
			e.mustStatus(204, "DELETE", "/api/v1/programs/"+pid, testAdminToken, nil)
			e.mustStatus(404, "GET", "/api/v1/surfaces/"+initial.ID, testAdminToken, nil)

			if n, err := e.svc.ExecuteDueJobs(t.Context(), 10); n != 0 || err != nil {
				t.Fatal("queued hidden example", n, err)
			}
		})
	}
}

func TestExamplesNeverRunReplacementSource(t *testing.T) {
	e := newTestEnv(t)
	const path = examplePath + "counter"
	const input = `{"language":"zh"}`
	initial := e.mustStatus(202, "POST", path, testAdminToken, input)
	pid := initial["programId"].(string)
	program := "/api/v1/programs/" + pid
	e.mustStatus(200, "PATCH", program, testAdminToken, `{"enabled":false}`)
	if code := errCode(e.mustStatus(409, "POST", path, testAdminToken, input)); code != "program_disabled" {
		t.Fatal(code)
	}
	e.mustStatus(200, "PUT", program, testAdminToken, map[string]any{"source": counterSource, "enabled": true})
	if code := errCode(e.mustStatus(409, "POST", path, testAdminToken, input)); code != "name_taken" {
		t.Fatal(code)
	}
	executePending(t, e)
	if job, err := e.store.GetJob(initial["jobId"].(string)); err != nil || job == nil || job.Status != "skipped" {
		t.Fatal("intervening edit was allowed to execute", err)
	}
	if items, err := e.store.ActiveSurfacesForProgram(pid); err != nil || len(items) != 0 {
		t.Fatal("replacement published", err)
	}
}
