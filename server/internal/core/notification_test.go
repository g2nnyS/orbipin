package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/model"
)

type alertSender struct {
	fakePush
	t    *testing.T
	opts []apns.SendOptions
	fail bool
}

func (p *alertSender) Send(_ context.Context, token string, payload []byte, opts apns.SendOptions) error {
	if token != "device-token" || opts.Topic != "app.test" || opts.PushType != "alert" || opts.Priority != "10" || opts.NotificationID == "" {
		p.t.Fatal("incorrect app push destination or APNs headers")
	}
	if string(payload) != `{"aps":{"alert":{"title":"Check in","body":"Message content"},"sound":"default"}}` {
		p.t.Fatal("invalid alert payload")
	}
	p.opts = append(p.opts, opts)
	if p.fail {
		return errors.New("private diagnostic: device-token, Message content")
	}
	return nil
}

func TestNotificationDeliveryAfterCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, _ := deliveryFixture(t, "app")
		push := &alertSender{t: t, fail: true}
		s.delivery.push = push
		run := func(name, source string) string {
			perm := model.DefaultPermissions()
			perm.Notifications = true
			program, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source, Permissions: &perm})
			if err != nil {
				t.Fatal(err)
			}
			id, err := s.ManualRun(program.ID, nil)
			if err != nil {
				t.Fatal(err)
			}
			if count, err := s.ExecuteDueJobs(t.Context(), 1); err != nil || count != 1 {
				t.Fatalf("job %d: %v", count, err)
			}
			return id
		}
		const script = `export function run(){orbipin.notify({key:"check-1",title:"Check in",body:"Message content"});`
		id := run("notify-error", script+` throw Error("stop"); }`)
		s.DrainDelivery(t.Context())
		if len(push.opts) != 0 {
			t.Fatal("failed execution sent an alert")
		}
		failed, err := s.Store.GetJob(id)
		if err != nil || failed.Status == "done" {
			t.Fatal("expected a script error")
		}
		id = run("notify-ok", script+` }`)
		if len(push.opts) != 0 {
			t.Fatal("synchronous APNs delivery")
		}
		s.DrainDelivery(t.Context())
		push.fail = false
		time.Sleep(time.Second)
		s.DrainDelivery(t.Context())
		time.Sleep(time.Minute)
		s.DrainDelivery(t.Context())
		if len(push.opts) != 2 || push.opts[0].NotificationID != push.opts[1].NotificationID {
			t.Fatal("retry lost identity or redelivered an accepted alert")
		}
		job, err := s.Store.GetJob(id)
		if err != nil || job.Status != "done" || job.Attempts != 1 {
			t.Fatal("notification retried program")
		}
		events, err := s.Store.ListEvents(model.EventFilter{Type: "delivery"})
		if err != nil || len(events) != 2 {
			t.Fatalf("unexpected receipts %d: %v", len(events), err)
		}
		for _, e := range events {
			var data map[string]any
			if json.Unmarshal(e.Data, &data) != nil || data["jobId"] != id || data["kind"] != "notification" || data["apnsId"] != push.opts[0].NotificationID {
				t.Fatal("receipt does not identify delivery")
			}
			for _, value := range []string{"check-1", "Check in", "Message content", "device-token", "private diagnostic"} {
				if strings.Contains(e.Message+string(e.Data), value) {
					t.Fatal("delivery receipt exposed private contents")
				}
			}
		}
	})
}
