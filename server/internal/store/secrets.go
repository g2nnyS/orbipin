package store

import (
	"errors"

	"github.com/orbipin/orbipin/server/internal/model"
)

// UseVault must be called once before serving or creating scoped stores.
func (p *Postgres) UseVault(v *Vault) { p.vault = v }

func (s *Store) openSecret(name, value string) (string, error) {
	if !s.hosted {
		return value, nil
	}
	if s.vault == nil {
		return "", errors.New("credential vault is unavailable")
	}
	return s.vault.open(s.workspaceID, name, value)
}

func (s *Store) SetSecret(name, value string) error {
	if s.hosted {
		if s.vault == nil {
			return errors.New("credential vault is unavailable")
		}
		value = s.vault.seal(s.workspaceID, name, value)
	}
	_, err := s.db.Exec(`INSERT INTO secrets(name, value, updated_at) VALUES(?, ?, ?) ON CONFLICT(`+s.db.key("name")+`) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		name, value, model.NowMs())
	return err
}

func (s *Store) DeleteSecret(name string) error {
	_, err := s.db.Exec(`DELETE FROM secrets WHERE name = ?`, name)
	return err
}

func (s *Store) ListSecrets() ([]model.SecretMeta, error) {
	rows, err := s.db.Query(`SELECT name, updated_at FROM secrets ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SecretMeta{}
	for rows.Next() {
		var m model.SecretMeta
		var ts int64
		if err := rows.Scan(&m.Name, &ts); err != nil {
			return nil, err
		}
		m.UpdatedAt = model.FormatMs(ts)
		out = append(out, m)
	}
	return out, rows.Err()
}
