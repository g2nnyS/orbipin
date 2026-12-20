package store

import (
	"database/sql"
	"errors"
	"fmt"
)

const (
	MaxPrograms        = 10
	MaxTriggers        = 8
	MaxSchedules       = 5
	MinIntervalSeconds = 300
	MaxQueuedJobs      = 32
)

var (
	ErrProgramLimit  = fmt.Errorf("limit of %d programs per account reached", MaxPrograms)
	ErrTriggerLimit  = fmt.Errorf("a program can have at most %d triggers", MaxTriggers)
	ErrScheduleLimit = fmt.Errorf("an account can have at most %d interval or cron triggers", MaxSchedules)
	ErrIntervalLimit = fmt.Errorf("interval.everySeconds must be at least %d", MinIntervalSeconds)
	ErrQueueFull     = fmt.Errorf("an account can have at most %d pending or running jobs", MaxQueuedJobs)
)

// Writers hold the account lock. Inspect the resulting trigger set rather than
// charging an update twice for rules it is about to replace.
func (tx *transaction) checkProgramLimits(id string, create bool) error {
	if tx.db.scope == "" {
		return nil
	}
	if create {
		var count int
		if err := tx.QueryRow("SELECT count(*) FROM programs WHERE workspace_id=?", tx.db.scope).Scan(&count); err != nil {
			return err
		}
		if count > MaxPrograms {
			return ErrProgramLimit
		}
	}
	var triggers, scheduled, tooFast int
	err := tx.QueryRow(`SELECT
        count(*) FILTER (WHERE program_id=?),
        count(*) FILTER (WHERE kind IN ('interval','cron')),
        count(*) FILTER (WHERE program_id=? AND kind='interval' AND coalesce((config->>'everySeconds')::bigint,0) < ?)
        FROM triggers WHERE workspace_id=?`, id, id, MinIntervalSeconds, tx.db.scope).Scan(&triggers, &scheduled, &tooFast)
	switch {
	case err != nil:
		return err
	case triggers > MaxTriggers:
		return ErrTriggerLimit
	case tooFast != 0:
		return ErrIntervalLimit
	case scheduled > MaxSchedules:
		return ErrScheduleLimit
	}
	return nil
}

// At capacity a retried button press still receives its original job ID.
func (tx *transaction) queueCapacity(key string) (string, error) {
	if tx.db.scope == "" {
		return "", nil
	}
	var count int
	err := tx.QueryRow("SELECT count(*) FROM jobs WHERE workspace_id=? AND status IN ('pending','running')", tx.db.scope).Scan(&count)
	if err != nil || count < MaxQueuedJobs {
		return "", err
	}
	var existing string
	err = tx.QueryRow("SELECT id FROM jobs WHERE workspace_id=? AND idempotency_key=?", tx.db.scope, key).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrQueueFull
	}
	return existing, err
}
