package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/orbipin/orbipin/server/internal/model"
)

type Store struct {
	workspaceID string
	db          *sql.DB
}

// Each database is the persistence boundary for a single workspace.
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
	s := &Store{db: db}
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

func (s *Store) Close() error { return s.db.Close() }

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

func NewID(prefix string) string {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(b)
}

func tokenPrefix(kind string) string {
	switch kind {
	case "admin":
		return "op_adm_"
	case "device":
		return "op_dev_"
	default:
		return "op_agt_"
	}
}

func GenerateToken(kind string) (raw string, hash string) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	raw = tokenPrefix(kind) + base64.RawURLEncoding.EncodeToString(b)
	return raw, HashToken(raw)
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Settings ------------------------------------------------------------------

func (s *Store) GetSetting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Auth ----------------------------------------------------------------------

type AuthToken struct {
	ID        string
	Kind      string
	DeviceID  *string
	RevokedAt *int64
}

func (s *Store) EnsureAdminToken(explicit string) (string, bool, error) {
	_, ok, err := s.GetSetting("admin_token_hash")
	if err != nil {
		return "", false, err
	}
	if ok {
		return "", false, nil
	}
	raw := explicit
	if raw == "" {
		raw, _ = GenerateToken("admin")
	}
	now := model.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR REPLACE INTO settings(key, value) VALUES('admin_token_hash', ?)`, HashToken(raw)); err != nil {
		return "", false, err
	}
	id := NewID("tok")
	if _, err := tx.Exec(`INSERT INTO tokens(id, name, kind, token_hash, created_at) VALUES(?, ?, ?, ?, ?)`,
		id, "bootstrap-admin", "admin", HashToken(raw), now); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	return raw, true, nil
}

func (s *Store) FindToken(hash string) (*AuthToken, error) {
	var t AuthToken
	var deviceID sql.NullString
	var revoked sql.NullInt64
	err := s.db.QueryRow(`SELECT id, kind, device_id, revoked_at FROM tokens WHERE token_hash = ?`, hash).Scan(&t.ID, &t.Kind, &deviceID, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if deviceID.Valid {
		t.DeviceID = &deviceID.String
	}
	if revoked.Valid {
		t.RevokedAt = &revoked.Int64
	}
	return &t, nil
}

func (s *Store) CreateToken(name, kind string, deviceID *string) (string, model.TokenMeta, error) {
	raw, hash := GenerateToken(kind)
	now := model.NowMs()
	id := NewID("tok")
	if name == "" {
		name = kind
	}
	if _, err := s.db.Exec(`INSERT INTO tokens(id, name, kind, token_hash, device_id, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		id, name, kind, hash, deviceID, now); err != nil {
		return "", model.TokenMeta{}, err
	}
	return raw, model.TokenMeta{ID: id, Name: name, Kind: kind, DeviceID: deviceID, CreatedAt: model.FormatMs(now)}, nil
}

func (s *Store) ListTokens() ([]model.TokenMeta, error) {
	rows, err := s.db.Query(`SELECT id, name, kind, device_id, created_at, revoked_at FROM tokens WHERE kind != 'device' ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TokenMeta{}
	for rows.Next() {
		var t model.TokenMeta
		var deviceID sql.NullString
		var created int64
		var revoked sql.NullInt64
		if err := rows.Scan(&t.ID, &t.Name, &t.Kind, &deviceID, &created, &revoked); err != nil {
			return nil, err
		}
		if deviceID.Valid {
			t.DeviceID = &deviceID.String
		}
		t.CreatedAt = model.FormatMs(created)
		if revoked.Valid {
			v := model.FormatMs(revoked.Int64)
			t.RevokedAt = &v
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) RevokeToken(id string) error {
	res, err := s.db.Exec(`UPDATE tokens SET revoked_at = ? WHERE id = ? AND kind != 'admin' AND revoked_at IS NULL`, model.NowMs(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Secrets -------------------------------------------------------------------

func (s *Store) SetSecret(name, value string) error {
	_, err := s.db.Exec(`INSERT INTO secrets(name, value, updated_at) VALUES(?, ?, ?) ON CONFLICT(name) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		name, value, model.NowMs())
	return err
}

func (s *Store) DeleteSecret(name string) error {
	_, err := s.db.Exec(`DELETE FROM secrets WHERE name = ?`, name)
	return err
}

func (s *Store) GetSecret(name string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM secrets WHERE name = ?`, name).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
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

// Events --------------------------------------------------------------------

func (s *Store) InsertEvent(e *model.Event) error {
	if e.ID == "" {
		e.ID = NewID("evt")
	}
	now := model.NowMs()
	e.CreatedAt = model.FormatMs(now)
	if len(e.Data) == 0 {
		e.Data = json.RawMessage(`{}`)
	}
	if e.Level == "" {
		e.Level = "info"
	}
	_, err := s.db.Exec(`INSERT INTO events(id, type, level, program_id, surface_id, device_id, message, data, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.Type, e.Level, e.ProgramID, e.SurfaceID, e.DeviceID, e.Message, string(e.Data), now)
	return err
}

func (s *Store) ListEvents(f model.EventFilter) ([]model.Event, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	var where []string
	var args []any
	if f.Type != "" {
		where = append(where, "type = ?")
		args = append(args, f.Type)
	}
	if f.ProgramID != "" {
		where = append(where, "program_id = ?")
		args = append(args, f.ProgramID)
	}
	if f.SurfaceID != "" {
		where = append(where, "surface_id = ?")
		args = append(args, f.SurfaceID)
	}
	if f.BeforeID != "" {
		var before int64
		err := s.db.QueryRow(`SELECT created_at FROM events WHERE id = ?`, f.BeforeID).Scan(&before)
		if err == nil {
			where = append(where, "(created_at < ? OR (created_at = ? AND id < ?))")
			args = append(args, before, before, f.BeforeID)
		}
	}
	q := `SELECT id, type, level, program_id, surface_id, device_id, message, data, created_at FROM events`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY created_at DESC, id DESC LIMIT ?"
	args = append(args, f.Limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Event{}
	for rows.Next() {
		var e model.Event
		var pid, sid, did sql.NullString
		var data string
		var created int64
		if err := rows.Scan(&e.ID, &e.Type, &e.Level, &pid, &sid, &did, &e.Message, &data, &created); err != nil {
			return nil, err
		}
		e.ProgramID = nullStr(pid)
		e.SurfaceID = nullStr(sid)
		e.DeviceID = nullStr(did)
		e.Data = json.RawMessage(data)
		e.CreatedAt = model.FormatMs(created)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) InsertDelivery(deviceID, surfaceID, kind, token, status, errMsg string, payloadBytes int) error {
	_, err := s.db.Exec(`INSERT INTO delivery_logs(id, device_id, surface_id, kind, token_suffix, status, error, payload_bytes, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		NewID("dlv"), deviceID, surfaceID, kind, tokenSuffix(token), status, errMsg, payloadBytes, model.NowMs())
	return err
}

func (s *Store) HasSentDelivery(deviceID, surfaceID, kind string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(1) FROM delivery_logs WHERE device_id = ? AND surface_id = ? AND kind = ? AND status = 'sent'`, deviceID, surfaceID, kind).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func tokenSuffix(tok string) string {
	if len(tok) <= 6 {
		return tok
	}
	return tok[len(tok)-6:]
}

func nullStr(ns sql.NullString) *string {
	if ns.Valid {
		v := ns.String
		return &v
	}
	return nil
}

func nullInt(n sql.NullInt64) *int64 {
	if n.Valid {
		v := n.Int64
		return &v
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
