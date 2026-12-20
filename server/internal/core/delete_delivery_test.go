package core

import (
	"context"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
)

func TestDeletingProgramDuringAPNsSendDropsLateEvents(t *testing.T) {
	s, push, _ := deliveryFixture(t, "widget")
	name, source := "late-receipt", "export function run() {}"
	p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PublishSurface(&p.ID, model.SurfaceInput{
		Title: &name, Presentations: []string{"widget"},
		View: []byte(`{"version":2,"root":{"type":"text","text":"private"}}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	messages, unsubscribe := s.Bus.Subscribe()
	defer unsubscribe()
	push.respond = func(_ context.Context, attempt int) error {
		if attempt == 1 {
			if err := s.DeleteProgram(p.ID); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}
	s.DrainDelivery(t.Context())
	if len(push.calls) != 2 {
		t.Fatalf("expected the original push and a final reload, got %d", len(push.calls))
	}
	// A running job can also finish after the delete commits.
	s.recordEvent(model.Event{Type: "job.done", ProgramID: &p.ID})
	events, err := s.Store.ListEvents(model.EventFilter{ProgramID: p.ID})
	if err != nil || len(events) != 0 {
		t.Fatalf("late events persisted: %d, %v", len(events), err)
	}
	for len(messages) > 0 {
		if msg := <-messages; msg["type"] == "event" {
			t.Fatal("late event broadcast for a deleted program")
		}
	}
}
