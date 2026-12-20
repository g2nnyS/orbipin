package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var incrementalSQL embed.FS

func (p *Postgres) migrate(ctx context.Context) error {
	migrations, err := fs.Sub(incrementalSQL, "migrations")
	if err != nil {
		return err
	}
	return p.applyMigrations(ctx, migrations)
}

// Ship only forward, backward-compatible changes. An older binary can serve
// requests after a rollback without attempting to undo newer migrations.
func (p *Postgres) applyMigrations(ctx context.Context, migrations fs.FS) error {
	// A migration must never run with an identity that can bypass tenant isolation.
	// The session lock also serializes upgrades with pre-Goose binaries.
	var id int64
	var privileged bool
	if err := p.pool.QueryRowContext(ctx, `SELECT hashtext('orbipin.schema')::bigint, rolsuper OR rolbypassrls
 FROM pg_roles WHERE rolname=current_user`).Scan(&id, &privileged); err != nil {
		return err
	}
	if privileged {
		return errors.New("database role must not have SUPERUSER or BYPASSRLS")
	}
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockID(id), lock.WithLockTimeout(1, 5))
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, p.pool, migrations,
		goose.WithTableName("orbipin_schema_history"),
		goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(goose.NewGoMigration(1, &goose.GoFunc{RunTx: bootstrapPostgres}, nil)),
		goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

//go:embed postgres.sql
var initialSchema string

//go:embed postgres_retention.sql
var retentionSchema string

//go:embed postgres_push.sql
var pushOwnership string

//go:embed postgres_notifications.sql
var notificationSchema string

// Goose runs this bridge exactly once. Keep orbipin_migrations at version
// two so pre-Goose binaries still start after a rollback. New changes belong
// in numbered SQL files, never in this bootstrap.
func bootstrapPostgres(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS orbipin_migrations(version integer PRIMARY KEY)"); err != nil {
		return err
	}
	var version, count int
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(version),0), count(*) FROM orbipin_migrations").Scan(&version, &count); err != nil {
		return err
	}
	if version != count || version > 2 {
		return fmt.Errorf("unsupported PostgreSQL baseline %d (%d entries)", version, count)
	}
	if version == 0 {
		if _, err := tx.ExecContext(ctx, initialSchema+"\nINSERT INTO orbipin_migrations (version) VALUES (1)"); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
	}
	if version < 2 {
		if _, err := tx.ExecContext(ctx, retentionSchema+"\nINSERT INTO orbipin_migrations (version) VALUES (2)"); err != nil {
			return fmt.Errorf("add retention indexes: %w", err)
		}
	}

	// These two additions originally shipped without their own version markers.
	var push, notifications bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regprocedure('orbipin_claim_push_route()') IS NOT NULL,
		to_regclass('notification_outbox') IS NOT NULL`).Scan(&push, &notifications); err != nil {
		return err
	}
	if !push {
		if _, err := tx.ExecContext(ctx, pushOwnership); err != nil {
			return fmt.Errorf("protect push routes: %w", err)
		}
	}
	if !notifications {
		if _, err := tx.ExecContext(ctx, notificationSchema); err != nil {
			return fmt.Errorf("install notification outbox: %w", err)
		}
	}
	return nil
}
