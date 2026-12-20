package store

import (
	"context"
	"database/sql"
	"errors"
	"sync"
)

// Rotate through accounts in bounded batches. Maintenance uses ordinary tenant
// transactions so cleanup never needs a role capable of bypassing row security.
type retentionCursor struct {
	mu    sync.Mutex
	after string
}

func (p *Postgres) Prune(ctx context.Context, beforeMs int64) error {
	c := &p.retention
	if !c.mu.TryLock() {
		return nil
	}
	defer c.mu.Unlock()
	const batch = 32
	rows, err := p.pool.QueryContext(ctx, "SELECT workspace_id FROM accounts WHERE workspace_id > $1 ORDER BY workspace_id LIMIT $2", c.after, batch)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var firstErr error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := p.scoped(id).pruneHistory(ctx, beforeMs)
		if err != nil && !errors.Is(err, sql.ErrNoRows) && firstErr == nil {
			firstErr = err
		}
		c.after = id
	}
	if len(ids) < batch {
		c.after = ""
	}
	return firstErr
}

// Retain actionable deduplication keys, ongoing leases and uncertain writes.
// A live activity may start once per cycle, and an existing widget may need a
// final invalidation even when its presentation is no longer requested.
var pruneHistoryStatements = []string{
	`DELETE FROM jobs WHERE id IN (
        SELECT j.id FROM jobs j WHERE j.workspace_id=current_setting('orbipin.workspace') AND j.updated_at < $1 AND j.status IN ('done','failed','skipped')
        AND NOT EXISTS (SELECT 1 FROM job_external_writes WHERE job_id=j.id)
        AND (j.kind!='action' OR NOT EXISTS (SELECT 1 FROM triggers WHERE id=j.trigger_id))
        ORDER BY j.updated_at LIMIT 256)`,
	`DELETE FROM events WHERE id IN (
        SELECT id FROM events WHERE created_at < $1 ORDER BY created_at LIMIT 256)`,
	`DELETE FROM delivery_logs WHERE id IN (
        SELECT l.id FROM delivery_logs l WHERE l.created_at < $1
        AND NOT (l.status='sent'
            AND EXISTS (SELECT 1 FROM devices WHERE id=l.device_id AND revoked_at IS NULL)
            AND (
                (l.kind='liveactivity_start' AND EXISTS (
                    SELECT 1 FROM surfaces WHERE id=l.surface_id AND cycle=l.cycle AND status='active'))
                OR (l.kind='widget_push' AND NOT EXISTS (
                    SELECT 1 FROM delivery_logs newer WHERE newer.device_id=l.device_id AND newer.surface_id=l.surface_id
                    AND newer.kind='widget_push' AND newer.status='sent'
                    AND (newer.created_at,newer.id)>(l.created_at,l.id)))
            ))
        ORDER BY l.created_at LIMIT 256)`,
}

func (s *Store) pruneHistory(ctx context.Context, beforeMs int64) error {
	tx, err := s.db.beginContext(ctx, true)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range pruneHistoryStatements {
		if _, err = tx.ExecContext(ctx, stmt, beforeMs); err != nil {
			return err
		}
	}
	return tx.Commit()
}
