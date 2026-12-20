package runtime

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestModuleInitializationHasSameDeadlineAsHook(t *testing.T) {
	engine := New()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	err := engine.Run(ctx, RunSpec{
		VersionID: "endless",
		Source:    "let n = 0; while (true) { n++; } export function run() {}",
	}, nil)
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("expected an interrupted initialization: %v", err)
	}
	if err := engine.Run(t.Context(), RunSpec{VersionID: "next", Source: "export function run() {}"}, nil); err != nil {
		t.Fatalf("next program was interrupted: %v", err)
	}
}
