package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/orbipin/orbipin/server/internal/cron"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

// EnqueueDue enqueues jobs for due schedule triggers and expires stale surfaces.
func (s *Service) EnqueueDue(ctx context.Context) error {
	now := s.now()
	triggers, err := s.Store.DueScheduleTriggers(now)
	if err != nil {
		return err
	}
	for _, t := range triggers {
		if t.NextRunAtMs == nil {
			continue
		}
		slot := *t.NextRunAtMs
		payload := mustJSON(map[string]any{
			"triggerId": t.ID, "kind": t.Kind, "config": t.Config, "scheduledAtMs": slot,
		})
		triggerID := t.ID
		if _, _, err := s.Store.EnqueueJob(store.EnqueueJobData{
			ProgramID:      t.ProgramID,
			TriggerID:      &triggerID,
			Kind:           "trigger",
			Payload:        payload,
			IdempotencyKey: fmt.Sprintf("trigger:%s:%d", t.ID, slot),
			RunAtMs:        now,
			MaxAttempts:    3,
		}); err != nil {
			return err
		}
		next, err := nextRunForTrigger(t, now)
		if err != nil {
			// Keep the trigger from spinning if its config became invalid.
			next = now + 60_000
		}
		if err := s.Store.SetTriggerNextRun(t.ID, next); err != nil {
			return err
		}
	}

	expired, err := s.Store.ExpireSurfaces(now)
	if err != nil {
		return err
	}
	for i := range expired {
		sf := expired[i]
		s.recordEvent(model.Event{
			Type: "surface.expired", Level: "info", ProgramID: sf.ProgramID, SurfaceID: &sf.ID,
			Message: sf.Title, Data: mustJSON(map[string]any{"version": sf.Version}),
		})
		s.broadcastSurface(&sf, true)
		s.NotifySurfaceEnded(&sf)
	}
	return nil
}

func nextRunForTrigger(t model.Trigger, nowMs int64) (int64, error) {
	switch t.Kind {
	case "interval":
		secs, ok := numericValue(t.Config["everySeconds"])
		if !ok || secs < 1 {
			return 0, errors.New("invalid interval")
		}
		everyMs := int64(secs) * 1000
		base := nowMs
		if t.NextRunAtMs != nil && *t.NextRunAtMs > 0 {
			base = *t.NextRunAtMs
		}
		next := base + everyMs
		if next <= nowMs {
			// Skip missed slots and only schedule the next future slot.
			skipped := (nowMs-next)/everyMs + 1
			next += skipped * everyMs
		}
		return next, nil
	case "cron":
		expr, _ := t.Config["expr"].(string)
		sch, err := cron.Parse(expr)
		if err != nil {
			return 0, err
		}
		next := sch.Next(time.UnixMilli(nowMs))
		if next.IsZero() {
			return 0, errors.New("cron never fires")
		}
		if next.UnixMilli() <= nowMs {
			return nowMs + 60_000, nil
		}
		return next.UnixMilli(), nil
	default:
		return nowMs + 60_000, nil
	}
}

// ExecuteDueJobs claims and executes due jobs synchronously (used by tests and tooling).
func (s *Service) ExecuteDueJobs(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 4
	}
	jobs, err := s.Store.ClaimDueJobs(s.now(), 120_000, limit)
	if err != nil {
		return 0, err
	}
	for _, job := range jobs {
		if err := s.ExecuteJob(ctx, job); err != nil {
			return len(jobs), err
		}
	}
	return len(jobs), nil
}

// ExecuteJob runs one claimed job through the runtime and records the outcome.
func (s *Service) ExecuteJob(ctx context.Context, job model.Job) error {
	now := s.now()
	if job.ExpiresAtMs != nil && now > *job.ExpiresAtMs {
		_ = s.Store.MarkJobSkipped(job.ID, "expired")
		s.recordEvent(model.Event{
			Type: "job.skipped", Level: "info", ProgramID: &job.ProgramID,
			Message: "expired", Data: mustJSON(map[string]any{"jobId": job.ID}),
		})
		return nil
	}
	versionID, _, source, perms, enabled, err := s.Store.GetLatestVersion(job.ProgramID)
	if errors.Is(err, store.ErrProgramNotFound) {
		_ = s.Store.MarkJobSkipped(job.ID, "program removed")
		return nil
	}
	if err != nil {
		return err
	}
	if !enabled {
		_ = s.Store.MarkJobSkipped(job.ID, "program disabled")
		s.recordEvent(model.Event{
			Type: "job.skipped", Level: "info", ProgramID: &job.ProgramID,
			Message: "program disabled", Data: mustJSON(map[string]any{"jobId": job.ID}),
		})
		return nil
	}

	var payload map[string]any
	if len(job.Payload) > 0 {
		_ = json.Unmarshal(job.Payload, &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	trigger := map[string]any{"kind": job.Kind, "id": "", "config": map[string]any{}}
	if job.Kind == "trigger" {
		if tid, ok := payload["triggerId"].(string); ok {
			trigger["id"] = tid
		}
		if kind, ok := payload["kind"].(string); ok {
			trigger["kind"] = kind
		}
		if cfg, ok := payload["config"].(map[string]any); ok {
			trigger["config"] = cfg
		}
	}
	input := map[string]any{
		"trigger": trigger,
		"event":   map[string]any{"id": job.ID, "type": job.Kind, "payload": payload},
		"jobId":   job.ID,
		"now":     model.FormatMs(now),
	}

	timeoutMs := s.Runtime.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = 8000
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	host := s.newProgramHost(job.ProgramID, perms)
	start := time.Now()
	runErr := s.Runtime.Run(runCtx, runtime.RunSpec{
		ProgramID: job.ProgramID, VersionID: versionID, Source: source, Hook: "run", Input: input,
	}, host)
	durationMs := time.Since(start).Milliseconds()

	if runErr != nil {
		errMsg := strings.TrimSpace(runErr.Error())
		if len(errMsg) > 2000 {
			errMsg = errMsg[:2000]
		}
		if job.Attempts >= job.MaxAttempts {
			_ = s.Store.MarkJobFailed(job.ID, errMsg)
			s.recordEvent(model.Event{
				Type: "program.failed", Level: "error", ProgramID: &job.ProgramID,
				Message: "run failed", Data: mustJSON(map[string]any{
					"jobId": job.ID, "attempt": job.Attempts, "error": errMsg, "durationMs": durationMs,
				}),
			})
			return nil
		}
		backoffMs := int64(1000) << (job.Attempts - 1)
		if backoffMs > 30_000 {
			backoffMs = 30_000
		}
		_ = s.Store.MarkJobRetry(job.ID, s.now()+backoffMs, errMsg)
		s.recordEvent(model.Event{
			Type: "program.run", Level: "warn", ProgramID: &job.ProgramID,
			Message: "retry scheduled", Data: mustJSON(map[string]any{
				"jobId": job.ID, "attempt": job.Attempts, "error": errMsg, "retryInMs": backoffMs,
			}),
		})
		return nil
	}
	_ = s.Store.MarkJobDone(job.ID)
	s.recordEvent(model.Event{
		Type: "program.run", Level: "info", ProgramID: &job.ProgramID,
		Message: "completed", Data: mustJSON(map[string]any{
			"jobId": job.ID, "attempt": job.Attempts, "kind": job.Kind, "durationMs": durationMs,
		}),
	})
	return nil
}

// Run is the background scheduler loop used by the server process.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	sem := make(chan struct{}, 4)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.EnqueueDue(ctx)
			for i := 0; i < 4; i++ {
				select {
				case sem <- struct{}{}:
				default:
					i = 4
					continue
				}
				jobs, err := s.Store.ClaimDueJobs(s.now(), 120_000, 1)
				if err != nil || len(jobs) == 0 {
					<-sem
					break
				}
				go func(job model.Job) {
					defer func() { <-sem }()
					_ = s.ExecuteJob(ctx, job)
				}(jobs[0])
			}
		}
	}
}
