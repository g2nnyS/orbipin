package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/orbipin/orbipin/server/internal/model"
)

var (
	ErrProgramNotFound = errors.New("program not found")
	ErrNameTaken       = errors.New("program name already exists")
)

type TriggerSpec struct {
	Kind        string
	Config      map[string]any
	Enabled     bool
	WebhookKey  string
	NextRunAtMs *int64
}

type CreateProgramData struct {
	Name        string
	Source      string
	Permissions model.Permissions
	Triggers    []TriggerSpec
	Enabled     bool
}

type UpdateProgramData struct {
	Name        *string
	Source      *string
	Permissions *model.Permissions
	Triggers    *[]TriggerSpec
	Enabled     *bool
}

func triggerConfigJSON(cfg map[string]any) string {
	if cfg == nil {
		return "{}"
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func (s *Store) insertTrigger(tx *sql.Tx, programID string, spec TriggerSpec, now int64) error {
	id := NewID("trg")
	var webhookKey any
	if spec.WebhookKey != "" {
		webhookKey = spec.WebhookKey
	}
	var nextRun any
	if spec.NextRunAtMs != nil {
		nextRun = *spec.NextRunAtMs
	}
	_, err := tx.Exec(`INSERT INTO triggers(id, program_id, kind, config, enabled, webhook_key, next_run_at, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		id, programID, spec.Kind, triggerConfigJSON(spec.Config), boolInt(spec.Enabled), webhookKey, nextRun, now)
	return err
}

func (s *Store) CreateProgram(d CreateProgramData) (*model.ProgramDetail, error) {
	now := model.NowMs()
	perms := d.Permissions.Normalize()
	permsJSON, _ := json.Marshal(perms)
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id := NewID("prg")
	if _, err := tx.Exec(`INSERT INTO programs(id, name, enabled, permissions, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
		id, d.Name, boolInt(d.Enabled), string(permsJSON), now, now); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrNameTaken
		}
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO program_versions(id, program_id, version, source, permissions, created_at) VALUES(?, ?, 1, ?, ?, ?)`,
		NewID("prv"), id, d.Source, string(permsJSON), now); err != nil {
		return nil, err
	}
	for _, spec := range d.Triggers {
		if err := s.insertTrigger(tx, id, spec, now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetProgramDetail(id)
}

func (s *Store) UpdateProgram(id string, d UpdateProgramData) (*model.ProgramDetail, error) {
	now := model.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var name, permsJSON string
	var enabled int
	var latestVersion int
	var latestSource string
	err = tx.QueryRow(`SELECT name, enabled, permissions FROM programs WHERE id = ?`, id).Scan(&name, &enabled, &permsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProgramNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := tx.QueryRow(`SELECT version, source FROM program_versions WHERE program_id = ? ORDER BY version DESC LIMIT 1`, id).Scan(&latestVersion, &latestSource); err != nil {
		return nil, err
	}
	var currentPerms model.Permissions
	_ = json.Unmarshal([]byte(permsJSON), &currentPerms)

	newSource := latestSource
	newPerms := currentPerms
	sourceChanged := false
	if d.Source != nil && *d.Source != latestSource {
		newSource = *d.Source
		sourceChanged = true
	}
	if d.Permissions != nil {
		np := d.Permissions.Normalize()
		if !permissionsEqual(np, currentPerms) {
			newPerms = np
			sourceChanged = true
		}
	}
	if d.Name != nil {
		name = *d.Name
	}
	if d.Enabled != nil {
		enabled = boolInt(*d.Enabled)
	}
	newPermsJSON, _ := json.Marshal(newPerms)

	if d.Name != nil {
		if _, err := tx.Exec(`UPDATE programs SET name = ? WHERE id = ?`, name, id); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return nil, ErrNameTaken
			}
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE programs SET enabled = ?, permissions = ?, updated_at = ? WHERE id = ?`, enabled, string(newPermsJSON), now, id); err != nil {
		return nil, err
	}
	if sourceChanged {
		if _, err := tx.Exec(`INSERT INTO program_versions(id, program_id, version, source, permissions, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
			NewID("prv"), id, latestVersion+1, newSource, string(newPermsJSON), now); err != nil {
			return nil, err
		}
	}
	if d.Triggers != nil {
		if _, err := tx.Exec(`DELETE FROM jobs WHERE program_id = ? AND status = 'pending'`, id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`DELETE FROM triggers WHERE program_id = ?`, id); err != nil {
			return nil, err
		}
		for _, spec := range *d.Triggers {
			if err := s.insertTrigger(tx, id, spec, now); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetProgramDetail(id)
}

func permissionsEqual(a, b model.Permissions) bool {
	aj, _ := json.Marshal(a.Normalize())
	bj, _ := json.Marshal(b.Normalize())
	return string(aj) == string(bj)
}

// DeleteProgram removes a program and returns the surfaces it ended.
func (s *Store) DeleteProgram(id string) ([]model.Surface, error) {
	now := model.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var exists string
	if err := tx.QueryRow(`SELECT id FROM programs WHERE id = ?`, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProgramNotFound
	} else if err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT id, program_id, key, title, presentations, view, status, version, created_at, updated_at, ended_at, expires_at FROM surfaces WHERE program_id = ? AND status = 'active'`, id)
	if err != nil {
		return nil, err
	}
	var ended []model.Surface
	for rows.Next() {
		sf, err := scanSurface(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		ended = append(ended, *sf)
	}
	rows.Close()
	if _, err := tx.Exec(`UPDATE surfaces SET status = 'ended', ended_at = ?, updated_at = ?, version = version + 1 WHERE program_id = ? AND status = 'active'`, now, now, id); err != nil {
		return nil, err
	}
	for i := range ended {
		ended[i].Status = "ended"
		ended[i].Version++
		ended[i].EndedAt = model.FormatMs(now)
		ended[i].UpdatedAt = model.FormatMs(now)
	}
	if _, err := tx.Exec(`DELETE FROM jobs WHERE program_id = ? AND status IN ('pending', 'running')`, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`DELETE FROM programs WHERE id = ?`, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ended, nil
}

func (s *Store) ListPrograms() ([]model.ProgramSummary, error) {
	rows, err := s.db.Query(`SELECT id, name, enabled, permissions, created_at, updated_at FROM programs ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	var out []model.ProgramSummary
	for rows.Next() {
		var p model.ProgramSummary
		var perms string
		var enabled int
		var created, updated int64
		if err := rows.Scan(&p.ID, &p.Name, &enabled, &perms, &created, &updated); err != nil {
			rows.Close()
			return nil, err
		}
		p.Enabled = enabled != 0
		_ = json.Unmarshal([]byte(perms), &p.Permissions)
		p.CreatedAt = model.FormatMs(created)
		p.UpdatedAt = model.FormatMs(updated)
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.fillProgramSummary(&out[i]); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []model.ProgramSummary{}
	}
	return out, nil
}

func (s *Store) fillProgramSummary(p *model.ProgramSummary) error {
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM program_versions WHERE program_id = ?`, p.ID).Scan(&p.LatestVersion); err != nil {
		return err
	}
	triggers, err := s.listTriggers(p.ID, nil)
	if err != nil {
		return err
	}
	p.Triggers = triggers
	return nil
}

func (s *Store) listTriggers(programID string, tx *sql.Tx) ([]model.Trigger, error) {
	q := `SELECT id, program_id, kind, config, enabled, webhook_key, next_run_at FROM triggers WHERE program_id = ? ORDER BY created_at ASC, id ASC`
	var rows *sql.Rows
	var err error
	if tx != nil {
		rows, err = tx.Query(q, programID)
	} else {
		rows, err = s.db.Query(q, programID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Trigger{}
	for rows.Next() {
		var t model.Trigger
		var cfg string
		var enabled int
		var webhookKey sql.NullString
		var nextRun sql.NullInt64
		if err := rows.Scan(&t.ID, &t.ProgramID, &t.Kind, &cfg, &enabled, &webhookKey, &nextRun); err != nil {
			return nil, err
		}
		t.Enabled = enabled != 0
		t.Config = map[string]any{}
		_ = json.Unmarshal([]byte(cfg), &t.Config)
		if webhookKey.Valid {
			t.WebhookKey = webhookKey.String
		}
		t.NextRunAtMs = nullInt(nextRun)
		t.NextRunAt = model.FormatMsPtr(t.NextRunAtMs)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetProgramDetail(id string) (*model.ProgramDetail, error) {
	var p model.ProgramDetail
	var perms string
	var enabled int
	var created, updated int64
	err := s.db.QueryRow(`SELECT id, name, enabled, permissions, created_at, updated_at FROM programs WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &enabled, &perms, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProgramNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Enabled = enabled != 0
	_ = json.Unmarshal([]byte(perms), &p.Permissions)
	p.CreatedAt = model.FormatMs(created)
	p.UpdatedAt = model.FormatMs(updated)
	if err := s.fillProgramSummary(&p.ProgramSummary); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT version, source, permissions, created_at FROM program_versions WHERE program_id = ? ORDER BY version DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p.Versions = []model.ProgramVersion{}
	for rows.Next() {
		var v model.ProgramVersion
		var srcPerms string
		var ts int64
		if err := rows.Scan(&v.Version, &v.Source, &srcPerms, &ts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(srcPerms), &v.Permissions)
		v.CreatedAt = model.FormatMs(ts)
		if v.Version == p.LatestVersion {
			p.Source = v.Source
		}
		p.Versions = append(p.Versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) GetLatestVersion(programID string) (versionID string, version int, source string, perms model.Permissions, enabled bool, err error) {
	var enabledInt int
	var permsJSON string
	err = s.db.QueryRow(`SELECT enabled, permissions FROM programs WHERE id = ?`, programID).Scan(&enabledInt, &permsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, "", perms, false, ErrProgramNotFound
	}
	if err != nil {
		return "", 0, "", perms, false, err
	}
	enabled = enabledInt != 0
	err = s.db.QueryRow(`SELECT id, version, source, permissions FROM program_versions WHERE program_id = ? ORDER BY version DESC LIMIT 1`, programID).
		Scan(&versionID, &version, &source, &permsJSON)
	if err != nil {
		return "", 0, "", perms, enabled, err
	}
	_ = json.Unmarshal([]byte(permsJSON), &perms)
	return versionID, version, source, perms, enabled, nil
}

// Trigger and job queries -----------------------------------------------

func (s *Store) DueScheduleTriggers(nowMs int64) ([]model.Trigger, error) {
	rows, err := s.db.Query(`SELECT t.id, t.program_id, t.kind, t.config, t.enabled, t.webhook_key, t.next_run_at
		FROM triggers t JOIN programs p ON p.id = t.program_id
		WHERE t.enabled = 1 AND p.enabled = 1 AND t.kind IN ('interval', 'cron') AND t.next_run_at IS NOT NULL AND t.next_run_at <= ?
		ORDER BY t.next_run_at ASC LIMIT 100`, nowMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Trigger{}
	for rows.Next() {
		var t model.Trigger
		var cfg string
		var enabled int
		var webhookKey sql.NullString
		var next sql.NullInt64
		if err := rows.Scan(&t.ID, &t.ProgramID, &t.Kind, &cfg, &enabled, &webhookKey, &next); err != nil {
			return nil, err
		}
		t.Enabled = enabled != 0
		t.Config = map[string]any{}
		_ = json.Unmarshal([]byte(cfg), &t.Config)
		if webhookKey.Valid {
			t.WebhookKey = webhookKey.String
		}
		t.NextRunAtMs = nullInt(next)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) SetTriggerNextRun(triggerID string, nextMs int64) error {
	_, err := s.db.Exec(`UPDATE triggers SET next_run_at = ? WHERE id = ?`, nextMs, triggerID)
	return err
}

// FindWebhookTrigger finds an enabled webhook trigger with its program.
func (s *Store) FindWebhookTrigger(key string) (*model.Trigger, error) {
	var t model.Trigger
	var cfg, permsJSON string
	var enabled, pEnabled int
	var next sql.NullInt64
	err := s.db.QueryRow(`SELECT t.id, t.program_id, t.kind, t.config, t.enabled, t.next_run_at, p.enabled, p.permissions
		FROM triggers t JOIN programs p ON p.id = t.program_id
		WHERE t.webhook_key = ? AND t.kind = 'webhook' AND t.enabled = 1 AND p.enabled = 1`, key).
		Scan(&t.ID, &t.ProgramID, &t.Kind, &cfg, &enabled, &next, &pEnabled, &permsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.Enabled = enabled != 0
	t.Config = map[string]any{}
	_ = json.Unmarshal([]byte(cfg), &t.Config)
	t.NextRunAtMs = nullInt(next)
	t.ProgramEnabled = pEnabled != 0
	var perms model.Permissions
	_ = json.Unmarshal([]byte(permsJSON), &perms)
	return &t, nil
}

// ActionTriggers returns enabled action triggers matching actionId, optionally scoped to a program.
func (s *Store) ActionTriggers(programID *string, actionID string) ([]model.Trigger, error) {
	q := `SELECT t.id, t.program_id, t.kind, t.config, t.enabled, t.next_run_at
		FROM triggers t JOIN programs p ON p.id = t.program_id
		WHERE t.kind = 'action' AND t.enabled = 1 AND p.enabled = 1 AND json_extract(t.config, '$.actionId') = ?`
	args := []any{actionID}
	if programID != nil {
		q += ` AND t.program_id = ?`
		args = append(args, *programID)
	}
	q += ` ORDER BY t.created_at ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Trigger{}
	for rows.Next() {
		var t model.Trigger
		var cfg string
		var enabled int
		var next sql.NullInt64
		if err := rows.Scan(&t.ID, &t.ProgramID, &t.Kind, &cfg, &enabled, &next); err != nil {
			return nil, err
		}
		t.Enabled = enabled != 0
		t.Config = map[string]any{}
		_ = json.Unmarshal([]byte(cfg), &t.Config)
		out = append(out, t)
	}
	return out, rows.Err()
}

// Program state ---------------------------------------------------------------

func (s *Store) StateGet(programID, key string) ([]byte, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM program_state WHERE program_id = ? AND key = ?`, programID, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return []byte(v), true, nil
}

func (s *Store) StateSet(programID, key string, valueJson []byte) error {
	_, err := s.db.Exec(`INSERT INTO program_state(program_id, key, value, updated_at) VALUES(?, ?, ?, ?) ON CONFLICT(program_id, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		programID, key, string(valueJson), model.NowMs())
	return err
}

func (s *Store) StateDelete(programID, key string) error {
	_, err := s.db.Exec(`DELETE FROM program_state WHERE program_id = ? AND key = ?`, programID, key)
	return err
}

func (s *Store) StateList(programID, prefix string) (map[string]json.RawMessage, error) {
	q := `SELECT key, value FROM program_state WHERE program_id = ?`
	args := []any{programID}
	if prefix != "" {
		q += ` AND key LIKE ? ESCAPE '\'`
		args = append(args, escapeLike(prefix)+"%")
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = json.RawMessage(v)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
