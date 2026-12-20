package store

import (
	"errors"
	"sync"
	"testing"

	"github.com/orbipin/orbipin/server/internal/billing"
	"github.com/orbipin/orbipin/server/internal/model"
)

func TestPostgresConcurrentExampleInstallation(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	b, _ := account(t, p)
	d := CreateProgramData{Name: "starter-count", Source: "fixed", Enabled: true, Permissions: model.DefaultPermissions()}
	now := model.NowMs()
	results := make([]ExampleInstallation, 6)
	var group sync.WaitGroup
	for i := range results {
		group.Go(func() {
			var err error
			results[i], err = a.InstallExample(d, "translated", now)
			if err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	created := 0
	for _, r := range results {
		if r.Created {
			created++
		}
		if r.ProgramID == "" || r.JobID == "" || r.ProgramID != results[0].ProgramID || r.JobID != results[0].JobID {
			t.Fatal("expected a single program and job")
		}
	}
	if created != 1 {
		t.Fatalf("created %d programs", created)
	}
	second, err := b.InstallExample(d, "translated", now)
	mustPG(t, err)
	if !second.Created || second.ProgramID == results[0].ProgramID || second.JobID == results[0].JobID {
		t.Fatal("example leaked between accounts")
	}
	claimJobs(t, a, now, 1)
	claimJobs(t, b, now, 1)
}

func TestExampleInstallRollsBackAtQuota(t *testing.T) {
	d := CreateProgramData{Name: "starter-count", Source: "fixed", Enabled: true}
	p := pgDirectory(t)
	a, _ := account(t, p)
	other, err := a.CreateProgram(CreateProgramData{Name: "first", Enabled: true})
	mustPG(t, err)
	for range MaxQueuedJobs {
		queueTestJob(t, a, other.ID)
	}
	if _, err := a.InstallExample(d, "translated", model.NowMs()); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("queue full: %v", err)
	}
	programs, err := a.ListPrograms()
	mustPG(t, err)
	if len(programs) != 1 || programs[0].ID != other.ID {
		t.Fatal("orphaned program after failed job enqueue")
	}
	for range MaxPrograms - 1 {
		_, err = a.CreateProgram(CreateProgramData{Name: NewID("other"), Enabled: true})
		mustPG(t, err)
	}
	if _, err := a.InstallExample(d, "translated", model.NowMs()); !errors.Is(err, ErrProgramLimit) {
		t.Fatalf("program limit: %v", err)
	}
	policy, err := billing.NewWidgetPolicy("0", "", nil)
	mustPG(t, err)
	p.UseWidgetPolicy(policy)
	b, _ := account(t, p)
	if _, err := b.InstallExample(d, "translated", model.NowMs()); !errors.Is(err, billing.ErrWidgetLimit) {
		t.Fatalf("widget limit: %v", err)
	}
	programs, err = b.ListPrograms()
	mustPG(t, err)
	if len(programs) != 0 {
		t.Fatal("program persisted beyond widget limit")
	}
}
