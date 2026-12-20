package store

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
)

func TestPostgresProgramLimitsAreTransactional(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	interval := TriggerSpec{Kind: "interval", Enabled: true, Config: map[string]any{"everySeconds": MinIntervalSeconds}}
	rapid := TriggerSpec{Kind: "interval", Enabled: true, Config: map[string]any{"everySeconds": MinIntervalSeconds - 1}}
	if _, err := a.CreateProgram(CreateProgramData{Name: "fast", Triggers: []TriggerSpec{rapid}}); !errors.Is(err, ErrIntervalLimit) {
		t.Fatalf("rapid interval accepted: %v", err)
	}
	many := make([]TriggerSpec, MaxTriggers+1)
	if _, err := a.CreateProgram(CreateProgramData{Name: "many", Triggers: many}); !errors.Is(err, ErrTriggerLimit) {
		t.Fatalf("trigger quota: %v", err)
	}
	schedule := []TriggerSpec{interval, {Kind: "cron", Enabled: true, Config: map[string]any{"expr": "0 8 * * *"}}}
	for len(schedule) < MaxSchedules {
		schedule = append(schedule, interval)
	}
	program, err := a.CreateProgram(CreateProgramData{Name: "plan", Enabled: true, Triggers: schedule})
	mustPG(t, err)
	_, err = a.UpdateProgram(program.ID, UpdateProgramData{Triggers: &schedule})
	mustPG(t, err)
	over := append(schedule, interval)
	renamed := "different"
	if _, err := a.UpdateProgram(program.ID, UpdateProgramData{Triggers: &over, Name: &renamed}); !errors.Is(err, ErrScheduleLimit) {
		t.Fatalf("schedule quota: %v", err)
	}
	unchanged, err := a.GetProgramDetail(program.ID)
	mustPG(t, err)
	if unchanged.Name != program.Name || len(unchanged.Triggers) != MaxSchedules {
		t.Fatal("rejected update was partially committed")
	}

	var wg sync.WaitGroup
	for range MaxPrograms + 1 {
		wg.Go(func() {
			if _, err := a.CreateProgram(CreateProgramData{Name: NewID("prog")}); err != nil && !errors.Is(err, ErrProgramLimit) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	programs, err := a.ListPrograms()
	mustPG(t, err)
	if len(programs) != MaxPrograms {
		t.Fatalf("concurrent quota: %d", len(programs))
	}
	b, _ := account(t, p)
	_, err = b.CreateProgram(CreateProgramData{Name: program.Name, Enabled: true, Triggers: schedule})
	mustPG(t, err)
}

func TestPostgresQueueCapPreservesRetriesAndAdvancesSchedule(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	slot := int64(100)
	program, err := a.CreateProgram(CreateProgramData{Name: "run", Enabled: true, Triggers: []TriggerSpec{{Kind: "interval", Enabled: true, NextRunAtMs: &slot, Config: map[string]any{"everySeconds": MinIntervalSeconds}}}})
	mustPG(t, err)
	job := func() EnqueueJobData {
		return EnqueueJobData{ProgramID: program.ID, IdempotencyKey: NewID("req"), Kind: "manual", RunAtMs: slot}
	}
	initial := job()
	original, _, err := a.EnqueueJob(initial)
	mustPG(t, err)
	first := claimJobs(t, a, slot, 1)[0]
	for range MaxQueuedJobs - 2 {
		_, _, err = a.EnqueueJob(job())
		mustPG(t, err)
	}
	if _, err := a.EnqueueActions([]EnqueueJobData{job(), job()}); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("partial batch accepted: %v", err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, _, err := a.EnqueueJob(job()); err != nil && !errors.Is(err, ErrQueueFull) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var count int
	mustPG(t, a.db.QueryRow("SELECT count(*) FROM jobs").Scan(&count))
	if count != MaxQueuedJobs {
		t.Fatalf("queue size %d", count)
	}
	if id, created, err := a.EnqueueJob(initial); err != nil || created || id != original {
		t.Fatalf("lost duplicate at capacity: %v", err)
	}
	overflow := job()
	overflow.TriggerID = &program.Triggers[0].ID
	overflow.Kind = "trigger"
	for range 2 {
		mustPG(t, a.AdvanceSchedule(overflow, slot, slot+300_000))
	}
	due, err := a.DueScheduleTriggers(slot)
	mustPG(t, err)
	skipped, err := a.ListEvents(model.EventFilter{Type: "job.skipped"})
	mustPG(t, err)
	if len(due) != 0 || len(skipped) != 1 {
		t.Fatal("blocked schedule fired repeatedly")
	}
	mustPG(t, a.SkipAttempt(first, "completed"))
	_, _, err = a.EnqueueJob(job())
	mustPG(t, err)
}

func TestPostgresStateLimitsUseFinalSerializedSize(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	program, err := a.CreateProgram(CreateProgramData{Name: "state", Enabled: true})
	mustPG(t, err)
	values := StateChanges{}
	for i := range MaxStateKeys {
		values[fmt.Sprint(i)] = []byte("null")
	}
	queueTestJob(t, a, program.ID)
	job := claimJobs(t, a, 100, 1)[0]
	def, err := a.LoadExecution(job)
	mustPG(t, err)
	mustPG(t, a.CommitExecution(job, def.VersionID, values, nil))
	queueTestJob(t, a, program.ID)
	job = claimJobs(t, a, 100, 1)[0]
	if err := a.CommitExecution(job, def.VersionID, StateChanges{"added": []byte("true")}, nil); !errors.Is(err, ErrStateKeys) {
		t.Fatalf("key budget: %v", err)
	}
	replacement := StateChanges{"0": nil, "added": []byte("true")}
	mustPG(t, a.CommitExecution(job, def.VersionID, replacement, nil))
	state, err := a.StateList(program.ID, "")
	mustPG(t, err)
	if len(state) != MaxStateKeys || state["0"] != nil || string(state["added"]) != "true" {
		t.Fatal("delete-and-replace was not atomic")
	}

	second, err := a.CreateProgram(CreateProgramData{Name: "bytes", Enabled: true})
	mustPG(t, err)
	queueTestJob(t, a, second.ID)
	job = claimJobs(t, a, 100, 1)[0]
	def, err = a.LoadExecution(job)
	mustPG(t, err)
	// Four one-byte keys plus four JSON strings total exactly 1 MiB.
	data := StateChanges{}
	for _, k := range []string{"a", "b", "c", "d"} {
		data[k] = []byte(`"` + strings.Repeat("x", MaxStateBytes/4-3) + `"`)
	}
	mustPG(t, a.CommitExecution(job, def.VersionID, data, nil))
	queueTestJob(t, a, second.ID)
	job = claimJobs(t, a, 100, 1)[0]
	over := []byte(`"é` + strings.Repeat("x", MaxStateBytes/4-4) + `"`)
	if err := a.CommitExecution(job, def.VersionID, StateChanges{"d": over}, nil); !errors.Is(err, ErrStateBytes) {
		t.Fatalf("byte budget: %v", err)
	}
	before, ok, err := a.StateGet(second.ID, "d")
	if err != nil || !ok || string(before) != string(data["d"]) {
		t.Fatal("rejected update changed state")
	}
	mustPG(t, a.CommitExecution(job, def.VersionID, StateChanges{"c": nil, "d": over}, nil))
}

func TestPostgresSurfaceCapIncludesHistoryAndRollsBackState(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	program, err := a.CreateProgram(CreateProgramData{Name: "surfaces", Enabled: true})
	mustPG(t, err)
	_, err = a.db.Exec(`INSERT INTO surfaces (id,title,view,status,created_at,updated_at,card_id)
        SELECT 'past-'||n,'Old','{}','ended',1,1,'card-'||n FROM generate_series(1,?::integer) n`, MaxSurfaces-1)
	mustPG(t, err)
	change := func(key string) SurfaceChange {
		return SurfaceChange{Surface: model.Surface{
			ID: NewID("sf"), Key: &key, ProgramID: &program.ID, Status: "active", View: []byte("{}"), Version: 1, Cycle: 1,
			CreatedAt: model.FormatMs(100), UpdatedAt: model.FormatMs(100),
		}}
	}
	queueTestJob(t, a, program.ID)
	job := claimJobs(t, a, 100, 1)[0]
	def, err := a.LoadExecution(job)
	mustPG(t, err)
	one, two := change("one"), change("two")
	if err := a.CommitExecution(job, def.VersionID, StateChanges{"written": []byte("1")}, []SurfaceChange{one, two}); !errors.Is(err, ErrSurfaceLimit) {
		t.Fatalf("surface budget: %v", err)
	}
	if _, ok, err := a.StateGet(program.ID, "written"); err != nil || ok {
		t.Fatal("partial state leaked")
	}
	if sf, err := a.FindSurface(&program.ID, "one"); err != nil || sf != nil {
		t.Fatal("partial surface leaked")
	}
	mustPG(t, a.CommitExecution(job, def.VersionID, nil, []SurfaceChange{one}))
	if err := a.CommitSurfaces([]SurfaceChange{two}); !errors.Is(err, ErrSurfaceLimit) {
		t.Fatalf("direct publication bypassed cap: %v", err)
	}
	one.PreviousVersion = 1
	one.Surface.Version = 2
	one.Surface.Title = "Updated"
	mustPG(t, a.CommitSurfaces([]SurfaceChange{one}))
	if sf, err := a.FindSurface(&program.ID, "one"); err != nil || sf == nil || sf.Title != "Updated" {
		t.Fatal("existing key stopped updating")
	}
	if old, err := a.GetSurface("past-1"); err != nil || old.Status != "ended" {
		t.Fatal("history was evicted")
	}
}
