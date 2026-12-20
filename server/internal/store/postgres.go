package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/orbipin/orbipin/server/internal/billing"
)

// Postgres owns the only pool. Its directory API returns workspace IDs, never
// user data. The caller must still authenticate with the selected Store.
type Postgres struct {
	pool         *sql.DB
	vault        *Vault
	retention    retentionCursor
	widgetPolicy billing.WidgetPolicy
}

//go:embed postgres.sql
var initialSchema string

//go:embed postgres_retention.sql
var retentionSchema string

//go:embed postgres_push.sql
var pushOwnership string

//go:embed postgres_notifications.sql
var notificationSchema string

func OpenPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("PostgreSQL DSN is required")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	cfg.RuntimeParams["statement_timeout"] = "15000"
	cfg.RuntimeParams["idle_in_transaction_session_timeout"] = "15000"
	cfg.RuntimeParams["lock_timeout"] = "5000"
	cfg.RuntimeParams["search_path"] = "public"
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(2 * time.Minute)
	p := &Postgres{pool: db}
	if err = p.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize PostgreSQL: %w", err)
	}
	return p, nil
}

func (p *Postgres) Close() error { return p.pool.Close() }

func (p *Postgres) migrate(ctx context.Context) error {
	tx, err := p.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var bypass bool
	if err = tx.QueryRowContext(ctx, "SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&bypass); err != nil {
		return err
	}
	if bypass {
		return errors.New("database role must not have SUPERUSER or BYPASSRLS")
	}
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('orbipin.schema'))"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS orbipin_migrations(version integer PRIMARY KEY)"); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT coalesce(max(version),0) FROM orbipin_migrations").Scan(&version); err != nil {
		return err
	}
	migrations := []string{initialSchema, retentionSchema}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("unsupported PostgreSQL schema version %d", version)
	}
	for version < len(migrations) {
		if _, err = tx.ExecContext(ctx, migrations[version]); err != nil {
			return fmt.Errorf("apply migration %d: %w", version+1, err)
		}
		version++
		if _, err = tx.ExecContext(ctx, "INSERT INTO orbipin_migrations VALUES($1)", version); err != nil {
			return err
		}
	}
	// A compatible addition to schema 2. Keep enforcing exclusive ownership
	// inside PostgreSQL even if an older application binary is restored.
	var hasPushGuard bool
	if err = tx.QueryRowContext(ctx, "SELECT to_regprocedure('public.orbipin_claim_push_route()') IS NOT NULL").Scan(&hasPushGuard); err != nil {
		return err
	}
	if !hasPushGuard {
		if _, err = tx.ExecContext(ctx, pushOwnership); err != nil {
			return fmt.Errorf("protect push routes: %w", err)
		}
	}
	// Additive schema-2 change. Older releases can still open the database.
	var installed bool
	if err = tx.QueryRowContext(ctx, "SELECT to_regclass('public.notification_outbox') IS NOT NULL").Scan(&installed); err != nil {
		return err
	}
	if !installed {
		if _, err = tx.ExecContext(ctx, notificationSchema); err != nil {
			return fmt.Errorf("install notification outbox: %w", err)
		}
	}
	// An additive column inherits the programs table's forced row security.
	// Avoid taking a DDL lock at every subsequent start.
	var hasMetadata bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_attribute
       WHERE attrelid='public.programs'::regclass AND attname='metadata' AND NOT attisdropped)`).Scan(&hasMetadata); err != nil {
		return err
	}
	if !hasMetadata {
		if _, err = tx.ExecContext(ctx, "ALTER TABLE programs ADD COLUMN metadata TEXT NOT NULL DEFAULT '{}'"); err != nil {
			return fmt.Errorf("install program metadata: %w", err)
		}
	}
	return tx.Commit()
}

func (p *Postgres) scoped(id string) *Store {
	return &Store{
		workspaceID: id,
		hosted:      true,
		vault:       p.vault,
		db:          workspaceDB{pool: p.pool, scope: id, widgetPolicy: p.widgetPolicy},
	}
}

// Scoped returns an ephemeral tenant-bound Store view sharing the pool.
// Every query still binds and verifies the workspace under forced RLS.
func (p *Postgres) Scoped(id string) *Store { return p.scoped(id) }

// AppleWorkspace accepts only verified Apple subjects. An email address, a
// client-selected account ID or a device name must never participate in lookup.
func (p *Postgres) AppleWorkspace(ctx context.Context, sub string) (*Store, error) {
	if strings.TrimSpace(sub) == "" {
		return nil, errors.New("missing Apple subject")
	}
	var id string
	err := p.pool.QueryRowContext(ctx, `INSERT INTO accounts(workspace_id,apple_subject_hash) VALUES($1,$2)
        ON CONFLICT(apple_subject_hash) DO UPDATE SET apple_subject_hash=excluded.apple_subject_hash
        RETURNING workspace_id`, NewID("ws"), HashToken(sub)).Scan(&id)
	if err != nil {
		return nil, err
	}
	return p.scoped(id), nil
}

func (p *Postgres) Workspace(ctx context.Context, id string) (*Store, error) {
	var scope string
	if err := p.pool.QueryRowContext(ctx, "SELECT workspace_id FROM accounts WHERE workspace_id=$1", id).Scan(&scope); err != nil {
		return nil, err
	}
	return p.scoped(scope), nil
}

// DeleteAccount requires a fresh Apple proof for the same workspace. Every
// persisted resource, including revoked sessions and queued jobs, cascades.
func (p *Postgres) DeleteAccount(ctx context.Context, id, sub string) error {
	result, err := p.pool.ExecContext(ctx, "DELETE FROM accounts WHERE workspace_id=$1 AND apple_subject_hash=$2", id, HashToken(sub))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

type TokenAuth struct {
	WorkspaceID string
	TokenID     string
	Kind        string
	DeviceID    *string
	IsAdmin     bool
}

// AuthenticateToken resolves workspace routing and validates the token and
// owning device inside a single read-only PostgreSQL transaction.
func (p *Postgres) AuthenticateToken(ctx context.Context, hash string) (*TokenAuth, error) {
	if hash == "" {
		return nil, sql.ErrNoRows
	}
	tx, err := p.pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT set_config('orbipin.token_hash',$1,true)", hash); err != nil {
		return nil, err
	}
	var ws string
	if err = tx.QueryRowContext(ctx, "SELECT workspace_id FROM tokens WHERE token_hash=$1 AND revoked_at IS NULL", hash).Scan(&ws); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "SELECT set_config('orbipin.workspace',$1,true)", ws); err != nil {
		return nil, err
	}
	var (
		tokID, kind string
		tokDevID    sql.NullString
		devID       sql.NullString
		devRevoked  sql.NullInt64
		isAdmin     int
	)
	err = tx.QueryRowContext(ctx, `SELECT t.id, t.kind, t.device_id, d.id, d.revoked_at, coalesce(d.is_admin, 0)
		FROM tokens t LEFT JOIN devices d ON d.id = t.device_id
		WHERE t.token_hash = $1 AND t.revoked_at IS NULL`, hash).Scan(&tokID, &kind, &tokDevID, &devID, &devRevoked, &isAdmin)
	if err != nil {
		return nil, err
	}
	auth := &TokenAuth{WorkspaceID: ws, TokenID: tokID, Kind: kind, IsAdmin: isAdmin != 0}
	if tokDevID.Valid {
		id := tokDevID.String
		auth.DeviceID = &id
	}
	switch kind {
	case "admin", "agent":
		return auth, nil
	case "device", "manager":
		if !tokDevID.Valid || !devID.Valid || devRevoked.Valid {
			return nil, sql.ErrNoRows
		}
		if kind == "manager" && isAdmin == 0 {
			return nil, sql.ErrNoRows
		}
		return auth, nil
	default:
		return nil, sql.ErrNoRows
	}
}

// TouchDeviceDirect updates last_seen_at without acquiring the account write lock.
func (p *Postgres) TouchDeviceDirect(ctx context.Context, workspaceID, deviceID string, nowMs int64) error {
	return p.touchDirect(ctx, workspaceID,
		"UPDATE devices SET last_seen_at=$1 WHERE id=$2 AND (last_seen_at IS NULL OR last_seen_at < $3)",
		nowMs, deviceID, nowMs-15000)
}

// TouchAgentDirect updates last_used_at without acquiring the account write lock.
func (p *Postgres) TouchAgentDirect(ctx context.Context, workspaceID, tokenID string, nowMs int64) error {
	return p.touchDirect(ctx, workspaceID,
		"UPDATE tokens SET last_used_at=$1 WHERE id=$2 AND kind='agent' AND (last_used_at IS NULL OR last_used_at < $3)",
		nowMs, tokenID, nowMs-15000)
}

func (p *Postgres) touchDirect(ctx context.Context, workspaceID, query string, args ...any) error {
	tx, err := p.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var scope string
	if err = tx.QueryRowContext(ctx, "SELECT set_config('orbipin.workspace', workspace_id, true) FROM accounts WHERE workspace_id=$1", workspaceID).Scan(&scope); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if _, err = tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *Postgres) TokenWorkspace(ctx context.Context, hash string) (string, error) {
	return p.lookup(ctx, "orbipin.token_hash", hash, "SELECT workspace_id FROM tokens WHERE token_hash=$1 AND revoked_at IS NULL")
}

func (p *Postgres) HookWorkspace(ctx context.Context, key string) (string, error) {
	return p.lookup(ctx, "orbipin.webhook_key", key, "SELECT workspace_id FROM triggers WHERE webhook_key=$1 AND enabled=1 AND kind='webhook'")
}

func (p *Postgres) lookup(ctx context.Context, setting, credential, query string) (string, error) {
	if credential == "" {
		return "", sql.ErrNoRows
	}
	tx, err := p.pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT set_config($1,$2,true)", setting, credential); err != nil {
		return "", err
	}
	var id string
	err = tx.QueryRowContext(ctx, query, credential).Scan(&id)
	return id, err
}

// The scheduler scans indexed deadlines once, independent of the number of
// accounts. It receives only workspace IDs. Work is claimed under normal RLS.
func (p *Postgres) DueWorkspaces(ctx context.Context, nowMs int64) ([]string, error) {
	tx, err := p.pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SET LOCAL orbipin.scheduling='on'"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT workspace_id FROM (
        SELECT t.workspace_id,t.next_run_at AS due FROM triggers t
        JOIN programs p ON p.workspace_id=t.workspace_id AND p.id=t.program_id
        WHERE t.enabled=1 AND p.enabled=1 AND t.kind IN ('interval','cron') AND t.next_run_at <= $1
        UNION ALL SELECT workspace_id,run_at FROM jobs WHERE status='pending' AND run_at <= $1
        UNION ALL SELECT workspace_id,lease_until FROM jobs WHERE status='running' AND lease_until <= $1
        UNION ALL SELECT workspace_id,expires_at FROM surfaces WHERE status='active' AND expires_at <= $1
        UNION ALL SELECT workspace_id,due FROM delivery_queue WHERE due <= $1
        UNION ALL SELECT workspace_id,due FROM notification_outbox WHERE due <= $1
    ) q GROUP BY workspace_id ORDER BY min(due),workspace_id`, nowMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// DueScheduleWorkspaces returns workspaces with due triggers, jobs or expiring
// surfaces, placing workspaces with interactive actions/manual runs first.
func (p *Postgres) DueScheduleWorkspaces(ctx context.Context, nowMs int64) ([]string, error) {
	return p.scanDueWorkspaces(ctx, `SELECT workspace_id FROM (
        SELECT t.workspace_id, t.next_run_at AS due, 0 AS prio FROM triggers t
        JOIN programs p ON p.workspace_id=t.workspace_id AND p.id=t.program_id
        WHERE t.enabled=1 AND p.enabled=1 AND t.kind IN ('interval','cron') AND t.next_run_at <= $1
        UNION ALL SELECT workspace_id, run_at, CASE WHEN kind IN ('action','manual') THEN 1 ELSE 0 END FROM jobs WHERE status='pending' AND run_at <= $1
        UNION ALL SELECT workspace_id, lease_until, CASE WHEN kind IN ('action','manual') THEN 1 ELSE 0 END FROM jobs WHERE status='running' AND lease_until <= $1
        UNION ALL SELECT workspace_id, expires_at, 0 FROM surfaces WHERE status='active' AND expires_at <= $1
    ) q GROUP BY workspace_id ORDER BY max(prio) DESC, min(due), workspace_id`, nowMs)
}

// DueDeliveryWorkspaces returns workspaces with pending widget, Live Activity
// or notification deliveries independent of script scheduling.
func (p *Postgres) DueDeliveryWorkspaces(ctx context.Context, nowMs int64) ([]string, error) {
	return p.scanDueWorkspaces(ctx, `SELECT workspace_id FROM (
        SELECT workspace_id, due FROM delivery_queue WHERE due <= $1
        UNION ALL SELECT workspace_id, due FROM notification_outbox WHERE due <= $1
    ) q GROUP BY workspace_id ORDER BY min(due), workspace_id`, nowMs)
}

func (p *Postgres) scanDueWorkspaces(ctx context.Context, query string, nowMs int64) ([]string, error) {
	tx, err := p.pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SET LOCAL orbipin.scheduling='on'"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, query, nowMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
