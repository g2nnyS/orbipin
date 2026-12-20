package store

import (
	"context"
	"database/sql"
	"time"
)

// QueueBacklogged uses the scheduler's read-only scope for one aggregate bit.
// An immediate push has due=0, so measure delivery depth instead of its age.
func (p *Postgres) QueueBacklogged(ctx context.Context, now time.Time) (bool, error) {
	tx, err := p.pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SET LOCAL orbipin.scheduling='on'"); err != nil {
		return false, err
	}
	var lag bool
	err = tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM jobs WHERE status='pending' AND run_at <= $1)
		OR EXISTS(SELECT 1 FROM jobs WHERE status='running' AND lease_until <= $1)
		OR EXISTS(SELECT 1 FROM triggers t JOIN programs p ON p.workspace_id=t.workspace_id AND p.id=t.program_id
			WHERE p.enabled=1 AND t.enabled=1 AND t.kind IN ('cron','interval') AND t.next_run_at <= $1)
		OR EXISTS(SELECT 1 FROM notification_outbox WHERE due <= $1)
		OR EXISTS(SELECT 1 FROM delivery_queue WHERE due <= $2 OFFSET 99 LIMIT 1)`,
		now.Add(-2*time.Minute).UnixMilli(), now.UnixMilli()).Scan(&lag)
	return lag, err
}
