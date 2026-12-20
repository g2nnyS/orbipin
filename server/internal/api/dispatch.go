package api

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

// Queues live in Postgres. Local notifications are only hints: the next
// deadline scan also handles restarts, dropped notifications and retries.
func (h *Hosted) notify(id string) {
	select {
	case h.wake <- id:
	default:
	}
}

// LastScan reports progress of the actual scheduler, including idle scans.
func (h *Hosted) LastScan() time.Time {
	return time.UnixMilli(h.lastScan.Load())
}

func (h *Hosted) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	ready := make(chan struct{})
	close(ready)
	pending := map[string]bool{}
	var queue []string
	enqueue := func(id string) {
		if !pending[id] {
			pending[id] = true
			queue = append(queue, id)
		}
	}
	scan := func() {
		ids, err := h.db.DueWorkspaces(ctx, model.NowMs())
		if err != nil {
			if ctx.Err() == nil {
				log.Print("could not load scheduled work")
			}
			return
		}
		h.lastScan.Store(time.Now().UnixMilli())
		for _, id := range ids {
			enqueue(id)
		}
	}
	scan()
	// The single-core host has one warm runner. Return a busy workspace to
	// the tail after every execution instead of draining a tenant's backlog.
	deliver := make(chan *Server, 128)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for s := range deliver {
			if ctx.Err() != nil {
				return
			}
			s.background(ctx, s.svc.DrainDelivery)
		}
	}()
	defer func() { close(deliver); <-done }()
	for ctx.Err() == nil {
		var run <-chan struct{}
		if len(queue) > 0 {
			run = ready
		}
		select {
		case <-ctx.Done():
			return
		case id := <-h.wake:
			enqueue(id)
			continue
		case <-tick.C:
			scan()
			continue
		case <-run:
		}
		id := queue[0]
		queue = queue[1:]
		delete(pending, id)
		s, err := h.scope(ctx, id)
		if errors.Is(err, sql.ErrNoRows) || ctx.Err() != nil {
			continue
		}
		if err != nil {
			log.Print("scheduled workspace unavailable")
			continue
		}
		s.background(ctx, func(jobCtx context.Context) {
			if err := s.svc.EnqueueDue(jobCtx); err != nil {
				if errors.Is(err, sql.ErrNoRows) || jobCtx.Err() != nil {
					return
				}
				log.Print("schedule update failed")
			}
			n, err := s.svc.ExecuteDueJobs(jobCtx, 1)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) || jobCtx.Err() != nil {
					return
				}
				log.Print("job execution failed")
			} else if n > 0 {
				enqueue(id)
			}
			select {
			case deliver <- s:
			default:
			}
		})
	}
}

// Stop in-flight host requests and scripts on account deletion as well as
// server shutdown. A stale notification carries no authority to run work.
func (s *Server) background(parent context.Context, work func(context.Context)) {
	if s.active.Err() != nil || parent.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(s.active, cancel)
	defer stop()
	defer cancel()
	work(ctx)
}
