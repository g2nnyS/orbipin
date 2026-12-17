package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/orbipin/orbipin/server/internal/model"
)

type EnqueueJobData struct {
	ProgramID      string
	TriggerID      *string
	Kind           string
	Payload        json.RawMessage
	IdempotencyKey string
	RunAtMs        int64
	ExpiresAtMs    *int64
	MaxAttempts    int
}

// EnqueueJob inserts a job unless its idempotency key already exists.
func (s *Store) EnqueueJob(d EnqueueJobData) (string, bool, error) {
	now := model.NowMs()
	if d.MaxAttempts <= 0 {
		d.MaxAttempts = 3
	}
	if len(d.Payload) == 0 {
		d.Payload = json.RawMessage(`{}`)
	}
	id := NewID("job")
	var expires any
	if d.ExpiresAtMs != nil {
		expires = *d.ExpiresAtMs
	}
	res, err := s.db.Exec(`INSERT OR IGNORE INTO jobs(id, program_id, trigger_id, kind, payload, idempotency_key, run_at, expires_at, status, attempts, max_attempts, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'pending', 0, ?, ?, ?)`,
		id, d.ProgramID, d.TriggerID, d.Kind, string(d.Payload), d.IdempotencyKey, d.RunAtMs, expires, d.MaxAttempts, now, now)
	if err != nil {
		return "", false, err
	}
	n, _ := res.RowsAffected()
	if n == 1 {
		return id, true, nil
	}
	var existing string
	if err := s.db.QueryRow(`SELECT id FROM jobs WHERE idempotency_key = ?`, d.IdempotencyKey).Scan(&existing); err != nil {
		return "", false, err
	}
	return existing, false, nil
}

func (s *Store) GetJob(id string) (*model.Job, error) {
	row := s.db.QueryRow(`SELECT id, program_id, trigger_id, kind, payload, idempotency_key, run_at, expires_at, status, attempts, max_attempts, lease_until, last_error FROM jobs WHERE id = ?`, id)
	j, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return j, err
}

func scanJob(row rowScanner) (*model.Job, error) {
	var j model.Job
	var triggerID sql.NullString
	var payload string
	var expires, lease sql.NullInt64
	if err := row.Scan(&j.ID, &j.ProgramID, &triggerID, &j.Kind, &payload, &j.IdempotencyKey, &j.RunAtMs, &expires, &j.Status, &j.Attempts, &j.MaxAttempts, &lease, &j.LastError); err != nil {
		return nil, err
	}
	j.Payload = json.RawMessage(payload)
	if triggerID.Valid {
		j.TriggerID = &triggerID.String
	}
	j.ExpiresAtMs = nullInt(expires)
	j.LeaseUntilMs = nullInt(lease)
	return &j, nil
}

// ClaimDueJobs leases due pending jobs or jobs whose lease expired.
func (s *Store) ClaimDueJobs(nowMs int64, leaseMs int64, limit int) ([]model.Job, error) {
	if limit <= 0 {
		limit = 4
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id, program_id, trigger_id, kind, payload, idempotency_key, run_at, expires_at, status, attempts, max_attempts, lease_until, last_error
		FROM jobs
		WHERE (status = 'pending' AND run_at <= ?) OR (status = 'running' AND lease_until IS NOT NULL AND lease_until <= ?)
		ORDER BY run_at ASC LIMIT ?`, nowMs, nowMs, limit)
	if err != nil {
		return nil, err
	}
	var jobs []model.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, *j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range jobs {
		lease := nowMs + leaseMs
		if _, err := tx.Exec(`UPDATE jobs SET status = 'running', attempts = attempts + 1, lease_until = ?, updated_at = ? WHERE id = ?`, lease, nowMs, jobs[i].ID); err != nil {
			return nil, err
		}
		jobs[i].Status = "running"
		jobs[i].Attempts++
		jobs[i].LeaseUntilMs = &lease
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *Store) MarkJobDone(id string) error {
	_, err := s.db.Exec(`UPDATE jobs SET status = 'done', lease_until = NULL, updated_at = ? WHERE id = ?`, model.NowMs(), id)
	return err
}

func (s *Store) MarkJobRetry(id string, nextRunAtMs int64, errMsg string) error {
	_, err := s.db.Exec(`UPDATE jobs SET status = 'pending', run_at = ?, lease_until = NULL, last_error = ?, updated_at = ? WHERE id = ?`, nextRunAtMs, errMsg, model.NowMs(), id)
	return err
}

func (s *Store) MarkJobFailed(id string, errMsg string) error {
	_, err := s.db.Exec(`UPDATE jobs SET status = 'failed', lease_until = NULL, last_error = ?, updated_at = ? WHERE id = ?`, errMsg, model.NowMs(), id)
	return err
}

func (s *Store) MarkJobSkipped(id string, reason string) error {
	_, err := s.db.Exec(`UPDATE jobs SET status = 'skipped', lease_until = NULL, last_error = ?, updated_at = ? WHERE id = ?`, reason, model.NowMs(), id)
	return err
}
