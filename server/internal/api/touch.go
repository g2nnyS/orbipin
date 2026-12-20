package api

import (
	"context"
	"sync"
	"time"
)

const (
	touchDebounceMs = 45_000
	touchMaxEntries = 4096
	touchFlushEvery = 3 * time.Second
)

type touchKey struct {
	workspace string
	kind      string // "device" or "agent"
	id        string
}

type touchWriter interface {
	TouchDeviceDirect(ctx context.Context, workspaceID, deviceID string, nowMs int64) error
	TouchAgentDirect(ctx context.Context, workspaceID, tokenID string, nowMs int64) error
}

// touchFlusher coalesces last_seen_at and last_used_at updates in memory so
// read-only GET requests never acquire database write locks.
type touchFlusher struct {
	db      touchWriter
	mu      sync.Mutex
	seen    map[touchKey]int64
	pending map[touchKey]int64
}

func newTouchFlusher(db touchWriter) *touchFlusher {
	return &touchFlusher{
		db:      db,
		seen:    make(map[touchKey]int64),
		pending: make(map[touchKey]int64),
	}
}

func (f *touchFlusher) Record(workspaceID, kind, id string, nowMs int64) {
	if f == nil || workspaceID == "" || id == "" {
		return
	}
	k := touchKey{workspace: workspaceID, kind: kind, id: id}
	f.mu.Lock()
	defer f.mu.Unlock()
	if prev, ok := f.seen[k]; ok && nowMs-prev < touchDebounceMs {
		return
	}
	if len(f.seen) >= touchMaxEntries {
		cutoff := nowMs - 2*touchDebounceMs
		for ek, ts := range f.seen {
			if ts < cutoff {
				delete(f.seen, ek)
			}
		}
		if len(f.seen) >= touchMaxEntries {
			clear(f.seen)
		}
	}
	f.seen[k] = nowMs
	if len(f.pending) < touchMaxEntries {
		f.pending[k] = nowMs
	}
}

func (f *touchFlusher) Flush(ctx context.Context) {
	if f == nil || f.db == nil {
		return
	}
	f.mu.Lock()
	if len(f.pending) == 0 {
		f.mu.Unlock()
		return
	}
	batch := f.pending
	f.pending = make(map[touchKey]int64)
	f.mu.Unlock()
	for k, ts := range batch {
		if ctx.Err() != nil {
			return
		}
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if k.kind == "agent" {
			_ = f.db.TouchAgentDirect(reqCtx, k.workspace, k.id, ts)
		} else {
			_ = f.db.TouchDeviceDirect(reqCtx, k.workspace, k.id, ts)
		}
		cancel()
	}
}

func (f *touchFlusher) Run(ctx context.Context) {
	ticker := time.NewTicker(touchFlushEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			f.Flush(flushCtx)
			cancel()
			return
		case <-ticker.C:
			f.Flush(ctx)
		}
	}
}
