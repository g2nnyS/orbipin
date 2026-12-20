package store

import (
	"context"
	"os"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Start before schema initialization. Every pooled connection, including
// concurrent migrators, sees only the schema created by this test.
func migrationDatabase(t *testing.T) *Postgres {
	t.Helper()
	dsn := os.Getenv("ORBIPIN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set ORBIPIN_TEST_POSTGRES to a disposable database with a non-superuser owner")
	}
	cfg, err := pgx.ParseConfig(dsn)
	mustPG(t, err)
	schema := pgx.Identifier{NewID("migration")}.Sanitize()
	cfg.RuntimeParams["search_path"] = schema
	cfg.RuntimeParams["lock_timeout"] = "5000"
	p := &Postgres{pool: stdlib.OpenDB(*cfg)}
	t.Cleanup(func() { p.Close() })
	_, err = p.pool.ExecContext(t.Context(), "CREATE SCHEMA "+schema)
	mustPG(t, err)
	t.Cleanup(func() {
		_, err := p.pool.Exec("DROP SCHEMA " + schema + " CASCADE")
		mustPG(t, err)
	})
	return p
}

func seedPreGoose(t *testing.T, p *Postgres, ctx context.Context) {
	t.Helper()
	tx, err := p.pool.BeginTx(ctx, nil)
	mustPG(t, err)
	defer tx.Rollback()
	mustPG(t, bootstrapPostgres(ctx, tx))
	mustPG(t, tx.Commit())
}

func TestPostgresUpgradeFromSchemaTwo(t *testing.T) {
	for _, tc := range []struct {
		name     string
		metadata bool
	}{{"without metadata", false}, {"already has metadata", true}} {
		t.Run(tc.name, func(t *testing.T) {
			p := migrationDatabase(t)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			seedPreGoose(t, p, ctx)
			if tc.metadata {
				_, err := p.pool.ExecContext(ctx, "ALTER TABLE programs ADD COLUMN metadata TEXT NOT NULL DEFAULT '{}'")
				mustPG(t, err)
			}
			// Both tenants can have the same program ID under forced RLS.
			a, _ := account(t, p)
			b, _ := account(t, p)
			for _, s := range []*Store{a, b} {
				_, err := s.db.Exec("INSERT INTO programs(id,name,created_at,updated_at) VALUES('shared',?,1,1)", s.WorkspaceID())
				mustPG(t, err)
			}
			want := "{}"
			if tc.metadata {
				want = `{"displayName":"Keep me"}`
				_, err := a.db.Exec("UPDATE programs SET metadata=?", want)
				mustPG(t, err)
			}

			var wg sync.WaitGroup
			var results [3]error
			for i := range results {
				wg.Go(func() { results[i] = p.migrate(ctx) })
			}
			wg.Wait()
			for _, err := range results {
				mustPG(t, err)
			}
			mustPG(t, p.migrate(ctx))
			// The previous binary still has to accept the legacy version table.
			seedPreGoose(t, p, ctx)
			var legacy, applied int
			mustPG(t, p.pool.QueryRow("SELECT max(version) FROM orbipin_migrations").Scan(&legacy))
			mustPG(t, p.pool.QueryRow("SELECT count(*) FROM orbipin_schema_history WHERE version_id=2 AND is_applied").Scan(&applied))
			if legacy != 2 || applied != 1 {
				t.Fatalf("legacy version %d, metadata migration applied %d times", legacy, applied)
			}
			for s, metadata := range map[*Store]string{a: want, b: "{}"} {
				var count int
				var name, got string
				mustPG(t, s.db.QueryRow("SELECT count(*), min(name), min(metadata) FROM programs").Scan(&count, &name, &got))
				if count != 1 || name != s.WorkspaceID() || got != metadata {
					t.Fatal("migration changed a tenant's program, metadata or visibility")
				}
			}
		})
	}
}

func TestPostgresMigrationRollsBackAndRetries(t *testing.T) {
	p := migrationDatabase(t)
	ctx := t.Context()
	const second = "-- +goose Up\nINSERT INTO migration_probe(step) VALUES(2);\n"
	files := fstest.MapFS{
		"00002_probe.sql": {Data: []byte("-- +goose Up\nCREATE TABLE migration_probe(step integer PRIMARY KEY);\n")},
		"00003_write.sql": {Data: []byte(second + "SELECT 1/0;\n")},
	}
	if err := p.applyMigrations(ctx, files); err == nil {
		t.Fatal("expected a failed migration")
	}
	check := func(want int) {
		t.Helper()
		var data, history int
		mustPG(t, p.pool.QueryRow("SELECT count(*) FROM migration_probe").Scan(&data))
		mustPG(t, p.pool.QueryRow("SELECT count(*) FROM orbipin_schema_history WHERE version_id=3").Scan(&history))
		if data != want || history != want {
			t.Fatalf("migration left %d rows and %d history entries, want %d each", data, history, want)
		}
	}
	check(0)
	files["00003_write.sql"].Data = []byte(second)
	mustPG(t, p.applyMigrations(ctx, files))
	mustPG(t, p.applyMigrations(ctx, files))
	check(1)
}
