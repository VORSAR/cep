package runtime

// Shared helpers for internal/runtime's internal tests (package runtime): the helpers more than one of its test files
// uses.

import (
	"context"
	"testing"

	"github.com/vorsar/cep/internal/event"
)

// raceCalls runs other on its own goroutine and mine on the test's, and returns other's error.
func raceCalls(t *testing.T, ctx context.Context, other, mine func() error) (otherErr, mineErr error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- other() }()
	mineErr = mine()
	return ldErr(t, ctx, done, "the racing call"), mineErr
}

// addPassThroughApp adds a cgApp with a no-op sink.
func addPassThroughApp(t *testing.T, ctx context.Context, r *Runtime) AppID {
	t.Helper()
	id, err := r.Add(ctx, cgApp(t, func(event.Event) error { return nil }))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	return id
}
