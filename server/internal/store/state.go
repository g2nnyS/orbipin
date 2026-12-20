package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/orbipin/orbipin/server/internal/model"
)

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

func (s *Store) StateList(programID, prefix string) (map[string]json.RawMessage, error) {
	q := `SELECT key, value FROM program_state WHERE program_id = ?`
	args := []any{programID}
	if prefix != "" {
		if s.hosted {
			q += ` AND starts_with(key, ?)`
		} else {
			q += ` AND instr(key, ?) = 1`
		}
		args = append(args, prefix)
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

// StateChanges uses a nil value for deletion. A JS null is encoded as "null".
type StateChanges map[string]json.RawMessage

func applyState(tx *transaction, programID string, state StateChanges) error {
	if err := tx.checkStateBudget(programID, state); err != nil {
		return err
	}
	var err error
	now := model.NowMs()
	for key, value := range state {
		if value == nil {
			_, err = tx.Exec("DELETE FROM program_state WHERE program_id = ? AND key = ?", programID, key)
		} else {
			_, err = tx.Exec(`INSERT INTO program_state(program_id, key, value, updated_at) VALUES(?, ?, ?, ?)
				ON CONFLICT(`+tx.db.key("program_id,key")+`) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
				programID, key, string(value), now)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
