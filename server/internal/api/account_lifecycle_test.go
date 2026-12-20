package api

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestWorkspaceCancellation(t *testing.T) {
	s := &Server{}
	s.active, s.stop = context.WithCancel(t.Context())
	var tasks sync.WaitGroup
	started := make(chan struct{})
	tasks.Go(func() {
		s.background(t.Context(), func(ctx context.Context) {
			close(started)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
				t.Error("active work did not stop")
			}
		})
	})
	<-started
	s.stop()
	tasks.Wait()
	s.background(t.Context(), func(context.Context) { t.Fatal("ran stale notification") })
}
