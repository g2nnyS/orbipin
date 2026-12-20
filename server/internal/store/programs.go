package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/orbipin/orbipin/server/internal/model"
)

var (
	ErrProgramNotFound = errors.New("program not found")
	ErrNameTaken       = errors.New("program name already exists")
)

type CreateProgramData struct {
	Name        string
	Source      string
	Permissions model.Permissions
	Triggers    []TriggerSpec
	Enabled     bool
}

type UpdateProgramData struct {
	ExpectedUpdatedAt *int64
	Name              *string
	Source            *string
	Permissions       *model.Permissions
	Triggers          *[]TriggerSpec
	Enabled           *bool
}

func (s *Store) CreateProgram(d CreateProgramData) (*model.ProgramDetail, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id := NewID("prg")
	if err := tx.insertProgram(id, NewID("prv"), d); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetProgramDetail(id)
}

func (tx *transaction) insertProgram(id, versionID string, d CreateProgramData) error {
	now := model.NowMs()
	permsJSON, _ := json.Marshal(d.Permissions.Normalize())
	if _, err := tx.Exec(`INSERT INTO programs(id, name, enabled, permissions, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?)`,
		id, d.Name, boolInt(d.Enabled), string(permsJSON), now, now); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrNameTaken
		}
		return err
	}
	if _, err := tx.Exec(`INSERT INTO program_versions(id, program_id, version, source, permissions, created_at) VALUES(?, ?, 1, ?, ?, ?)`,
		versionID, id, d.Source, string(permsJSON), now); err != nil {
		return err
	}
	if tx.db.scope != "" && len(d.Triggers) > MaxTriggers {
		return ErrTriggerLimit
	}
	for _, spec := range d.Triggers {
		if err := insertTrigger(tx, id, spec, now); err != nil {
			return err
		}
	}
	if err := tx.checkProgramLimits(id, true); err != nil {
		return err
	}
	return nil
}

func (s *Store) UpdateProgram(id string, d UpdateProgramData) (*model.ProgramDetail, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var name, source, permsJSON string
	var enabled bool
	var version int
	var updated int64
	err = tx.QueryRow(`SELECT p.name,p.enabled,v.permissions,v.version,v.source,p.updated_at
        FROM programs p JOIN program_versions v ON v.program_id=p.id
        WHERE p.id=? ORDER BY v.version DESC LIMIT 1`, id).Scan(&name, &enabled, &permsJSON, &version, &source, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProgramNotFound
	}
	if err != nil {
		return nil, err
	}

	if d.ExpectedUpdatedAt != nil && *d.ExpectedUpdatedAt != updated {
		return nil, ErrProgramChanged
	}
	previousEnabled := enabled
	if d.Name != nil {
		name = *d.Name
	}
	if d.Enabled != nil {
		enabled = *d.Enabled
	}

	// Version IDs bind both compiled code and explicit secret grants. A
	// metadata-only edit (including reordered permissions) keeps the version.
	changed := false
	if d.Source != nil && *d.Source != source {
		source = *d.Source
		changed = true
	}
	if d.Permissions != nil {
		var current model.Permissions
		if err := json.Unmarshal([]byte(permsJSON), &current); err != nil {
			return nil, err
		}
		next := d.Permissions.Normalize()
		if !permissionsEqual(next, current) {
			raw, err := json.Marshal(next)
			if err != nil {
				return nil, err
			}
			permsJSON = string(raw)
			changed = true
		}
	}

	// Strictly monotonic even when two edits land in one millisecond.
	now := max(model.NowMs(), updated+1)
	if err := tx.changeWidgets(func() error {
		_, err := tx.Exec(`UPDATE programs SET name=?,enabled=?,permissions=?,updated_at=? WHERE id=?`, name, boolInt(enabled), permsJSON, now, id)
		return err
	}); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrNameTaken
		}
		return nil, err
	}
	if changed {
		if _, err := tx.Exec(`INSERT INTO program_versions(id,program_id,version,source,permissions,created_at)
            VALUES(?,?,?,?,?,?)`, NewID("prv"), id, version+1, source, permsJSON, now); err != nil {
			return nil, err
		}
	}
	if d.Triggers != nil {
		if s.hosted && len(*d.Triggers) > MaxTriggers {
			return nil, ErrTriggerLimit
		}
		if err := reconcileTriggers(tx, id, *d.Triggers, now); err != nil {
			return nil, err
		}
		if err := tx.checkProgramLimits(id, false); err != nil {
			return nil, err
		}
	}
	if previousEnabled != enabled {
		if err := queueProgramChange(tx, id, enabled); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetProgramDetail(id)
}

func permissionsEqual(a, b model.Permissions) bool {
	a, b = a.Normalize(), b.Normalize()
	slices.Sort(a.HTTP)
	slices.Sort(b.HTTP)
	slices.Sort(a.Secrets)
	slices.Sort(b.Secrets)
	return a.State == b.State && a.Surfaces == b.Surfaces && a.Notifications == b.Notifications &&
		slices.Equal(a.HTTP, b.HTTP) && slices.Equal(a.Secrets, b.Secrets)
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
	rows, err := tx.Query(`SELECT `+surfaceCols+` FROM surfaces WHERE program_id = ? AND status = 'active'`, id)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE surfaces SET status = 'ended', ended_at = ?, updated_at = ?, version = version + 1 WHERE program_id = ? AND status = 'active'`, now, now, id); err != nil {
		return nil, err
	}
	for i := range ended {
		ended[i].Status = "ended"
		ended[i].Version++
		ended[i].EndedAt = model.FormatMs(now)
		ended[i].UpdatedAt = model.FormatMs(now)
		if err := QueueDelivery(tx, ended[i]); err != nil {
			return nil, err
		}
	}
	// A deleted program loses its foreign key. Do not let a subsequent
	// direct publication accidentally take ownership of its old card.
	if _, err := tx.Exec("UPDATE surfaces SET key=NULL WHERE program_id=?", id); err != nil {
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

func (s *Store) ProgramEnabled(id string) (bool, error) {
	var enabled bool
	err := s.db.QueryRow("SELECT enabled FROM programs WHERE id=?", id).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrProgramNotFound
	}
	return enabled, err
}

const summaryQuery = `SELECT p.id,p.name,p.enabled,p.permissions,p.created_at,p.updated_at,
    (SELECT MAX(version) FROM program_versions WHERE program_id=p.id)
    FROM programs p`

func scanProgram(row rowScanner) (model.ProgramSummary, error) {
	var p model.ProgramSummary
	var raw string
	var created, updated int64
	if err := row.Scan(&p.ID, &p.Name, &p.Enabled, &raw, &created, &updated, &p.LatestVersion); err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(raw), &p.Permissions); err != nil {
		return p, err
	}
	p.Triggers = []model.Trigger{}
	p.CreatedAt = model.FormatMs(created)
	p.UpdatedAt = model.FormatMs(updated)
	return p, nil
}

func (s *Store) ListPrograms() ([]model.ProgramSummary, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(summaryQuery + ` ORDER BY p.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	programs := []model.ProgramSummary{}
	positions := map[string]int{}
	for rows.Next() {
		p, err := scanProgram(rows)
		if err != nil {
			return nil, err
		}
		positions[p.ID] = len(programs)
		programs = append(programs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	triggers, err := readTriggers(tx.Query(`SELECT ` + triggerColumns + ` FROM triggers t ORDER BY t.created_at,t.id`))
	if err != nil {
		return nil, err
	}
	for _, trigger := range triggers {
		i := positions[trigger.ProgramID]
		programs[i].Triggers = append(programs[i].Triggers, trigger)
	}
	return programs, nil
}

func (s *Store) GetProgramDetail(id string) (*model.ProgramDetail, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	summary, err := scanProgram(tx.QueryRow(summaryQuery+` WHERE p.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProgramNotFound
	}
	if err != nil {
		return nil, err
	}
	summary.Triggers, err = listTriggers(tx, id)
	if err != nil {
		return nil, err
	}
	p := model.ProgramDetail{ProgramSummary: summary}
	rows, err := tx.Query(`SELECT version,source,permissions,created_at FROM program_versions WHERE program_id=? ORDER BY version DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v model.ProgramVersion
		var perms string
		var ts int64
		if err := rows.Scan(&v.Version, &v.Source, &perms, &ts); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(perms), &v.Permissions); err != nil {
			return nil, err
		}
		v.CreatedAt = model.FormatMs(ts)
		if v.Version == p.LatestVersion {
			p.Source = v.Source
		}
		p.Versions = append(p.Versions, v)
	}
	return &p, rows.Err()
}
