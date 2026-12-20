package runtime

import (
	"context"
	"net"
)

// NewPreview uses the same one-shot engine and bounded message protocol as
// hosted jobs, in memory. This is a local developer tool, not an OS sandbox.
func NewPreview() *Engine {
	return &Engine{
		MemoryLimit: DefaultMemoryLimit, TimeoutMs: DefaultTimeoutMs,
		remote: &isolated{dial: func(context.Context) (net.Conn, error) {
			host, guest := net.Pipe()
			go func() { defer guest.Close(); _ = RunOnce(guest, guest) }()
			return host, nil
		}},
	}
}
