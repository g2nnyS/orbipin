package store

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

func TestStatsWorkspaceLifecycle(t *testing.T) {
	p := pgDirectory(t)
	a, subject := account(t, p)
	b, _ := account(t, p)
	dsn := os.Getenv("ORBIPIN_TEST_POSTGRES")
	read := func(yesterday bool) Stats {
		t.Helper()
		r, err := ReadStats(t.Context(), dsn, yesterday)
		mustPG(t, err)
		return r
	}
	start := read(false)
	// Empty accounts that haven't completed login must be excluded.
	session, err := a.RegisterDevice(model.Device{Platform: "ios", Name: "Sensitive Name"})
	mustPG(t, err)
	_, err = a.RegisterDevice(model.Device{Platform: "macos"})
	mustPG(t, err)
	phone, err := b.RegisterDevice(model.Device{Platform: "ios"})
	mustPG(t, err)
	agent, meta, err := a.CreateToken("Sensitive Agent", "agent", nil)
	mustPG(t, err)
	mustPG(t, a.TouchAgent(meta.ID))
	mustPG(t, a.RevokeToken(meta.ID))
	_, _, err = b.CreateToken("Never authenticated", "agent", nil)
	mustPG(t, err)
	mustPG(t, b.TouchDevice(phone.Device.ID))
	now := time.Now().UTC().Add(-time.Minute)
	old := now.Add(-26 * time.Hour)
	_, err = a.db.Exec("UPDATE devices SET created_at=?", old.UnixMilli())
	mustPG(t, err)
	// One program, two surfaces with one card ID, one activated account.
	program, err := a.CreateProgram(CreateProgramData{Name: "Sensitive Program", Enabled: true, Source: "Sensitive Code"})
	mustPG(t, err)
	first := old.Add(time.Minute)
	sf := model.Surface{
		ID: NewID("surface"), ProgramID: &program.ID, Title: "Sensitive Title",
		Version: 1, Cycle: 1, Status: "active",
		Presentations: []string{"widget", "live_activity"}, View: []byte("{}"),
		CreatedAt: model.FormatMs(first.UnixMilli()), UpdatedAt: model.FormatMs(first.UnixMilli()),
	}
	sf.CardID = NewID("card")
	mustPG(t, a.CommitSurfaces([]SurfaceChange{{Surface: sf}}))
	sf.ID = NewID("surface")
	mustPG(t, a.CommitSurfaces([]SurfaceChange{{Surface: sf}}))
	_, err = a.UpsertLiveActivity(session.Device.ID, &sf, "Sensitive Activity", "")
	mustPG(t, err)
	_, err = a.db.Exec("UPDATE live_activities SET created_at=?", now.UnixMilli())
	mustPG(t, err)
	for _, status := range []string{"sent", "failed", "sent", "skipped"} {
		mustPG(t, a.RecordDelivery(session.Device.ID, sf.ID, 1, "widget_push", "", status, "Sensitive error", 0))
	}
	_, err = a.db.Exec("UPDATE delivery_logs SET created_at=?", now.UnixMilli())
	mustPG(t, err)
	// Counting log events would overstate successful button presses. Only
	// terminal job rows count, independently of how many attempts were needed.
	for _, status := range []string{"done", "failed", "skipped", "pending", "running"} {
		id := NewID("job")
		_, err = a.db.Exec(`INSERT INTO jobs(id,program_id,kind,idempotency_key,run_at,status,attempts,lease_until,created_at,updated_at)
 VALUES(?,?,'action',?,?,?,2,?,?,?)`, id, program.ID, id, now.UnixMilli(), status, now.UnixMilli(), now.UnixMilli(), now.UnixMilli())
		mustPG(t, err)
	}
	_, err = a.db.Exec("INSERT INTO delivery_queue(surface_id,device_id,channel) VALUES(?,?,'widget') ON CONFLICT DO NOTHING", sf.ID, session.Device.ID)
	mustPG(t, err)
	got := read(false)
	// Count distinct accounts rather than tokens, surfaces, or sessions.
	wantAccounts := start.Accounts
	wantAccounts.SignedIn += 2
	wantAccounts.IssuedAgent += 2
	wantAccounts.AuthenticatedAgent++
	wantAccounts.AuthenticatedAgentAndCard++
	wantAccounts.ActiveCard++
	wantAccounts.DeviceRequest24h++
	if got.Accounts != wantAccounts {
		t.Fatalf("milestones %+v, want %+v", got.Accounts, wantAccounts)
	}
	if got.Activation.Eligible != start.Activation.Eligible+1 ||
		got.Activation.FirstCard != start.Activation.FirstCard+1 || got.Activation.Ratio == nil {
		t.Fatalf("unexpected activation: %+v", got.Activation)
	}
	if got.Queue.JobsDue != start.Queue.JobsDue+1 ||
		got.Queue.ExpiredLeases != start.Queue.ExpiredLeases+1 ||
		got.Queue.OldestDueSeconds < 60 || got.Queue.PushesDue <= start.Queue.PushesDue {
		t.Fatalf("queue: %+v", got.Queue)
	}
	w := got.Window
	if w.NewAccounts != start.Window.NewAccounts+1 ||
		w.FirstCardAccounts != start.Window.FirstCardAccounts ||
		w.SuccessfulJobAccounts != start.Window.SuccessfulJobAccounts+1 ||
		w.SuccessfulActionAccounts != start.Window.SuccessfulActionAccounts+1 ||
		w.LiveActivityAccounts != start.Window.LiveActivityAccounts+1 {
		t.Fatalf("activity accounts: %+v", w)
	}
	if w.Jobs.Done != start.Window.Jobs.Done+1 ||
		w.Jobs.Failed != start.Window.Jobs.Failed+1 ||
		w.Jobs.Skipped != start.Window.Jobs.Skipped+1 ||
		w.Jobs.Success == nil || *w.Jobs.Success != float64(w.Jobs.Done)/float64(w.Jobs.Done+w.Jobs.Failed) {
		t.Fatalf("job outcomes: %+v", w.Jobs)
	}
	if w.Push.Accepted != start.Window.Push.Accepted+2 ||
		w.Push.Failed != start.Window.Push.Failed+1 ||
		w.Push.Skipped != start.Window.Push.Skipped+1 ||
		w.Push.Acceptance == nil || *w.Push.Acceptance != float64(w.Push.Accepted)/float64(w.Push.Accepted+w.Push.Failed) {
		t.Fatalf("push attempts: %+v", w.Push)
	}
	encoded, err := json.Marshal(got)
	mustPG(t, err)
	for _, s := range []string{"Sensitive", agent, subject, program.ID, session.Device.ID, sf.CardID, a.WorkspaceID(), b.WorkspaceID()} {
		if bytes.Contains(encoded, []byte(s)) {
			t.Fatal("report retained private content or identifier")
		}
	}
	paused := true
	mustPG(t, a.SetCardPreferences(sf.CardID, model.CardPatch{Paused: &paused}))
	if read(false).Accounts.ActiveCard != start.Accounts.ActiveCard {
		t.Fatal("paused card counted")
	}
	mustPG(t, p.DeleteAccount(t.Context(), a.WorkspaceID(), subject))
	after := read(false)
	if after.Accounts.SignedIn != start.Accounts.SignedIn+1 ||
		after.Accounts.AuthenticatedAgent != start.Accounts.AuthenticatedAgent ||
		after.Window.Jobs.Done != start.Window.Jobs.Done ||
		after.Window.Push.Accepted != start.Window.Push.Accepted {
		t.Fatal("deleted account survived reporting")
	}
}

func TestStatsPreviousUTCWindow(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	sess, err := a.RegisterDevice(model.Device{Platform: "ios"})
	mustPG(t, err)
	read := func() Stats {
		t.Helper()
		r, err := ReadStats(t.Context(), os.Getenv("ORBIPIN_TEST_POSTGRES"), true)
		mustPG(t, err)
		return r
	}
	start := read()
	w := start.Window
	if w.Until != start.AsOf.Truncate(24*time.Hour) || w.From != w.Until.Add(-24*time.Hour) {
		t.Fatal("not the previous complete UTC day")
	}
	for _, ts := range []time.Time{w.From.Add(-time.Millisecond), w.From, w.Until.Add(-time.Millisecond), w.Until} {
		_, err := a.db.Exec("INSERT INTO delivery_logs(id,device_id,kind,status,created_at) VALUES(?,?,'widget_push','sent',?)", NewID("delivery"), sess.Device.ID, ts.UnixMilli())
		mustPG(t, err)
	}
	if got := read().Window.Push.Accepted - w.Push.Accepted; got != 2 {
		t.Fatalf("half-open day counted %d attempts", got)
	}
}

func TestStatsNoSamples(t *testing.T) {
	if ratio(0, 0) != nil {
		t.Fatal("empty sample must report null")
	}
	if got := ratio(0, 1); got == nil || *got != 0 {
		t.Fatal("one failure must report zero")
	}
	if _, err := ReadStats(t.Context(), "postgres://%sensitive", false); err == nil || bytes.Contains([]byte(err.Error()), []byte("sensitive")) {
		t.Fatal("invalid DSN was accepted or disclosed")
	}
}
