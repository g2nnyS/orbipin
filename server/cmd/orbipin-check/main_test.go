package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

func writeFile(t *testing.T, name, value string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func runOK(t *testing.T, input string, args ...string) (string, string, []model.Surface) {
	t.Helper()
	var out, logs bytes.Buffer
	if err := run(t.Context(), args, strings.NewReader(input), &out, &logs); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Surfaces []model.Surface `json:"surfaces"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Surfaces == nil {
		t.Fatalf("unexpected output %s", out.String())
	}
	return out.String(), logs.String(), got.Surfaces
}

func TestJSONAndSnapshot(t *testing.T) {
	const doc = `{"version":2,"root":{"type":"text","text":"Hello"}}`
	for _, source := range []string{doc, `{"title":"Test","view":` + doc + `}`, `{"surfaces":[{"title":"Test","view":` + doc + `}]}`} {
		raw, _, rows := runOK(t, source, "-")
		if len(rows) != 1 || rows[0].ID == "" || rows[0].Version != 1 || rows[0].Status != "active" {
			t.Fatal(raw)
		}
		copy, _, _ := runOK(t, raw, "-")
		if copy != raw {
			t.Fatal("snapshot changed")
		}
	}
}

func TestScriptWithFixture(t *testing.T) {
	f := writeFile(t, "fixture.json", `{"now":"2026-01-01T00:00:00Z","state":{"n":5},"event":{"type":"action","payload":{"actionId":"inc","params":{"step":"2"}}},"http":[{"url":"https://example.invalid/read","body":"mock"}]}`)
	program := `export function run(ctx){
  const count=orbipin.state.get("n")+Number(ctx.event.payload.params.step);
  const response=orbipin.fetch("https://example.invalid/read");
  orbipin.log("test log",{count});
  orbipin.surface.publish({title:ctx.trigger.kind,presentations:["widget","live_activity"],view:{version:2,root:{type:"text",text:response.body+count}}});
 }`
	raw, logs, rows := runOK(t, program, "--fixture", f, "-")
	if len(rows) != 1 || rows[0].Title != "action" || rows[0].CreatedAt != "2026-01-01T00:00:00Z" || !strings.Contains(raw, "mock7") || strings.Contains(raw, "test log") || !strings.Contains(logs, "test log") {
		t.Fatal(raw, logs)
	}
}

func TestOfflinePermissionsAndLimits(t *testing.T) {
	var hits atomic.Int32
	svr := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer svr.Close()
	manifest := writeFile(t, "manifest.json", `{"permissions":{"http":["127.0.0.1"],"state":false,"secrets":["API_KEY"]}}`)
	t.Setenv("API_KEY", "ambient")
	for _, tc := range []struct{ in, match string }{
		{`{"version":2,"root":{"type":"bad"}}`, "type"},
		{`{"version":2}{}`, "invalid"},
		{`export function run(ctx){orbipin.state.set("a",1)}`, "state permission"},
		{`export function run(ctx){orbipin.secret("API_KEY")}`, "credential"},
		{`export function run(ctx){orbipin.fetch("` + svr.URL + `")}`, "offline HTTP response"},
		{`export function run(ctx){for (let i=0;i<18;i++) orbipin.log("many")}`, "limit"},
		{`export function run(ctx){orbipin.surface.publish({title:"a",view:{version:2,root:{type:"text",text:"staged"}}});throw Error("stop")}`, "stop"},
	} {
		var out, logs bytes.Buffer
		args := []string{"--manifest", manifest, "-"}
		if tc.in[0] == '{' {
			args = []string{"-"}
		}
		err := run(t.Context(), args, strings.NewReader(tc.in), &out, &logs)
		if err == nil || !strings.Contains(err.Error(), tc.match) || out.Len() != 0 {
			t.Errorf("%s: %v", tc.in, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatal("real network call")
	}
}
func TestDeadlinesAndHelp(t *testing.T) {
	for _, script := range []string{"while(true){} export function run(ctx){}", "export function run(ctx){while(true){}}"} {
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
		err := run(ctx, []string{"-"}, strings.NewReader(script), &bytes.Buffer{}, &bytes.Buffer{})
		cancel()
		if err == nil || !strings.Contains(err.Error(), "deadline") {
			t.Fatalf("want timeout, got %v", err)
		}
	}
	if err := run(t.Context(), []string{"--help"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); !errors.Is(err, flag.ErrHelp) {
		t.Fatal(err)
	}
}
