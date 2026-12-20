package store

import (
	"database/sql"
	"errors"
	"fmt"
)

var ErrGrantConflict = errors.New("the program changed, review its current version before granting access")
var ErrSecretDenied = errors.New("credential access requires approval for this program version")

func (s *Store) GrantedSecrets(id string) ([]string, int, error) {
	var version int
	if err := s.db.QueryRow("SELECT version FROM program_versions WHERE program_id=? ORDER BY version DESC LIMIT 1", id).Scan(&version); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(`SELECT g.name FROM secret_grants g JOIN program_versions v ON g.version_id=v.id WHERE g.program_id=? AND v.version=? ORDER BY g.name`, id, version)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, 0, err
		}
		out = append(out, name)
	}
	return out, version, rows.Err()
}

// Grants bind to exactly the reviewed code and outbound permissions. Editing either
// creates a new version with no grants. Removing a stored secret revokes its grants.
func (s *Store) GrantSecrets(id string, version int, names []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var vid string
	var latest int
	if err = tx.QueryRow("SELECT id,version FROM program_versions WHERE program_id=? ORDER BY version DESC LIMIT 1", id).Scan(&vid, &latest); err != nil {
		return err
	}
	if latest != version {
		return ErrGrantConflict
	}
	if _, err = tx.Exec("DELETE FROM secret_grants WHERE program_id=?", id); err != nil {
		return err
	}
	for _, name := range names {
		res, err := tx.Exec(`INSERT INTO secret_grants(program_id,version_id,name)
   SELECT ?,?,? WHERE EXISTS(SELECT 1 FROM secrets WHERE name=?)
     AND EXISTS(SELECT 1 FROM program_versions v,json_each(v.permissions,'$.secrets') p WHERE v.id=? AND p.value=?)`, id, vid, name, name, vid, name)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("%w: credential must be saved and declared by the selected version", ErrSecretDenied)
		}
	}
	return tx.Commit()
}

func (s *Store) ProgramSecret(id, versionID, name string) (string, bool, error) {
	var value string
	err := s.db.QueryRow(`SELECT s.value FROM secrets s JOIN secret_grants g ON g.name=s.name WHERE g.program_id=? AND g.version_id=? AND s.name=?
 AND g.version_id=(SELECT id FROM program_versions WHERE program_id=? ORDER BY version DESC LIMIT 1)`, id, versionID, name, id).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		var present bool
		if err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM secrets WHERE name=?)", name).Scan(&present); err != nil {
			return "", false, err
		}
		if !present {
			return "", false, nil
		}
		return "", false, ErrSecretDenied
	}
	return value, err == nil, err
}
