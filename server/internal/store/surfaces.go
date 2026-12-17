package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/orbipin/orbipin/server/internal/model"
)

var (
	ErrSurfaceNotFound = errors.New("surface not found")
	ErrSurfaceEnded    = errors.New("surface has ended")
)

type PublishSurfaceData struct {
	ProgramID     *string
	Key           *string
	Title         string
	Presentations []string
	View          json.RawMessage
	ExpiresAtMs   *int64
}

type UpdateSurfaceData struct {
	Title         *string
	Presentations []string
	View          json.RawMessage
	ExpiresAtSet  bool
	ExpiresAtMs   *int64
}

const surfaceCols = `id, program_id, key, title, presentations, view, status, version, created_at, updated_at, ended_at, expires_at`

func scanSurface(row rowScanner) (*model.Surface, error) {
	var sf model.Surface
	var pid, key sql.NullString
	var presentations, viewJSON string
	var created, updated, ended, expires sql.NullInt64
	if err := row.Scan(&sf.ID, &pid, &key, &sf.Title, &presentations, &viewJSON, &sf.Status, &sf.Version, &created, &updated, &ended, &expires); err != nil {
		return nil, err
	}
	if pid.Valid {
		sf.ProgramID = &pid.String
	}
	if key.Valid {
		sf.Key = &key.String
	}
	_ = json.Unmarshal([]byte(presentations), &sf.Presentations)
	if sf.Presentations == nil {
		sf.Presentations = []string{"widget"}
	}
	sf.View = json.RawMessage(viewJSON)
	sf.CreatedAt = model.FormatMs(created.Int64)
	sf.UpdatedAt = model.FormatMs(updated.Int64)
	if ended.Valid {
		sf.EndedAt = model.FormatMs(ended.Int64)
	}
	if expires.Valid {
		sf.ExpiresAt = model.FormatMs(expires.Int64)
	}
	return &sf, nil
}

func (s *Store) PublishSurface(d PublishSurfaceData) (*model.Surface, bool, error) {
	now := model.NowMs()
	presJSON, _ := json.Marshal(d.Presentations)
	tx, err := s.db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()

	var existing *model.Surface
	if d.Key != nil && *d.Key != "" {
		var row *sql.Row
		if d.ProgramID == nil {
			row = tx.QueryRow(`SELECT `+surfaceCols+` FROM surfaces WHERE program_id IS NULL AND key = ? ORDER BY created_at DESC LIMIT 1`, *d.Key)
		} else {
			row = tx.QueryRow(`SELECT `+surfaceCols+` FROM surfaces WHERE program_id = ? AND key = ? ORDER BY created_at DESC LIMIT 1`, *d.ProgramID, *d.Key)
		}
		sf, err := scanSurface(row)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, false, err
		}
		existing = sf
	}

	var id string
	created := false
	if existing != nil {
		id = existing.ID
		var expires any
		if d.ExpiresAtMs != nil {
			expires = *d.ExpiresAtMs
		}
		if _, err := tx.Exec(`UPDATE surfaces SET title = ?, presentations = ?, view = ?, status = 'active', version = version + 1, updated_at = ?, ended_at = NULL, expires_at = ? WHERE id = ?`,
			d.Title, string(presJSON), string(d.View), now, expires, id); err != nil {
			return nil, false, err
		}
	} else {
		id = NewID("srf")
		created = true
		var expires any
		if d.ExpiresAtMs != nil {
			expires = *d.ExpiresAtMs
		}
		if _, err := tx.Exec(`INSERT INTO surfaces(id, program_id, key, title, presentations, view, status, version, created_at, updated_at, expires_at) VALUES(?, ?, ?, ?, ?, ?, 'active', 1, ?, ?, ?)`,
			id, d.ProgramID, d.Key, d.Title, string(presJSON), string(d.View), now, now, expires); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	sf, err := s.GetSurface(id)
	if err != nil {
		return nil, false, err
	}
	return sf, created, nil
}

func (s *Store) UpdateSurface(id string, d UpdateSurfaceData) (*model.Surface, error) {
	now := model.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	cur, err := scanSurface(tx.QueryRow(`SELECT `+surfaceCols+` FROM surfaces WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSurfaceNotFound
	}
	if err != nil {
		return nil, err
	}
	if cur.Status == "ended" {
		return nil, ErrSurfaceEnded
	}
	title := cur.Title
	if d.Title != nil {
		title = *d.Title
	}
	pres := cur.Presentations
	if len(d.Presentations) > 0 {
		pres = d.Presentations
	}
	viewJSON := string(cur.View)
	if len(d.View) > 0 {
		viewJSON = string(d.View)
	}
	expires := cur.ExpiresAt
	var expiresArg any
	if expires != "" {
		if ms, err := model.ParseTime(expires); err == nil {
			expiresArg = ms
		}
	}
	if d.ExpiresAtSet {
		if d.ExpiresAtMs == nil {
			expiresArg = nil
		} else {
			expiresArg = *d.ExpiresAtMs
		}
	}
	presJSON, _ := json.Marshal(pres)
	if _, err := tx.Exec(`UPDATE surfaces SET title = ?, presentations = ?, view = ?, version = version + 1, updated_at = ?, expires_at = ? WHERE id = ?`,
		title, string(presJSON), viewJSON, now, expiresArg, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetSurface(id)
}

func (s *Store) EndSurface(id string, finalView json.RawMessage) (*model.Surface, bool, error) {
	now := model.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	cur, err := scanSurface(tx.QueryRow(`SELECT `+surfaceCols+` FROM surfaces WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, ErrSurfaceNotFound
	}
	if err != nil {
		return nil, false, err
	}
	if cur.Status == "ended" {
		return cur, false, nil
	}
	if len(finalView) > 0 {
		if _, err := tx.Exec(`UPDATE surfaces SET status = 'ended', ended_at = ?, updated_at = ?, version = version + 1, view = ? WHERE id = ?`, now, now, string(finalView), id); err != nil {
			return nil, false, err
		}
	} else {
		if _, err := tx.Exec(`UPDATE surfaces SET status = 'ended', ended_at = ?, updated_at = ?, version = version + 1 WHERE id = ?`, now, now, id); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	sf, err := s.GetSurface(id)
	if err != nil {
		return nil, false, err
	}
	return sf, true, nil
}

func (s *Store) GetSurface(id string) (*model.Surface, error) {
	sf, err := scanSurface(s.db.QueryRow(`SELECT `+surfaceCols+` FROM surfaces WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSurfaceNotFound
	}
	return sf, err
}

func (s *Store) ListSurfaces(status string, limit int) ([]model.Surface, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `SELECT ` + surfaceCols + ` FROM surfaces`
	args := []any{}
	if status != "" {
		q += ` WHERE status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY updated_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Surface{}
	for rows.Next() {
		sf, err := scanSurface(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sf)
	}
	return out, rows.Err()
}

func (s *Store) ActiveSurfaces(nowMs int64) ([]model.Surface, error) {
	rows, err := s.db.Query(`SELECT `+surfaceCols+` FROM surfaces WHERE status = 'active' AND (expires_at IS NULL OR expires_at > ?) ORDER BY updated_at DESC`, nowMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Surface{}
	for rows.Next() {
		sf, err := scanSurface(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sf)
	}
	return out, rows.Err()
}

// ActiveSurfacesForProgram returns active surfaces owned by a program.
func (s *Store) ActiveSurfacesForProgram(programID string) ([]model.Surface, error) {
	rows, err := s.db.Query(`SELECT `+surfaceCols+` FROM surfaces WHERE program_id = ? AND status = 'active' ORDER BY updated_at DESC`, programID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Surface{}
	for rows.Next() {
		sf, err := scanSurface(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sf)
	}
	return out, rows.Err()
}

// ExpireSurfaces ends all active surfaces whose expires_at has passed.
func (s *Store) ExpireSurfaces(nowMs int64) ([]model.Surface, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT `+surfaceCols+` FROM surfaces WHERE status = 'active' AND expires_at IS NOT NULL AND expires_at <= ?`, nowMs)
	if err != nil {
		return nil, err
	}
	var expired []model.Surface
	for rows.Next() {
		sf, err := scanSurface(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		expired = append(expired, *sf)
	}
	rows.Close()
	for i := range expired {
		if _, err := tx.Exec(`UPDATE surfaces SET status = 'ended', ended_at = ?, updated_at = ?, version = version + 1 WHERE id = ?`, nowMs, nowMs, expired[i].ID); err != nil {
			return nil, err
		}
		expired[i].Status = "ended"
		expired[i].EndedAt = model.FormatMs(nowMs)
		expired[i].UpdatedAt = model.FormatMs(nowMs)
		expired[i].Version++
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return expired, nil
}
