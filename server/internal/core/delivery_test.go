package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

type pushCall struct {
	phase, token string
	version      int
}

type fakePush struct {
	lastNotificationID string
	calls              []pushCall
	respond            func(context.Context, int) error
}

func (*fakePush) Configured() bool          { return true }
func (*fakePush) Topic() string             { return "app.test" }
func (*fakePush) WidgetTopic() string       { return "widgets.test" }
func (*fakePush) LiveActivityTopic() string { return "live.test" }

func (f *fakePush) Send(ctx context.Context, token string, payload []byte, opts apns.SendOptions) error {
	f.lastNotificationID = opts.NotificationID
	call := pushCall{phase: opts.PushType, token: token}
	if opts.PushType == "liveactivity" {
		var envelope struct {
			APS struct {
				Event string                        `json:"event"`
				State apns.LiveActivityContentState `json:"content-state"`
			} `json:"aps"`
		}
		if err := json.Unmarshal(payload, &envelope); err != nil {
			return err
		}
		call.phase = envelope.APS.Event
		call.version = envelope.APS.State.Version
	}
	f.calls = append(f.calls, call)
	if f.respond != nil {
		return f.respond(ctx, len(f.calls))
	}
	return nil
}

func deliveryFixture(t *testing.T, kind string) (*Service, *fakePush, string) {
	t.Helper()
	s := testExecutionService(t)
	push := &fakePush{}
	s.delivery.push = push
	code, _, err := s.Store.CreatePairingCode()
	if err != nil {
		t.Fatal(err)
	}
	paired, err := s.Pair(PairRequest{Code: code, Platform: "ios", Name: "Test"})
	if err != nil {
		t.Fatal(err)
	}
	dev := paired.Device
	if err = s.RegisterPushToken(dev.ID, kind, "device-token"); err != nil {
		t.Fatal(err)
	}
	return s, push, dev.ID
}

func pendingDelivery(t *testing.T, db *store.Store, at int64) *store.Delivery {
	t.Helper()
	w, err := db.NextDelivery(at)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func publishLive(t *testing.T, s *Service) *model.Surface {
	t.Helper()
	title, key := "Room A", "course"
	sf, err := s.PublishSurface(nil, model.SurfaceInput{
		Key: &key, Title: &title, Presentations: []string{"live_activity"},
		View: json.RawMessage(`{"version":2,"root":{"type":"text","text":"room"}}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return sf
}

func TestPushRetryDoesNotRerunProgram(t *testing.T) {
	// Virtual time exercises the real queue and backoff without wall-clock sleeps.
	synctest.Test(t, func(t *testing.T) {
		s, push, _ := deliveryFixture(t, "widget")
		push.respond = func(ctx context.Context, attempt int) error {
			if attempt == 1 {
				return errors.New("temporary push failure")
			}
			return nil
		}
		name := "counter"
		source := `export function run() {
            orbipin.state.set("n", (orbipin.state.get("n") || 0) + 1);
            orbipin.surface.publish({key:"count",title:"Count",view:{version:2,root:{type:"text",text:"Counter"}}});
        }`
		p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source})
		if err != nil {
			t.Fatal(err)
		}
		id, err := s.ManualRun(p.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := s.ExecuteDueJobs(t.Context(), 1); err != nil || n != 1 {
			t.Fatalf("jobs=%d, %v", n, err)
		}
		if len(push.calls) != 0 {
			t.Fatal("program called APNs synchronously")
		}
		before := pendingDelivery(t, s.Store, model.NowMs())
		if before == nil || before.Channel != "widget" {
			t.Fatalf("missing widget push: %v", before)
		}
		s.delivery.drain(t.Context())
		if w := pendingDelivery(t, s.Store, model.NowMs()+999); w != nil {
			t.Fatalf("early retry: %v", w)
		}
		retry := pendingDelivery(t, s.Store, model.NowMs()+1000)
		if retry == nil || retry.Sequence != before.Sequence || retry.Attempts != 1 {
			t.Fatalf("missing retry: %v", retry)
		}
		time.Sleep(time.Second)
		s.delivery.drain(t.Context())
		if n, err := s.ExecuteDueJobs(t.Context(), 1); err != nil || n != 0 {
			t.Fatalf("push failure triggered %d new runs: %v", n, err)
		}
		if job, err := s.Store.GetJob(id); err != nil || job == nil || job.Status != "done" || job.Attempts != 1 {
			t.Fatalf("program was retried: %v %v", job, err)
		}
		if n, _, err := s.Store.StateGet(p.ID, "n"); err != nil || string(n) != "1" {
			t.Fatalf("counter after delivery = %s, %v", n, err)
		}
		if len(push.calls) != 2 || push.calls[1] != (pushCall{phase: "widgets", token: "device-token"}) {
			t.Fatalf("calls: %v", push.calls)
		}
		if w := pendingDelivery(t, s.Store, model.NowMs()+60000); w != nil {
			t.Fatalf("successful retry was not settled: %v", w)
		}
	})
}

func TestPushStopsAfterThreeFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, push, device := deliveryFixture(t, "live_activity_start")
		push.respond = func(context.Context, int) error { return errors.New("APNs unavailable") }
		sf := publishLive(t, s)
		for _, delay := range []time.Duration{0, time.Second, 2 * time.Second, time.Minute} {
			time.Sleep(delay)
			s.delivery.drain(t.Context())
		}
		if len(push.calls) != 3 {
			t.Fatalf("unbounded or missing retries: %v", push.calls)
		}
		if ok, err := s.Store.Started(device, sf.ID, sf.Cycle); err != nil || ok {
			t.Fatalf("failed start recorded as sent: %v %v", ok, err)
		}
		if w := pendingDelivery(t, s.Store, model.NowMs()+60000); w != nil {
			t.Fatalf("failed delivery still queued: %v", w)
		}
	})
}

func TestPushReplacementDoesNotInheritOlderRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, push, _ := deliveryFixture(t, "live_activity_start")
		push.respond = func(ctx context.Context, attempt int) error {
			if attempt == 1 {
				return errors.New("temporary error")
			}
			return nil
		}
		sf := publishLive(t, s)
		s.delivery.drain(t.Context())
		old := pendingDelivery(t, s.Store, model.NowMs()+1000)
		if old == nil || old.Attempts != 1 {
			t.Fatalf("missing backed-off delivery: %v", old)
		}
		title := "Room B"
		if _, err := s.UpdateSurface(sf.ID, model.SurfaceInput{Title: &title}); err != nil {
			t.Fatal(err)
		}
		// A delayed failure receipt must not move the next version into backoff.
		if err := s.Store.CompleteDelivery(*old, model.NowMs()+30000); err != nil {
			t.Fatal(err)
		}
		next := pendingDelivery(t, s.Store, model.NowMs())
		if next == nil || next.Sequence <= old.Sequence || next.Attempts != 0 {
			t.Fatalf("replacement: %v -> %v", old, next)
		}
		s.delivery.drain(t.Context())
		want := []pushCall{{"start", "device-token", 1}, {"start", "device-token", 2}}
		if !slices.Equal(push.calls, want) {
			t.Fatalf("sent %v, want %v", push.calls, want)
		}
		if w := pendingDelivery(t, s.Store, model.NowMs()+60000); w != nil {
			t.Fatalf("older work was left in queue: %v", w)
		}
	})
}

func TestSlowPushDoesNotBlockWritesOrAcknowledgeLaterVersions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, push, device := deliveryFixture(t, "live_activity_start")
		sf := publishLive(t, s)
		if err := s.RegisterActivity(device, sf.ID, "activity", "update-token", ""); err != nil {
			t.Fatal(err)
		}
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		push.respond = func(ctx context.Context, attempt int) error {
			if attempt != 1 {
				return nil
			}
			close(started)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		before := pendingDelivery(t, s.Store, model.NowMs())
		if before == nil {
			t.Fatal("missing initial queue entry")
		}
		go func() { defer close(done); s.delivery.drain(t.Context()) }()
		select {
		case <-started:
		case <-done:
			t.Fatal("dispatcher returned without calling APNs")
		}
		// The in-flight notification holds no SQLite transaction. Both writes
		// finish before APNs answers and coalesce into the latest version.
		for _, title := range []string{"Room B", "Room C"} {
			if _, err := s.UpdateSurface(sf.ID, model.SurfaceInput{Title: &title}); err != nil {
				t.Fatal(err)
			}
		}
		after := pendingDelivery(t, s.Store, model.NowMs())
		if after == nil || after.Sequence <= before.Sequence || after.Attempts != 0 {
			t.Fatalf("replacement: %v -> %v", before, after)
		}
		select {
		case <-done:
			t.Fatal("writes waited for push timeout")
		default:
		}
		close(release)
		<-done
		want := []pushCall{{"update", "update-token", 1}, {"update", "update-token", 3}}
		if !slices.Equal(push.calls, want) {
			t.Fatalf("sent %v, want %v", push.calls, want)
		}
		if w := pendingDelivery(t, s.Store, model.NowMs()+60000); w != nil {
			t.Fatalf("unsettled delivery: %v", w)
		}
	})
}

func TestLateActivityTokenCatchesUpOncePerToken(t *testing.T) {
	s, push, device := deliveryFixture(t, "live_activity_start")
	sf := publishLive(t, s)
	drain := func() { s.delivery.drain(t.Context()) }
	report := func(token string) {
		t.Helper()
		if err := s.RegisterActivity(device, sf.ID, "activity", token, ""); err != nil {
			t.Fatal(err)
		}
	}
	update := func(title string) {
		t.Helper()
		if _, err := s.UpdateSurface(sf.ID, model.SurfaceInput{Title: &title}); err != nil {
			t.Fatal(err)
		}
	}
	// APNs accepted the start. The phone has not returned an update token
	// when the next version arrives, so no update can be sent yet.
	drain()
	update("Room B")
	drain()
	if len(push.calls) != 1 || pendingDelivery(t, s.Store, model.NowMs()) != nil {
		t.Fatalf("unexpected delivery before registration: %v", push.calls)
	}

	report("first-token")
	first := pendingDelivery(t, s.Store, model.NowMs())
	report("first-token")
	again := pendingDelivery(t, s.Store, model.NowMs())
	if first == nil || again == nil || first.Sequence != again.Sequence {
		t.Fatalf("duplicate report changed pending work: %v -> %v", first, again)
	}
	drain()
	report("first-token")
	drain()
	report("rotated-token")
	drain()
	report("rotated-token")
	report("")
	drain()
	update("Room C")
	drain()
	want := []pushCall{
		{"start", "device-token", 1},
		{"update", "first-token", 2},
		{"update", "rotated-token", 2},
		{"update", "rotated-token", 3},
	}
	if !slices.Equal(push.calls, want) {
		t.Fatalf("sent %v, want %v", push.calls, want)
	}
	events, err := s.Store.ListEvents(model.EventFilter{Type: "live_activity.started"})
	if err != nil || len(events) != 1 {
		t.Fatalf("expected one activity registration, got %d: %v", len(events), err)
	}
}

func TestPauseAndResumeStartFreshActivityCycles(t *testing.T) {
	s, push, device := deliveryFixture(t, "live_activity_start")
	sf := publishLive(t, s)
	drain := func() { s.delivery.drain(t.Context()) }
	pause := func(paused bool) {
		t.Helper()
		if err := s.PatchCard(sf.CardID, model.CardPatch{Paused: &paused}); err != nil {
			t.Fatal(err)
		}
	}
	drain()
	title := "Room B"
	if _, err := s.UpdateSurface(sf.ID, model.SurfaceInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	drain()
	if len(push.calls) != 1 {
		t.Fatalf("same cycle started twice: %v", push.calls)
	}
	if err := s.RegisterActivity(device, sf.ID, "first", "first-token", ""); err != nil {
		t.Fatal(err)
	}
	pause(true)
	drain()
	if recs, err := s.Store.ActiveLiveActivitiesForSurface(sf.ID); err != nil || len(recs) != 0 {
		t.Fatalf("paused activities: %v, %v", recs, err)
	}
	pause(false)
	drain()
	if err := s.RegisterActivity(device, sf.ID, "second", "second-token", ""); err != nil {
		t.Fatal(err)
	}
	// No delivery in between. The dispatcher must retire the second cycle
	// before starting the third, even though the latest snapshot is visible.
	pause(true)
	pause(false)
	drain()
	latest, err := s.Store.GetSurface(sf.ID)
	if err != nil || latest.Cycle != sf.Cycle+2 {
		t.Fatalf("latest surface: %v, %v", latest, err)
	}
	for cycle := sf.Cycle; cycle <= latest.Cycle; cycle++ {
		if started, err := s.Store.Started(device, sf.ID, cycle); err != nil || !started {
			t.Fatalf("missing receipt for cycle %d: %v", cycle, err)
		}
	}
	var transitions []string
	for _, call := range push.calls {
		transitions = append(transitions, call.phase+":"+call.token)
	}
	want := []string{"start:device-token", "end:first-token", "start:device-token", "end:second-token", "start:device-token"}
	if !slices.Equal(transitions, want) {
		t.Fatalf("sent %v, want %v", transitions, want)
	}
}

func TestAPNsIDOnDeliveryEvent(t *testing.T) {
	s, push, _ := deliveryFixture(t, "live_activity_start")
	publishLive(t, s)
	s.delivery.drain(t.Context())
	events, err := s.Store.ListEvents(model.EventFilter{Type: "delivery"})
	if err != nil || len(events) != 1 {
		t.Fatalf("expected one push event: %d %v", len(events), err)
	}
	var data map[string]any
	if err = json.Unmarshal(events[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if len(push.lastNotificationID) != 36 || data["apnsId"] != push.lastNotificationID || data["token"] != nil {
		t.Fatal("missing or invalid APNs correlation")
	}
}

func TestPermanentRejectionStopsRetriesAndClearsInvalidTokens(t *testing.T) {
	t.Run("non-token permanent error keeps route", func(t *testing.T) {
		s, push, device := deliveryFixture(t, "widget")
		push.respond = func(context.Context, int) error {
			return &apns.StatusError{Status: 400, Reason: "PayloadTooLarge"}
		}
		title, key := "Card", "k"
		if _, err := s.PublishSurface(nil, model.SurfaceInput{
			Key: &key, Title: &title, Presentations: []string{"widget"},
			View: json.RawMessage(`{"version":2,"root":{"type":"text","text":"hi"}}`),
		}); err != nil {
			t.Fatal(err)
		}
		s.delivery.drain(t.Context())
		if len(push.calls) != 1 {
			t.Fatalf("expected 1 attempt, got %d", len(push.calls))
		}
		if w := pendingDelivery(t, s.Store, model.NowMs()+60000); w != nil {
			t.Fatalf("permanent rejection was retried: %v", w)
		}
		_, widget, _, err := s.Store.DevicePushTokens(device)
		if err != nil || widget != "device-token" {
			t.Fatalf("valid token cleared unexpectedly: %q, %v", widget, err)
		}
	})

	t.Run("410 clears widget token and stops retries", func(t *testing.T) {
		s, push, device := deliveryFixture(t, "widget")
		push.respond = func(context.Context, int) error {
			return &apns.StatusError{Status: 410, Reason: "Unregistered"}
		}
		title, key := "Card", "k"
		if _, err := s.PublishSurface(nil, model.SurfaceInput{
			Key: &key, Title: &title, Presentations: []string{"widget"},
			View: json.RawMessage(`{"version":2,"root":{"type":"text","text":"hi"}}`),
		}); err != nil {
			t.Fatal(err)
		}
		s.delivery.drain(t.Context())
		if len(push.calls) != 1 || pendingDelivery(t, s.Store, model.NowMs()+60000) != nil {
			t.Fatalf("unexpected retries: %v", push.calls)
		}
		_, widget, _, err := s.Store.DevicePushTokens(device)
		if err != nil || widget != "" {
			t.Fatalf("dead widget token survived: %q, %v", widget, err)
		}
	})

	t.Run("BadDeviceToken clears dead activity update route", func(t *testing.T) {
		s, push, device := deliveryFixture(t, "live_activity_start")
		sf := publishLive(t, s)
		s.delivery.drain(t.Context())
		if err := s.RegisterActivity(device, sf.ID, "act-1", "dead-token", ""); err != nil {
			t.Fatal(err)
		}
		push.respond = func(context.Context, int) error {
			return &apns.StatusError{Status: 400, Reason: "BadDeviceToken"}
		}
		s.delivery.drain(t.Context())
		recs, err := s.Store.ActiveLiveActivitiesForSurface(sf.ID)
		if err != nil || len(recs) != 0 {
			t.Fatalf("dead live activity survived: %v, %v", recs, err)
		}
	})

	t.Run("410 on notification clears app token", func(t *testing.T) {
		s, _, device := deliveryFixture(t, "app")
		push := &fakePush{respond: func(context.Context, int) error {
			return &apns.StatusError{Status: 410, Reason: "Unregistered"}
		}}
		s.delivery.push = push
		name := "notify-dead"
		source := `export function run(){orbipin.notify({key:"k1",title:"Hi",body:"Body"});}`
		perm := model.DefaultPermissions()
		perm.Notifications = true
		p, err := s.CreateProgram(model.ProgramInput{Name: &name, Source: &source, Permissions: &perm})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.ManualRun(p.ID, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ExecuteDueJobs(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		s.DrainDelivery(t.Context())
		appTok, _, _, err := s.Store.DevicePushTokens(device)
		if err != nil || appTok != "" {
			t.Fatalf("dead app push token survived: %q, %v", appTok, err)
		}
	})
}

func TestInteractiveJobsPreemptScheduledJobs(t *testing.T) {
	s := testExecutionService(t)
	nameA, nameB := "bg-prog", "tap-prog"
	src := `export function run() {}`
	bg, err := s.CreateProgram(model.ProgramInput{Name: &nameA, Source: &src})
	if err != nil {
		t.Fatal(err)
	}
	tap, err := s.CreateProgram(model.ProgramInput{Name: &nameB, Source: &src})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Store.EnqueueJob(store.EnqueueJobData{
		ProgramID: bg.ID, Kind: "trigger", IdempotencyKey: "bg:1", RunAtMs: 1000,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Store.EnqueueJob(store.EnqueueJobData{
		ProgramID: tap.ID, Kind: "action", IdempotencyKey: "act:1", RunAtMs: 2000,
	}); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.Store.ClaimDueJobs(3000, 60_000, 1)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim: %v, %v", claimed, err)
	}
	if claimed[0].ProgramID != tap.ID || claimed[0].Kind != "action" {
		t.Fatalf("expected action job to preempt earlier trigger, got %+v", claimed[0])
	}
	if offset := cronJitterMs("trg_sample"); offset < 0 || offset >= cronJitterWindow || offset != cronJitterMs("trg_sample") {
		t.Fatalf("non-deterministic or out-of-range jitter: %d", offset)
	}
}
