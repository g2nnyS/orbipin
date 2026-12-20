package store

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
)

func TestLegacyProgramMetadataUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db := executionDB(t, path)
	p, err := db.CreateProgram(CreateProgramData{Name: "legacy", Source: "old", Enabled: true, Permissions: model.DefaultPermissions()})
	mustPG(t, err)
	_, err = db.db.Exec("ALTER TABLE programs DROP COLUMN metadata")
	mustPG(t, err)
	_, err = db.db.Exec("INSERT INTO program_versions(id, program_id, version,source,permissions,created_at) VALUES(?,?,2,?,'{}',?)", NewID("prv"), p.ID, "current", model.NowMs())
	mustPG(t, err)
	db.Close()
	db = executionDB(t, path)
	current, err := db.GetProgramDetail(p.ID)
	mustPG(t, err)
	if current.DisplayName != "" || current.Source != "current" || current.LatestVersion != 2 {
		t.Fatal("wrong legacy program after upgrade")
	}
	change := "new"
	updated, err := db.UpdateProgram(p.ID, UpdateProgramData{Source: &change})
	mustPG(t, err)
	var rows int
	mustPG(t, db.db.QueryRow("SELECT count(*) FROM program_versions WHERE program_id=?", p.ID).Scan(&rows))
	if rows != 2 || updated.Source != "new" || updated.LatestVersion != 3 {
		t.Fatal("upgrading should neither append nor prune old snapshots")
	}
	db.Close()
	db = executionDB(t, path)
	loaded, err := db.GetProgramDetail(p.ID)
	mustPG(t, err)
	if loaded.Source != "new" {
		t.Fatal("current source changed after reopening")
	}
}

func TestProgramMetadataIsolationAndGrantContinuity(t *testing.T) {
	p := pgDirectory(t)
	a, _ := account(t, p)
	b, _ := account(t, p)
	perms := model.DefaultPermissions()
	perms.Secrets = []string{"SERVICE"}
	input := CreateProgramData{Name: "counter", Enabled: true, Source: "test", Permissions: perms, Metadata: model.ProgramMetadata{DisplayName: "Private title"}}
	program, err := a.CreateProgram(input)
	mustPG(t, err)
	input.Metadata.DisplayName = "Other title"
	_, err = b.CreateProgram(input)
	mustPG(t, err)
	mustPG(t, a.SetSecret("SERVICE", "private value"))
	mustPG(t, a.GrantSecrets(program.ID, program.LatestVersion, perms.Secrets))
	job, rev := notificationJob(t, a, program.ID)
	pending := []string{"Daily update"}
	_, err = b.UpdateProgram(program.ID, UpdateProgramData{Behaviors: &pending})
	if !errors.Is(err, ErrProgramNotFound) {
		t.Fatal("foreign metadata editable")
	}
	updated, err := a.UpdateProgram(program.ID, UpdateProgramData{Behaviors: &pending})
	mustPG(t, err)
	if updated.LatestVersion != program.LatestVersion || updated.DisplayName != "Private title" || len(updated.Behaviors) != 1 {
		t.Fatal("bad metadata change")
	}
	if _, ok, err := a.ProgramSecret(program.ID, rev, "SERVICE"); err != nil || !ok {
		t.Fatal("metadata-only edit revoked grant")
	}
	mustPG(t, a.CommitExecution(job, rev, nil, nil))
	others, err := b.ListPrograms()
	mustPG(t, err)
	if len(others) != 1 || others[0].DisplayName != "Other title" || len(others[0].Behaviors) != 0 {
		t.Fatal("metadata leaked to another workspace")
	}
}
