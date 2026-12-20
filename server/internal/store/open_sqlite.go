//go:build !orbipin_check

package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	if path == ":memory:" {
		dsn = "file::memory:?cache=shared&_pragma=foreign_keys(1)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: workspaceDB{pool: db}}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := db.QueryRow("SELECT value FROM settings WHERE key='workspace_id'").Scan(&s.workspaceID); err != nil || s.workspaceID == "" {
		db.Close()
		return nil, fmt.Errorf("invalid workspace id: %v", err)
	}
	return s, nil
}
