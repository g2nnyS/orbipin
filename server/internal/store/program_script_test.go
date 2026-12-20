package store

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
)

func TestCurrentScriptOnly(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		checkCurrentScript(t, executionDB(t, filepath.Join(t.TempDir(), "program.db")))
	})
	t.Run("postgres", func(t *testing.T) {
		db, _ := account(t, pgDirectory(t))
		checkCurrentScript(t, db)
	})
}

func checkCurrentScript(t *testing.T, s *Store) {
	t.Helper()
	perms := model.DefaultPermissions()
	perms.Secrets = []string{"PRIVATE"}
	perms.Notifications = true
	p, err := s.CreateProgram(CreateProgramData{Name: "current", Source: "old", Enabled: true, Permissions: perms})
	mustPG(t, err)
	mustPG(t, s.SetSecret("PRIVATE", "value"))
	mustPG(t, s.GrantSecrets(p.ID, p.LatestVersion, []string{"PRIVATE"}))
	_, err = s.db.Exec("INSERT INTO devices(id,name,platform,created_at,app_push_token) VALUES('first','Phone','ios',1,'active')")
	mustPG(t, err)
	putNotification(t, s, p.ID, "n1")
	oldJob, oldID := notificationJob(t, s, p.ID)
	if _, ok, err := s.ProgramSecret(p.ID, oldID, "PRIVATE"); err != nil || !ok {
		t.Fatal("approved credential unavailable")
	}
	queued := queueTestJob(t, s, p.ID)
	activeSource := "new"
	current, err := s.UpdateProgram(p.ID, UpdateProgramData{Source: &activeSource})
	mustPG(t, err)
	if current.Source != "new" || current.LatestVersion != p.LatestVersion+1 {
		t.Fatal("wrong current script")
	}
	var count int
	mustPG(t, s.db.QueryRow("SELECT count(*) FROM program_versions WHERE program_id=?", p.ID).Scan(&count))
	if count != 1 {
		t.Fatal("script retained after replacement")
	}
	if err = s.GrantSecrets(p.ID, p.LatestVersion, []string{"PRIVATE"}); !errors.Is(err, ErrGrantConflict) {
		t.Fatal("stale approval accepted")
	}
	if _, ok, err := s.ProgramSecret(p.ID, oldID, "PRIVATE"); ok || !errors.Is(err, ErrSecretDenied) {
		t.Fatal("old worker retained grant")
	}
	if err = s.CommitExecution(oldJob, oldID, nil, nil); !errors.Is(err, ErrProgramChanged) {
		t.Fatalf("stale work: %v", err)
	}
	mustPG(t, s.SkipAttempt(oldJob, "updated"))
	pending := claimJobs(t, s, 100, 1)[0]
	def, err := s.LoadExecution(pending)
	mustPG(t, err)
	if pending.ID != queued || def.Source != activeSource || def.VersionID == oldID {
		t.Fatal("pending job was lost or loaded stale source")
	}
	if _, ok, err := s.ProgramSecret(p.ID, def.VersionID, "PRIVATE"); ok || !errors.Is(err, ErrSecretDenied) {
		t.Fatal("new worker inherited grant")
	}
	stale, err := s.ClaimNotification(model.NowMs())
	mustPG(t, err)
	if stale == nil || stale.SkipReason == "" || stale.Token != "" {
		t.Fatal("stale alert remained routable")
	}
}
