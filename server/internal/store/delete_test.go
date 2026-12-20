package store

import (
	"errors"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
)

func TestDeletionDrainsDeviceUpdatesWithoutRestoringCardData(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	b, _ := account(t, p)
	session, err := a.RegisterDevice(model.Device{Platform: "ios"})
	mustPG(t, err)
	device := session.Device.ID
	mustPG(t, a.UpdateDevicePushToken(device, "widget", "widget-token"))
	change := widgetSurface("shared", "widget")
	id := change.Surface.ID
	for _, workspace := range []*Store{a, b} {
		mustPG(t, workspace.CommitSurfaces([]SurfaceChange{change}))
	}
	prior, err := a.NextDelivery(model.NowMs())
	mustPG(t, err)
	if prior == nil {
		t.Fatal("widget update was never queued")
	}
	mustPG(t, a.DeleteCard("shared"))
	if _, err = a.GetSurface(id); !errors.Is(err, ErrSurfaceNotFound) {
		t.Fatalf("still available: %v", err)
	}
	if _, err = b.GetSurface(id); err != nil {
		t.Fatal("deleted another account's card")
	}
	mustPG(t, a.CompleteDelivery(*prior, 0))
	last, err := a.NextDelivery(model.NowMs())
	mustPG(t, err)
	if last == nil || last.Sequence == prior.Sequence {
		t.Fatal("lost final invalidation")
	}
	route, err := a.DeliverySurface(id)
	mustPG(t, err)
	if route.Status != "retiring" || route.CardID != "" || route.Title != "" || route.ProgramID != nil {
		t.Fatal("kept card metadata")
	}
	mustPG(t, a.RecordDelivery(device, id, 1, "widget_push", "", "sent", "", 0))
	if err := a.InsertEvent(&model.Event{Type: "late", SurfaceID: &id}); !errors.Is(err, ErrEventTargetDeleted) {
		t.Fatalf("accepted late event: %v", err)
	}
	for _, table := range []string{"events", "delivery_logs"} {
		var count int
		mustPG(t, a.db.QueryRow("SELECT count(*) FROM "+table+" WHERE surface_id=?", id).Scan(&count))
		if count != 0 {
			t.Fatalf("restored %s after deletion", table)
		}
	}
	mustPG(t, a.CompleteDelivery(*last, 0))
	if _, err = a.DeliverySurface(id); !errors.Is(err, ErrSurfaceNotFound) {
		t.Fatalf("kept a retired record: %v", err)
	}
	mustPG(t, a.RecordDelivery(device, "", 1, "notification", "", "sent", "", 0))
	var receipts int
	mustPG(t, a.db.QueryRow("SELECT count(*) FROM delivery_logs WHERE kind='notification' AND device_id=?", device).Scan(&receipts))
	if receipts != 1 {
		t.Fatal("lost a notification receipt without a surface")
	}
}
