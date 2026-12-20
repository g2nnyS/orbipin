package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

func TestHostedSurfaceQuotaKeepsUpdatesAndStopsRetries(t *testing.T) {
	dsn := os.Getenv("ORBIPIN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	pg, err := store.OpenPostgres(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	sub := store.NewID("subject")
	db, err := pg.AppleWorkspace(t.Context(), sub)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.DeleteAccount(context.Background(), db.WorkspaceID(), sub)
	svc := New(db, bus.New(), nil, runtime.New(), "")
	title := "Original"
	view := []byte(`{"version":2,"root":{"type":"text","text":"ok"}}`)
	seed := make([]store.SurfaceChange, store.MaxSurfaces)
	for i := range seed {
		key := fmt.Sprintf("surface-%d", i)
		seed[i].Surface = model.Surface{ID: store.NewID("sf"), Key: &key, Title: title, Version: 1, Cycle: 1,
			View: view, Presentations: []string{"widget"}, Status: "active", CreatedAt: model.FormatMs(100), UpdatedAt: model.FormatMs(100)}
	}
	if err := db.CommitSurfaces(seed); err != nil {
		t.Fatal(err)
	}
	input := model.SurfaceInput{Title: &title, View: view}
	_, err = svc.PublishSurface(nil, input)
	var apiError *apperr.Error
	if !errors.As(err, &apiError) || apiError.Code != "surface_limit" || apiError.Status != 409 {
		t.Fatalf("unexpected API error: %v", err)
	}
	input.Key = seed[0].Surface.Key
	updated, err := svc.PublishSurface(nil, input)
	if err != nil || updated.ID != seed[0].Surface.ID || updated.Version != 2 {
		t.Fatalf("key update: %v %v", updated, err)
	}

	source := `export function run(){
        orbipin.state.set("progress",1);
        orbipin.surface.publish({title:"overflow",view:{version:2,root:{type:"text",text:"x"}}});
    }`
	name := "limit-test"
	program, err := svc.CreateProgram(model.ProgramInput{Name: &name, Source: &source})
	if err != nil {
		t.Fatal(err)
	}
	id, err := svc.ManualRun(program.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ExecuteDueJobs(t.Context(), 1); err != nil || n != 1 {
		t.Fatalf("execution: %d %v", n, err)
	}
	job, err := db.GetJob(id)
	if err != nil || job == nil || job.Status != "failed" || job.Attempts != 1 || !strings.Contains(job.LastError, "surfaces") {
		t.Fatalf("quota failure: %+v %v", job, err)
	}
	if _, ok, err := db.StateGet(program.ID, "progress"); err != nil || ok {
		t.Fatalf("partial state committed: %v", err)
	}
}
