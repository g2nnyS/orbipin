package store

import (
	"database/sql"
	"errors"
	"github.com/orbipin/orbipin/server/internal/model"
)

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
