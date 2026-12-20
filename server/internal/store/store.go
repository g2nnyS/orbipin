package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Store struct {
	workspaceID string
	db          workspaceDB
	hosted      bool
	vault       *Vault
}

// A Store never changes its workspace, including when it shares a connection pool.
func (s *Store) WorkspaceID() string { return s.workspaceID }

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

func (s *Store) Close() error {
	if s.hosted {
		return nil // The directory owns the shared pool.
	}
	return s.db.pool.Close()
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS tokens (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			kind TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			device_id TEXT,
			created_at INTEGER NOT NULL,
			revoked_at INTEGER
		);`,
		`CREATE TABLE IF NOT EXISTS devices (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			platform TEXT NOT NULL,
			model TEXT NOT NULL DEFAULT '',
			os_version TEXT NOT NULL DEFAULT '',
			capabilities TEXT NOT NULL DEFAULT '{}',
			app_push_token TEXT NOT NULL DEFAULT '',
			widget_push_token TEXT NOT NULL DEFAULT '',
			live_activity_start_token TEXT NOT NULL DEFAULT '',
			push_updated_at INTEGER,
			created_at INTEGER NOT NULL,
			last_seen_at INTEGER,
			revoked_at INTEGER
		);`,
		`CREATE TABLE IF NOT EXISTS pairing_codes (
			code TEXT PRIMARY KEY,
			expires_at INTEGER NOT NULL,
			used_at INTEGER,
			created_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS programs (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			enabled INTEGER NOT NULL DEFAULT 1,
			permissions TEXT NOT NULL DEFAULT '{}',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS program_versions (
			id TEXT PRIMARY KEY,
			program_id TEXT NOT NULL REFERENCES programs(id) ON DELETE CASCADE,
			version INTEGER NOT NULL,
			source TEXT NOT NULL,
			permissions TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			UNIQUE(program_id, version)
		);`,
		`CREATE TABLE IF NOT EXISTS triggers (
			id TEXT PRIMARY KEY,
			program_id TEXT NOT NULL REFERENCES programs(id) ON DELETE CASCADE,
			kind TEXT NOT NULL,
			config TEXT NOT NULL DEFAULT '{}',
			enabled INTEGER NOT NULL DEFAULT 1,
			webhook_key TEXT UNIQUE,
			next_run_at INTEGER,
			created_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS jobs (
			id TEXT PRIMARY KEY,
			program_id TEXT NOT NULL REFERENCES programs(id) ON DELETE CASCADE,
			trigger_id TEXT,
			kind TEXT NOT NULL,
			payload TEXT NOT NULL DEFAULT '{}',
			idempotency_key TEXT NOT NULL UNIQUE,
			run_at INTEGER NOT NULL,
			expires_at INTEGER,
			status TEXT NOT NULL DEFAULT 'pending',
			attempts INTEGER NOT NULL DEFAULT 0,
			max_attempts INTEGER NOT NULL DEFAULT 3,
			lease_until INTEGER,
			last_error TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS jobs_due_idx ON jobs(status, run_at);`,
		`CREATE TABLE IF NOT EXISTS program_state (
			program_id TEXT NOT NULL REFERENCES programs(id) ON DELETE CASCADE,
			key TEXT NOT NULL,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY(program_id, key)
		);`,
		`CREATE TABLE IF NOT EXISTS surfaces (
			id TEXT PRIMARY KEY,
			program_id TEXT REFERENCES programs(id) ON DELETE SET NULL,
			key TEXT,
			title TEXT NOT NULL,
			presentations TEXT NOT NULL DEFAULT '["widget"]',
			view TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'active',
			version INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			ended_at INTEGER,
			expires_at INTEGER
		);`,
		`CREATE INDEX IF NOT EXISTS surfaces_scope_idx ON surfaces(program_id, key);`,
		`CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			type TEXT NOT NULL,
			level TEXT NOT NULL DEFAULT 'info',
			program_id TEXT,
			surface_id TEXT,
			device_id TEXT,
			message TEXT NOT NULL DEFAULT '',
			data TEXT NOT NULL DEFAULT '{}',
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS events_created_idx ON events(created_at DESC);`,
		`CREATE TABLE IF NOT EXISTS delivery_logs (
			id TEXT PRIMARY KEY,
			device_id TEXT,
			surface_id TEXT,
			kind TEXT NOT NULL,
			token_suffix TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			error TEXT NOT NULL DEFAULT '',
			payload_bytes INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS live_activities (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL,
			surface_id TEXT NOT NULL,
			activity_id TEXT NOT NULL DEFAULT '',
			push_token TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			ended_at INTEGER
		);`,
		`CREATE INDEX IF NOT EXISTS live_activities_surface_idx ON live_activities(surface_id, ended_at);`,
		`CREATE TABLE IF NOT EXISTS secrets (
			name TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return s.upgrade()
}
