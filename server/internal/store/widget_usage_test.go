package store

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/billing"
	"github.com/orbipin/orbipin/server/internal/model"
)

func widgetSurface(card string, presentations ...string) SurfaceChange {
	now := model.FormatMs(model.NowMs())
	s := model.Surface{ID: NewID("srf"), Status: "active", Version: 1, Cycle: 1, Presentations: presentations,
		Title: "Card", View: []byte("{}"), CreatedAt: now, UpdatedAt: now}
	s.CardID = card
	return SurfaceChange{Surface: s}
}

func limitedAccounts(t *testing.T, free, paid string, source billing.PaidLookup) *Postgres {
	t.Helper()
	p := pgDirectory(t)
	policy, err := billing.NewWidgetPolicy(free, paid, source)
	mustPG(t, err)
	p.UseWidgetPolicy(policy)
	return p
}

func checkUsage(t *testing.T, s *Store, want, limit int) {
	t.Helper()
	got, err := s.WidgetUsage()
	mustPG(t, err)
	if got.Used != want || got.Limit == nil || *got.Limit != limit {
		t.Fatalf("unexpected usage %+v, want %d/%d", got, want, limit)
	}
}

func TestWidgetUsageByCardAndPreference(t *testing.T) {
	p := limitedAccounts(t, "1", "", nil)
	a, _ := account(t, p)
	_, err := a.RegisterDevice(model.Device{Platform: "ios"})
	mustPG(t, err)
	_, err = a.RegisterDevice(model.Device{Platform: "macos"})
	mustPG(t, err)
	grouped := widgetSurface("course", "widget", "live_activity")
	second := widgetSurface("course", "widget")
	live := widgetSurface("activity", "live_activity")
	ended := widgetSurface("ended", "widget")
	ended.Surface.Status = "ended"
	expired := widgetSurface("expired", "widget")
	expired.Surface.ExpiresAt = model.FormatMs(time.Now().Add(-time.Hour).UnixMilli())
	mustPG(t, a.CommitSurfaces([]SurfaceChange{grouped, second, live, ended, expired}))
	checkUsage(t, a, 1, 1)
	// Adding a widget presentation to a previously live-only card uses a slot.
	live.PreviousVersion = 1
	live.Surface.Version = 2
	live.Surface.Presentations = []string{"widget", "live_activity"}
	if err := a.CommitSurfaces([]SurfaceChange{live}); !errors.Is(err, billing.ErrWidgetLimit) {
		t.Fatalf("unexpected conversion result %v", err)
	}
	original, err := a.GetSurface(live.Surface.ID)
	mustPG(t, err)
	if original.Version != 1 {
		t.Fatal("rejected change advanced the surface version")
	}

	hide, show := []string{"menu_bar", "live_activity"}, []string{"widget"}
	on, off := true, false
	for _, tc := range []struct {
		name            string
		disable, enable model.CardPatch
	}{
		{"paused", model.CardPatch{Paused: &on}, model.CardPatch{Paused: &off}},
		{"removed", model.CardPatch{Removed: &on}, model.CardPatch{Removed: &off}},
		{"location", model.CardPatch{Locations: &hide}, model.CardPatch{Locations: &show}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustPG(t, a.SetCardPreferences("course", tc.disable))
			checkUsage(t, a, 0, 1)
			id := NewID("card")
			mustPG(t, a.CommitSurfaces([]SurfaceChange{widgetSurface(id, "widget")}))
			if err := a.SetCardPreferences("course", tc.enable); !errors.Is(err, billing.ErrWidgetLimit) {
				t.Fatalf("restoration returned %v", err)
			}
			checkUsage(t, a, 1, 1)
			mustPG(t, a.SetCardPreferences(id, model.CardPatch{Paused: &on}))
			checkUsage(t, a, 0, 1)
			mustPG(t, a.SetCardPreferences("course", tc.enable))
			checkUsage(t, a, 1, 1)
		})
	}
}

func TestWidgetUsageProgramAndScriptCommit(t *testing.T) {
	p := limitedAccounts(t, "1", "", nil)
	a, _ := account(t, p)
	sess, err := a.RegisterDevice(model.Device{Platform: "ios"})
	mustPG(t, err)
	mustPG(t, a.UpdateDevicePushToken(sess.Device.ID, "widget", NewID("push")))
	program, err := a.CreateProgram(CreateProgramData{Name: "transaction", Enabled: true})
	mustPG(t, err)
	queueTestJob(t, a, program.ID)
	job := claimJobs(t, a, 100, 1)[0]
	def, err := a.LoadExecution(job)
	mustPG(t, err)
	one, two := widgetSurface("one", "widget"), widgetSurface("two", "widget")
	one.Surface.ProgramID, two.Surface.ProgramID = &program.ID, &program.ID
	err = a.CommitExecution(job, def.VersionID, StateChanges{"count": []byte("1")}, []SurfaceChange{one, two})
	if !errors.Is(err, billing.ErrWidgetLimit) {
		t.Fatalf("batch over limit: %v", err)
	}
	if _, exists, err := a.StateGet(program.ID, "count"); exists || err != nil {
		t.Fatal("state committed on failed batch")
	}
	if d, err := a.NextDelivery(model.NowMs()); d != nil || err != nil {
		t.Fatal("push committed on failed batch")
	}
	checkUsage(t, a, 0, 1)
	mustPG(t, a.CommitExecution(job, def.VersionID, nil, []SurfaceChange{one}))
	checkUsage(t, a, 1, 1)

	// The replacement comes first. A per-row quota check would reject it.
	one.PreviousVersion = 1
	one.Surface.Version = 2
	one.Surface.Status = "ended"
	mustPG(t, a.CommitSurfaces([]SurfaceChange{two, one}))
	checkUsage(t, a, 1, 1)
	on, off := true, false
	_, err = a.UpdateProgram(program.ID, UpdateProgramData{Enabled: &off})
	mustPG(t, err)
	checkUsage(t, a, 0, 1)
	mustPG(t, a.CommitSurfaces([]SurfaceChange{widgetSurface("other", "widget")}))
	if _, err = a.UpdateProgram(program.ID, UpdateProgramData{Enabled: &on}); !errors.Is(err, billing.ErrWidgetLimit) {
		t.Fatalf("program reactivation: %v", err)
	}
	if enabled, err := a.ProgramEnabled(program.ID); err != nil || enabled {
		t.Fatal("program enabled on quota failure")
	}
}

func TestWidgetConcurrentPublicationAndEntitlementChange(t *testing.T) {
	var paid atomic.Bool
	paid.Store(true)
	var entitled string
	p := limitedAccounts(t, "0", "1", func(id string) (bool, error) { return id == entitled && paid.Load(), nil })
	a, _ := account(t, p)
	entitled = a.WorkspaceID()
	b, _ := account(t, p)
	checkUsage(t, b, 0, 0)
	if err := b.CommitSurfaces([]SurfaceChange{widgetSurface("other", "widget")}); !errors.Is(err, billing.ErrWidgetLimit) {
		t.Fatalf("wrong entitlement: %v", err)
	}
	results := make(chan SurfaceChange, 12)
	var wg sync.WaitGroup
	for range cap(results) {
		wg.Go(func() {
			worker, err := p.Workspace(t.Context(), entitled)
			if err != nil {
				t.Error(err)
				return
			}
			change := widgetSurface(NewID("card"), "widget")
			err = worker.CommitSurfaces([]SurfaceChange{change})
			if err == nil {
				results <- change
			} else if !errors.Is(err, billing.ErrWidgetLimit) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	close(results)
	if len(results) != 1 {
		t.Fatalf("%d writes won the last slot", len(results))
	}
	paid.Store(false)
	checkUsage(t, a, 1, 0)
	existing := <-results
	existing.PreviousVersion = 1
	existing.Surface.Version = 2
	existing.Surface.Title = "Refresh"
	mustPG(t, a.CommitSurfaces([]SurfaceChange{existing}))
	if err := a.CommitSurfaces([]SurfaceChange{widgetSurface("extra", "widget")}); !errors.Is(err, billing.ErrWidgetLimit) {
		t.Fatalf("downgrade: %v", err)
	}
	mustPG(t, a.CommitSurfaces([]SurfaceChange{widgetSurface("still-allowed", "live_activity")}))
}

func TestWidgetUsageDefaultPolicy(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	mustPG(t, a.CommitSurfaces([]SurfaceChange{widgetSurface("a", "widget"), widgetSurface("b", "widget")}))
	usage, err := a.WidgetUsage()
	mustPG(t, err)
	if usage.Used != 2 || usage.Limit != nil {
		t.Fatalf("default usage %+v", usage)
	}
}
