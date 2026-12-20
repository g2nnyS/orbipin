package api

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestWorkspaceCancellation(t *testing.T) {
	runs := newWorkspaceRuns()
	const ws = "ws_test"
	var tasks sync.WaitGroup
	started := make(chan struct{})
	tasks.Go(func() {
		runs.background(t.Context(), ws, func(ctx context.Context) {
			close(started)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
				t.Error("active work did not stop")
			}
		})
	})
	<-started
	runs.cancel(ws)
	tasks.Wait()
	runs.mu.Lock()
	remaining := len(runs.cancels)
	runs.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected zero retained workspace entries, got %d", remaining)
	}
}
