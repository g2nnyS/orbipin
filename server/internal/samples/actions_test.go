//go:build !orbipin_check

package samples_test

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/samples"
	"github.com/orbipin/orbipin/server/internal/store"
)

// Exercise the same action triggers and persisted state as a device. A
// preview alone cannot verify that an action mutates the right surface.
func TestStarterActions(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "starters.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	push, err := apns.New(apns.Config{})
	if err != nil {
		t.Fatal(err)
	}
	s := core.New(db, bus.New(), push, runtime.New(), "")
	clock := time.Now().UTC().Truncate(time.Millisecond)
	s.Clock = func() int64 { return clock.UnixMilli() }

	run := func(jobID string) {
		t.Helper()
		n, err := s.ExecuteDueJobs(t.Context(), 1)
		if err != nil || n != 1 {
			t.Fatalf("%d jobs executed: %v", n, err)
		}
		job, err := db.GetJob(jobID)
		if err != nil || job == nil || job.Status != "done" {
			t.Fatalf("starter job %+v: %v", job, err)
		}
	}
	add := func(id string) *model.Surface {
		t.Helper()
		def, _ := samples.Lookup(id, "en")
		p, err := s.CreateProgram(def)
		if err != nil {
			t.Fatal(err)
		}
		job, err := s.ManualRun(p.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		run(job)
		sf, err := db.FindSurface(&p.ID, id)
		if err != nil || sf == nil {
			t.Fatalf("missing %s: %v", id, err)
		}
		return sf
	}
	tap := func(sf *model.Surface, id string, params map[string]string) *model.Surface {
		t.Helper()
		_, jobs, triggered, err := s.SubmitAction("", core.ActionRequest{SurfaceID: sf.ID, ActionID: id, Params: params})
		if err != nil || !triggered || len(jobs) != 1 {
			t.Fatalf("action %s: %v jobs, %v", id, jobs, err)
		}
		run(jobs[0])
		updated, err := db.GetSurface(sf.ID)
		if err != nil {
			t.Fatal(err)
		}
		return updated
	}

	focus := add("focus")
	if until, err := model.ParseTime(focus.ExpiresAt); err != nil || until != clock.Add(25*time.Minute).UnixMilli() {
		t.Fatal("timer has incorrect duration")
	}
	if stale := tap(focus, "stop", map[string]string{"until": "2025-05-01T12:00:00Z"}); stale.Status != "active" {
		t.Fatal("stale tap ended current session")
	}
	if ended := tap(focus, "stop", map[string]string{"until": focus.ExpiresAt}); ended.Status != "ended" {
		t.Fatal("timer did not end")
	}
	job, err := s.ManualRun(*focus.ProgramID, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(job)
	if restarted, err := db.GetSurface(focus.ID); err != nil || restarted.Status != "active" {
		t.Fatal("timer did not restart")
	}
	clock = clock.Add(25 * time.Minute)
	if err := s.EnqueueDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if sf, err := db.GetSurface(focus.ID); err != nil || sf.Status != "ended" {
		t.Fatal("timer failed to expire")
	}

	count := add("counter")
	for _, action := range []string{"increment", "increment", "reset"} {
		count = tap(count, action, nil)
	}
	if v, ok, err := db.StateGet(*count.ProgramID, "count"); err != nil || !ok || string(v) != "0" {
		t.Fatal("counter did not reset")
	}
	if sf := tap(count, "increment", nil); !bytes.Contains(sf.View, []byte(`"text":"1"`)) {
		t.Fatal("counter did not display incremented value")
	}

	list := add("checklist")
	for _, item := range []string{"keys", "wallet", "phone"} {
		list = tap(list, "toggle", map[string]string{"item": item})
	}
	if !bytes.Contains(list.View, []byte("All set")) {
		t.Fatal("missing completion state")
	}
	undone := tap(list, "toggle", map[string]string{"item": "wallet"})
	if !bytes.Contains(undone.View, []byte("2 / 3")) {
		t.Fatal("item did not toggle off")
	}
}
