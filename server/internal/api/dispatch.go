package api

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

const deliveryWorkers = 4

// Queues live in Postgres. Local notifications are only hints: the next
// deadline scan also handles restarts, dropped notifications and retries.
func (h *Hosted) notifySched(id string) {
	select {
	case h.wakeSched <- id:
	default:
	}
}

func (h *Hosted) notifyDeliver(id string) {
	select {
	case h.wakeDeliver <- id:
	default:
	}
}

// LastScan reports progress of the actual scheduler, including idle scans.
func (h *Hosted) LastScan() time.Time {
	return time.UnixMilli(h.lastScan.Load())
}

func (h *Hosted) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { h.runScheduler(ctx) })
	wg.Go(func() { h.runDelivery(ctx) })
	wg.Go(func() { h.touches.Run(ctx) })
	wg.Go(func() { h.limits.runSweep(ctx) })
	wg.Wait()
}

func (h *Hosted) runScheduler(ctx context.Context) {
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
		ids, err := h.db.DueScheduleWorkspaces(ctx, model.NowMs())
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
	for ctx.Err() == nil {
		var run <-chan struct{}
		if len(queue) > 0 {
			run = ready
		}
		select {
		case <-ctx.Done():
			return
		case id := <-h.wakeSched:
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
		s := h.ephemeral(id)
		h.runs.background(ctx, id, func(jobCtx context.Context) {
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
				h.notifyDeliver(id)
			}
		})
	}
}

// runDelivery drains APNs widget, Live Activity and alert queues independently
// of script execution, fanning out across workspaces over shared HTTP/2.
func (h *Hosted) runDelivery(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var (
		mu      sync.Mutex
		pending = map[string]bool{}
		active  = map[string]bool{}
		dirty   = map[string]bool{}
		queue   []string
		cond    = sync.NewCond(&mu)
	)
	enqueue := func(id string) {
		mu.Lock()
		if active[id] {
			dirty[id] = true
		} else if !pending[id] {
			pending[id] = true
			queue = append(queue, id)
			cond.Signal()
		}
		mu.Unlock()
	}
	scan := func() {
		ids, err := h.db.DueDeliveryWorkspaces(ctx, model.NowMs())
		if err != nil {
			if ctx.Err() == nil {
				log.Print("could not load delivery work")
			}
			return
		}
		for _, id := range ids {
			enqueue(id)
		}
	}
	var wg sync.WaitGroup
	for range deliveryWorkers {
		wg.Go(func() {
			for {
				mu.Lock()
				for len(queue) == 0 && ctx.Err() == nil {
					cond.Wait()
				}
				if ctx.Err() != nil {
					mu.Unlock()
					return
				}
				id := queue[0]
				queue = queue[1:]
				delete(pending, id)
				active[id] = true
				mu.Unlock()

				s := h.ephemeral(id)
				h.runs.background(ctx, id, s.svc.DrainDelivery)

				mu.Lock()
				delete(active, id)
				if dirty[id] {
					delete(dirty, id)
					if !pending[id] {
						pending[id] = true
						queue = append(queue, id)
						cond.Signal()
					}
				}
				mu.Unlock()
			}
		})
	}
	defer func() {
		mu.Lock()
		cond.Broadcast()
		mu.Unlock()
		wg.Wait()
	}()
	scan()
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-h.wakeDeliver:
			enqueue(id)
		case <-tick.C:
			scan()
		}
	}
}

// workspaceRuns tracks only currently executing background contexts per
// workspace so account deletion cancels in-flight work while idle accounts
// retain zero memory.
type workspaceRuns struct {
	mu      sync.Mutex
	cancels map[string]map[*context.CancelFunc]struct{}
}

func newWorkspaceRuns() *workspaceRuns {
	return &workspaceRuns{cancels: make(map[string]map[*context.CancelFunc]struct{})}
}

func (r *workspaceRuns) background(parent context.Context, ws string, work func(context.Context)) {
	if parent.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	entry := &cancel
	r.mu.Lock()
	set := r.cancels[ws]
	if set == nil {
		set = make(map[*context.CancelFunc]struct{})
		r.cancels[ws] = set
	}
	set[entry] = struct{}{}
	r.mu.Unlock()
	defer func() {
		cancel()
		r.mu.Lock()
		if cur := r.cancels[ws]; cur != nil {
			delete(cur, entry)
			if len(cur) == 0 {
				delete(r.cancels, ws)
			}
		}
		r.mu.Unlock()
	}()
	work(ctx)
}

func (r *workspaceRuns) cancel(ws string) {
	r.mu.Lock()
	set := r.cancels[ws]
	delete(r.cancels, ws)
	r.mu.Unlock()
	for fn := range set {
		(*fn)()
	}
}
