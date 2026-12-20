package store

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
)

func executionDB(t *testing.T, path string) *Store {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func queueTestJob(t *testing.T, db *Store, programID string) string {
	t.Helper()
	id, created, err := db.EnqueueJob(EnqueueJobData{
		ProgramID: programID, Kind: "manual", IdempotencyKey: NewID("key"), RunAtMs: 100,
	})
	if err != nil || !created {
		t.Fatalf("enqueue: %v", err)
	}
	return id
}

func claimJobs(t *testing.T, db *Store, now int64, want int) []model.Job {
	t.Helper()
	jobs, err := db.ClaimDueJobs(now, 1000, 4)
	if err != nil || len(jobs) != want {
		t.Fatalf("claimed %v, want %d jobs: %v", jobs, want, err)
	}
	return jobs
}

func TestLeasesReserveOneJobPerProgramAndFenceStaleOwners(t *testing.T) {
	db := executionDB(t, filepath.Join(t.TempDir(), "jobs.db"))
	p1, err := db.CreateProgram(CreateProgramData{Name: "first", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := db.CreateProgram(CreateProgramData{Name: "second", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	a := queueTestJob(t, db, p1.ID)
	b := queueTestJob(t, db, p1.ID)
	c := queueTestJob(t, db, p2.ID)
	claimed := claimJobs(t, db, 100, 2)
	if claimed[0].ID != a || claimed[1].ID != c {
		t.Fatalf("wrong jobs: %v", claimed)
	}
	claimJobs(t, db, 101, 0)
	def, err := db.LoadExecution(claimed[0])
	if err != nil {
		t.Fatal(err)
	}
	newer := claimJobs(t, db, 1100, 2)
	if newer[0].ID != a || newer[0].Attempts != 2 {
		t.Fatalf("wrong recovery: %v", newer)
	}
	stale := claimed[0]
	for _, err := range []error{
		db.BeginExternalWrite(stale, def.VersionID),
		db.CommitExecution(stale, def.VersionID, nil, nil),
		db.FailAttempt(stale, 2000, "stale"),
		db.SkipAttempt(stale, "stale"),
	} {
		if !errors.Is(err, ErrAttemptSuperseded) {
			t.Fatalf("old attempt was not fenced: %v", err)
		}
	}
	if err := db.CommitExecution(newer[0], def.VersionID, nil, nil); err != nil {
		t.Fatal(err)
	}
	ready := claimJobs(t, db, 1101, 1)
	if ready[0].ID != b {
		t.Fatal("next job was lost")
	}
}

func TestCommitRollsBackOnSurfaceConflictAndRejectsOldVersions(t *testing.T) {
	db := executionDB(t, filepath.Join(t.TempDir(), "jobs.db"))
	p, err := db.CreateProgram(CreateProgramData{Name: "first", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	queueTestJob(t, db, p.ID)
	job := claimJobs(t, db, 100, 1)[0]
	def, err := db.LoadExecution(job)
	if err != nil {
		t.Fatal(err)
	}
	changes := StateChanges{"n": []byte("1")}
	conflict := SurfaceChange{Surface: model.Surface{ID: "gone", ProgramID: &p.ID}, PreviousVersion: 1}
	if err := db.CommitExecution(job, def.VersionID, changes, []SurfaceChange{conflict}); !errors.Is(err, ErrSurfaceConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if _, ok, err := db.StateGet(p.ID, "n"); ok || err != nil {
		t.Fatalf("state survived rollback: %v %v", ok, err)
	}
	if _, err := db.LoadExecution(job); err != nil {
		t.Fatalf("job was closed: %v", err)
	}
	source := "export function run(){}"
	if _, err := db.UpdateProgram(p.ID, UpdateProgramData{Source: &source}); err != nil {
		t.Fatal(err)
	}
	if err := db.CommitExecution(job, def.VersionID, changes, nil); !errors.Is(err, ErrProgramChanged) {
		t.Fatalf("old version committed: %v", err)
	}
	if err := db.BeginExternalWrite(job, def.VersionID); !errors.Is(err, ErrProgramChanged) {
		t.Fatalf("old version began a write: %v", err)
	}
	if err := db.FailAttempt(job, 200, "version changed"); err != nil {
		t.Fatal(err)
	}
	requeued := claimJobs(t, db, 200, 1)[0]
	next, err := db.LoadExecution(requeued)
	if err != nil || requeued.ID != job.ID || next.Source != source || next.VersionID == def.VersionID {
		t.Fatalf("retry did not pick up the new version: %v %v", next, err)
	}
	enabled := false
	if _, err := db.UpdateProgram(p.ID, UpdateProgramData{Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	if err := db.CommitExecution(requeued, next.VersionID, changes, nil); !errors.Is(err, ErrProgramDisabled) {
		t.Fatalf("disabled program committed: %v", err)
	}
	if err := db.BeginExternalWrite(requeued, next.VersionID); !errors.Is(err, ErrProgramDisabled) {
		t.Fatalf("disabled program began a write: %v", err)
	}
	if _, ok, err := db.StateGet(p.ID, "n"); ok || err != nil {
		t.Fatalf("stale state leaked: %v %v", ok, err)
	}
}

func TestExternalWriteMarkerSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.db")
	db := executionDB(t, path)
	p, err := db.CreateProgram(CreateProgramData{Name: "first", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	queueTestJob(t, db, p.ID)
	job := claimJobs(t, db, 100, 1)[0]
	def, err := db.LoadExecution(job)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.BeginExternalWrite(job, def.VersionID); err != nil {
		t.Fatal(err)
	}
	if err := db.FailAttempt(job, 500, "unsafe"); !errors.Is(err, ErrExternalWritePending) {
		t.Fatalf("unexpected retry: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = executionDB(t, path)
	replacement := claimJobs(t, db, 1100, 1)[0]
	if _, err := db.LoadExecution(replacement); !errors.Is(err, ErrExternalWritePending) {
		t.Fatalf("replayed external write: %v", err)
	}
	if err := db.FailAttempt(replacement, 0, "uncertain result"); err != nil {
		t.Fatal(err)
	}
	claimJobs(t, db, 2200, 0)
}
