package store

import (
	"errors"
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
