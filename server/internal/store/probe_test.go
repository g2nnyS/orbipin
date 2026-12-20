package store

import (
	"context"
	"testing"
	"time"
)

func TestQueueProbe(t *testing.T) {
	p := pgDirectory(t)
	p.pool.SetMaxOpenConns(1)
	workspace, _ := account(t, p)
	ctx := t.Context()
	program, err := workspace.CreateProgram(CreateProgramData{Name: "health", Enabled: true})
	mustPG(t, err)
	now := time.Now()
	check := func(at time.Time, want bool) {
		t.Helper()
		got, err := p.QueueBacklogged(ctx, at)
		mustPG(t, err)
		if got != want {
			t.Fatalf("queue backlog = %v, want %v", got, want)
		}
		var visible int
		mustPG(t, p.pool.QueryRow("SELECT count(*) FROM programs").Scan(&visible))
		if visible != 0 {
			t.Fatal("readiness scope survived pool reuse")
		}
	}
	check(now, false)
	_, _, err = workspace.EnqueueJob(EnqueueJobData{
		Kind: "manual", IdempotencyKey: "health", ProgramID: program.ID, RunAtMs: now.UnixMilli(),
	})
	mustPG(t, err)
	check(now.Add(time.Minute), false)
	check(now.Add(2*time.Minute), true)
	_, err = workspace.ClaimDueJobs(now.UnixMilli(), time.Minute.Milliseconds(), 1)
	mustPG(t, err)
	check(now.Add(2*time.Minute), false)
	check(now.Add(3*time.Minute), true)

	ended, cancel := context.WithCancel(ctx)
	cancel()
	// A failed probe must never report an empty queue as a healthy database.
	if _, err := p.QueueBacklogged(ended, now); err == nil {
		t.Fatal("cancelled query was reported healthy")
	}
}

func TestQueueProbeImmediatePushThreshold(t *testing.T) {
	p := pgDirectory(t)
	account, _ := account(t, p)
	now := time.Now()
	_, err := account.db.Exec(`INSERT INTO devices(id,name,platform,created_at) VALUES('phone','phone','ios',0)`)
	mustPG(t, err)
	_, err = account.db.Exec(`INSERT INTO surfaces(id,title,view,created_at,updated_at,card_id)
		SELECT n::text,'title','{}',0,0,'test' FROM generate_series(1,100) n`)
	mustPG(t, err)
	_, err = account.db.Exec(`INSERT INTO delivery_queue(surface_id,device_id,channel,due)
		SELECT id,'phone','widget',CASE WHEN id='100' THEN ?::bigint ELSE 0 END FROM surfaces`, now.Add(time.Minute).UnixMilli())
	mustPG(t, err)
	lag, err := p.QueueBacklogged(t.Context(), now)
	mustPG(t, err)
	if lag {
		t.Fatal("99 immediate pushes and a future retry are not a backlog")
	}
	lag, err = p.QueueBacklogged(t.Context(), now.Add(time.Minute))
	mustPG(t, err)
	if !lag {
		t.Fatal("missed the 100th due push")
	}
}
